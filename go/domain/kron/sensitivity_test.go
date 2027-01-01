package kron_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/kron"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
)

func TestReduceGridWithSensitivity(t *testing.T) {
	t.Run("MUST match ReduceGrid and analytical derivative", func(t *testing.T) {
		ctx := t.Context()

		rapid.Check(t, func(rt *rapid.T) {
			y12 := rapid.Float64Range(0.5, 5.0).Draw(rt, "y12")
			y13 := rapid.Float64Range(0.5, 5.0).Draw(rt, "y13")
			y23 := rapid.Float64Range(0.5, 5.0).Draw(rt, "y23")

			grid := kron.Grid{
				BoundaryBuses: graph.CapturingStates{1, 2},
				Lines: []kron.Line{
					{From: 1, To: 2, Admittance: y12},
					{From: 1, To: 3, Admittance: y13},
					{From: 2, To: 3, Admittance: y23},
				},
			}

			ref, err := kron.ReduceGrid(ctx, grid, reducer.DefaultConditioningPolicy())
			require.NoError(rt, err)

			got, err := kron.ReduceGridWithSensitivity(ctx, grid, 1, 3)
			require.NoError(rt, err)

			// Effective admittance: y_eff = y12 + (y13 * y23) / (y13 + y23)
			// Analytical derivative: d(y_eff)/d(y13) = y23^2 / (y13 + y23)^2.
			refEff, ok := ref.EffectiveAdmittance(1, 2)
			require.True(rt, ok)
			gotEff, ok := got.Circuit.EffectiveAdmittance(1, 2)
			require.True(rt, ok)
			require.InDelta(rt, refEff, gotEff, 1e-10)

			wantSens := (y23 * y23) / ((y13 + y23) * (y13 + y23))
			gotSens, ok := got.EffectiveAdmittanceSensitivity(1, 2)
			require.True(rt, ok)
			require.InDelta(rt, wantSens, gotSens, 1e-10)

			// Verified invariants (Dörfler & Bullo 2013, https://arxiv.org/abs/1102.2950):
			// (1) Rayleigh monotonicity: d(y_eff)/d(y_e) >= 0,
			// (2) Symmetry of d(Y_red)/d(y_e), and (3) Zero row sums of d(Y_red)/d(y_e).
			require.GreaterOrEqual(rt, gotSens, 0.0)
			s12, ok12 := got.SensitivityAt(1, 2)
			s21, ok21 := got.SensitivityAt(2, 1)
			require.True(rt, ok12 && ok21)
			require.InDelta(rt, s12, s21, 1e-12)
			for i, row := range got.SensitivityMatrix {
				rowSum := 0.0
				for _, v := range row {
					rowSum += v
				}
				require.InDelta(rt, 0.0, rowSum, 1e-10, "row %d sum must be zero", i)
			}
		})
	})

	t.Run("MUST match unzoned sensitivity when disjoint Zones are provided", func(t *testing.T) {
		base := kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines: []kron.Line{
				{From: 1, To: 3, Admittance: 2.0},
				{From: 2, To: 3, Admittance: 3.0},
				{From: 1, To: 4, Admittance: 1.5},
				{From: 2, To: 4, Admittance: 2.5},
			},
		}
		zoned := base
		zoned.Zones = map[graph.NodeID]graph.SubdomainID{3: "east", 4: "west"}

		want, err := kron.ReduceGridWithSensitivity(t.Context(), base, 1, 3)
		require.NoError(t, err)
		got, err := kron.ReduceGridWithSensitivity(t.Context(), zoned, 1, 3)
		require.NoError(t, err)

		wSens, ok := want.EffectiveAdmittanceSensitivity(1, 2)
		require.True(t, ok)
		gSens, ok := got.EffectiveAdmittanceSensitivity(1, 2)
		require.True(t, ok)
		require.InDelta(t, wSens, gSens, 1e-10)
	})

	t.Run("MUST return false for unknown bus or diagonal EffectiveAdmittanceSensitivity", func(t *testing.T) {
		grid := kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines: []kron.Line{
				{From: 1, To: 3, Admittance: 2.0},
				{From: 2, To: 3, Admittance: 3.0},
			},
		}
		res, err := kron.ReduceGridWithSensitivity(t.Context(), grid, 1, 3)
		require.NoError(t, err)
		_, ok := res.SensitivityAt(1, 999)
		require.False(t, ok)
		_, ok = res.EffectiveAdmittanceSensitivity(1, 1)
		require.False(t, ok)
	})

	t.Run("MUST reject invalid target lines", func(t *testing.T) {
		grid := kron.Grid{
			BoundaryBuses: graph.CapturingStates{1, 2},
			Lines: []kron.Line{
				{From: 1, To: 3, Admittance: 2.0},
				{From: 2, To: 3, Admittance: 3.0},
			},
		}
		_, err := kron.ReduceGridWithSensitivity(t.Context(), grid, 1, 1)
		require.Error(t, err)

		_, err = kron.ReduceGridWithSensitivity(t.Context(), grid, 1, 2)
		require.Error(t, err)
	})
}

func ExampleReduceGridWithSensitivity() {
	grid := kron.Grid{
		BoundaryBuses: graph.CapturingStates{1, 2},
		Lines: []kron.Line{
			{From: 1, To: 2, Admittance: 1.0},
			{From: 1, To: 3, Admittance: 2.0},
			{From: 2, To: 3, Admittance: 3.0},
		},
	}

	res, err := kron.ReduceGridWithSensitivity(context.Background(), grid, 1, 3)
	if err != nil {
		panic(err)
	}
	eff, _ := res.Circuit.EffectiveAdmittance(1, 2)
	sens, _ := res.EffectiveAdmittanceSensitivity(1, 2)
	fmt.Printf("y_eff(1<->2)=%.2f S, d(y_eff)/d(y_13)=%.2f\n", eff, sens)
	// Output:
	// y_eff(1<->2)=2.20 S, d(y_eff)/d(y_13)=0.36
}
