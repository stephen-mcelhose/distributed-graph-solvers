package factor_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/factor"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestDomainSolvers(t *testing.T) {
	t.Run("MUST reduce all factor solver aliases", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 3}

		lpRes, err := factor.NewLogPartitionSolver().Reduce(ctx, reducer.Graph[factor.LogPotential]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[factor.LogPotential]{
				{SourceNode: 1, TargetNode: 2, Weight: math.Log(0.5)},
				{SourceNode: 2, TargetNode: 3, Weight: math.Log(0.4)},
			},
		})
		require.NoError(t, err)
		lp, _ := lpRes.At(1, 3)
		require.InDelta(t, math.Log(0.2), lp, 1e-12)

		mmRes, err := factor.NewMaxMarginalsSolver().Reduce(ctx, factor.PotentialGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[factor.PotentialValue]{
				{SourceNode: 1, TargetNode: 2, Weight: 0.6},
				{SourceNode: 2, TargetNode: 3, Weight: 0.5},
			},
		})
		require.NoError(t, err)
		mm, _ := mmRes.At(1, 3)
		require.InDelta(t, 0.3, mm, 1e-12)

		entRes, err := factor.NewFactorEntropySolver().Reduce(ctx, factor.FactorEntropyGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.NewExpectationEdge(1.0, 1.5)},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.NewExpectationEdge(1.0, 2.5)},
			},
		})
		require.NoError(t, err)
		ent, _ := entRes.At(1, 3)
		require.InDelta(t, 4.0, ent.ConditionalMean(), 1e-12)

		momRes, err := factor.NewMomentMatchingSolver().Reduce(ctx, factor.MomentMatchingGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.NewSecondOrderEdge(1.0, 2.0, 2.0)},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.NewSecondOrderEdge(1.0, 3.0, 3.0)},
			},
		})
		require.NoError(t, err)
		mom, _ := momRes.At(1, 3)
		require.InDelta(t, 5.0, mom.MeanFirst(), 1e-12)
	})

	t.Run("MUST preserve exp(LogPartition) == SumProduct isomorphism across random potentials", func(t *testing.T) {
		// Verified algebraic isomorphism: (logaddexp, +) <-> (+, *) under exp
		// (Mohri 2002, https://doi.org/10.25596/jalc-2002-321).
		ctx := t.Context()
		rapid.Check(t, func(rt *rapid.T) {
			p12 := rapid.Float64Range(0.05, 0.9).Draw(rt, "p12")
			p23 := rapid.Float64Range(0.05, 0.9).Draw(rt, "p23")
			p22 := rapid.Float64Range(0.0, 0.6).Draw(rt, "p22")
			caps := graph.CapturingStates{1, 3}

			logRes, err := factor.NewLogPartitionSolver().Reduce(ctx, reducer.Graph[factor.LogPotential]{
				CapturingStates: caps,
				Edges: []reducer.SemiringEdge[factor.LogPotential]{
					{SourceNode: 1, TargetNode: 2, Weight: math.Log(p12)},
					{SourceNode: 2, TargetNode: 2, Weight: math.Log(p22)},
					{SourceNode: 2, TargetNode: 3, Weight: math.Log(p23)},
				},
			})
			require.NoError(rt, err)

			linRes, err := factor.NewMarginalizeSolver().Reduce(ctx, factor.PotentialGraph{
				CapturingStates: caps,
				Edges: []reducer.SemiringEdge[factor.PotentialValue]{
					{SourceNode: 1, TargetNode: 2, Weight: p12},
					{SourceNode: 2, TargetNode: 2, Weight: p22},
					{SourceNode: 2, TargetNode: 3, Weight: p23},
				},
			})
			require.NoError(rt, err)

			gotLog, _ := logRes.At(1, 3)
			gotLin, _ := linRes.At(1, 3)
			require.InDelta(rt, gotLin, math.Exp(gotLog), 1e-9)
		})
	})

	t.Run("MUST reject divergent cycles across factor solver guards", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 3}

		_, err := factor.NewLogPartitionSolver().Reduce(ctx, reducer.Graph[factor.LogPotential]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[factor.LogPotential]{
				{SourceNode: 1, TargetNode: 2, Weight: 0},
				{SourceNode: 2, TargetNode: 2, Weight: 0.5}, // exp(0.5) > 1
				{SourceNode: 2, TargetNode: 3, Weight: 0},
			},
		})
		require.Error(t, err)

		_, err = factor.NewMaxMarginalsSolver().Reduce(ctx, factor.PotentialGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[factor.PotentialValue]{
				{SourceNode: 1, TargetNode: 2, Weight: 0.5},
				{SourceNode: 2, TargetNode: 2, Weight: 1.5}, // > 1
				{SourceNode: 2, TargetNode: 3, Weight: 0.5},
			},
		})
		require.Error(t, err)

		_, err = factor.NewFactorEntropySolver().Reduce(ctx, factor.FactorEntropyGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.NewExpectationEdge(1.0, 1.0)},
				{SourceNode: 2, TargetNode: 2, Weight: semiring.NewExpectationEdge(1.0, 1.0)},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.NewExpectationEdge(1.0, 1.0)},
			},
		})
		require.Error(t, err)

		_, err = factor.NewMomentMatchingSolver().Reduce(ctx, factor.MomentMatchingGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.SecondOrderExpectationValue]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.NewSecondOrderEdge(1.0, 1.0, 1.0)},
				{SourceNode: 2, TargetNode: 2, Weight: semiring.NewSecondOrderEdge(1.0, 1.0, 1.0)},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.NewSecondOrderEdge(1.0, 1.0, 1.0)},
			},
		})
		require.Error(t, err)
	})
}
