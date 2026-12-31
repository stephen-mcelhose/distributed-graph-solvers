package reducer

import (
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
)

func TestReduceToCapturingStates_ArbitraryNodeIDsAndOddCounts(t *testing.T) {
	// Covers C-01 (sparse fill-in), C-02 (absent pivot zeros), C-03 (odd internal count),
	// C-04 (non-0..N-1 arbitrary NodeIDs), and C-05 (unsorted CapturingStates).
	reducer, err := NewStateReducer(DefaultConditioningPolicy())
	require.NoError(t, err)

	type testCase struct {
		name        string
		systemGraph graph.SystemGraph
		wantValues  [][]float64
		wantPasses  int
	}

	testCases := []testCase{
		{
			name: "MUST preserve sparse fill-in with arbitrary unsorted NodeIDs (C-01, C-02, C-04, C-05)",
			systemGraph: graph.SystemGraph{
				DatasetID:       "sparse-arbitrary-ids",
				OperatorFamily:  graph.OperatorFamilyEquilibrium,
				CapturingStates: graph.CapturingStates{200, 100}, // reversed order
				Edges: []graph.Edge{
					{SourceNode: 100, TargetNode: 100, Weight: 4.0},
					{SourceNode: 200, TargetNode: 200, Weight: 4.0},
					{SourceNode: 100, TargetNode: 300, Weight: 1.0},
					{SourceNode: 300, TargetNode: 200, Weight: 1.0},
					{SourceNode: 300, TargetNode: 300, Weight: 2.0},
					{SourceNode: 400, TargetNode: 400, Weight: 2.0},
				},
			},
			// In (100, 200) order: [[4, -0.5], [0, 4]].
			// In caller order (200, 100): [[4, 0], [-0.5, 4]].
			wantValues: [][]float64{
				{4.0, 0.0},
				{-0.5, 4.0},
			},
			wantPasses: 1,
		},
		{
			name: "MUST eliminate odd count of internal nodes via 2x2 + 1x1 tail pass (C-03)",
			systemGraph: graph.SystemGraph{
				DatasetID:       "odd-internal-3",
				OperatorFamily:  graph.OperatorFamilyEquilibrium,
				CapturingStates: graph.CapturingStates{10, 20},
				// 3 internal nodes: 30, 40, 50 (diagonal 2, 2, 4)
				// 10 -> 30 -> 20 contributes -0.5 to (10, 20)
				// 20 -> 50 -> 10 contributes -0.25 to (20, 10)
				Edges: []graph.Edge{
					{SourceNode: 10, TargetNode: 10, Weight: 5.0},
					{SourceNode: 20, TargetNode: 20, Weight: 5.0},
					{SourceNode: 10, TargetNode: 30, Weight: 1.0},
					{SourceNode: 30, TargetNode: 20, Weight: 1.0},
					{SourceNode: 30, TargetNode: 30, Weight: 2.0},
					{SourceNode: 40, TargetNode: 40, Weight: 2.0},
					{SourceNode: 20, TargetNode: 50, Weight: 1.0},
					{SourceNode: 50, TargetNode: 10, Weight: 1.0},
					{SourceNode: 50, TargetNode: 50, Weight: 4.0},
				},
			},
			wantValues: [][]float64{
				{5.0, -0.5},
				{-0.25, 5.0},
			},
			wantPasses: 2,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := reducer.ReduceToCapturingStates(t.Context(), tc.systemGraph)
			require.NoError(t, err)
			require.Equal(t, tc.systemGraph.CapturingStates, got.CapturingStates)
			require.Equal(t, tc.wantPasses, got.EliminationPasses)
			requireMatrixClose(t, tc.wantValues, got.Values, 1e-11)
		})
	}
}

