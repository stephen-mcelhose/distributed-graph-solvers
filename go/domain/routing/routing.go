package routing

import (
	"context"
	"fmt"
	"math"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// Link represents a directed network link from Source to Target with a scalar
// metric (latency/cost for shortest paths, or bandwidth capacity for widest paths).
type Link struct {
	Source graph.NodeID
	Target graph.NodeID
	Weight float64
}

// Topology defines a routing network with designated BoundaryRouters
// (CapturingStates) and optional Zones (Subdomains) for parallel scatter-gather.
type Topology struct {
	BoundaryRouters graph.CapturingStates
	Links           []Link
	Zones           map[graph.NodeID]graph.SubdomainID
}

// RouteTable holds the reduced M×M boundary routing matrix aligned strictly to
// BoundaryRouters order, with safe router-ID lookup via At.
type RouteTable struct {
	BoundaryRouters   graph.CapturingStates
	Values            [][]float64
	EliminationPasses int
}

// At looks up the reduced route metric between src and dst boundary routers.
func (t RouteTable) At(src, dst graph.NodeID) (float64, bool) {
	return reducer.Result[float64]{CapturingStates: t.BoundaryRouters, Values: t.Values}.At(src, dst)
}

// CostHopMetric pairs total path cost (primary) with hop count (tie-breaker).
type CostHopMetric struct {
	Cost float64
	Hops float64
}

// CostHopRouteTable holds the reduced M×M multi-objective boundary route table.
type CostHopRouteTable struct {
	BoundaryRouters   graph.CapturingStates
	Values            [][]CostHopMetric
	EliminationPasses int
}

// At looks up the reduced (Cost, Hops) metric between src and dst boundary routers.
func (t CostHopRouteTable) At(src, dst graph.NodeID) (CostHopMetric, bool) {
	return reducer.Result[CostHopMetric]{CapturingStates: t.BoundaryRouters, Values: t.Values}.At(src, dst)
}

// ReduceShortestPaths eliminates all interior transit routers in topology using
// [semiring.TropicalMinPlus] (min, +) and returns the exact boundary [RouteTable]:
//
//	S = A ⊕ (B ⊗ D* ⊗ C)   under (min, +)
//
// It rejects non-finite link weights at entry and fails with [*reducer.NegativeCycleError]
// if any eliminated interior cycle has negative total weight.
func ReduceShortestPaths(ctx context.Context, topology Topology) (RouteTable, error) {
	if err := validateFiniteLinks(topology.Links); err != nil {
		return RouteTable{}, err
	}
	res, err := NewShortestPathSolver().Reduce(ctx, buildFloatSemiringGraph(topology))
	if err != nil {
		return RouteTable{}, err
	}
	return RouteTable{
		BoundaryRouters:   res.CapturingStates,
		Values:            res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

// ReduceWidestPaths eliminates all interior transit routers in topology using
// [semiring.Bottleneck] (max, min) and returns the maximum bottleneck capacity
// between every pair of BoundaryRouters:
//
//	S = A ⊕ (B ⊗ D* ⊗ C)   under (max, min)
//
// Link weights MUST be finite and non-negative (>= 0.0).
func ReduceWidestPaths(ctx context.Context, topology Topology) (RouteTable, error) {
	if err := validateNonNegativeLinks(topology.Links); err != nil {
		return RouteTable{}, err
	}
	var solver WidestPathSolver
	res, err := solver.Reduce(ctx, buildFloatSemiringGraph(topology))
	if err != nil {
		return RouteTable{}, err
	}
	return RouteTable{
		BoundaryRouters:   res.CapturingStates,
		Values:            res.Values,
		EliminationPasses: res.EliminationPasses,
	}, nil
}

// ReduceLowestCostFewestHops eliminates all interior transit routers using
// [semiring.Lexicographic] over (TropicalMinPlus, TropicalMinPlus), minimizing
// total cost first and breaking exact cost ties by fewest hops (1.0 per link).
//
// Link weights MUST be finite and non-negative (>= 0.0).
func ReduceLowestCostFewestHops(ctx context.Context, topology Topology) (CostHopRouteTable, error) {
	if err := validateNonNegativeLinks(topology.Links); err != nil {
		return CostHopRouteTable{}, err
	}
	res, err := NewCostHopSolver().Reduce(ctx, buildCostHopSemiringGraph(topology))
	if err != nil {
		return CostHopRouteTable{}, err
	}
	return interpretCostHopTable(res), nil
}

func validateFiniteLinks(links []Link) error {
	for _, link := range links {
		if !(math.Abs(link.Weight) < math.Inf(1)) {
			return fmt.Errorf("link (%d -> %d) has non-finite weight %v", link.Source, link.Target, link.Weight)
		}
	}
	return nil
}

func validateNonNegativeLinks(links []Link) error {
	for _, link := range links {
		if !(0.0 <= link.Weight && link.Weight < math.Inf(1)) {
			return fmt.Errorf("link (%d -> %d) must have finite non-negative weight, got %v", link.Source, link.Target, link.Weight)
		}
	}
	return nil
}

func buildFloatSemiringGraph(topology Topology) reducer.SemiringGraph[float64] {
	edges := make([]reducer.SemiringEdge[float64], len(topology.Links))
	for i, link := range topology.Links {
		edges[i] = reducer.SemiringEdge[float64]{
			SourceNode: link.Source,
			TargetNode: link.Target,
			Weight:     link.Weight,
		}
	}
	return reducer.SemiringGraph[float64]{
		CapturingStates: topology.BoundaryRouters,
		Edges:           edges,
		Subdomains:      topology.Zones,
	}
}

func buildCostHopSemiringGraph(topology Topology) reducer.SemiringGraph[semiring.Tuple[float64, float64]] {
	edges := make([]reducer.SemiringEdge[semiring.Tuple[float64, float64]], len(topology.Links))
	for i, link := range topology.Links {
		edges[i] = reducer.SemiringEdge[semiring.Tuple[float64, float64]]{
			SourceNode: link.Source,
			TargetNode: link.Target,
			Weight:     semiring.Tuple[float64, float64]{First: link.Weight, Second: 1.0},
		}
	}
	return reducer.SemiringGraph[semiring.Tuple[float64, float64]]{
		CapturingStates: topology.BoundaryRouters,
		Edges:           edges,
		Subdomains:      topology.Zones,
	}
}

func interpretCostHopTable(res reducer.SemiringReductionResult[semiring.Tuple[float64, float64]]) CostHopRouteTable {
	m := len(res.Values)
	values := make([][]CostHopMetric, m)
	for r := range m {
		values[r] = make([]CostHopMetric, m)
		for c := range m {
			values[r][c] = CostHopMetric{
				Cost: res.Values[r][c].First,
				Hops: res.Values[r][c].Second,
			}
		}
	}
	return CostHopRouteTable{
		BoundaryRouters:   res.CapturingStates,
		Values:            values,
		EliminationPasses: res.EliminationPasses,
	}
}
