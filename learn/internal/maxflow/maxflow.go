// Package maxflow implements splittable maximum-flow using two side-by-side
// engines over the same residual-capacity loop:
//
//  1. ComputeMaxFlowSemiring (100% pure semirings, zero Dijkstra):
//     Each augmenting round runs two distributive star-semiring reductions:
//     - Pass 1 (Bottleneck): finds the exact widest remaining capacity w*.
//     - Pass 2 (ShortLex on edges with c >= w*): extracts the exact fewest-hop
//     widest augmenting path without any custom graph-search code.
//
//  2. ComputeMaxFlowDijkstra (classical O(V^2) widest-path Dijkstra, zero
//     ceremonial semiring calls): strictly faster in production because each
//     round only needs one s->t augmenting path rather than all-pairs closure.
//
// Teaching note (distributivity & state):
//   - Single-pass Max-Flow cannot be a semiring because shared wire capacities
//     break distributivity: min(c, a + b) != min(c, a) + min(c, b).
//   - Single-pass Lexicographic[Bottleneck, ShortLex] also breaks distributivity
//     (Shortest-Widest Path counterexample): a downstream choke point can turn
//     two distinct upstream widths into a tie, flipping the winner after pruning.
//   - Lifting residual capacities into the outer loop and freezing the bottleneck
//     threshold (c >= w*) between Pass 1 and Pass 2 restores exact stateless
//     distributivity for ShortLex (https://en.wikipedia.org/wiki/Shortlex_order).
package maxflow

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/domain/routing"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

const flowEpsilon = 1e-12

// AugmentingRound records one widest-augmenting-path iteration.
type AugmentingRound struct {
	Round         int
	Path          []graph.NodeID
	PushedFlow    float64
	ResidualLinks []routing.Link
}

// Result holds the aggregate splittable throughput from Source to Sink and the
// round-by-round residual graph trace.
type Result struct {
	Source         graph.NodeID
	Sink           graph.NodeID
	TotalFlow      float64
	InitialLinks   []routing.Link
	Rounds         []AugmentingRound
	ActiveNodeList []graph.NodeID
}

// ComputeMaxFlowSemiring computes exact splittable maximum flow from source to
// sink using ONLY semiring reductions (zero Dijkstra):
//   - Pass 1: routing.WidestPathSolver (Bottleneck) computes widest capacity w*.
//   - Pass 2: reducer.Solver[string, semiring.ShortLex] on the threshold subgraph
//     (edges with residual capacity >= w* - 1e-12) extracts the exact fewest-hop
//     widest augmenting path.
//
// Complexity: O(V^3) per augmenting round (all-pairs elimination). Prefer
// ComputeMaxFlowDijkstra (O(V^2) per round) for production workloads; this
// implementation demonstrates that augmenting-path witness extraction is 100%
// algebraic via ShortLex.
func ComputeMaxFlowSemiring(
	ctx context.Context,
	topology routing.Topology,
	source, sink graph.NodeID,
) (Result, error) {
	allNodes, resCap, err := initResidualNetwork(ctx, topology, source, sink)
	if err != nil {
		return Result{}, err
	}
	caps := graph.CapturingStates{source, sink}
	var bwSolver routing.WidestPathSolver
	var pathSolver reducer.Solver[string, semiring.ShortLex]

	return runResidualLoop(ctx, allNodes, resCap, source, sink, func(roundCtx context.Context) ([]graph.NodeID, float64, error) {
		bEdges := make([]reducer.SemiringEdge[routing.Bandwidth], 0, len(resCap))
		for k, c := range resCap {
			if c > flowEpsilon {
				bEdges = append(bEdges, reducer.SemiringEdge[routing.Bandwidth]{
					SourceNode: k[0],
					TargetNode: k[1],
					Weight:     c,
				})
			}
		}
		bwRes, err := bwSolver.Reduce(roundCtx, routing.WidestPathGraph{
			CapturingStates: caps,
			Edges:           bEdges,
		})
		if err != nil {
			return nil, 0, err
		}
		widest, ok := bwRes.At(source, sink)
		if !ok || !(widest > flowEpsilon) || math.IsInf(widest, 1) {
			return nil, 0, nil
		}

		// Threshold subgraph: Bottleneck (max, min) performs zero arithmetic and
		// copies exact float64 values from resCap, so c >= widest is bit-for-bit
		// exact and guarantees every s->t path has bottleneck capacity == widest.
		wEdges := make([]reducer.SemiringEdge[string], 0, len(bEdges))
		for k, c := range resCap {
			if c >= widest {
				wEdges = append(wEdges, reducer.SemiringEdge[string]{
					SourceNode: k[0],
					TargetNode: k[1],
					Weight:     semiring.EncodeShortLexToken(int64(k[1])),
				})
			}
		}
		pathRes, err := pathSolver.Reduce(roundCtx, reducer.Graph[string]{
			CapturingStates: caps,
			Edges:           wEdges,
		})
		if err != nil {
			return nil, 0, err
		}
		encoded, ok := pathRes.At(source, sink)
		if !ok || encoded == (semiring.ShortLex{}).Zero() {
			return nil, 0, nil
		}
		tailIDs, err := semiring.DecodeShortLexTokens(encoded)
		if err != nil {
			return nil, 0, err
		}
		path := make([]graph.NodeID, 0, len(tailIDs)+1)
		path = append(path, source)
		for _, id := range tailIDs {
			path = append(path, graph.NodeID(id))
		}
		pushed := widest
		for i := range len(path) - 1 {
			if c := resCap[[2]graph.NodeID{path[i], path[i+1]}]; c < pushed {
				pushed = c
			}
		}
		return path, pushed, nil
	})
}