func TestReduceToCapturingStates_ConditioningAndOperatorFamilies(t *testing.T) {
	reducer, err := NewStateReducer(DefaultConditioningPolicy())
	require.NoError(t, err)

	t.Run("MUST accept small-scale well-conditioned block and reject ill-conditioned block (C-06)", func(t *testing.T) {
		smallScale := graph.SystemGraph{
			DatasetID:       "small-scale",
			OperatorFamily:  graph.OperatorFamilyEquilibrium,
			CapturingStates: graph.CapturingStates{1, 2},
			Edges: []graph.Edge{
				{SourceNode: 1, TargetNode: 1, Weight: 1e-5},
				{SourceNode: 2, TargetNode: 2, Weight: 1e-5},
				{SourceNode: 1, TargetNode: 3, Weight: 1e-6},
				{SourceNode: 3, TargetNode: 2, Weight: 1e-6},
				{SourceNode: 3, TargetNode: 3, Weight: 1e-6},
				{SourceNode: 4, TargetNode: 4, Weight: 1e-6},
			},
		}
		got, err := reducer.ReduceToCapturingStates(t.Context(), smallScale)
		require.NoError(t, err)
		require.InDelta(t, -1e-6, got.Values[0][1], 1e-15)

		illCond := graph.SystemGraph{
			DatasetID:       "ill-cond",
			OperatorFamily:  graph.OperatorFamilyEquilibrium,
			CapturingStates: graph.CapturingStates{1, 2},
			Edges: []graph.Edge{
				{SourceNode: 1, TargetNode: 1, Weight: 5.0},
				{SourceNode: 2, TargetNode: 2, Weight: 5.0},
				{SourceNode: 1, TargetNode: 3, Weight: 1.0},
				{SourceNode: 3, TargetNode: 2, Weight: 1.0},
				{SourceNode: 3, TargetNode: 3, Weight: 1e8},
				{SourceNode: 3, TargetNode: 4, Weight: 1e8},
				{SourceNode: 4, TargetNode: 3, Weight: 1e8},
				{SourceNode: 4, TargetNode: 4, Weight: 1e8 + 1e-7},
			},
		}
		_, err = reducer.ReduceToCapturingStates(t.Context(), illCond)
		require.Error(t, err)
		require.Contains(t, err.Error(), "ill-conditioned")
	})

	t.Run("MUST preserve row-stochasticity and directed asymmetry on Markov chain (C-07)", func(t *testing.T) {
		markov := graph.SystemGraph{
			DatasetID:       "markov-mesh",
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1, 2},
			Edges: []graph.Edge{
				{SourceNode: 1, TargetNode: 3, Weight: 0.8},
				{SourceNode: 1, TargetNode: 2, Weight: 0.2},
				{SourceNode: 2, TargetNode: 4, Weight: 0.5},
				{SourceNode: 2, TargetNode: 1, Weight: 0.5},
				{SourceNode: 3, TargetNode: 4, Weight: 0.4},
				{SourceNode: 3, TargetNode: 2, Weight: 0.6},
				{SourceNode: 4, TargetNode: 1, Weight: 0.7},
				{SourceNode: 4, TargetNode: 2, Weight: 0.3},
			},
		}
		got, err := reducer.ReduceToCapturingStates(t.Context(), markov)
		require.NoError(t, err)

		for rowIdx := range got.Values {
			rowSum := got.Values[rowIdx][0] + got.Values[rowIdx][1]
			require.InDelta(t, 1.0, rowSum, 1e-11)
		}
		require.Greater(t, math.Abs(got.Values[0][1]-got.Values[1][0]), 1e-3)
	})

	t.Run("MUST compute exact DAG path weights via Fundamental Form (C-07)", func(t *testing.T) {
		// 1 -> 2 (0.5), 2 -> 3 (0.4), 1 -> 3 (0.1) => total 1 -> 3 weight = 0.1 + 0.5*0.4 = 0.3
		dag := graph.SystemGraph{
			DatasetID:       "dag-3",
			OperatorFamily:  graph.OperatorFamilyAcyclicPath,
			CapturingStates: graph.CapturingStates{1, 3},
			Edges: []graph.Edge{
				{SourceNode: 1, TargetNode: 2, Weight: 0.5},
				{SourceNode: 2, TargetNode: 3, Weight: 0.4},
				{SourceNode: 1, TargetNode: 3, Weight: 0.1},
			},
		}
		got, err := reducer.ReduceToCapturingStates(t.Context(), dag)
		require.NoError(t, err)
		requireMatrixClose(t, [][]float64{{0.0, 0.3}, {0.0, 0.0}}, got.Values, 1e-12)
	})

	t.Run("MUST guard ConditionOnBoundarySurvival to MarkovTransition family", func(t *testing.T) {
		eqOp := graph.BoundaryOperator{
			OperatorFamily:  graph.OperatorFamilyEquilibrium,
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{4, -0.5}, {0, 4}},
		}
		_, err := ConditionOnBoundarySurvival(eqOp)
		require.Error(t, err)

		leakyOp := graph.BoundaryOperator{
			OperatorFamily:  graph.OperatorFamilyMarkovTransition,
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{0.2, 0.6}, {0.0, 0.0}},
		}
		got, err := ConditionOnBoundarySurvival(leakyOp)
		require.NoError(t, err)
		requireMatrixClose(t, [][]float64{{0.25, 0.75}, {0.0, 0.0}}, got.Values, 1e-12)
	})
}

