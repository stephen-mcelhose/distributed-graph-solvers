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
				numCapturing := rapid.IntRange(2, 5).Draw(rt, "numCapturing")
				numInternal := rapid.IntRange(1, 7).Draw(rt, "numInternal")
				totalNodes := numCapturing + numInternal

				allNodes := make([]graph.NodeID, totalNodes)
				for i := range totalNodes {
					allNodes[i] = graph.NodeID(100 + i*17)
				}
				capturing := graph.CapturingStates(allNodes[:numCapturing])

				rowAbsSum := make([]float64, totalNodes)
				var edges []graph.Edge
				for i := range totalNodes {
					for j := i + 1; j < totalNodes; j++ {
						if rapid.Bool().Draw(rt, "hasEdge") {
							w := rapid.Float64Range(-1.0, 1.0).Draw(rt, "weight")
							if w == 0 {
								continue
							}
							edges = append(edges,
								graph.Edge{SourceNode: allNodes[i], TargetNode: allNodes[j], Weight: w},
								graph.Edge{SourceNode: allNodes[j], TargetNode: allNodes[i], Weight: w},
							)
							rowAbsSum[i] += math.Abs(w)
							rowAbsSum[j] += math.Abs(w)
						}
					}
				}
				for i := range totalNodes {
					diag := rowAbsSum[i] + rapid.Float64Range(1.0, 3.0).Draw(rt, "diagMargin")
					edges = append(edges, graph.Edge{SourceNode: allNodes[i], TargetNode: allNodes[i], Weight: diag})
				}

				sg := graph.SystemGraph{
					DatasetID:       "rapid-spd",
					OperatorFamily:  graph.OperatorFamilyEquilibrium,
					CapturingStates: capturing,
					Edges:           edges,
				}

				got, err := stateReducer.ReduceToCapturingStates(t.Context(), sg)
				require.NoError(rt, err)
				require.Len(rt, got.Values, numCapturing)

				for i := range numCapturing {
					require.False(rt, math.IsNaN(got.Values[i][i]) || math.IsInf(got.Values[i][i], 0))
					require.Greater(rt, got.Values[i][i], 0.0)
					for j := i + 1; j < numCapturing; j++ {
						require.False(rt, math.IsNaN(got.Values[i][j]) || math.IsInf(got.Values[i][j], 0))
						require.InDelta(rt, got.Values[i][j], got.Values[j][i], 1e-10)
					}
				}
			},
		},
		{
			name: "MUST preserve finite non-negative entries and unit row sums on random Markov chains (Meyer stochastic complement)",
			check: func(rt *rapid.T) {
				numCapturing := rapid.IntRange(2, 4).Draw(rt, "numCapturing")
				numInternal := rapid.IntRange(1, 6).Draw(rt, "numInternal")
				totalNodes := numCapturing + numInternal

				allNodes := make([]graph.NodeID, totalNodes)
				for i := range totalNodes {
					allNodes[i] = graph.NodeID(10 + i*3)
				}
				capturing := graph.CapturingStates(allNodes[:numCapturing])

				var edges []graph.Edge
				for i := range totalNodes {
					raw := make([]float64, totalNodes)
					var sum float64
					exitTarget := rapid.IntRange(0, numCapturing-1).Draw(rt, "exitTarget")
					raw[exitTarget] = rapid.Float64Range(0.2, 1.0).Draw(rt, "exitWeight")
					sum += raw[exitTarget]

					for j := range totalNodes {
						if j == exitTarget {
							continue
						}
						if rapid.Bool().Draw(rt, "hasTransition") {
							w := rapid.Float64Range(0.05, 1.0).Draw(rt, "transWeight")
							raw[j] = w
							sum += w
						}
					}
					for j := range totalNodes {
						if raw[j] > 0 {
							edges = append(edges, graph.Edge{
								SourceNode: allNodes[i],
								TargetNode: allNodes[j],
								Weight:     raw[j] / sum,
							})
						}
					}
				}

				sg := graph.SystemGraph{
					DatasetID:       "rapid-markov",
					OperatorFamily:  graph.OperatorFamilyMarkovTransition,
					CapturingStates: capturing,
					Edges:           edges,
				}

				got, err := stateReducer.ReduceToCapturingStates(t.Context(), sg)
				require.NoError(rt, err)

				for i := range numCapturing {
					var rowSum float64
					for j := range numCapturing {
						v := got.Values[i][j]
						require.False(rt, math.IsNaN(v) || math.IsInf(v, 0))
						require.GreaterOrEqual(rt, v, -1e-10)
						rowSum += v
					}
					require.InDelta(rt, 1.0, rowSum, 1e-10)
				}
			},
		},
		{
			name: "MUST match sequential reduction in parallel ReduceAcrossSubdomains when subdomains share no backdoor edges",
			check: func(rt *rapid.T) {
				numCapturing := rapid.IntRange(2, 4).Draw(rt, "numCapturing")
				subASize := rapid.IntRange(1, 3).Draw(rt, "subASize")
				subBSize := rapid.IntRange(1, 3).Draw(rt, "subBSize")
				total := numCapturing + subASize + subBSize

				nodes := make([]graph.NodeID, total)
				for i := range total {
					nodes[i] = graph.NodeID(i + 1)
				}
				capturing := graph.CapturingStates(nodes[:numCapturing])
				subdomains := make(map[graph.NodeID]graph.SubdomainID, subASize+subBSize)
				for _, n := range nodes[numCapturing : numCapturing+subASize] {
					subdomains[n] = "sub-a"
				}
				for _, n := range nodes[numCapturing+subASize:] {
					subdomains[n] = "sub-b"
				}

				rowAbsSum := make([]float64, total)
				var edges []graph.Edge
				for i := range total {
					for j := i + 1; j < total; j++ {
						subI, inSubI := subdomains[nodes[i]]
						subJ, inSubJ := subdomains[nodes[j]]
						if inSubI && inSubJ && subI != subJ {
							continue
						}
						if rapid.Bool().Draw(rt, "hasEdge") {
							w := rapid.Float64Range(-0.8, 0.8).Draw(rt, "w")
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
				}
				for i := range total {
					diag := rowAbsSum[i] + rapid.Float64Range(1.0, 3.0).Draw(rt, "diag")
					edges = append(edges, graph.Edge{SourceNode: nodes[i], TargetNode: nodes[i], Weight: diag})
				}

				sg := graph.SystemGraph{
					DatasetID:       "rapid-parallel",
					OperatorFamily:  graph.OperatorFamilyEquilibrium,
					CapturingStates: capturing,
					Edges:           edges,
					Subdomains:      subdomains,
				}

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
				scaleExp := rapid.Float64Range(-50, 50).Draw(rt, "scaleExp")
				alpha := math.Pow(10, scaleExp)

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
