package reducer

import (
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

func TestStateReducer_TropicalMinPlus(t *testing.T) {
	type testCase struct {
		name              string
		systemGraph       graph.SystemGraph
		wantValues        [][]float64
		wantNegativeCycle bool
		wantErr           bool
	}

	inf := math.Inf(1)
	testCases := []testCase{
		{
			name: "MUST compute exact shortest path through eliminated internal nodes",
			systemGraph: graph.SystemGraph{
				DatasetID:       "tropical_basic",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1, 2},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 2, Weight: 10.0}, // direct expensive edge
					{SourceNode: 1, TargetNode: 3, Weight: 2.0},
					{SourceNode: 3, TargetNode: 4, Weight: 1.5},
					{SourceNode: 4, TargetNode: 2, Weight: 3.0}, // 1 -> 3 -> 4 -> 2 = 6.5
				},
			},
			wantValues: [][]float64{
				{inf, 6.5},
				{inf, inf},
			},
		},
		{
			name: "MUST preserve 0.0-cost edges as real paths distinct from +Inf",
			systemGraph: graph.SystemGraph{
				DatasetID:       "tropical_zero_cost",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1, 2},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 3, Weight: 0.0},
					{SourceNode: 3, TargetNode: 2, Weight: 0.0},
				},
			},
			wantValues: [][]float64{
				{inf, 0.0},
				{inf, inf},
			},
		},
		{
			name: "MUST combine parallel edges with min instead of sum",
			systemGraph: graph.SystemGraph{
				DatasetID:       "tropical_parallel_edges",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1, 2},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 2, Weight: 7.0},
					{SourceNode: 1, TargetNode: 2, Weight: 2.5},
					{SourceNode: 1, TargetNode: 2, Weight: 5.0},
				},
			},
			wantValues: [][]float64{
				{inf, 2.5},
				{inf, inf},
			},
		},
		{
			name: "MUST allow negative edges when no negative cycle exists",
			systemGraph: graph.SystemGraph{
				DatasetID:       "tropical_negative_acyclic",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1, 2},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 3, Weight: 5.0},
					{SourceNode: 3, TargetNode: 4, Weight: -2.0},
					{SourceNode: 4, TargetNode: 2, Weight: 1.0}, // 5 - 2 + 1 = 4.0
				},
			},
			wantValues: [][]float64{
				{inf, 4.0},
				{inf, inf},
			},
		},
		{
			name: "MUST return NegativeCycleError on length-1 negative self-loop in Y",
			systemGraph: graph.SystemGraph{
				DatasetID:       "tropical_neg_cycle_1",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1, 2},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 3, Weight: 1.0},
					{SourceNode: 3, TargetNode: 3, Weight: -0.5},
					{SourceNode: 3, TargetNode: 2, Weight: 1.0},
				},
			},
			wantNegativeCycle: true,
			wantErr:           true,
		},
		{
			name: "MUST return NegativeCycleError on length-2 negative cycle in Y",
			systemGraph: graph.SystemGraph{
				DatasetID:       "tropical_neg_cycle_2",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1, 2},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 3, Weight: 1.0},
					{SourceNode: 3, TargetNode: 4, Weight: 1.0},
					{SourceNode: 4, TargetNode: 3, Weight: -2.5},
					{SourceNode: 4, TargetNode: 2, Weight: 1.0},
				},
			},
			wantNegativeCycle: true,
			wantErr:           true,
		},
		{
			name: "MUST return NegativeCycleError on length-3 negative cycle in Y",
			systemGraph: graph.SystemGraph{
				DatasetID:       "tropical_neg_cycle_3",
				OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
				CapturingStates: graph.CapturingStates{1, 2},
				Edges: []graph.Edge{
					{SourceNode: 1, TargetNode: 3, Weight: 1.0},
					{SourceNode: 3, TargetNode: 4, Weight: 1.0},
					{SourceNode: 4, TargetNode: 5, Weight: 1.0},
					{SourceNode: 5, TargetNode: 3, Weight: -3.5},
					{SourceNode: 5, TargetNode: 2, Weight: 1.0},
				},
			},
			wantNegativeCycle: true,
			wantErr:           true,
		},
	}

	stateReducer, err := NewStateReducer(DefaultConditioningPolicy())
	require.NoError(t, err)

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, reduceErr := stateReducer.ReduceToCapturingStates(t.Context(), tc.systemGraph)
			if tc.wantErr {
				require.Error(t, reduceErr)
				if tc.wantNegativeCycle {
					var negErr *NegativeCycleError
					require.True(t, errors.As(reduceErr, &negErr), "expected *NegativeCycleError, got %T: %v", reduceErr, reduceErr)
				}
				return
			}
			require.NoError(t, reduceErr)
			requireTropicalMatrixEqual(t, tc.wantValues, got.Values, 1e-12)
		})
	}
}

func TestStateReducer_TropicalSubdomainBackdoorZeroCostEdge(t *testing.T) {
	stateReducer, err := NewStateReducer(DefaultConditioningPolicy())
	require.NoError(t, err)

	// A 0.0-weight edge between subdomains subA (node 3) and subB (node 4) IS a
	// real zero-cost backdoor edge in tropical_min_plus and MUST be rejected.
	systemGraph := graph.SystemGraph{
		DatasetID:       "tropical_zero_backdoor",
		OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
		CapturingStates: graph.CapturingStates{1, 2},
		Subdomains: map[graph.NodeID]graph.SubdomainID{
			3: "subA",
			4: "subB",
		},
		Edges: []graph.Edge{
			{SourceNode: 1, TargetNode: 3, Weight: 1.0},
			{SourceNode: 3, TargetNode: 4, Weight: 0.0}, // zero-cost backdoor!
			{SourceNode: 4, TargetNode: 2, Weight: 1.0},
		},
	}

	_, reduceErr := stateReducer.ReduceAcrossSubdomains(t.Context(), systemGraph)
	require.Error(t, reduceErr)
	var backdoorErr *BackdoorEdgesError
	require.True(t, errors.As(reduceErr, &backdoorErr))
	require.Len(t, backdoorErr.Edges, 1)
}

func requireTropicalMatrixEqual(t *testing.T, want, got [][]float64, tol float64) {
	t.Helper()
	require.Len(t, got, len(want))
	for r := range want {
		require.Len(t, got[r], len(want[r]))
		for c := range want[r] {
			if math.IsInf(want[r][c], 1) {
				require.True(t, math.IsInf(got[r][c], 1), "cell (%d,%d): want +Inf, got %v", r, c, got[r][c])
			} else {
				require.InDelta(t, want[r][c], got[r][c], tol, "cell (%d,%d)", r, c)
			}
		}
	}
}
