package reducer_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
)

func TestSolver_Reduce_MUST_dispatch_single_and_multi_subdomain(t *testing.T) {
	ctx := t.Context()
	solver := reducer.Solver[float64, semiring.TropicalMinPlus]{
		Rig:   semiring.TropicalMinPlus{},
		Guard: reducer.TropicalMinPlusGuard(),
	}

	gSingle := reducer.Graph[float64]{
		CapturingStates: graph.CapturingStates{1, 3},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 1, TargetNode: 2, Weight: 4},
			{SourceNode: 2, TargetNode: 3, Weight: 6},
		},
	}
	resSingle, err := solver.Reduce(ctx, gSingle)
	require.NoError(t, err)
	got, ok := resSingle.At(1, 3)
	require.True(t, ok)
	require.InDelta(t, 10.0, got, 1e-12)

	_, ok = resSingle.At(1, 999)
	require.False(t, ok)

	gMulti := reducer.Graph[float64]{
		CapturingStates: graph.CapturingStates{1, 3},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 1, TargetNode: 10, Weight: 5},
			{SourceNode: 10, TargetNode: 3, Weight: 7},
			{SourceNode: 1, TargetNode: 20, Weight: 3},
			{SourceNode: 20, TargetNode: 3, Weight: 4},
		},
		Subdomains: map[graph.NodeID]graph.SubdomainID{
			10: "sub-a",
			20: "sub-b",
		},
	}
	resMulti, err := solver.Reduce(ctx, gMulti)
	require.NoError(t, err)
	gotMulti, ok := resMulti.At(1, 3)
	require.True(t, ok)
	require.InDelta(t, 7.0, gotMulti, 1e-12)
}

func TestSolver_Compose_MUST_match_flat_reduction(t *testing.T) {
	ctx := t.Context()
	solver := reducer.Solver[float64, semiring.TropicalMinPlus]{
		Rig:   semiring.TropicalMinPlus{},
		Guard: reducer.TropicalMinPlusGuard(),
	}

	sub1, err := solver.Reduce(ctx, reducer.Graph[float64]{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 1, TargetNode: 10, Weight: 2},
			{SourceNode: 10, TargetNode: 2, Weight: 3},
		},
	})
	require.NoError(t, err)

	edges, err := solver.ToEdges(sub1)
	require.NoError(t, err)
	require.Len(t, edges, 1)

	asG, err := solver.AsGraph(sub1, nil)
	require.NoError(t, err)
	require.Len(t, asG.Edges, 1)

	sub2, err := solver.Reduce(ctx, reducer.Graph[float64]{
		CapturingStates: graph.CapturingStates{2, 3},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 2, TargetNode: 20, Weight: 4},
			{SourceNode: 20, TargetNode: 3, Weight: 5},
		},
	})
	require.NoError(t, err)

	composed, err := solver.Compose(ctx, graph.CapturingStates{1, 3}, []reducer.Result[float64]{sub1, sub2}, nil, nil)
	require.NoError(t, err)
	got, ok := composed.At(1, 3)
	require.True(t, ok)
	require.InDelta(t, 14.0, got, 1e-12)
}

func TestSolver_ZeroValue_MUST_work_for_unguarded_rigs(t *testing.T) {
	ctx := t.Context()
	var bw reducer.Solver[float64, semiring.Bottleneck]
	res, err := bw.Reduce(ctx, reducer.Graph[float64]{
		CapturingStates: graph.CapturingStates{1, 3},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 1, TargetNode: 2, Weight: 40},
			{SourceNode: 2, TargetNode: 3, Weight: 15},
		},
	})
	require.NoError(t, err)
	got, ok := res.At(1, 3)
	require.True(t, ok)
	require.InDelta(t, 15.0, got, 1e-12)

	var reach reducer.Solver[bool, semiring.Boolean]
	rBool, err := reach.Reduce(ctx, reducer.Graph[bool]{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges:           []reducer.SemiringEdge[bool]{{SourceNode: 1, TargetNode: 2, Weight: true}},
	})
	require.NoError(t, err)
	connected, ok := rBool.At(1, 2)
	require.True(t, ok)
	require.True(t, connected)
}

