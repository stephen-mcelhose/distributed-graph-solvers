package routing_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/star-schur/graph"
	"github.com/stephen-mcelhose/star-schur/reducer"
	"github.com/stephen-mcelhose/star-schur/semiring"
	"github.com/stretchr/testify/require"
)

func TestDomainSolvers(t *testing.T) {
	t.Run("MUST reduce and guard all routing solver aliases", func(t *testing.T) {
		ctx := t.Context()
		caps := graph.CapturingStates{1, 3}

		// ShortestPath / LowestCost / MinHop (TropicalMinPlus + guard)
		for _, solver := range []routing.ShortestPathSolver{
			routing.NewShortestPathSolver(),
			routing.NewLowestCostSolver(),
			routing.NewMinHopSolver(),
		} {
			res, err := solver.Reduce(ctx, routing.ShortestPathGraph{
				CapturingStates: caps,
				Edges: []reducer.SemiringEdge[routing.Latency]{
					{SourceNode: 1, TargetNode: 2, Weight: 3},
					{SourceNode: 2, TargetNode: 3, Weight: 4},
				},
			})
			require.NoError(t, err)
			got, ok := res.At(1, 3)
			require.True(t, ok)
			require.InDelta(t, 7.0, got, 1e-12)
		}

		// WorstCaseDelay (TropicalMaxPlus + positive-cycle guard)
		wc := routing.NewWorstCaseDelaySolver()
		wcRes, err := wc.Reduce(ctx, routing.WorstCaseDelayGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[routing.Delay]{
				{SourceNode: 1, TargetNode: 2, Weight: 5},
				{SourceNode: 2, TargetNode: 3, Weight: 6},
				{SourceNode: 1, TargetNode: 3, Weight: 8},
			},
		})
		require.NoError(t, err)
		gotWC, ok := wcRes.At(1, 3)
		require.True(t, ok)
		require.InDelta(t, 11.0, gotWC, 1e-12)
		_, err = wc.Reduce(ctx, routing.WorstCaseDelayGraph{
			CapturingStates: caps,
			Edges:           []reducer.SemiringEdge[routing.Delay]{{SourceNode: 2, TargetNode: 2, Weight: 1.0}},
		})
		require.Error(t, err)

		// WidestPath / MaxLinkSLA / RouteReachability (zero-value safe)
		var bw routing.WidestPathSolver
		bwRes, err := bw.Reduce(ctx, routing.WidestPathGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[routing.Bandwidth]{
				{SourceNode: 1, TargetNode: 2, Weight: 40},
				{SourceNode: 2, TargetNode: 3, Weight: 15},
			},
		})
		require.NoError(t, err)
		gotBW, _ := bwRes.At(1, 3)
		require.InDelta(t, 15.0, gotBW, 1e-12)

		var reach routing.RouteReachabilitySolver
		rBool, err := reach.Reduce(ctx, routing.RouteReachabilityGraph{
			CapturingStates: graph.CapturingStates{1, 2},
			Edges:           []reducer.SemiringEdge[routing.LinkActive]{{SourceNode: 1, TargetNode: 2, Weight: true}},
		})
		require.NoError(t, err)
		conn, ok := rBool.At(1, 2)
		require.True(t, ok)
		require.True(t, conn)

		// CostHop / LatencyCost (Lexicographic + guard)
		for _, solver := range []routing.CostHopSolver{
			routing.NewCostHopSolver(),
			routing.NewLatencyCostSolver(),
		} {
			chRes, err := solver.Reduce(ctx, routing.CostHopGraph{
				CapturingStates: graph.CapturingStates{1, 4},
				Edges: []reducer.SemiringEdge[semiring.Tuple[routing.Cost, routing.Hops]]{
					{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[routing.Cost, routing.Hops]{First: 5, Second: 1}},
					{SourceNode: 2, TargetNode: 4, Weight: semiring.Tuple[routing.Cost, routing.Hops]{First: 5, Second: 1}},
					{SourceNode: 1, TargetNode: 4, Weight: semiring.Tuple[routing.Cost, routing.Hops]{First: 10, Second: 1}},
				},
			})
			require.NoError(t, err)
			best, _ := chRes.At(1, 4)
			require.InDelta(t, 10.0, best.First, 1e-12)
			require.InDelta(t, 1.0, best.Second, 1e-12)
		}

		// MostReliableRoute (MaxProduct + guard)
		rel := routing.NewMostReliableRouteSolver()
		relRes, err := rel.Reduce(ctx, routing.MostReliableRouteGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[routing.Reliability]{
				{SourceNode: 1, TargetNode: 2, Weight: 0.9},
				{SourceNode: 2, TargetNode: 3, Weight: 0.8},
			},
		})
		require.NoError(t, err)
		gotRel, _ := relRes.At(1, 3)
		require.InDelta(t, 0.72, gotRel, 1e-12)

		// ExpectedRouteLatency (Expectation + guard)
		exp := routing.NewExpectedRouteLatencySolver()
		expRes, err := exp.Reduce(ctx, routing.ExpectedRouteLatencyGraph{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.ExpectationValue]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.NewExpectationEdge(1.0, 10.0)},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.NewExpectationEdge(1.0, 5.0)},
			},
		})
		require.NoError(t, err)
		gotExp, _ := expRes.At(1, 3)
		require.InDelta(t, 15.0, gotExp.ConditionalMean(), 1e-12)

		srtRes, err := routing.NewShortestRouteTraceSolver().Reduce(ctx, reducer.Graph[semiring.Tuple[routing.Latency, routing.RouteTrace]]{
			CapturingStates: caps,
			Edges: []reducer.SemiringEdge[semiring.Tuple[routing.Latency, routing.RouteTrace]]{
				{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[routing.Latency, routing.RouteTrace]{First: 2, Second: semiring.EncodeShortLexToken(2)}},
				{SourceNode: 2, TargetNode: 3, Weight: semiring.Tuple[routing.Latency, routing.RouteTrace]{First: 3, Second: semiring.EncodeShortLexToken(3)}},
				{SourceNode: 1, TargetNode: 3, Weight: semiring.Tuple[routing.Latency, routing.RouteTrace]{First: 9, Second: semiring.EncodeShortLexToken(3)}},
			},
		})
		require.NoError(t, err)
		srt, _ := srtRes.At(1, 3)
		require.InDelta(t, 5.0, srt.First, 1e-12)
		hops, err := semiring.DecodeShortLexTokens(srt.Second)
		require.NoError(t, err)
		require.Equal(t, []int64{2, 3}, hops)
	})
}
