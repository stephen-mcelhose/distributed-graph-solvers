package factor_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/factor"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
	"github.com/stretchr/testify/require"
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
}
