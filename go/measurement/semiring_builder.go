package measurement

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
)

// EdgeAggregation selects how repeated TransitionEvents on the same directed
// (SourceNode, TargetNode) pair are collapsed into a single semiring edge weight.
type EdgeAggregation string

// Supported EdgeAggregation modes for collapsing repeated directed transitions.
const (
	AggregateSum  EdgeAggregation = "sum"
	AggregateMean EdgeAggregation = "mean"
	AggregateMin  EdgeAggregation = "min"
	AggregateMax  EdgeAggregation = "max"
)

// IsValid reports whether a is a supported edge aggregation mode.
func (a EdgeAggregation) IsValid() bool {
	switch a {
	case AggregateSum, AggregateMean, AggregateMin, AggregateMax:
		return true
	default:
		return false
	}
}

type edgeStats struct {
	sum   float64
	min   float64
	max   float64
	count int
}

// BuildSemiringTransitionGraph aggregates directed TransitionEvents into a
// sparse [reducer.SemiringGraph] pinned to window.CapturingStates.
//
// Absent (u, v) pairs are omitted so downstream reducers treat them as rig.Zero()
// (e.g., +Inf for TropicalMinPlus and 0.0 for SumProduct) rather than 0.0.
func BuildSemiringTransitionGraph(
	window WindowSpec,
	events []TransitionEvent,
	agg EdgeAggregation,
) (reducer.SemiringGraph[float64], error) {
	if err := validateWindowSpec(window); err != nil {
		return reducer.SemiringGraph[float64]{}, err
	}
	if !agg.IsValid() {
		return reducer.SemiringGraph[float64]{}, fmt.Errorf("unsupported edge aggregation %q", agg)
	}
	if len(events) == 0 {
		return reducer.SemiringGraph[float64]{}, errors.New("transition events cannot be empty")
	}

	statsByPair, err := collectEdgeStats(events, agg)
	if err != nil {
		return reducer.SemiringGraph[float64]{}, err
	}

	edges := materializeSemiringEdges(statsByPair, agg)
	return reducer.SemiringGraph[float64]{
		CapturingStates: slices.Clone(window.CapturingStates),
		Edges:           edges,
		Subdomains:      maps.Clone(window.Subdomains),
	}, nil
}

// MeanNodeMetric computes the per-node arithmetic mean of a named non-negative
// metric channel (such as "self_time_ms") across a window's NodeMetricEvents.
func MeanNodeMetric(
	events []NodeMetricEvent,
	metricName string,
) (map[graph.NodeID]float64, error) {
	if metricName == "" {
		return nil, errors.New("metric name cannot be empty")
	}
	sums := make(map[graph.NodeID]float64)
	counts := make(map[graph.NodeID]int)

	for _, ev := range events {
		if ev.MetricName != metricName {
			continue
		}
		if !(0.0 <= ev.Value && ev.Value < math.Inf(1)) {
			return nil, fmt.Errorf("metric %q for node %d must be finite and non-negative, got %v", metricName, ev.Node, ev.Value)
		}
		nextSum := sums[ev.Node] + ev.Value
		if !(nextSum < math.Inf(1)) {
			return nil, fmt.Errorf("metric %q sum for node %d overflows float64", metricName, ev.Node)
		}
		sums[ev.Node] = nextSum
		counts[ev.Node]++
	}

	means := make(map[graph.NodeID]float64, len(sums))
	for node, sum := range sums {
		means[node] = sum / float64(counts[node])
	}
	return means, nil
}

// FoldTargetDwellTime returns a cloned SemiringGraph[float64] whose edge weights
// include target-node dwell time: w'(u -> v) = w(u -> v) + sojournMS[v].
//
// This additive projection is intended for pure transport/transit edge weights
// (not inclusive child span durations, which already include target self time)
// so TropicalMinPlus shortest-path reduction accounts for node dwell time.
func FoldTargetDwellTime(
	sg reducer.SemiringGraph[float64],
	sojournMS map[graph.NodeID]float64,
) (reducer.SemiringGraph[float64], error) {
	if err := validateCapturingStatesUnique(sg.CapturingStates); err != nil {
		return reducer.SemiringGraph[float64]{}, err
	}
	if err := validateSojournMap(sojournMS); err != nil {
		return reducer.SemiringGraph[float64]{}, err
	}

	edges := make([]reducer.SemiringEdge[float64], len(sg.Edges))
	for i, e := range sg.Edges {
		if !(0.0 <= e.Weight && e.Weight < math.Inf(1)) {
			return reducer.SemiringGraph[float64]{}, fmt.Errorf("edge (%d -> %d) weight must be finite and non-negative, got %v", e.SourceNode, e.TargetNode, e.Weight)
		}
		folded := e.Weight + sojournMS[e.TargetNode]
		if !(folded < math.Inf(1)) {
			return reducer.SemiringGraph[float64]{}, fmt.Errorf("folded weight for edge (%d -> %d) overflows float64", e.SourceNode, e.TargetNode)
		}
		edges[i] = reducer.SemiringEdge[float64]{
			SourceNode: e.SourceNode,
			TargetNode: e.TargetNode,
			Weight:     folded,
		}
	}

	return reducer.SemiringGraph[float64]{
		CapturingStates: slices.Clone(sg.CapturingStates),
		Edges:           edges,
		Subdomains:      maps.Clone(sg.Subdomains),
	}, nil
}

