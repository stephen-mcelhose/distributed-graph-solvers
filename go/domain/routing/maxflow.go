package routing

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

// AugmentingRound records one widest-augmenting-path iteration of [ComputeMaxFlow].
type AugmentingRound struct {
	Round         int
	Path          []graph.NodeID
	PushedFlow    float64
	ResidualLinks []Link
}

// MaxFlowResult holds the total aggregate splittable throughput from Source to Sink
// computed by composing [semiring.Bottleneck] with a residual-capacity update loop,
// along with each augmenting round snapshot.
type MaxFlowResult struct {
	Source         graph.NodeID
	Sink           graph.NodeID
	TotalFlow      float64
	InitialLinks   []Link
	Rounds         []AugmentingRound
	ActiveNodeList []graph.NodeID
}

// ComputeMaxFlow computes exact aggregate splittable throughput from source to sink
// by composing [semiring.Bottleneck] (max, min) with a residual-capacity update loop
// (Widest-Augmenting-Path / Fattest-Path Ford-Fulkerson).
//
// Capacitated Max-Flow cannot be solved in a single scalar semiring fold because
// shared wire capacities break distributivity: min(c, a+b) != min(c, a) + min(c, b).
// Each outer round folds the residual network over [semiring.Bottleneck] to confirm
// the widest remaining bottleneck capacity, pushes flow along a path achieving that
// capacity, and updates forward/reverse residual capacities until the cut saturates.
//
// Link weights MUST be finite and non-negative (>= 0.0), and source MUST differ from sink.
func ComputeMaxFlow(
	ctx context.Context,
	topology Topology,
	source, sink graph.NodeID,
) (MaxFlowResult, error) {
	if ctx == nil {
		return MaxFlowResult{}, errors.New("context must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return MaxFlowResult{}, err
	}
	if source == sink {
		return MaxFlowResult{}, fmt.Errorf("source and sink must be distinct (got %d)", source)
	}
	if err := validateNonNegativeLinks(topology.Links); err != nil {
		return MaxFlowResult{}, err
	}

	nodeSet := map[graph.NodeID]struct{}{source: {}, sink: {}}
	resCap := make(map[[2]graph.NodeID]float64, len(topology.Links)*2)
	for _, l := range topology.Links {
		nodeSet[l.Source] = struct{}{}
		nodeSet[l.Target] = struct{}{}
		if l.Source != l.Target && l.Weight > 0 {
			resCap[[2]graph.NodeID{l.Source, l.Target}] += l.Weight
		}
	}

	allNodes := make([]graph.NodeID, 0, len(nodeSet))
	for id := range nodeSet {
		allNodes = append(allNodes, id)
	}
	slices.Sort(allNodes)

	snapshotLinks := func() []Link {
		out := make([]Link, 0, len(resCap))
		for _, u := range allNodes {
			for _, v := range allNodes {
				if c := resCap[[2]graph.NodeID{u, v}]; c > 1e-12 {
					out = append(out, Link{Source: u, Target: v, Weight: c})
				}
			}
		}
		return out
	}

	caps := graph.CapturingStates{source, sink}
	initialLinks := snapshotLinks()
	var rounds []AugmentingRound
	totalFlow := 0.0
	maxRounds := len(allNodes)*len(allNodes) + 16
	saturated := false

	for round := 1; round <= maxRounds; round++ {
		if err := ctx.Err(); err != nil {
			return MaxFlowResult{}, err
		}

		bEdges := make([]reducer.SemiringEdge[float64], 0, len(resCap))
		for k, c := range resCap {
			if c > 1e-12 {
				bEdges = append(bEdges, reducer.SemiringEdge[float64]{
					SourceNode: k[0],
					TargetNode: k[1],
					Weight:     c,
				})
			}
		}

		res, err := reducer.ReduceSemiringToCapturingStates(
			ctx,
			semiring.Bottleneck{},
			reducer.SemiringGraph[float64]{CapturingStates: caps, Edges: bEdges},
			reducer.SemiringGuard[float64]{},
		)
		if err != nil {
			return MaxFlowResult{}, err
		}
		widest := res.Values[0][1]
		if !(widest > 1e-12) || math.IsInf(widest, 1) {
			saturated = true
			break
		}

		path, flow := findWidestAugmentingPath(allNodes, resCap, source, sink)
		if !(flow > 1e-12) || len(path) < 2 {
			saturated = true
			break
		}

		for i := 0; i < len(path)-1; i++ {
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
		return MaxFlowResult{}, fmt.Errorf("max-flow did not saturate cut within %d rounds", maxRounds)
	}

	return MaxFlowResult{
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
		if !found || !(bestVal > 1e-12) {
			break
		}
		visited[u] = true
		if u == sink {
			break
		}
		for _, v := range allNodes {
			c := resCap[[2]graph.NodeID{u, v}]
			if c > 1e-12 {
				cand := math.Min(best[u], c)
				if cand > best[v] {
					best[v] = cand
					parent[v] = u
				}
			}
		}
	}

	flow := best[sink]
	if !(flow > 1e-12) {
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
