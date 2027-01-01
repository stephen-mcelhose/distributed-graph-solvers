package measurement

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

type nodePair struct {
	source graph.NodeID
	target graph.NodeID
}

type transitionTally struct {
	edgeCounts map[nodePair]float64
	rowTotals  map[graph.NodeID]float64
}

func validateWindowSpec(window WindowSpec) error {
	if window.WindowID == "" {
		return errors.New("window ID cannot be empty")
	}
	if len(window.CapturingStates) == 0 {
		return errors.New("capturing states cannot be empty")
	}
	seen := make(map[graph.NodeID]struct{}, len(window.CapturingStates))
	for _, id := range window.CapturingStates {
		if _, dup := seen[id]; dup {
			return fmt.Errorf("duplicate capturing state %d", id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

func accumulateDirectedTransitionCounts(events []TransitionEvent) (transitionTally, error) {
	if len(events) == 0 {
		return transitionTally{}, errors.New("transition events cannot be empty")
	}

	edgeCounts := make(map[nodePair]float64, len(events))
	rowTotals := make(map[graph.NodeID]float64)

	for _, event := range events {
		if math.IsNaN(event.Weight) || math.IsInf(event.Weight, 0) {
			return transitionTally{}, fmt.Errorf("transition weight must be finite: %v", event.Weight)
		}
		if event.Weight < 0 {
			return transitionTally{}, fmt.Errorf("transition weight cannot be negative: %g", event.Weight)
		}
		if event.Weight == 0 {
			continue
		}
		pair := nodePair{source: event.SourceNode, target: event.TargetNode}
		nextEdge := edgeCounts[pair] + event.Weight
		if !(nextEdge < math.Inf(1)) {
			return transitionTally{}, fmt.Errorf("transition weight sum for (%d -> %d) overflows float64", event.SourceNode, event.TargetNode)
		}
		nextRow := rowTotals[event.SourceNode] + event.Weight
		if !(nextRow < math.Inf(1)) {
			return transitionTally{}, fmt.Errorf("outgoing transition weight total for node %d overflows float64", event.SourceNode)
		}
		edgeCounts[pair] = nextEdge
		rowTotals[event.SourceNode] = nextRow
	}

	return transitionTally{
		edgeCounts: edgeCounts,
		rowTotals:  rowTotals,
	}, nil
}

func normalizeCountsIntoProbabilities(tally transitionTally) []graph.Edge {
	edges := make([]graph.Edge, 0, len(tally.edgeCounts))
	for pair, count := range tally.edgeCounts {
		total := tally.rowTotals[pair.source]
		if total <= 0 {
			continue
		}
		edges = append(edges, graph.Edge{
			SourceNode: pair.source,
			TargetNode: pair.target,
			Weight:     count / total,
		})
	}

	slices.SortFunc(edges, func(a, b graph.Edge) int {
		if diff := cmp.Compare(a.SourceNode, b.SourceNode); diff != 0 {
			return diff
		}
		return cmp.Compare(a.TargetNode, b.TargetNode)
	})
	return edges
}

type metricChannel struct {
	node       graph.NodeID
	metricName string
}

func inspectMetricWindowHygiene(
	events []NodeMetricEvent,
	storageMode graph.StorageMode,
) (HygieneReport, error) {
	if len(events) == 0 {
		return HygieneReport{}, errors.New("metric events cannot be empty")
	}
	if !storageMode.IsValid() {
		return HygieneReport{}, fmt.Errorf("unsupported storage mode %q", storageMode)
	}

	byTimestamp, channelCount, err := groupMetricEventsByInstant(events)
	if err != nil {
		return HygieneReport{}, err
	}

	rawTimestampCount := len(byTimestamp)
	completeSamples := countCompleteTimestamps(byTimestamp, channelCount)
	completeness := float64(completeSamples) / float64(rawTimestampCount)
	needsBucketing := completeness < 0.8
	needsRidge := completeSamples <= channelCount

	recommendedLambda := 0.0
	if needsRidge {
		recommendedLambda = 0.1
	}

	return HygieneReport{
		NodeCount:              channelCount,
		RawTimestampCount:      rawTimestampCount,
		CompleteSampleCount:    completeSamples,
		CompletenessRatio:      completeness,
		NeedsTimeBucketing:     needsBucketing,
		NeedsRidgeShrinkage:    needsRidge,
		RecommendedRidgeLambda: recommendedLambda,
		RecommendedEngine:      recommendSolverEngine(channelCount, storageMode),
	}, nil
}

func groupMetricEventsByInstant(
	events []NodeMetricEvent,
) (map[time.Time]map[metricChannel]struct{}, int, error) {
	streamID := events[0].StreamID
	byTimestamp := make(map[time.Time]map[metricChannel]struct{})
	channelSet := make(map[metricChannel]struct{})

	for _, event := range events {
		if err := validateMetricEventForStream(event, streamID); err != nil {
			return nil, 0, err
		}
		channel := metricChannel{node: event.Node, metricName: event.MetricName}
		channelSet[channel] = struct{}{}

		instant := event.ObservedAt.UTC().Round(0)
		bucket := byTimestamp[instant]
		if bucket == nil {
			bucket = make(map[metricChannel]struct{})
			byTimestamp[instant] = bucket
		}
		if _, exists := bucket[channel]; exists {
			return nil, 0, fmt.Errorf(
				"duplicate metric observation for node %d metric %q at %s",
				event.Node, event.MetricName, instant.Format(time.RFC3339Nano),
			)
		}
		bucket[channel] = struct{}{}
	}
	return byTimestamp, len(channelSet), nil
}

func validateMetricEventForStream(event NodeMetricEvent, expectedStreamID string) error {
	if event.StreamID != expectedStreamID {
		return fmt.Errorf(
			"metric events must belong to a single stream: got %q and %q",
			expectedStreamID, event.StreamID,
		)
	}
	if math.IsNaN(event.Value) || math.IsInf(event.Value, 0) {
		return fmt.Errorf("metric value for node %d must be finite: %v", event.Node, event.Value)
	}
	return nil
}

func countCompleteTimestamps(
	byTimestamp map[time.Time]map[metricChannel]struct{},
	channelCount int,
) int {
	completeSamples := 0
	for _, bucket := range byTimestamp {
		if len(bucket) == channelCount {
			completeSamples++
		}
	}
	return completeSamples
}

func recommendSolverEngine(nodeCount int, storageMode graph.StorageMode) SolverEngine {
	if storageMode == graph.StorageModeSparse && nodeCount <= 60 {
		return SolverEngineSQLiteInDB
	}
	if storageMode == graph.StorageModeDense && nodeCount <= 20 {
		return SolverEngineSQLiteInDB
	}
	return SolverEngineHybridLocal
}
