package detector

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/adapter/otel"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

// PathShiftConfig configures a PathShiftDetector.
type PathShiftConfig struct {
	DetectorID          string
	Aggregation         measurement.EdgeAggregation
	IncludeSojourn      bool
	RegressionThreshold float64
	Hygiene             HygienePolicy
}

// PathShiftDetector monitors reduced TropicalMinPlus shortest-path boundary
// costs across telemetry windows and emits CalibrationProposals whenever a
// boundary pair (src -> dst) regresses beyond RegressionThreshold relative to
// the established baseline window.
type PathShiftDetector struct {
	cfg      PathShiftConfig
	baseline *routing.RouteTable
}

// NewPathShiftDetector validates cfg and constructs a PathShiftDetector.
func NewPathShiftDetector(cfg PathShiftConfig) (*PathShiftDetector, error) {
	if cfg.DetectorID == "" {
		return nil, errors.New("detector ID cannot be empty")
	}
	if !cfg.Aggregation.IsValid() {
		return nil, fmt.Errorf("unsupported edge aggregation %q", cfg.Aggregation)
	}
	if !(0.0 <= cfg.RegressionThreshold && cfg.RegressionThreshold < math.Inf(1)) {
		return nil, fmt.Errorf("regression threshold must be finite and non-negative, got %v", cfg.RegressionThreshold)
	}
	return &PathShiftDetector{cfg: cfg}, nil
}

// ID returns the detector's stable identifier.
func (d *PathShiftDetector) ID() string { return d.cfg.DetectorID }

// Semiring returns SemiringTropicalMinPlus.
func (d *PathShiftDetector) Semiring() SemiringType { return SemiringTropicalMinPlus }

// Evaluate reduces batch onto its CapturingStates using routing.ReduceShortestPaths
// (optionally folding per-node sojourn_ms), gating on HygienePolicy.
//
// The first clean window establishes the baseline RouteTable and emits no
// proposals. Subsequent clean windows emit a CalibrationProposal for every
// boundary pair (src -> dst) whose finite cost increased by strictly more than
// RegressionThreshold.
func (d *PathShiftDetector) Evaluate(
	ctx context.Context,
	batch adapter.NormalizedBatch,
) ([]CalibrationProposal, error) {
	clean, report, err := checkWindowHygiene(batch, d.cfg.Hygiene)
	if err != nil {
		return nil, err
	}
	if !clean {
		return nil, nil
	}

	table, err := d.reduceWindow(ctx, batch)
	if err != nil {
		return nil, err
	}
	if d.baseline == nil {
		d.baseline = &table
		return nil, nil
	}
	return d.compareAgainstBaseline(batch, table, report.CompletenessRatio), nil
}

func (d *PathShiftDetector) reduceWindow(
	ctx context.Context,
	batch adapter.NormalizedBatch,
) (routing.RouteTable, error) {
	sg, err := measurement.BuildSemiringTransitionGraph(batch.Window, batch.Transitions, d.cfg.Aggregation)
	if err != nil {
		return routing.RouteTable{}, err
	}
	if d.cfg.IncludeSojourn && len(batch.NodeMetrics) > 0 {
		sojourn, err := measurement.MeanNodeMetric(batch.NodeMetrics, otel.MetricSojournMS)
		if err != nil {
			return routing.RouteTable{}, err
		}
		sg, err = measurement.FoldTargetSojourn(sg, sojourn)
		if err != nil {
			return routing.RouteTable{}, err
		}
	}

	links := make([]routing.Link, len(sg.Edges))
	for i, e := range sg.Edges {
		links[i] = routing.Link{Source: e.SourceNode, Target: e.TargetNode, Weight: e.Weight}
	}
	return routing.ReduceShortestPaths(ctx, routing.Topology{
		BoundaryRouters: sg.CapturingStates,
		Links:           links,
		Zones:           sg.Subdomains,
	})
}

func (d *PathShiftDetector) compareAgainstBaseline(
	batch adapter.NormalizedBatch,
	current routing.RouteTable,
	completeness float64,
) []CalibrationProposal {
	var proposals []CalibrationProposal
	for _, src := range current.BoundaryRouters {
		for _, dst := range current.BoundaryRouters {
			if src == dst {
				continue
			}
			baseCost, baseOK := d.baseline.At(src, dst)
			curCost, curOK := current.At(src, dst)
			if !baseOK || !curOK || math.IsInf(baseCost, 0) || math.IsInf(curCost, 0) {
				continue
			}
			delta := curCost - baseCost
			if delta > d.cfg.RegressionThreshold {
				knob := fmt.Sprintf("route:%s->%s",
					formatNodeLabel(batch.Registry, src),
					formatNodeLabel(batch.Registry, dst),
				)
				proposals = append(proposals, CalibrationProposal{
					DetectorID:     d.cfg.DetectorID,
					WindowID:       batch.Window.WindowID,
					TargetKnob:     knob,
					SuggestedDelta: delta,
					Confidence:     completeness,
					Evidence:       fmt.Sprintf("boundary cost increased from %.3f to %.3f (+%.3f)", baseCost, curCost, delta),
				})
			}
		}
	}
	return proposals
}
