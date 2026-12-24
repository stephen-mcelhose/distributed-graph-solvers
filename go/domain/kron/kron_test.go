package kron_test

import (
	"context"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/kron"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestReduceGrid_Properties(t *testing.T) {
	policy := reducer.DefaultConditioningPolicy()

	t.Run("MUST reject self-loop lines at entry", func(t *testing.T) {
		g := kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines:         []kron.Line{{From: 1, To: 1, Admittance: 1.0}},
		}
		_, err := kron.ReduceGrid(context.Background(), g, policy)
		require.ErrorContains(t, err, "self-loop")
	})

	t.Run("MUST reject non-positive or non-finite admittances at entry", func(t *testing.T) {
		for _, bad := range []float64{0.0, -2.0, math.NaN(), math.Inf(1)} {
			g := kron.Grid{
				BoundaryBuses: graph.CapturingStates{1, 2},
				Lines:         []kron.Line{{From: 1, To: 2, Admittance: bad}},
			}
			_, err := kron.ReduceGrid(context.Background(), g, policy)
			require.ErrorContains(t, err, "finite positive weight")
		}
	})

	t.Run("MUST sum parallel lines and emit zero rows/columns for isolated boundary buses", func(t *testing.T) {
		g := kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2, 99}, // bus 99 is isolated
			Lines: []kron.Line{
				{From: 1, To: 2, Admittance: 1.5},
				{From: 1, To: 2, Admittance: 2.5}, // parallel line -> total 4.0 S
			},
		}
		got, err := kron.ReduceGrid(context.Background(), g, policy)
		require.NoError(t, err)

		eff12, ok := got.EffectiveAdmittance(1, 2)
		require.True(t, ok)
		require.InDelta(t, 4.0, eff12, 1e-12)

		for _, b := range []graph.NodeID{1, 2, 99} {
			v1, _ := got.At(99, b)
			v2, _ := got.At(b, 99)
			require.InDelta(t, 0.0, v1, 1e-12)
			require.InDelta(t, 0.0, v2, 1e-12)
		}
	})

	t.Run("MUST reject disconnected floating interior islands with singular L_bb", func(t *testing.T) {
		g := kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines: []kron.Line{
				{From: 1, To: 2, Admittance: 1.0},
				{From: 10, To: 11, Admittance: 2.0}, // floating interior island disconnected from {1, 2}
			},
		}
		_, err := kron.ReduceGrid(context.Background(), g, policy)
		require.Error(t, err)
	})

	t.Run("MUST reject invalid ConditioningPolicy including NaN thresholds", func(t *testing.T) {
		g := kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines:         []kron.Line{{From: 1, To: 2, Admittance: 1.0}},
		}
		_, err := kron.ReduceGrid(context.Background(), g, reducer.ConditioningPolicy{
			MaxFrobeniusConditionNumber: math.NaN(),
			MinScalarPivotRelativeRatio: 1e-12,
		})
		require.Error(t, err)
	})

	t.Run("MUST match unzoned reduction across disjoint Zones and reject cross-zone backdoor lines", func(t *testing.T) {
		lines := []kron.Line{
			{From: 1, To: 10, Admittance: 2.0},
			{From: 10, To: 2, Admittance: 3.0},
			{From: 1, To: 20, Admittance: 1.0},
			{From: 20, To: 2, Admittance: 4.0},
		}
		seq, err := kron.ReduceGrid(context.Background(), kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines:         lines,
		}, policy)
		require.NoError(t, err)

		zoned, err := kron.ReduceGrid(context.Background(), kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines:         lines,
			Zones:         map[graph.NodeID]graph.SubdomainID{10: "zA", 20: "zB"},
		}, policy)
		require.NoError(t, err)

		eSeq, _ := seq.EffectiveAdmittance(1, 2)
		eZoned, _ := zoned.EffectiveAdmittance(1, 2)
		require.InDelta(t, eSeq, eZoned, 1e-12)

		var bdErr *reducer.BackdoorEdgesError
		_, err = kron.ReduceGrid(context.Background(), kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines:         append(lines, kron.Line{From: 10, To: 20, Admittance: 1.0}),
			Zones:         map[graph.NodeID]graph.SubdomainID{10: "zA", 20: "zB"},
		}, policy)
		require.ErrorAs(t, err, &bdErr)

		_, okSelf := zoned.EffectiveAdmittance(1, 1)
		require.False(t, okSelf)
		_, okUnknown := zoned.At(999, 1)
		require.False(t, okUnknown)
	})

	t.Run("MUST preserve Laplacian symmetry, zero row sums, and non-negative off-diagonal effective admittances", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			// Connected 5-bus grid: boundary {1, 2}, interior {3, 4, 5}.
			lines := []kron.Line{
				{From: 1, To: 3, Admittance: rapid.Float64Range(0.5, 10.0).Draw(rt, "y13")},
				{From: 2, To: 4, Admittance: rapid.Float64Range(0.5, 10.0).Draw(rt, "y24")},
				{From: 3, To: 4, Admittance: rapid.Float64Range(0.5, 10.0).Draw(rt, "y34")},
				{From: 3, To: 5, Admittance: rapid.Float64Range(0.5, 10.0).Draw(rt, "y35")},
				{From: 4, To: 5, Admittance: rapid.Float64Range(0.5, 10.0).Draw(rt, "y45")},
			}
			if rapid.Bool().Draw(rt, "direct12") {
				lines = append(lines, kron.Line{
					From: 1, To: 2, Admittance: rapid.Float64Range(0.5, 10.0).Draw(rt, "y12"),
				})
			}

			got, err := kron.ReduceGrid(context.Background(), kron.Grid{
				BoundaryBuses: graph.CapturingStates{1, 2},
				Lines:         lines,
			}, policy)
			require.NoError(rt, err)

			// Symmetry and zero row sums (fundamental Laplacian invariants of Dörfler & Bullo).
			y11, _ := got.At(1, 1)
			y12, _ := got.At(1, 2)
			y21, _ := got.At(2, 1)
			y22, _ := got.At(2, 2)

			require.InDelta(rt, y12, y21, 1e-9)
			require.InDelta(rt, 0.0, y11+y12, 1e-9)
			require.InDelta(rt, 0.0, y21+y22, 1e-9)

			eff, ok := got.EffectiveAdmittance(1, 2)
			require.True(rt, ok)
			require.Greater(rt, eff, 0.0)
		})
	})
}