// ExpectedInteriorDwellTime computes the expected total holding time spent in
// eliminated interior states Y before hitting CapturingStates X (Trick T-10):
//
//	(I - P_YY) * t_Y = s_Y   <=>   t_Y = (I - P_YY)^-1 * s_Y
//
// where P_YY is the sub-stochastic transition block among interior nodes Y
// (every interior row sum <= 1) and s_Y is the vector of per-node mean sojourn
// times (sojournMS[y], defaulting to 0 for absent entries). Returns an empty
// map when Y is empty, or an error if P is not sub-stochastic or (I - P_YY) is
// singular (an interior trapping class that cannot reach X).
//
// Reference: https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps
func ExpectedInteriorDwellTime(
	markovGraph graph.SystemGraph,
	sojournMS map[graph.NodeID]float64,
) (map[graph.NodeID]float64, error) {
	if markovGraph.OperatorFamily != graph.OperatorFamilyMarkovTransition {
		return nil, fmt.Errorf("expected markov_transition graph, got %q", markovGraph.OperatorFamily)
	}
	if err := validateCapturingStatesUnique(markovGraph.CapturingStates); err != nil {
		return nil, err
	}
	if err := validateSojournMap(sojournMS); err != nil {
		return nil, err
	}

	if err := validateMarkovEdgeProbabilities(markovGraph.Edges); err != nil {
		return nil, err
	}

	interiorNodes := collectInteriorNodes(markovGraph)
	if len(interiorNodes) == 0 {
		return map[graph.NodeID]float64{}, nil
	}

	mat, rhs, err := assembleInteriorSojournSystem(markovGraph.Edges, interiorNodes, sojournMS)
	if err != nil {
		return nil, err
	}
	sol, err := solveLinearSystem(mat, rhs)
	if err != nil {
		return nil, err
	}

	result := make(map[graph.NodeID]float64, len(interiorNodes))
	for i, id := range interiorNodes {
		result[id] = sol[i]
	}
	return result, nil
}

