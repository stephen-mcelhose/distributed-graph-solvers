package maxflow_test

import (
	"context"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/learn/internal/maxflow"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func sampleTopology() routing.Topology {
	return routing.Topology{
		BoundaryRouters: graph.CapturingStates{1, 2},
		Links: []routing.Link{
			{Source: 1, Target: 3, Weight: 25},
			{Source: 3, Target: 5, Weight: 10},
			{Source: 5, Target: 2, Weight: 30},
			{Source: 1, Target: 4, Weight: 20},
			{Source: 4, Target: 6, Weight: 18},
			{Source: 6, Target: 2, Weight: 22},
			{Source: 3, Target: 6, Weight: 15},
		},
	}
}

func TestComputeMaxFlow_SemiringAndDijkstra_MUST_match_exact_throughput(t *testing.T) {
	ctx := t.Context()
	topo := sampleTopology()

	semi, err := maxflow.ComputeMaxFlowSemiring(ctx, topo, 1, 2)
	require.NoError(t, err)
	require.InDelta(t, 32.0, semi.TotalFlow, 1e-9)
	require.Len(t, semi.Rounds, 3)

	dijk, err := maxflow.ComputeMaxFlowDijkstra(ctx, topo, 1, 2)
	require.NoError(t, err)
	require.InDelta(t, 32.0, dijk.TotalFlow, 1e-9)
	require.Len(t, dijk.Rounds, 3)
}

func TestComputeMaxFlow_MUST_reject_invalid_inputs(t *testing.T) {
	valid := routing.Topology{
		BoundaryRouters: graph.CapturingStates{1, 2},
		Links:           []routing.Link{{Source: 1, Target: 2, Weight: 5}},
	}
	neg := routing.Topology{
		BoundaryRouters: graph.CapturingStates{1, 2},
		Links:           []routing.Link{{Source: 1, Target: 2, Weight: -1}},
	}

	for _, fn := range []func(context.Context, routing.Topology, graph.NodeID, graph.NodeID) (maxflow.Result, error){
		maxflow.ComputeMaxFlowSemiring,
		maxflow.ComputeMaxFlowDijkstra,
	} {
		_, err := fn(nil, valid, 1, 2) //nolint:staticcheck // testing nil ctx rejection
		require.Error(t, err)
		_, err = fn(t.Context(), valid, 1, 1)
		require.Error(t, err)
		_, err = fn(t.Context(), neg, 1, 2)
		require.Error(t, err)
	}
}

func TestComputeMaxFlow_Semiring_MUST_match_Dijkstra_on_random_cyclic_topologies(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		links := []routing.Link{
			{Source: 1, Target: 3, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c13"))},
			{Source: 3, Target: 2, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c32"))},
			{Source: 1, Target: 4, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c14"))},
			{Source: 4, Target: 2, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c42"))},
			{Source: 3, Target: 4, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c34"))},
			{Source: 4, Target: 3, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c43"))},
			{Source: 3, Target: 5, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c35"))},
			{Source: 5, Target: 2, Weight: float64(rapid.IntRange(0, 50).Draw(rt, "c52"))},
		}
		topo := routing.Topology{
			BoundaryRouters: graph.CapturingStates{1, 2},
			Links:           links,
		}
		ctx := t.Context()
		semi, err := maxflow.ComputeMaxFlowSemiring(ctx, topo, 1, 2)
		require.NoError(rt, err)
		dijk, err := maxflow.ComputeMaxFlowDijkstra(ctx, topo, 1, 2)
		require.NoError(rt, err)
		require.LessOrEqual(rt, math.Abs(semi.TotalFlow-dijk.TotalFlow), 1e-9,
			"semiring=%v dijkstra=%v", semi.TotalFlow, dijk.TotalFlow)
	})
}

func BenchmarkMaxFlow_SemiringVsDijkstra(b *testing.B) {
	ctx := b.Context()
	topo := sampleTopology()

	b.Run("Semiring_2Pass_Bottleneck_ShortLex", func(b *testing.B) {
		for b.Loop() {
			_, err := maxflow.ComputeMaxFlowSemiring(ctx, topo, 1, 2)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Dijkstra_WidestAugmentingPath", func(b *testing.B) {
		for b.Loop() {
			_, err := maxflow.ComputeMaxFlowDijkstra(ctx, topo, 1, 2)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
