package reducer

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/internal/graph"
)

func TestStateReducer_Properties(t *testing.T) {
	stateReducer, err := NewStateReducer(DefaultConditioningPolicy())
	require.NoError(t, err)
	policy := DefaultConditioningPolicy()

	type testCase struct {
		name  string
		check func(rt *rapid.T)
	}

	testCases := []testCase{
		{
			name: "MUST keep reduced SPD boundary operator finite, symmetric, and positive-diagonal across arbitrary NodeIDs",
			check: func(rt *rapid.T) {
				sg := drawRandomSPDGraph(rt)
				got, err := stateReducer.ReduceToCapturingStates(t.Context(), sg)
				require.NoError(rt, err)
				assertSymmetricPositiveDiagonal(rt, got.Values)
			},
		},
		{
			name: "MUST preserve finite non-negative entries and unit row sums on random Markov chains (Meyer stochastic complement)",
			check: func(rt *rapid.T) {
				sg := drawRandomMarkovGraph(rt)
				got, err := stateReducer.ReduceToCapturingStates(t.Context(), sg)
				require.NoError(rt, err)
				assertRowStochastic(rt, got.Values)
			},
		},
		{
			name: "MUST match sequential reduction in parallel ReduceAcrossSubdomains when subdomains share no backdoor edges",
			check: func(rt *rapid.T) {
				sg := drawSeparatedSubdomainSPDGraph(rt)
				seq, err := stateReducer.ReduceToCapturingStates(t.Context(), sg)
				require.NoError(rt, err)

				par, err := stateReducer.ReduceAcrossSubdomains(t.Context(), sg)
				require.NoError(rt, err)
				requireMatrixClose(t, seq.Values, par.Values, 1e-10)
			},
		},
		{
			name: "MUST keep 2x2 Frobenius conditioning verdict invariant under uniform positive rescaling",
			check: func(rt *rapid.T) {
				p00 := rapid.Float64Range(1.0, 10.0).Draw(rt, "p00")
				p11 := rapid.Float64Range(1.0, 10.0).Draw(rt, "p11")
				p01 := rapid.Float64Range(-0.4, 0.4).Draw(rt, "p01")
				p10 := rapid.Float64Range(-0.4, 0.4).Draw(rt, "p10")
				alpha := math.Pow(10, rapid.Float64Range(-50, 50).Draw(rt, "scaleExp"))

				_, errBase := evaluatePivotPairConditioning(p00, p01, p10, p11, policy)
				_, errScaled := evaluatePivotPairConditioning(alpha*p00, alpha*p01, alpha*p10, alpha*p11, policy)
				require.Equal(rt, errBase == nil, errScaled == nil)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rapid.Check(t, tc.check)
		})
	}
}

func drawRandomSPDGraph(rt *rapid.T) graph.SystemGraph {
	numCapturing := rapid.IntRange(2, 5).Draw(rt, "numCapturing")
	numInternal := rapid.IntRange(1, 7).Draw(rt, "numInternal")
	totalNodes := numCapturing + numInternal

	allNodes := make([]graph.NodeID, totalNodes)
	for i := range totalNodes {
		allNodes[i] = graph.NodeID(100 + i*17)
	}

	edges := drawSymmetricDiagonallyDominantEdges(rt, allNodes, nil)
	return graph.SystemGraph{
		DatasetID:       "rapid-spd",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates(allNodes[:numCapturing]),
		Edges:           edges,
	}
}

func drawSeparatedSubdomainSPDGraph(rt *rapid.T) graph.SystemGraph {
	numCapturing := rapid.IntRange(2, 4).Draw(rt, "numCapturing")
	subASize := rapid.IntRange(1, 3).Draw(rt, "subASize")
	subBSize := rapid.IntRange(1, 3).Draw(rt, "subBSize")
	total := numCapturing + subASize + subBSize

	nodes := make([]graph.NodeID, total)
	for i := range total {
		nodes[i] = graph.NodeID(i + 1)
	}
	subdomains := make(map[graph.NodeID]graph.SubdomainID, subASize+subBSize)
	for _, n := range nodes[numCapturing : numCapturing+subASize] {
		subdomains[n] = "sub-a"
	}
	for _, n := range nodes[numCapturing+subASize:] {
		subdomains[n] = "sub-b"
	}

	edges := drawSymmetricDiagonallyDominantEdges(rt, nodes, subdomains)
	return graph.SystemGraph{
		DatasetID:       "rapid-parallel",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates(nodes[:numCapturing]),
		Edges:           edges,
		Subdomains:      subdomains,
	}
}

