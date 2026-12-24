package factor_test

import (
	"context"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/factor"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestMarginalizeInterior_Properties(t *testing.T) {
	t.Run("MUST reject negative or non-finite potentials at entry", func(t *testing.T) {
		for _, bad := range []float64{-0.1, math.NaN(), math.Inf(1)} {
			fg := factor.FactorGraph{
				SeparatorStates: graph.CapturingStates{0, 1},
				Potentials:      []factor.Potential{{From: 0, To: 1, Value: bad}},
			}
			_, err := factor.MarginalizeInterior(context.Background(), fg)
			require.ErrorContains(t, err, "finite and non-negative")
		}
	})

	t.Run("MUST reject divergent interior cycles with CycleHazardError", func(t *testing.T) {
		fg := factor.FactorGraph{
			SeparatorStates: graph.CapturingStates{0, 1},
			Potentials: []factor.Potential{
				{From: 0, To: 10, Value: 0.5},
				{From: 10, To: 11, Value: 1.0},
				{From: 11, To: 10, Value: 1.0}, // 2-cycle weight = 1.0 (divergent)
				{From: 11, To: 1, Value: 0.5},
			},
		}
		var hazErr *reducer.CycleHazardError
		_, err := factor.MarginalizeInterior(context.Background(), fg)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, "sum_product", hazErr.Domain)
	})

	t.Run("MUST compute exact geometric closure for convergent interior self-loops and reject cross-zone backdoors", func(t *testing.T) {
		// 0 -0.5-> 10 (self-loop 0.5, closure 1/(1-0.5)=2.0) -0.4-> 1  => 0.5 * 2.0 * 0.4 = 0.4
		fg := factor.FactorGraph{
			SeparatorStates: graph.CapturingStates{0, 1},
			Potentials: []factor.Potential{
				{From: 0, To: 10, Value: 0.5},
				{From: 10, To: 10, Value: 0.5},
				{From: 10, To: 1, Value: 0.4},
			},
			Zones: map[graph.NodeID]graph.SubdomainID{10: "zA"},
		}
		got, err := factor.MarginalizeInterior(context.Background(), fg)
		require.NoError(t, err)
		val, ok := got.At(0, 1)
		require.True(t, ok)
		require.InDelta(t, 0.4, val, 1e-12)

		_, ok = got.At(999, 1)
		require.False(t, ok)

		var bdErr *reducer.SemiringBackdoorEdgesError[float64]
		_, err = factor.MarginalizeInterior(context.Background(), factor.FactorGraph{
			SeparatorStates: graph.CapturingStates{0, 1},
			Potentials: []factor.Potential{
				{From: 0, To: 10, Value: 0.5},
				{From: 10, To: 20, Value: 0.5},
				{From: 20, To: 1, Value: 0.5},
			},
			Zones: map[graph.NodeID]graph.SubdomainID{10: "zA", 20: "zB"},
		})
		require.ErrorAs(t, err, &bdErr)
	})

	t.Run("MUST match brute-force marginalization over a 3-layer binary chain A -> B -> C -> D", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			// Node IDs: A={0,1}, D={2,3} (separators), B={10,11}, C={20,21} (interior).
			var phiAB, phiBC, phiCD [2][2]float64
			var potentials []factor.Potential
			for i := range 2 {
				for j := range 2 {
					phiAB[i][j] = rapid.Float64Range(0.0, 1.0).Draw(rt, "ab")
					phiBC[i][j] = rapid.Float64Range(0.0, 1.0).Draw(rt, "bc")
					phiCD[i][j] = rapid.Float64Range(0.0, 1.0).Draw(rt, "cd")
					potentials = append(potentials,
						factor.Potential{From: graph.NodeID(i), To: graph.NodeID(10 + j), Value: phiAB[i][j]},
						factor.Potential{From: graph.NodeID(10 + i), To: graph.NodeID(20 + j), Value: phiBC[i][j]},
						factor.Potential{From: graph.NodeID(20 + i), To: graph.NodeID(2 + j), Value: phiCD[i][j]},
					)
				}
			}

			got, err := factor.MarginalizeInterior(context.Background(), factor.FactorGraph{
				SeparatorStates: graph.CapturingStates{0, 1, 2, 3},
				Potentials:      potentials,
			})
			require.NoError(rt, err)

			// Brute-force marginal sum over B in {0,1} and C in {0,1}.
			for a := range 2 {
				for d := range 2 {
					var expected float64
					for b := range 2 {
						for c := range 2 {
							expected += phiAB[a][b] * phiBC[b][c] * phiCD[c][d]
						}
					}
					actual, ok := got.At(graph.NodeID(a), graph.NodeID(2+d))
					require.True(rt, ok)
					require.InDelta(rt, expected, actual, 1e-12)
				}
			}
		})
	})
}