func validateCapturingStatesUnique(states graph.CapturingStates) error {
	if len(states) == 0 {
		return errors.New("capturing states cannot be empty")
	}
	seen := make(map[graph.NodeID]struct{}, len(states))
	for _, id := range states {
		if _, dup := seen[id]; dup {
			return fmt.Errorf("duplicate capturing state %d", id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

func validateMarkovEdgeProbabilities(edges []graph.Edge) error {
	for _, e := range edges {
		if !(0.0 <= e.Weight && e.Weight <= 1.0) {
			return fmt.Errorf("markov edge (%d -> %d) probability must be in [0, 1], got %v", e.SourceNode, e.TargetNode, e.Weight)
		}
	}
	return nil
}

func validateSojournMap(sojournMS map[graph.NodeID]float64) error {
	for node, s := range sojournMS {
		if !(0.0 <= s && s < math.Inf(1)) {
			return fmt.Errorf("sojourn for node %d must be finite and non-negative, got %v", node, s)
		}
	}
	return nil
}

func assembleInteriorSojournSystem(
	edges []graph.Edge,
	interiorNodes []graph.NodeID,
	sojournMS map[graph.NodeID]float64,
) ([][]float64, []float64, error) {
	n := len(interiorNodes)
	idx := make(map[graph.NodeID]int, n)
	mat := make([][]float64, n)
	rhs := make([]float64, n)
	rowSums := make([]float64, n)
	for i, id := range interiorNodes {
		idx[id] = i
		row := make([]float64, n)
		row[i] = 1.0
		mat[i] = row
		rhs[i] = sojournMS[id]
	}

	for _, e := range edges {
		if !(0.0 <= e.Weight && e.Weight <= 1.0) {
			return nil, nil, fmt.Errorf("markov edge (%d -> %d) probability must be in [0, 1], got %v", e.SourceNode, e.TargetNode, e.Weight)
		}
		r, rOK := idx[e.SourceNode]
		if rOK {
			rowSums[r] += e.Weight
			if !(rowSums[r] <= 1.0+1e-12) {
				return nil, nil, fmt.Errorf("interior node %d outgoing probability sum %v exceeds 1.0", e.SourceNode, rowSums[r])
			}
		}
		if c, cOK := idx[e.TargetNode]; rOK && cOK {
			mat[r][c] -= e.Weight
		}
	}
	return mat, rhs, nil
}

func collectEdgeStats(events []TransitionEvent, agg EdgeAggregation) (map[nodePair]edgeStats, error) {
	needsSum := agg == AggregateMean || agg == AggregateSum
	stats := make(map[nodePair]edgeStats, len(events))
	for _, ev := range events {
		if !(0.0 <= ev.Weight && ev.Weight < math.Inf(1)) {
			return nil, fmt.Errorf("transition weight must be finite and non-negative, got %v", ev.Weight)
		}
		pair := nodePair{source: ev.SourceNode, target: ev.TargetNode}
		cur, exists := stats[pair]
		if !exists {
			stats[pair] = edgeStats{sum: ev.Weight, min: ev.Weight, max: ev.Weight, count: 1}
			continue
		}
		if needsSum {
			nextSum := cur.sum + ev.Weight
			if !(nextSum < math.Inf(1)) {
				return nil, fmt.Errorf("transition weight sum for (%d -> %d) overflows float64", ev.SourceNode, ev.TargetNode)
			}
			cur.sum = nextSum
		}
		cur.min = min(cur.min, ev.Weight)
		cur.max = max(cur.max, ev.Weight)
		cur.count++
		stats[pair] = cur
	}
	return stats, nil
}

func materializeSemiringEdges(
	statsByPair map[nodePair]edgeStats,
	agg EdgeAggregation,
) []reducer.SemiringEdge[float64] {
	edges := make([]reducer.SemiringEdge[float64], 0, len(statsByPair))
	for pair, st := range statsByPair {
		edges = append(edges, reducer.SemiringEdge[float64]{
			SourceNode: pair.source,
			TargetNode: pair.target,
			Weight:     reduceEdgeStats(st, agg),
		})
	}
	slices.SortFunc(edges, func(a, b reducer.SemiringEdge[float64]) int {
		if d := cmp.Compare(a.SourceNode, b.SourceNode); d != 0 {
			return d
		}
		return cmp.Compare(a.TargetNode, b.TargetNode)
	})
	return edges
}

func reduceEdgeStats(st edgeStats, agg EdgeAggregation) float64 {
	switch agg {
	case AggregateMean:
		return st.sum / float64(st.count)
	case AggregateMin:
		return st.min
	case AggregateMax:
		return st.max
	default:
		return st.sum
	}
}

func collectInteriorNodes(g graph.SystemGraph) []graph.NodeID {
	capSet := make(map[graph.NodeID]struct{}, len(g.CapturingStates))
	for _, id := range g.CapturingStates {
		capSet[id] = struct{}{}
	}
	interiorSet := make(map[graph.NodeID]struct{})
	for _, e := range g.Edges {
		if _, isCap := capSet[e.SourceNode]; !isCap {
			interiorSet[e.SourceNode] = struct{}{}
		}
		if _, isCap := capSet[e.TargetNode]; !isCap {
			interiorSet[e.TargetNode] = struct{}{}
		}
	}
	interior := make([]graph.NodeID, 0, len(interiorSet))
	for id := range interiorSet {
		interior = append(interior, id)
	}
	slices.Sort(interior)
	return interior
}

// solveLinearSystem solves A*x = b via Gaussian elimination with partial pivoting.
func solveLinearSystem(a [][]float64, b []float64) ([]float64, error) {
	n := len(b)
	for col := range n {
		pivotRow := findPivotRow(a, col)
		if !(math.Abs(a[pivotRow][col]) > 1e-12) {
			return nil, fmt.Errorf("interior sojourn system (I - P_YY) is singular at pivot %d (trapped interior class)", col)
		}
		a[col], a[pivotRow] = a[pivotRow], a[col]
		b[col], b[pivotRow] = b[pivotRow], b[col]
		eliminateColumnBelow(a, b, col)
	}
	return backSubstitute(a, b)
}

func findPivotRow(a [][]float64, col int) int {
	bestRow := col
	bestVal := math.Abs(a[col][col])
	for r := col + 1; r < len(a); r++ {
		if v := math.Abs(a[r][col]); v > bestVal {
			bestVal = v
			bestRow = r
		}
	}
	return bestRow
}

func eliminateColumnBelow(a [][]float64, b []float64, col int) {
	pivot := a[col][col]
	for r := col + 1; r < len(a); r++ {
		factor := a[r][col] / pivot
		a[r][col] = 0
		for c := col + 1; c < len(a); c++ {
			a[r][c] -= factor * a[col][c]
		}
		b[r] -= factor * b[col]
	}
}

func backSubstitute(a [][]float64, b []float64) ([]float64, error) {
	n := len(b)
	x := make([]float64, n)
	for r := n - 1; r >= 0; r-- {
		sum := b[r]
		for c := r + 1; c < n; c++ {
			sum -= a[r][c] * x[c]
		}
		val := sum / a[r][r]
		if !(val-val == 0.0) {
			return nil, fmt.Errorf("interior sojourn back-substitution overflowed at row %d: %v", r, val)
		}
		x[r] = val
	}
	return x, nil
}