func TestReduceAcrossSubdomains_ParallelScatterGatherAndBoundaryAudit(t *testing.T) {
	reducer, err := NewStateReducer(DefaultConditioningPolicy())
	require.NoError(t, err)

	baseEdges := []graph.Edge{
		{SourceNode: 1, TargetNode: 1, Weight: 5.0},
		{SourceNode: 2, TargetNode: 2, Weight: 5.0},
		// Subdomain A: internal nodes 3, 4
		{SourceNode: 1, TargetNode: 3, Weight: 1.0},
		{SourceNode: 3, TargetNode: 1, Weight: 1.0},
		{SourceNode: 3, TargetNode: 3, Weight: 4.0},
		{SourceNode: 3, TargetNode: 4, Weight: 0.5},
		{SourceNode: 4, TargetNode: 3, Weight: 0.5},
		{SourceNode: 4, TargetNode: 4, Weight: 4.0},
		{SourceNode: 4, TargetNode: 2, Weight: 0.6},
		{SourceNode: 2, TargetNode: 4, Weight: 0.6},
		// Subdomain B: internal nodes 5, 6
		{SourceNode: 1, TargetNode: 5, Weight: 0.7},
		{SourceNode: 5, TargetNode: 1, Weight: 0.7},
		{SourceNode: 5, TargetNode: 5, Weight: 4.0},
		{SourceNode: 5, TargetNode: 6, Weight: 0.4},
		{SourceNode: 6, TargetNode: 5, Weight: 0.4},
		{SourceNode: 6, TargetNode: 6, Weight: 4.0},
		{SourceNode: 6, TargetNode: 2, Weight: 1.0},
		{SourceNode: 2, TargetNode: 6, Weight: 1.0},
	}
	subdomains := map[graph.NodeID]graph.SubdomainID{
		3: "team-a",
		4: "team-a",
		5: "team-b",
		6: "team-b",
	}

	t.Run("MUST match sequential reduction exactly when subdomains are cleanly separated", func(t *testing.T) {
		sg := graph.SystemGraph{
			DatasetID:       "clean-subdomains",
			OperatorFamily:  graph.OperatorFamilyEquilibrium,
			CapturingStates: graph.CapturingStates{1, 2},
			Edges:           baseEdges,
			Subdomains:      subdomains,
		}
		seq, err := reducer.ReduceToCapturingStates(t.Context(), sg)
		require.NoError(t, err)

		par, err := reducer.ReduceAcrossSubdomains(t.Context(), sg)
		require.NoError(t, err)
		requireMatrixClose(t, seq.Values, par.Values, 1e-11)
	})

	t.Run("MUST fail fast with typed BackdoorEdgesError when a backdoor edge crosses subdomains (C-08)", func(t *testing.T) {
		leakingEdges := append(
			append([]graph.Edge(nil), baseEdges...),
			graph.Edge{SourceNode: 4, TargetNode: 5, Weight: 0.8},
		)
		sg := graph.SystemGraph{
			DatasetID:       "leaking-subdomains",
			OperatorFamily:  graph.OperatorFamilyEquilibrium,
			CapturingStates: graph.CapturingStates{1, 2},
			Edges:           leakingEdges,
			Subdomains:      subdomains,
		}
		backdoors, err := AuditSubdomainBoundaries(sg)
		require.NoError(t, err)
		require.Len(t, backdoors, 1)
		require.Equal(t, graph.NodeID(4), backdoors[0].Edge.SourceNode)
		require.Equal(t, graph.NodeID(5), backdoors[0].Edge.TargetNode)

		_, err = reducer.ReduceAcrossSubdomains(t.Context(), sg)
		backdoorErr, ok := errors.AsType[*BackdoorEdgesError](err)
		require.True(t, ok)
		require.Len(t, backdoorErr.Edges, 1)
	})
}