// ComputeMaxFlowDijkstra computes exact splittable maximum flow from source to
// sink using classical O(V^2) widest-path Dijkstra per augmenting round (zero
// ceremonial semiring calls). Strictly faster than ComputeMaxFlowSemiring on
// larger graphs because each round only needs one s->t witness path.
func ComputeMaxFlowDijkstra(
	ctx context.Context,
	topology routing.Topology,
	source, sink graph.NodeID,
) (Result, error) {
	allNodes, resCap, err := initResidualNetwork(ctx, topology, source, sink)
	if err != nil {
		return Result{}, err
	}
	return runResidualLoop(ctx, allNodes, resCap, source, sink, func(context.Context) ([]graph.NodeID, float64, error) {
		path, flow := findWidestAugmentingPath(allNodes, resCap, source, sink)
		return path, flow, nil
	})
}

func initResidualNetwork(
	ctx context.Context,
	topology routing.Topology,
	source, sink graph.NodeID,
) ([]graph.NodeID, map[[2]graph.NodeID]float64, error) {
	if ctx == nil {
		return nil, nil, errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if source == sink {
		return nil, nil, fmt.Errorf("source and sink must be distinct (got %d)", source)
	}
	for _, link := range topology.Links {
		if !(0.0 <= link.Weight && link.Weight < math.Inf(1)) {
			return nil, nil, fmt.Errorf("link (%d -> %d) must have finite non-negative capacity, got %v", link.Source, link.Target, link.Weight)
		}
	}

	resCap := make(map[[2]graph.NodeID]float64, len(topology.Links)*2)
	nodeSet := map[graph.NodeID]struct{}{source: {}, sink: {}}
	for _, id := range topology.BoundaryRouters {
		nodeSet[id] = struct{}{}
	}
	for _, l := range topology.Links {
		nodeSet[l.Source] = struct{}{}
		nodeSet[l.Target] = struct{}{}
		if l.Source == l.Target || l.Weight == 0 {
			continue
		}
		resCap[[2]graph.NodeID{l.Source, l.Target}] += l.Weight
	}
	allNodes := make([]graph.NodeID, 0, len(nodeSet))
	for id := range nodeSet {
		allNodes = append(allNodes, id)
	}
	slices.Sort(allNodes)
	return allNodes, resCap, nil
}

func runResidualLoop(
	ctx context.Context,
	allNodes []graph.NodeID,
	resCap map[[2]graph.NodeID]float64,
	source, sink graph.NodeID,
	nextPath func(context.Context) ([]graph.NodeID, float64, error),
) (Result, error) {
	snapshotLinks := func() []routing.Link {
		out := make([]routing.Link, 0, len(resCap))
		for _, u := range allNodes {
			for _, v := range allNodes {
				if c := resCap[[2]graph.NodeID{u, v}]; c > flowEpsilon {
					out = append(out, routing.Link{Source: u, Target: v, Weight: c})
				}
			}
		}
		return out
	}

	initialLinks := snapshotLinks()
	var rounds []AugmentingRound
	totalFlow := 0.0
	maxRounds := len(allNodes)*len(allNodes) + 16
	saturated := false

	for round := 1; round <= maxRounds; round++ {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		path, flow, err := nextPath(ctx)
		if err != nil {
			return Result{}, err
		}
		if !(flow > flowEpsilon) || len(path) < 2 {
			saturated = true
			break
		}
		for i := range len(path) - 1 {
			u, v := path[i], path[i+1]
			resCap[[2]graph.NodeID{u, v}] -= flow
			resCap[[2]graph.NodeID{v, u}] += flow
		}
		totalFlow += flow
		rounds = append(rounds, AugmentingRound{
			Round:         round,
			Path:          path,
			PushedFlow:    flow,
			ResidualLinks: snapshotLinks(),
		})
	}
	if !saturated {
		return Result{}, fmt.Errorf("max-flow did not saturate cut within %d rounds", maxRounds)
	}

	return Result{
		Source:         source,
		Sink:           sink,
		TotalFlow:      totalFlow,
		InitialLinks:   initialLinks,
		Rounds:         rounds,
		ActiveNodeList: allNodes,
	}, nil
}

func findWidestAugmentingPath(
	allNodes []graph.NodeID,
	resCap map[[2]graph.NodeID]float64,
	source, sink graph.NodeID,
) ([]graph.NodeID, float64) {
	best := make(map[graph.NodeID]float64, len(allNodes))
	parent := make(map[graph.NodeID]graph.NodeID, len(allNodes))
	visited := make(map[graph.NodeID]bool, len(allNodes))
	best[source] = math.Inf(1)

	for range allNodes {
		var u graph.NodeID
		found := false
		bestVal := -1.0
		for _, id := range allNodes {
			if !visited[id] && best[id] > bestVal {
				bestVal = best[id]
				u = id
				found = true
			}
		}
		if !found || !(bestVal > flowEpsilon) {
			break
		}
		visited[u] = true
		if u == sink {
			break
		}
		for _, v := range allNodes {
			c := resCap[[2]graph.NodeID{u, v}]
			if c > flowEpsilon {
				cand := math.Min(best[u], c)
				if cand > best[v] {
					best[v] = cand
					parent[v] = u
				}
			}
		}
	}

	flow := best[sink]
	if !(flow > flowEpsilon) {
		return nil, 0
	}
	rev := []graph.NodeID{sink}
	for cur := sink; cur != source; {
		prev, ok := parent[cur]
		if !ok {
			return nil, 0
		}
		rev = append(rev, prev)
		cur = prev
	}
	slices.Reverse(rev)
	return rev, flow
}