func drawSymmetricDiagonallyDominantEdges(
	rt *rapid.T,
	nodes []graph.NodeID,
	subdomains map[graph.NodeID]graph.SubdomainID,
) []graph.Edge {
	total := len(nodes)
	rowAbsSum := make([]float64, total)
	var edges []graph.Edge

	for i := range total {
		for j := i + 1; j < total; j++ {
			if isCrossSubdomainPair(nodes[i], nodes[j], subdomains) {
				continue
			}
			if !rapid.Bool().Draw(rt, "hasEdge") {
				continue
			}
			w := rapid.Float64Range(-0.8, 0.8).Draw(rt, "weight")
			if w == 0 {
				continue
			}
			edges = append(edges,
				graph.Edge{SourceNode: nodes[i], TargetNode: nodes[j], Weight: w},
				graph.Edge{SourceNode: nodes[j], TargetNode: nodes[i], Weight: w},
			)
			rowAbsSum[i] += math.Abs(w)
			rowAbsSum[j] += math.Abs(w)
		}
	}
	for i := range total {
		diag := rowAbsSum[i] + rapid.Float64Range(1.0, 3.0).Draw(rt, "diagMargin")
		edges = append(edges, graph.Edge{SourceNode: nodes[i], TargetNode: nodes[i], Weight: diag})
	}
	return edges
}

func isCrossSubdomainPair(
	a, b graph.NodeID,
	subdomains map[graph.NodeID]graph.SubdomainID,
) bool {
	if subdomains == nil {
		return false
	}
	subA, okA := subdomains[a]
	subB, okB := subdomains[b]
	return okA && okB && subA != subB
}

func drawRandomMarkovGraph(rt *rapid.T) graph.SystemGraph {
	numCapturing := rapid.IntRange(2, 4).Draw(rt, "numCapturing")
	numInternal := rapid.IntRange(1, 6).Draw(rt, "numInternal")
	totalNodes := numCapturing + numInternal

	allNodes := make([]graph.NodeID, totalNodes)
	for i := range totalNodes {
		allNodes[i] = graph.NodeID(10 + i*3)
	}

	var edges []graph.Edge
	for i := range totalNodes {
		edges = append(edges, drawStochasticRow(rt, allNodes, i, numCapturing)...)
	}
	return graph.SystemGraph{
		DatasetID:       "rapid-markov",
		OperatorFamily:  graph.OperatorFamilyMarkovTransition,
		CapturingStates: graph.CapturingStates(allNodes[:numCapturing]),
		Edges:           edges,
	}
}

func drawStochasticRow(
	rt *rapid.T,
	allNodes []graph.NodeID,
	rowIdx int,
	numCapturing int,
) []graph.Edge {
	totalNodes := len(allNodes)
	raw := make([]float64, totalNodes)
	exitTarget := rapid.IntRange(0, numCapturing-1).Draw(rt, "exitTarget")
	raw[exitTarget] = rapid.Float64Range(0.2, 1.0).Draw(rt, "exitWeight")
	sum := raw[exitTarget]

	for j := range totalNodes {
		if j == exitTarget || !rapid.Bool().Draw(rt, "hasTransition") {
			continue
		}
		raw[j] = rapid.Float64Range(0.05, 1.0).Draw(rt, "transWeight")
		sum += raw[j]
	}

	rowEdges := make([]graph.Edge, 0, totalNodes)
	for j := range totalNodes {
		if raw[j] > 0 {
			rowEdges = append(rowEdges, graph.Edge{
				SourceNode: allNodes[rowIdx],
				TargetNode: allNodes[j],
				Weight:     raw[j] / sum,
			})
		}
	}
	return rowEdges
}

func assertSymmetricPositiveDiagonal(rt *rapid.T, values [][]float64) {
	n := len(values)
	for i := range n {
		require.False(rt, math.IsNaN(values[i][i]) || math.IsInf(values[i][i], 0))
		require.Greater(rt, values[i][i], 0.0)
		for j := i + 1; j < n; j++ {
			require.False(rt, math.IsNaN(values[i][j]) || math.IsInf(values[i][j], 0))
			require.InDelta(rt, values[i][j], values[j][i], 1e-10)
		}
	}
}

func assertRowStochastic(rt *rapid.T, values [][]float64) {
	for i := range values {
		var rowSum float64
		for j := range values[i] {
			v := values[i][j]
			require.False(rt, math.IsNaN(v) || math.IsInf(v, 0))
			require.GreaterOrEqual(rt, v, -1e-10)
			rowSum += v
		}
		require.InDelta(rt, 1.0, rowSum, 1e-10)
	}
}
