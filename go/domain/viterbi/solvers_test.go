package viterbi_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/viterbi"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
	"github.com/stretchr/testify/require"
)

func TestDomainSolvers(t *testing.T) {
	t.Run("MUST reduce all viterbi solver aliases", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 3}

		logMAP, err := viterbi.NewLogMAPTrellisSolver().Reduce(ctx, reducer.Graph[viterbi.LogProbability]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[viterbi.LogProbability]{
				{SourceNode: 1, TargetNode: 2, Weight: math.Log(0.5)},
				{SourceNode: 2, TargetNode: 3, Weight: math.Log(0.4)},
			},
		})
		require.NoError(t, err)
		vLog, _ := logMAP.At(1, 3)
		require.InDelta(t, math.Log(0.2), vLog, 1e-12)

		negLogMAP, err := viterbi.NewNegLogMAPTrellisSolver().Reduce(ctx, reducer.Graph[viterbi.Surprisal]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[viterbi.Surprisal]{
				{SourceNode: 1, TargetNode: 2, Weight: -math.Log(0.5)},
				{SourceNode: 2, TargetNode: 3, Weight: -math.Log(0.4)},
			},
		})
		require.NoError(t, err)
		vNeg, _ := negLogMAP.At(1, 3)
		require.InDelta(t, -math.Log(0.2), vNeg, 1e-12)

		dwell, err := viterbi.NewExpectedStateDwellTrellisSolver().Reduce(ctx, viterbi.ExpectedStateDwellTrellisGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.NewExpectationEdge(1.0, 2.0)},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.NewExpectationEdge(1.0, 3.0)},
			},
		})
		require.NoError(t, err)
		dv, _ := dwell.At(1, 3)
		require.InDelta(t, 5.0, dv.ConditionalMean(), 1e-12)

		mapPathRes, err := viterbi.NewNegLogMAPPathSolver().Reduce(ctx, reducer.Graph[semiring.Tuple[viterbi.Surprisal, viterbi.StateSequence]]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.Tuple[viterbi.Surprisal, viterbi.StateSequence]]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[viterbi.Surprisal, viterbi.StateSequence]{First: -math.Log(0.8), Second: semiring.EncodeShortLexToken(2)}},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.Tuple[viterbi.Surprisal, viterbi.StateSequence]{First: -math.Log(0.5), Second: semiring.EncodeShortLexToken(3)}},
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[viterbi.Surprisal, viterbi.StateSequence]{First: -math.Log(0.1), Second: semiring.EncodeShortLexToken(3)}},
			},
		})
		require.NoError(t, err)
		mp, _ := mapPathRes.At(1, 3)
		require.InDelta(t, -math.Log(0.4), mp.First, 1e-12)
		states, err := semiring.DecodeShortLexTokens(mp.Second)
		require.NoError(t, err)
		require.Equal(t, []int64{2, 3}, states)
	})
}
