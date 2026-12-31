package kron_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/kron"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
)

func TestReduceGridWithSensitivity_MUST_match_ReduceGrid_and_analytical_derivative(t *testing.T) {
	ctx := context.Background()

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
	})
}

func TestReduceGridWithSensitivity_MUST_reject_invalid_target_lines(t *testing.T) {
	grid := kron.Grid{
		BoundaryBuses: graph.CapturingStates{1, 2},
		Lines: []kron.Line{
			{From: 1, To: 3, Admittance: 2.0},
			{From: 2, To: 3, Admittance: 3.0},
		},
	}
	_, err := kron.ReduceGridWithSensitivity(context.Background(), grid, 1, 1)
	require.Error(t, err)

	_, err = kron.ReduceGridWithSensitivity(context.Background(), grid, 1, 2)
	require.Error(t, err)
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
