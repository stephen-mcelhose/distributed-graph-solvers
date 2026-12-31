package graph_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestBuildWeightedLaplacian_Properties(t *testing.T) {
	t.Run("MUST reject self-loop edges at entry", func(t *testing.T) {
		_, err := graph.BuildWeightedLaplacian(
			graph.CapturingStates{1, 2},
			[]graph.UndirectedEdge{{NodeA: 1, NodeB: 1, Weight: 1.0}},
			nil,
		)
		require.ErrorContains(t, err, "self-loop")
	})

	t.Run("MUST reject non-positive or non-finite edge weights at entry", func(t *testing.T) {
		for _, bad := range []float64{0.0, -2.5, math.NaN(), math.Inf(1), math.Inf(-1)} {
			_, err := graph.BuildWeightedLaplacian(
				graph.CapturingStates{1, 2},
				[]graph.UndirectedEdge{{NodeA: 1, NodeB: 2, Weight: bad}},
				nil,
			)
			require.ErrorContains(t, err, "finite positive weight")
		}
	})

	t.Run("MUST declare OperatorFamilyEquilibrium and satisfy symmetry, zero row sums, PSD quadratic form, and L_ii = sum w_ij", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			const n = 5
			var edges []graph.UndirectedEdge
			var expected [n][n]float64
			for i := range n {
				for j := i + 1; j < n; j++ {
					if rapid.IntRange(0, 2).Draw(rt, "skip") == 0 {
						continue
					}
					w := rapid.Float64Range(0.1, 20.0).Draw(rt, "w")
					edges = append(edges, graph.UndirectedEdge{
						NodeA:  graph.NodeID(i),
						NodeB:  graph.NodeID(j),
						Weight: w,
					})
					expected[i][i] += w
					expected[j][j] += w
					expected[i][j] -= w
					expected[j][i] -= w
				}
			}

			sg, err := graph.BuildWeightedLaplacian(graph.CapturingStates{0, 1}, edges, nil)
			require.NoError(rt, err)
			require.Equal(rt, graph.OperatorFamilyEquilibrium, sg.OperatorFamily)

			var actual [n][n]float64
			for _, e := range sg.Edges {
				actual[e.SourceNode][e.TargetNode] += e.Weight
			}
			for i := range n {
				var rowSum float64
				for j := range n {
					require.InDelta(rt, expected[i][j], actual[i][j], 1e-12)
					require.InDelta(rt, actual[i][j], actual[j][i], 1e-12)
					rowSum += actual[i][j]
				}
				require.InDelta(rt, 0.0, rowSum, 1e-12)
			}

			// Verify positive semidefinite quadratic form: x^T L x = sum w_ij (x_i - x_j)^2 >= 0.
			var x [n]float64
			for i := range n {
				x[i] = rapid.Float64Range(-10.0, 10.0).Draw(rt, "x")
			}
			var quadActual, quadExpected float64
			for i := range n {
				for j := range n {
					quadActual += x[i] * actual[i][j] * x[j]
				}
			}
			for _, e := range edges {
				diff := x[e.NodeA] - x[e.NodeB]
				quadExpected += e.Weight * diff * diff
			}
			require.InDelta(rt, quadExpected, quadActual, 1e-9)
			require.GreaterOrEqual(rt, quadActual, -1e-12)
		})
	})
}
