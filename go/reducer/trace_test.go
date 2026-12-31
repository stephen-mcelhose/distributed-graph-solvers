package reducer_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func TestReduceSemiringWithTrace_MUST_match_ReduceSemiringToCapturingStates_and_record_all_steps(t *testing.T) {
	ctx := context.Background()
	rig := semiring.TropicalMinPlus{}

	rapid.Check(t, func(rt *rapid.T) {
		m := rapid.IntRange(2, 3).Draw(rt, "m")
		k := rapid.IntRange(0, 6).Draw(rt, "k")
		n := m + k

		caps := make(graph.CapturingStates, m)
		for i := range m {
			caps[i] = graph.NodeID(i + 1)
		}

		var edges []reducer.SemiringEdge[float64]
		for u := range n {
			for v := range n {
				if rapid.Bool().Draw(rt, "has_edge") {
					w := rapid.Float64Range(0.5, 25.0).Draw(rt, "w")
					edges = append(edges, reducer.SemiringEdge[float64]{
						SourceNode: graph.NodeID(u + 1),
						TargetNode: graph.NodeID(v + 1),
						Weight:     w,
					})
				}
			}
		}

		g := reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: edges}
		want, err := reducer.ReduceSemiringToCapturingStates(ctx, rig, g, reducer.TropicalMinPlusGuard())
		require.NoError(rt, err)

		got, steps, err := reducer.ReduceSemiringWithTrace(ctx, rig, g, reducer.TropicalMinPlusGuard())
		require.NoError(rt, err)

		// Final result MUST match ReduceSemiringToCapturingStates exactly.
		require.Equal(rt, want.CapturingStates, got.CapturingStates)
		require.Equal(rt, want.EliminationPasses, got.EliminationPasses)
		require.Equal(rt, want.Values, got.Values)

		// Steps length MUST equal EliminationPasses + 1 (Pass 0 + one per elimination pass).
		require.Len(rt, steps, got.EliminationPasses+1)
		require.Equal(rt, 0, steps[0].Pass)
		require.Nil(rt, steps[0].PivotNodes)

		// Each pass shrinks ActiveNodes by len(PivotNodes) (2 for pair, 1 for odd tail).
		for i := 1; i < len(steps); i++ {
			require.Equal(rt, i, steps[i].Pass)
			require.True(rt, len(steps[i].PivotNodes) == 1 || len(steps[i].PivotNodes) == 2)
			require.Equal(rt, len(steps[i-1].ActiveNodes)-len(steps[i].PivotNodes), len(steps[i].ActiveNodes))
		}

		// Final step ActiveNodes MUST equal CapturingStates.
		require.Equal(rt, []graph.NodeID(caps), steps[len(steps)-1].ActiveNodes)
	})
}

func TestReduceSemiringWithTrace_MUST_validate_boundary_inputs_and_guards(t *testing.T) {
	rig := semiring.TropicalMinPlus{}
	g := reducer.SemiringGraph[float64]{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 1, TargetNode: 3, Weight: 5.0},
			{SourceNode: 3, TargetNode: 3, Weight: -1.0}, // negative cycle hazard
			{SourceNode: 3, TargetNode: 2, Weight: 5.0},
		},
	}

	// nil ctx MUST return error.
	//lint:ignore SA1012 intentionally testing nil context boundary validation
	_, _, err := reducer.ReduceSemiringWithTrace(nil, rig, g, reducer.TropicalMinPlusGuard())
	require.Error(t, err)

	// canceled ctx MUST return error.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = reducer.ReduceSemiringWithTrace(canceled, rig, g, reducer.TropicalMinPlusGuard())
	require.Error(t, err)

	// nil semiring MUST return error.
	_, _, err = reducer.ReduceSemiringWithTrace[float64](context.Background(), nil, g, reducer.TropicalMinPlusGuard())
	require.Error(t, err)

	// guard hazard MUST fail fast and return nil steps.
	_, steps, err := reducer.ReduceSemiringWithTrace(context.Background(), rig, g, reducer.TropicalMinPlusGuard())
	require.Error(t, err)
	require.Nil(t, steps)
}

func ExampleReduceSemiringWithTrace() {
	shortestPath := semiring.TropicalMinPlus{}
	g := reducer.SemiringGraph[float64]{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 1, TargetNode: 3, Weight: 10},
			{SourceNode: 3, TargetNode: 4, Weight: 5},
			{SourceNode: 4, TargetNode: 2, Weight: 7},
		},
	}

	res, steps, err := reducer.ReduceSemiringWithTrace(context.Background(), shortestPath, g, reducer.TropicalMinPlusGuard())
	if err != nil {
		panic(err)
	}
	fmt.Printf("Steps: %d, Eliminated in pass 1: %v, Door 1->2: %.0f\n",
		len(steps), steps[1].PivotNodes, res.Values[0][1])
	// Output:
	// Steps: 2, Eliminated in pass 1: [3 4], Door 1->2: 22
}
