package routing_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
)

func TestDomainSolvers_MUST_reduce_and_compose_directly(t *testing.T) {
	ctx := t.Context()

	sp := routing.NewShortestPathSolver()
	res, err := sp.Reduce(ctx, routing.ShortestPathGraph{
		CapturingStates: graph.CapturingStates{1, 3},
		Edges: []reducer.SemiringEdge[float64]{
			{SourceNode: 1, TargetNode: 2, Weight: 3},
			{SourceNode: 2, TargetNode: 3, Weight: 4},
		},
	})
	require.NoError(t, err)
	got, ok := res.At(1, 3)
	require.True(t, ok)
	require.InDelta(t, 7.0, got, 1e-12)

	var reach routing.RouteReachabilitySolver
	rBool, err := reach.Reduce(ctx, routing.RouteReachabilityGraph{
		CapturingStates: graph.CapturingStates{1, 2},
		Edges:           []reducer.SemiringEdge[bool]{{SourceNode: 1, TargetNode: 2, Weight: true}},
	})
	require.NoError(t, err)
	conn, ok := rBool.At(1, 2)
	require.True(t, ok)
	require.True(t, conn)

	ch := routing.NewCostHopSolver()
	chRes, err := ch.Reduce(ctx, routing.CostHopGraph{
		CapturingStates: graph.CapturingStates{1, 4},
		Edges: []reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
			{SourceNode: 1, TargetNode: 2, Weight: semiring.Tuple[float64, float64]{First: 5, Second: 1}},
			{SourceNode: 2, TargetNode: 4, Weight: semiring.Tuple[float64, float64]{First: 5, Second: 1}},
			{SourceNode: 1, TargetNode: 4, Weight: semiring.Tuple[float64, float64]{First: 10, Second: 1}},
		},
	})
	require.NoError(t, err)
	best, ok := chRes.At(1, 4)
	require.True(t, ok)
	require.InDelta(t, 10.0, best.First, 1e-12)
	require.InDelta(t, 1.0, best.Second, 1e-12)
}
