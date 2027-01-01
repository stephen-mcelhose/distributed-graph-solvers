package measurement_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/measurement"
)

func TestBuildMarkovTransitionGraph_OverflowGuards(t *testing.T) {
	type testCase struct {
		name   string
		events []measurement.TransitionEvent
	}

	testCases := []testCase{
		{
			name: "MUST reject edge-sum overflow to +Inf",
			events: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 2, Weight: 1e308},
				{SourceNode: 1, TargetNode: 2, Weight: 1e308},
			},
		},
		{
			name: "MUST reject row-total overflow to +Inf across distinct targets",
			events: []measurement.TransitionEvent{
				{SourceNode: 1, TargetNode: 2, Weight: 1e308},
				{SourceNode: 1, TargetNode: 3, Weight: 1e308},
			},
		},
	}

	window := measurement.WindowSpec{
		WindowID:        "w_overflow",
		StreamID:        "s",
		CapturingStates: graph.CapturingStates{1, 2, 3},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := measurement.BuildMarkovTransitionGraph(window, tc.events)
			require.Error(t, err)
		})
	}
}

func TestExpectedInteriorDwellTime_ValidationAndOverflow(t *testing.T) {
	t.Run("MUST reject invalid boundary edges even when interior node set is empty", func(t *testing.T) {
		g := graph.SystemGraph{
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1, 2},
			Edges: []graph.Edge{
				{SourceNode: 1, TargetNode: 2, Weight: math.NaN()},
			},
		}
		_, err := measurement.ExpectedInteriorDwellTime(g, map[graph.NodeID]float64{})
		require.Error(t, err)
	})

	t.Run("MUST reject back-substitution +Inf overflow", func(t *testing.T) {
		g := graph.SystemGraph{
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1},
			Edges: []graph.Edge{
				{SourceNode: 2, TargetNode: 2, Weight: 1.0 - 1e-11},
				{SourceNode: 2, TargetNode: 1, Weight: 1e-11},
			},
		}
		_, err := measurement.ExpectedInteriorDwellTime(g, map[graph.NodeID]float64{2: 1e300})
		require.Error(t, err)
	})
}

func TestBuildSemiringTransitionGraph_MinMaxDoesNotFailOnUnusedSumOverflow(t *testing.T) {
	type testCase struct {
		name string
		agg  measurement.EdgeAggregation
		want float64
	}

	testCases := []testCase{
		{name: "MUST succeed for AggregateMax with two 1e308 events", agg: measurement.AggregateMax, want: 1e308},
		{name: "MUST succeed for AggregateMin with two 1e308 events", agg: measurement.AggregateMin, want: 1e308},
	}

	window := measurement.WindowSpec{
		WindowID:        "w_minmax",
		StreamID:        "s",
		CapturingStates: graph.CapturingStates{1, 2},
	}
	events := []measurement.TransitionEvent{
		{SourceNode: 1, TargetNode: 2, Weight: 1e308},
		{SourceNode: 1, TargetNode: 2, Weight: 1e308},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			g, err := measurement.BuildSemiringTransitionGraph(window, events, tc.agg)
			require.NoError(t, err)
			require.Len(t, g.Edges, 1)
			require.Equal(t, tc.want, g.Edges[0].Weight)
		})
	}
}
