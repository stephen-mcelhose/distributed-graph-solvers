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
	r, c := -1, -1
	for i, id := range t.BoundaryRouters {
		if id == src {
			r = i
		}
		if id == dst {
			c = i
		}
	}
	if r < 0 || c < 0 || r >= len(t.Values) || c >= len(t.Values[r]) {
		return 0, false
	}
	return t.Values[r][c], true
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
	r, c := -1, -1
	for i, id := range t.BoundaryRouters {
		if id == src {
			r = i
		}
		if id == dst {
			c = i
		}
	}
	if r < 0 || c < 0 || r >= len(t.Values) || c >= len(t.Values[r]) {
		return CostHopMetric{}, false
	}
	return t.Values[r][c], true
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
	sg := buildFloatSemiringGraph(topology)
	res, err := reduceWithOptionalZones(ctx, semiring.TropicalMinPlus{}, sg, reducer.TropicalMinPlusGuard())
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
	sg := buildFloatSemiringGraph(topology)
	res, err := reduceWithOptionalZones(ctx, semiring.Bottleneck{}, sg, reducer.SemiringGuard[float64]{})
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
	s := semiring.Lexicographic[float64, float64]{
		SemiringA: semiring.TropicalMinPlus{},
		SemiringB: semiring.TropicalMinPlus{},
	}
	sg := buildCostHopSemiringGraph(topology)
	res, err := reduceWithOptionalZones(ctx, s, sg, reducer.SemiringGuard[semiring.Tuple[float64, float64]]{})
	if err != nil {
		return CostHopRouteTable{}, err
	}
	return interpretCostHopTable(res), nil
}

func validateFiniteLinks(links []Link) error {
	for _, link := range links {
		if math.IsNaN(link.Weight) || math.IsInf(link.Weight, 0) {
			return fmt.Errorf("link (%d -> %d) has non-finite weight %v", link.Source, link.Target, link.Weight)
		}
	}
	return nil
}

func validateNonNegativeLinks(links []Link) error {
	for _, link := range links {
		if math.IsNaN(link.Weight) || math.IsInf(link.Weight, 0) || link.Weight < 0.0 {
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

func reduceWithOptionalZones[T comparable](
	ctx context.Context,
	s semiring.Semiring[T],
	sg reducer.SemiringGraph[T],
	guard reducer.SemiringGuard[T],
) (reducer.SemiringReductionResult[T], error) {
	if len(sg.Subdomains) > 0 {
		return reducer.ReduceSemiringAcrossSubdomains(ctx, s, sg, guard)
	}
	return reducer.ReduceSemiringToCapturingStates(ctx, s, sg, guard)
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
