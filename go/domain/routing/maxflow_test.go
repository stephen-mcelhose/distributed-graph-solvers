package routing_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"pgregory.net/rapid"
)

func TestComputeMaxFlow_MUSTComputeExactSplittableThroughput(t *testing.T) {
	topo := routing.Topology{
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

	res, err := routing.ComputeMaxFlow(context.Background(), topo, 1, 2)
	if err != nil {
		t.Fatalf("ComputeMaxFlow failed: %v", err)
	}
	if math.Abs(res.TotalFlow-32.0) > 1e-9 {
		t.Fatalf("TotalFlow = %v, want 32.0", res.TotalFlow)
	}
	if len(res.Rounds) != 3 {
		t.Fatalf("len(Rounds) = %d, want 3", len(res.Rounds))
	}
}

func TestComputeMaxFlow_MUSTRejectInvalidInputs(t *testing.T) {
	valid := routing.Topology{
		BoundaryRouters: graph.CapturingStates{1, 2},
		Links:           []routing.Link{{Source: 1, Target: 2, Weight: 5}},
	}
	if _, err := routing.ComputeMaxFlow(nil, valid, 1, 2); err == nil { //nolint:staticcheck // testing nil ctx rejection
		t.Fatal("expected error for nil context")
	}
	if _, err := routing.ComputeMaxFlow(context.Background(), valid, 1, 1); err == nil {
		t.Fatal("expected error when source == sink")
	}
	neg := routing.Topology{
		BoundaryRouters: graph.CapturingStates{1, 2},
		Links:           []routing.Link{{Source: 1, Target: 2, Weight: -1}},
	}
	if _, err := routing.ComputeMaxFlow(context.Background(), neg, 1, 2); err == nil {
		t.Fatal("expected error for negative link capacity")
	}
}

func TestComputeMaxFlow_MUSTExceedOrEqualWidestSinglePathAndRespectSinkCut(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		c13 := float64(rapid.IntRange(1, 50).Draw(rt, "c13"))
		c32 := float64(rapid.IntRange(1, 50).Draw(rt, "c32"))
		c14 := float64(rapid.IntRange(1, 50).Draw(rt, "c14"))
		c42 := float64(rapid.IntRange(1, 50).Draw(rt, "c42"))
		c34 := float64(rapid.IntRange(0, 50).Draw(rt, "c34"))

		topo := routing.Topology{
			BoundaryRouters: graph.CapturingStates{1, 2},
			Links: []routing.Link{
				{Source: 1, Target: 3, Weight: c13},
				{Source: 3, Target: 2, Weight: c32},
				{Source: 1, Target: 4, Weight: c14},
				{Source: 4, Target: 2, Weight: c42},
				{Source: 3, Target: 4, Weight: c34},
			},
		}
		mf, err := routing.ComputeMaxFlow(context.Background(), topo, 1, 2)
		if err != nil {
			rt.Fatalf("ComputeMaxFlow failed: %v", err)
		}
		wp, err := routing.ReduceWidestPaths(context.Background(), topo)
		if err != nil {
			rt.Fatalf("ReduceWidestPaths failed: %v", err)
		}
		widest, _ := wp.At(1, 2)
		if mf.TotalFlow+1e-9 < widest {
			rt.Fatalf("MaxFlow (%v) < WidestPath (%v)", mf.TotalFlow, widest)
		}
		if mf.TotalFlow > c32+c42+1e-9 || mf.TotalFlow > c13+c14+1e-9 {
			rt.Fatalf("MaxFlow (%v) exceeded trivial cut bound", mf.TotalFlow)
		}
	})
}

func ExampleComputeMaxFlow() {
	topo := routing.Topology{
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
	res, err := routing.ComputeMaxFlow(context.Background(), topo, 1, 2)
	if err != nil {
		panic(err)
	}
	fmt.Printf("Max-Flow: %.0f Gbps in %d rounds\n", res.TotalFlow, len(res.Rounds))
	// Output: Max-Flow: 32 Gbps in 3 rounds
}