func TestLexicographicGuard_MUST_reject_primary_cycle_and_invalid_secondary_edge(t *testing.T) {
	ctx := t.Context()
	solver := reducer.Solver[semiring.Tuple[float64, float64], semiring.Lexicographic[float64, float64]]{
		Rig: semiring.Lexicographic[float64, float64]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.TropicalMinPlus{},
		},
		Guard: reducer.LexicographicGuard(reducer.TropicalMinPlusGuard(), func(src, dst graph.NodeID, w float64) error {
			if math.IsNaN(w) {
				return &reducer.CycleHazardError{Domain: "lex_secondary", PivotNodes: []graph.NodeID{src, dst}, CycleWeight: w}
			}
			return nil
		}),
	}

	// Negative cycle on primary channel MUST fail.
	_, err := solver.Reduce(ctx, reducer.Graph[semiring.Tuple[float64, float64]]{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
			{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 1}},
			{SourceNode: 3, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: -1, Second: 1}},
			{SourceNode: 3, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 1}},
		},
	})
	require.Error(t, err)

	// NaN on secondary channel MUST fail via CheckEdge.
	_, err = solver.Reduce(ctx, reducer.Graph[semiring.Tuple[float64, float64]]{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
			{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 1, Second: math.NaN()}},
		},
	})
	require.Error(t, err)
}

func TestLexicographicMinPlusGuard(t *testing.T) {
	type testCase struct {
		name      string
		edges     []reducer.SemiringEdge[semiring.Tuple[float64, float64]]
		wantErr   bool
		wantFirst float64
		wantSec   float64
	}

	testCases := []testCase{
		{
			name: "MUST reject zero-primary negative-secondary 1x1 self-loop (0, -1)",
			edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 0}},
				{SourceNode: 3, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 0, Second: -1}},
				{SourceNode: 3, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 0}},
			},
			wantErr: true,
		},
		{
			name: "MUST reject zero-primary negative-secondary 2x2 off-diagonal cycle",
			edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 0}},
				{SourceNode: 3, TargetNode: 4, Weight: semiring.Tuple[float64, float64]{First: 0, Second: 1}},
				{SourceNode: 4, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 0, Second: -2}},
				{SourceNode: 4, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 0}},
			},
			wantErr: true,
		},
		{
			name: "MUST reject negative-primary self-loop (-1, 5)",
			edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 0}},
				{SourceNode: 3, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: -1, Second: 5}},
				{SourceNode: 3, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 1, Second: 0}},
			},
			wantErr: true,
		},
		{
			name: "MUST reject NaN secondary edge weight",
			edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 1, Second: math.NaN()}},
			},
			wantErr: true,
		},
		{
			name: "MUST allow positive-primary negative-secondary self-loop (1, -5)",
			edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 2, Second: 1}},
				{SourceNode: 3, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 1, Second: -5}},
				{SourceNode: 3, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 3, Second: 1}},
			},
			wantFirst: 5,
			wantSec:   2,
		},
		{
			name: "MUST allow zero-primary non-negative-secondary self-loop (0, 2)",
			edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 2, Second: 1}},
				{SourceNode: 3, TargetNode: 3, Weight: semiring.Tuple[float64, float64]{First: 0, Second: 2}},
				{SourceNode: 3, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 3, Second: 1}},
			},
			wantFirst: 5,
			wantSec:   2,
		},
	}

	solver := reducer.Solver[semiring.Tuple[float64, float64], semiring.Lexicographic[float64, float64]]{
		Rig:   semiring.MustNewLexicographic(semiring.TropicalMinPlus{}, semiring.TropicalMinPlus{}),
		Guard: reducer.LexicographicMinPlusGuard(),
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := solver.Reduce(t.Context(), reducer.Graph[semiring.Tuple[float64, float64]]{
				CapturingStates: graph.CapturingStates{1, 2},
				Edges:           tc.edges,
			})
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			got, ok := res.At(1, 2)
			require.True(t, ok)
			require.Equal(t, tc.wantFirst, got.First)
			require.Equal(t, tc.wantSec, got.Second)
		})
	}
}
