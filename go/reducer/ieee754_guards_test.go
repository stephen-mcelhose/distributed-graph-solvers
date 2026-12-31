package reducer_test

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func TestNewStateReducer_MUST_reject_nonfinite_policy_thresholds(t *testing.T) {
	for _, bad := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		_, err := reducer.NewStateReducer(reducer.ConditioningPolicy{
			MaxFrobeniusConditionNumber: bad,
			MinScalarPivotRelativeRatio: 1e-12,
		})
		require.Error(t, err, "expected error for MaxFrobeniusConditionNumber=%v", bad)

		_, err = reducer.NewStateReducer(reducer.ConditioningPolicy{
			MaxFrobeniusConditionNumber: 1e12,
			MinScalarPivotRelativeRatio: bad,
		})
		require.Error(t, err, "expected error for MinScalarPivotRelativeRatio=%v", bad)
	}
}

func TestStateReducer_MUST_reject_subnormal_overflow_and_rescale_frobenius_norm(t *testing.T) {
	r, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	require.NoError(t, err)
	ctx := context.Background()

	// 2x2 subnormal diagonal block D = diag(1e-320, 1e-320): kappa_F = 2.0, but inverse overflows to +Inf.
	_, err = r.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "subnormal_2x2",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{0},
		Edges: []graph.Edge{
			{SourceNode: 0, TargetNode: 0, Weight: 1.0},
			{SourceNode: 0, TargetNode: 1, Weight: 1.0},
			{SourceNode: 1, TargetNode: 0, Weight: 1.0},
			{SourceNode: 1, TargetNode: 1, Weight: 1e-320},
			{SourceNode: 2, TargetNode: 2, Weight: 1e-320},
		},
	})
	require.Error(t, err, "expected error when 2x2 subnormal pivot inversion overflows to +Inf")

	// 1x1 huge scale diagonal (1e200): direct sumSq overflows to +Inf, rescaled Frobenius norm succeeds.
	res, err := r.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "huge_scale_1x1",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{0},
		Edges: []graph.Edge{
			{SourceNode: 0, TargetNode: 0, Weight: 1e200},
			{SourceNode: 1, TargetNode: 1, Weight: 1e200},
		},
	})
	require.NoError(t, err, "well-conditioned 1e200 diagonal must not falsely fail due to sumSq overflow")
	require.Equal(t, 1e200, res.Values[0][0])

	// 1x1 subnormal diagonal (1e-320, 1e-320): relativePivot = 1/sqrt(2) passes, inv00 overflows to +Inf.
	_, err = r.ReduceToCapturingStates(ctx, graph.SystemGraph{
		DatasetID:       "subnormal_overflow_1x1",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{0},
		Edges: []graph.Edge{
			{SourceNode: 0, TargetNode: 0, Weight: 1e-320},
			{SourceNode: 1, TargetNode: 1, Weight: 1e-320},
		},
	})
	require.Error(t, err, "expected error when 1x1 subnormal pivot inversion overflows to +Inf")
}

func TestStateReducer_MUST_validate_ctx_skip_zero_weight_phantoms_and_allow_tropical_posInf(t *testing.T) {
	r, err := reducer.NewStateReducer(reducer.DefaultConditioningPolicy())
	require.NoError(t, err)

	g := graph.SystemGraph{
		DatasetID:       "phantom_zero",
		OperatorFamily:  graph.OperatorFamilyEquilibrium,
		CapturingStates: graph.CapturingStates{0},
		Edges: []graph.Edge{
			{SourceNode: 0, TargetNode: 0, Weight: 2.0},
			{SourceNode: 0, TargetNode: 1, Weight: 0.0}, // zero-weight edge must not create phantom internal node 1
		},
	}

	// nil ctx MUST return error (never panic) on both sequential and scatter-gather paths.
	//lint:ignore SA1012 intentionally testing nil context boundary validation
	_, err = r.ReduceToCapturingStates(nil, g)
	require.Error(t, err)
	//lint:ignore SA1012 intentionally testing nil context boundary validation
	_, err = r.ReduceAcrossSubdomains(nil, g)
	require.Error(t, err)

	// canceled ctx MUST return error even with 0 internal nodes on both paths.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = r.ReduceToCapturingStates(canceledCtx, g)
	require.Error(t, err)
	_, err = r.ReduceAcrossSubdomains(canceledCtx, g)
	require.Error(t, err)

	// Zero-weight edge must not trigger phantom internal node pivot failure.
	res, err := r.ReduceToCapturingStates(context.Background(), g)
	require.NoError(t, err)
	require.Equal(t, 2.0, res.Values[0][0])

	// TropicalMinPlus +Inf (Zero() = no edge) MUST be accepted, while NaN and -Inf MUST be rejected.
	tropRes, err := r.ReduceToCapturingStates(context.Background(), graph.SystemGraph{
		DatasetID:       "tropical_inf_zero",
		OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
		CapturingStates: graph.CapturingStates{0, 1},
		Edges: []graph.Edge{
			{SourceNode: 0, TargetNode: 1, Weight: 3.0},
			{SourceNode: 1, TargetNode: 0, Weight: math.Inf(1)},
		},
	})
	require.NoError(t, err)
	require.Equal(t, 3.0, tropRes.Values[0][1])
	require.True(t, math.IsInf(tropRes.Values[1][0], 1))

	for _, bad := range []float64{math.Inf(-1), math.NaN()} {
		badGraph := graph.SystemGraph{
			DatasetID:       "tropical_bad",
			OperatorFamily:  graph.OperatorFamilyTropicalMinPlus,
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []graph.Edge{
				{SourceNode: 0, TargetNode: 1, Weight: bad},
			},
		}
		_, err = r.ReduceToCapturingStates(context.Background(), badGraph)
		require.Error(t, err)
		_, err = r.ReduceAcrossSubdomains(context.Background(), badGraph)
		require.Error(t, err)
	}
}

