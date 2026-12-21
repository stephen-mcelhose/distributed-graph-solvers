package measurement

import "github.com/stephen-mcelhose/distributed-graph-solvers/go/internal/graph"

type nodePair struct {
	source graph.NodeID
	target graph.NodeID
}

type transitionTally struct {
	edgeCounts map[nodePair]float64
	rowTotals  map[graph.NodeID]float64
}

func validateWindowSpec(window WindowSpec) error {
	return errUnimplemented
}

func accumulateDirectedTransitionCounts(events []TransitionEvent) (transitionTally, error) {
	return transitionTally{}, errUnimplemented
}

func normalizeCountsIntoProbabilities(tally transitionTally) []graph.Edge {
	return nil
}

func inspectMetricWindowHygiene(
	events []NodeMetricEvent,
	storageMode graph.StorageMode,
) (HygieneReport, error) {
	return HygieneReport{}, errUnimplemented
}
