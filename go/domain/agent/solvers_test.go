package agent_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/agent"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
	"github.com/stretchr/testify/require"
)

func TestDomainSolvers(t *testing.T) {
	t.Run("MUST reduce all agent solver aliases", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 3}

		for _, solver := range []agent.ExpectedTokenBurnSolver{
			agent.NewExpectedTokenBurnSolver(),
			agent.NewExpectedToolCallsSolver(),
		} {
			res, err := solver.Reduce(ctx, reducer.Graph[semiring.ExpectationValue]{
				CapturingStates: caps,
				Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
					{SourceNode: 1, TargetNode: 2, Weight: semiring.NewExpectationEdge(1.0, 100)},
					{SourceNode: 2, TargetNode: 3, Weight: semiring.NewExpectationEdge(1.0, 50)},
				},
			})
			require.NoError(t, err)
			v, _ := res.At(1, 3)
			require.InDelta(t, 150.0, v.ConditionalMean(), 1e-12)
		}

		trajRes, err := agent.NewMostLikelyTrajectorySolver().Reduce(ctx, reducer.Graph[agent.Probability]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[agent.Probability]{
				{SourceNode: 1, TargetNode: 2, Weight: 0.8},
				{SourceNode: 2, TargetNode: 3, Weight: 0.5},
			},
		})
		require.NoError(t, err)
		tv, _ := trajRes.At(1, 3)
		require.InDelta(t, 0.4, tv, 1e-12)

		resProb, err := agent.NewResolutionProbabilitySolver().Reduce(ctx, reducer.Graph[agent.Probability]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[agent.Probability]{
				{SourceNode: 1, TargetNode: 2, Weight: 0.5},
				{SourceNode: 2, TargetNode: 2, Weight: 0.5},
				{SourceNode: 2, TargetNode: 3, Weight: 0.5},
			},
		})
		require.NoError(t, err)
		rp, _ := resProb.At(1, 3)
		require.InDelta(t, 0.5, rp, 1e-12)

		tokRes, err := agent.NewMinTokenPathSolver().Reduce(ctx, reducer.Graph[agent.TokenCost]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[agent.TokenCost]{
				{SourceNode: 1, TargetNode: 2, Weight: 120},
				{SourceNode: 2, TargetNode: 3, Weight: 80},
			},
		})
		require.NoError(t, err)
		tk, _ := tokRes.At(1, 3)
		require.InDelta(t, 200.0, tk, 1e-12)

		mttRes, err := agent.NewMinTokenTrajectorySolver().Reduce(ctx, reducer.Graph[semiring.Tuple[agent.TokenCost, agent.TrajectoryTrace]]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.Tuple[agent.TokenCost, agent.TrajectoryTrace]]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[agent.TokenCost, agent.TrajectoryTrace]{First: 40, Second: semiring.EncodeShortLexToken(2)}},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.Tuple[agent.TokenCost, agent.TrajectoryTrace]{First: 50, Second: semiring.EncodeShortLexToken(3)}},
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[agent.TokenCost, agent.TrajectoryTrace]{First: 150, Second: semiring.EncodeShortLexToken(3)}},
			},
		})
		require.NoError(t, err)
		mtt, _ := mttRes.At(1, 3)
		require.InDelta(t, 90.0, mtt.First, 1e-12)
		steps, err := semiring.DecodeShortLexTokens(mtt.Second)
		require.NoError(t, err)
		require.Equal(t, []int64{2, 3}, steps)
	})
}