func TestSemiringGuard_CheckEdge_MUST_reject_invalid_boundary_edges(t *testing.T) {
	ctx := t.Context()

	t.Run("TropicalMinPlus_rejects_NaN_and_negInf_boundary_edge", func(t *testing.T) {
		for _, bad := range []float64{math.NaN(), math.Inf(-1)} {
			g := reducer.SemiringGraph[float64]{
				CapturingStates: graph.CapturingStates{0, 1},
				Edges:           []reducer.SemiringEdge[float64]{{SourceNode: 0, TargetNode: 1, Weight: bad}},
			}
			_, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.TropicalMinPlus{}, g, reducer.TropicalMinPlusGuard())
			require.Error(t, err)
			_, err = reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.TropicalMinPlus{}, g, reducer.TropicalMinPlusGuard())
			require.Error(t, err)
			_, _, err = reducer.ReduceSemiringWithTrace(ctx, semiring.TropicalMinPlus{}, g, reducer.TropicalMinPlusGuard())
			require.Error(t, err)
		}
	})

	t.Run("SumProduct_rejects_negative_and_NaN_boundary_edge", func(t *testing.T) {
		for _, bad := range []float64{-0.1, math.NaN(), math.Inf(1)} {
			g := reducer.SemiringGraph[float64]{
				CapturingStates: graph.CapturingStates{0, 1},
				Edges:           []reducer.SemiringEdge[float64]{{SourceNode: 0, TargetNode: 1, Weight: bad}},
			}
			_, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.SumProduct{}, g, reducer.SumProductGuard())
			require.Error(t, err)
		}
	})

	t.Run("MaxProduct_and_Log_reject_out_of_domain_boundary_edge", func(t *testing.T) {
		gMax := reducer.SemiringGraph[float64]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges:           []reducer.SemiringEdge[float64]{{SourceNode: 0, TargetNode: 1, Weight: 1.5}},
		}
		_, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.MaxProduct{}, gMax, reducer.MaxProductGuard())
		require.Error(t, err)

		gLog := reducer.SemiringGraph[float64]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges:           []reducer.SemiringEdge[float64]{{SourceNode: 0, TargetNode: 1, Weight: 0.1}},
		}
		_, err = reducer.ReduceSemiringToCapturingStates(ctx, semiring.Log{}, gLog, reducer.LogGuard())
		require.Error(t, err)
	})

	t.Run("Expectation_and_SecondOrderExpectation_reject_invalid_boundary_edge", func(t *testing.T) {
		gExp := reducer.SemiringGraph[semiring.ExpectationValue]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
				{SourceNode: 0, TargetNode: 1, Weight: semiring.ExpectationValue{Probability: -0.2, WeightedValue: 1.0}},
			},
		}
		_, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Expectation{}, gExp, reducer.ExpectationGuard())
		require.Error(t, err)

		gSO := reducer.SemiringGraph[semiring.SecondOrderExpectationValue]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
				{SourceNode: 0, TargetNode: 1, Weight: semiring.NewSecondOrderEdge(-0.5, 10.0, 10.0)},
			},
		}
		_, err = reducer.ReduceSemiringToCapturingStates(ctx, semiring.SecondOrderExpectation{}, gSO, reducer.SecondOrderExpectationGuard())
		require.Error(t, err)
	})
}