func TestReducer_BoundaryValidationAndExtremeScale(t *testing.T) {
	reducer, err := NewStateReducer(DefaultConditioningPolicy())
	require.NoError(t, err)

	t.Run("MUST reject unknown or empty OperatorFamily", func(t *testing.T) {
		sg := graph.SystemGraph{
			DatasetID:       "bad-family",
			OperatorFamily:  "unknown_family",
			CapturingStates: graph.CapturingStates{1},
			Edges:           []graph.Edge{{SourceNode: 1, TargetNode: 1, Weight: 1.0}},
		}
		_, err := reducer.ReduceToCapturingStates(t.Context(), sg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "unsupported operator family")
	})

	t.Run("MUST reject NaN and Inf edge weights", func(t *testing.T) {
		for _, badWeight := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			sg := graph.SystemGraph{
				DatasetID:       "bad-weight",
				OperatorFamily:  graph.OperatorFamilyEquilibrium,
				CapturingStates: graph.CapturingStates{1},
				Edges:           []graph.Edge{{SourceNode: 1, TargetNode: 1, Weight: badWeight}},
			}
			_, err := reducer.ReduceToCapturingStates(t.Context(), sg)
			require.Error(t, err)
			require.Contains(t, err.Error(), "non-finite")
		}
	})

	t.Run("MUST invert extreme-scale 2x2 pivot without determinant overflow", func(t *testing.T) {
		policy := DefaultConditioningPolicy()
		inv, err := evaluatePivotPairConditioning(1e200, 0, 0, 1e200, policy)
		require.NoError(t, err)
		require.InDelta(t, 1e-200, inv[0], 1e-212)
		require.InDelta(t, 1e-200, inv[3], 1e-212)

		// Single IEEE-754 inequality MUST reject zeros, singular, NaN, and Inf
		for _, block := range [][4]float64{
			{0, 0, 0, 0},
			{1, 2, 2, 4},
			{math.NaN(), 0, 0, 1},
			{math.Inf(1), 0, 0, 1},
		} {
			_, err := evaluatePivotPairConditioning(block[0], block[1], block[2], block[3], policy)
			require.Error(t, err)
		}

		// Single IEEE-754 inequality MUST also reject 0, NaN, and Inf on 1x1 scalar pivots
		for _, badPivot := range []float64{0.0, math.NaN(), math.Inf(1)} {
			m := workingMatrix[float64]{
				nodes:       []graph.NodeID{1, 2},
				stride:      2,
				activeCount: 2,
				values:      []float64{1.0, 0.0, 0.0, badPivot},
			}
			require.Error(t, eliminateScalarPivotInPlace(&m, policy))
		}
	})

	t.Run("MUST provide NodeID lookup via BoundaryOperator.At", func(t *testing.T) {
		op := graph.BoundaryOperator{
			CapturingStates: graph.CapturingStates{200, 100},
			Values:          [][]float64{{4.0, 0.0}, {-0.5, 4.0}},
		}
		val, ok := op.At(100, 200)
		require.True(t, ok)
		require.InDelta(t, -0.5, val, 1e-12)

		_, ok = op.At(999, 100)
		require.False(t, ok)
	})
}

func TestFlatWorkingMatrix_frobeniusNormRespectsActiveCount(t *testing.T) {
	// Non-specable internal helper behavior: plain descriptive name (no RFC 2119 keyword).
	m := workingMatrix[float64]{
		nodes:       []graph.NodeID{1, 2, 3},
		stride:      3,
		activeCount: 2,
		values: []float64{
			3.0, 0.0, 99.0,
			0.0, 4.0, 99.0,
			99.0, 99.0, 99.0,
		},
	}
	require.InDelta(t, 5.0, frobeniusNorm(m), 1e-12)
}

func requireMatrixClose(t *testing.T, want, got [][]float64, tol float64) {
	t.Helper()
	require.Len(t, got, len(want))
	for i := range want {
		require.Len(t, got[i], len(want[i]))
		for j := range want[i] {
			require.InDelta(t, want[i][j], got[i][j], tol)
		}
	}
}
