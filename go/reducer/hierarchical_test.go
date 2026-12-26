package reducer_test

import (
	"container/heap"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
)

// hierarchicalNetwork1000 holds the deterministic 1,000-node two-level topology:
//   - Level 0: 8 global shared-bus Capturing States (X_bus)
//   - Level 1: 4 regions × 8 regional border nodes = 32 intermediate interface nodes
//   - Level 2: 4 regions × 4 leaf networks × 60 internal nodes = 960 leaf nodes
//
// Total = 8 + 32 + 960 = 1,000 nodes.
type hierarchicalNetwork1000[T comparable] struct {
	busStates      graph.CapturingStates
	regionIDs      []graph.SubdomainID
	regionGraphs   []reducer.SemiringGraph[T] // each region has 4 disjoint 60-node leaf subdomains
	busDirectEdges []reducer.SemiringEdge[T]  // region <-> bus and bus <-> bus edges
	monolithic     reducer.SemiringGraph[T]   // all 1,000 nodes in one flat graph
	flatOneLevel   reducer.SemiringGraph[T]   // 1-level 4-region scatter-gather directly onto X_bus
}

func buildHierarchicalNetwork1000[T comparable](
	seed uint64,
	drawWeight func(rng *rand.Rand) T,
) hierarchicalNetwork1000[T] {
	const (
		busCount     = 8
		numRegions   = 4
		borderPerReg = 8
		leavesPerReg = 4
		nodesPerLeaf = 60
	)
	rng := rand.New(rand.NewPCG(seed, seed^0x517cc1b727220a95))

	busStates := make(graph.CapturingStates, busCount)
	for i := range busCount {
		busStates[i] = graph.NodeID(i)
	}

	var busDirectEdges []reducer.SemiringEdge[T]
	for i := range busCount {
		busDirectEdges = append(busDirectEdges,
			reducer.SemiringEdge[T]{SourceNode: busStates[i], TargetNode: busStates[(i+1)%busCount], Weight: drawWeight(rng)},
			reducer.SemiringEdge[T]{SourceNode: busStates[i], TargetNode: busStates[(i+2)%busCount], Weight: drawWeight(rng)},
		)
	}

	regionIDs := make([]graph.SubdomainID, numRegions)
	regionGraphs := make([]reducer.SemiringGraph[T], numRegions)
	allEdges := make([]reducer.SemiringEdge[T], 0, 4096)
	allEdges = append(allEdges, busDirectEdges...)
	flatSubdomains := make(map[graph.NodeID]graph.SubdomainID, numRegions*(borderPerReg+leavesPerReg*nodesPerLeaf))

	nextID := graph.NodeID(100)
	for r := range numRegions {
		regID := graph.SubdomainID(fmt.Sprintf("region_%d", r))
		regionIDs[r] = regID
		borderNodes := make(graph.CapturingStates, borderPerReg)
		for b := range borderPerReg {
			borderNodes[b] = nextID
			flatSubdomains[nextID] = regID
			nextID++
		}

		busA, busB := busStates[(2*r)%busCount], busStates[(2*r+1)%busCount]
		for b, bn := range borderNodes {
			targetBus := busA
			if b%2 == 1 {
				targetBus = busB
			}
			e1 := reducer.SemiringEdge[T]{SourceNode: targetBus, TargetNode: bn, Weight: drawWeight(rng)}
			e2 := reducer.SemiringEdge[T]{SourceNode: bn, TargetNode: targetBus, Weight: drawWeight(rng)}
			busDirectEdges = append(busDirectEdges, e1, e2)
			allEdges = append(allEdges, e1, e2)
		}

		var regEdges []reducer.SemiringEdge[T]
		for b := range borderPerReg {
			e := reducer.SemiringEdge[T]{
				SourceNode: borderNodes[b],
				TargetNode: borderNodes[(b+1)%borderPerReg],
				Weight:     drawWeight(rng),
			}
			regEdges = append(regEdges, e)
			allEdges = append(allEdges, e)
		}

		leafSubdomains := make(map[graph.NodeID]graph.SubdomainID, leavesPerReg*nodesPerLeaf)
		for l := range leavesPerReg {
			leafID := graph.SubdomainID(fmt.Sprintf("r%d_leaf%d", r, l))
			leafNodes := make([]graph.NodeID, nodesPerLeaf)
			for k := range nodesPerLeaf {
				leafNodes[k] = nextID
				leafSubdomains[nextID] = leafID
				flatSubdomains[nextID] = regID
				nextID++
			}
			for k, u := range leafNodes {
				if k < borderPerReg {
					inEdge := reducer.SemiringEdge[T]{SourceNode: borderNodes[k], TargetNode: u, Weight: drawWeight(rng)}
					outEdge := reducer.SemiringEdge[T]{SourceNode: u, TargetNode: borderNodes[(k+1)%borderPerReg], Weight: drawWeight(rng)}
					regEdges = append(regEdges, inEdge, outEdge)
					allEdges = append(allEdges, inEdge, outEdge)
				}
				e1 := reducer.SemiringEdge[T]{SourceNode: u, TargetNode: leafNodes[(k+1)%nodesPerLeaf], Weight: drawWeight(rng)}
				e2 := reducer.SemiringEdge[T]{SourceNode: u, TargetNode: leafNodes[(k+2)%nodesPerLeaf], Weight: drawWeight(rng)}
				regEdges = append(regEdges, e1, e2)
				allEdges = append(allEdges, e1, e2)
			}
		}

		regionGraphs[r] = reducer.SemiringGraph[T]{
			CapturingStates: borderNodes,
			Edges:           regEdges,
			Subdomains:      leafSubdomains,
		}
	}

	return hierarchicalNetwork1000[T]{
		busStates:      busStates,
		regionIDs:      regionIDs,
		regionGraphs:   regionGraphs,
		busDirectEdges: busDirectEdges,
		monolithic: reducer.SemiringGraph[T]{
			CapturingStates: busStates,
			Edges:           allEdges,
		},
		flatOneLevel: reducer.SemiringGraph[T]{
			CapturingStates: busStates,
			Edges:           allEdges,
			Subdomains:      flatSubdomains,
		},
	}
}

// solveHierarchical executes the 2-level reduction without nested errgroup
// oversubscription:
//   - Level 1: each of the 4 regions scatters across its 4 leaf networks via
//     ReduceSemiringAcrossSubdomains (using <= min(4, GOMAXPROCS) workers).
//   - Lift & Merge: reducer.MergeSemiringReductions builds the 40-node higher-order graph.
//   - Level 2: ReduceSemiringAcrossSubdomains eliminates the 32 regional nodes onto X_bus.
func solveHierarchical[T comparable](
	ctx context.Context,
	s semiring.Semiring[T],
	net hierarchicalNetwork1000[T],
	guard reducer.SemiringGuard[T],
) (reducer.SemiringReductionResult[T], error) {
	regionResults := make([]reducer.SemiringReductionResult[T], len(net.regionGraphs))
	for r, regGraph := range net.regionGraphs {
		res, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, regGraph, guard)
		if err != nil {
			return reducer.SemiringReductionResult[T]{}, err
		}
		regionResults[r] = res
	}

	higherOrder, err := reducer.MergeSemiringReductions(
		s,
		net.busStates,
		regionResults,
		net.busDirectEdges,
		net.regionIDs,
	)
	if err != nil {
		return reducer.SemiringReductionResult[T]{}, err
	}
	return reducer.ReduceSemiringAcrossSubdomains(ctx, s, higherOrder, guard)
}

// --- Fair M-Source Absorbing-Boundary Dijkstra Baseline (TropicalMinPlus) ---

type dijkstraAdjEdge struct {
	to     int
	weight float64
}

type dijkstraItem struct {
	node int
	dist float64
}

type dijkstraMinHeap []dijkstraItem

func (h dijkstraMinHeap) Len() int           { return len(h) }
func (h dijkstraMinHeap) Less(i, j int) bool { return h[i].dist < h[j].dist }
func (h dijkstraMinHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *dijkstraMinHeap) Push(x any)        { *h = append(*h, x.(dijkstraItem)) }
func (h *dijkstraMinHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// dijkstraBoundaryMinPlus computes the exact M×M boundary shortest-path
// operator over g.CapturingStates using M single-source Dijkstra searches.
//
// Each search starts from one CapturingState x, stops once all M
// CapturingStates are settled, and does NOT relax outgoing edges from settled
// CapturingStates — matching ReduceSemiringToCapturingStates (Y-internal paths
// only) bit-for-bit.
//
// Note: uses stdlib container/heap (any-boxed pushes/pops), making this a
// conservative sparse baseline — a specialized typed binary heap would further
// reduce Dijkstra's latency and allocations. Rejects NaN and negative edge
// weights up front to match TropicalMinPlusGuard.
func dijkstraBoundaryMinPlus(g reducer.SemiringGraph[float64]) [][]float64 {
	m := len(g.CapturingStates)
	nodeToIdx := make(map[graph.NodeID]int, m+len(g.Edges))
	for i, id := range g.CapturingStates {
		nodeToIdx[id] = i
	}
	for _, e := range g.Edges {
		if math.IsNaN(e.Weight) || e.Weight < 0 {
			panic("dijkstraBoundaryMinPlus: non-negative non-NaN weights required")
		}
		if _, ok := nodeToIdx[e.SourceNode]; !ok {
			nodeToIdx[e.SourceNode] = len(nodeToIdx)
		}
		if _, ok := nodeToIdx[e.TargetNode]; !ok {
			nodeToIdx[e.TargetNode] = len(nodeToIdx)
		}
	}
	n := len(nodeToIdx)
	adj := make([][]dijkstraAdjEdge, n)
	for _, e := range g.Edges {
		if math.IsInf(e.Weight, 1) {
			continue
		}
		u, v := nodeToIdx[e.SourceNode], nodeToIdx[e.TargetNode]
		adj[u] = append(adj[u], dijkstraAdjEdge{to: v, weight: e.Weight})
	}

	out := make([][]float64, m)
	dist := make([]float64, n)
	settled := make([]bool, n)
	pq := make(dijkstraMinHeap, 0, n)

	for src := range m {
		for i := range n {
			dist[i] = math.Inf(1)
			settled[i] = false
		}
		pq = pq[:0]
		for _, e := range adj[src] {
			if e.weight < dist[e.to] {
				dist[e.to] = e.weight
				heap.Push(&pq, dijkstraItem{node: e.to, dist: e.weight})
			}
		}

		settledCaps := 0
		for len(pq) > 0 && settledCaps < m {
			cur := heap.Pop(&pq).(dijkstraItem)
			if settled[cur.node] {
				continue
			}
			settled[cur.node] = true
			if cur.node < m {
				settledCaps++
				// Absorbing boundary: do not relax outgoing edges from any settled CapturingState.
				continue
			}
			for _, e := range adj[cur.node] {
				if nd := cur.dist + e.weight; nd < dist[e.to] {
					dist[e.to] = nd
					heap.Push(&pq, dijkstraItem{node: e.to, dist: nd})
				}
			}
		}

		row := make([]float64, m)
		copy(row, dist[:m])
		out[src] = row
	}
	return out
}

func drawHierarchicalTropicalWeight(rng *rand.Rand) float64 {
	if rng.IntN(10) == 0 {
		return 0.0 // real zero-cost edge, MUST NOT be dropped as s.Zero()
	}
	return 1.0 + rng.Float64()*20.0
}

func TestHierarchical1000Node_matchesMonolithicSolve(t *testing.T) {
	ctx := context.Background()

	t.Run("TropicalMinPlus_includingZeroCostLinks_andFairDijkstraParity", func(t *testing.T) {
		net := buildHierarchicalNetwork1000(3101, drawHierarchicalTropicalWeight)
		s := semiring.TropicalMinPlus{}
		guard := reducer.TropicalMinPlusGuard()

		hier, err := solveHierarchical(ctx, s, net, guard)
		require.NoError(t, err)
		flat1, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, net.flatOneLevel, guard)
		require.NoError(t, err)
		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard)
		require.NoError(t, err)
		dijk := dijkstraBoundaryMinPlus(net.monolithic)

		assertFloatMatrixParity(t, mono.Values, hier.Values, 1e-9)
		assertFloatMatrixParity(t, mono.Values, flat1.Values, 1e-9)
		assertFloatMatrixParity(t, mono.Values, dijk, 1e-9)
	})

	t.Run("SumProduct_preservingCyclicSelfLoops", func(t *testing.T) {
		net := buildHierarchicalNetwork1000(3102, drawSumProductBenchWeight)
		s := semiring.SumProduct{}
		guard := reducer.SumProductGuard()

		hier, err := solveHierarchical(ctx, s, net, guard)
		require.NoError(t, err)
		flat1, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, net.flatOneLevel, guard)
		require.NoError(t, err)
		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard)
		require.NoError(t, err)

		assertFloatMatrixParity(t, mono.Values, hier.Values, 1e-9)
		assertFloatMatrixParity(t, mono.Values, flat1.Values, 1e-9)
	})

	t.Run("Boolean_exactReachability", func(t *testing.T) {
		net := buildHierarchicalNetwork1000(3103, drawBooleanBenchWeight)
		s := semiring.Boolean{}
		guard := reducer.SemiringGuard[bool]{}

		hier, err := solveHierarchical(ctx, s, net, guard)
		require.NoError(t, err)
		flat1, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, net.flatOneLevel, guard)
		require.NoError(t, err)
		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard)
		require.NoError(t, err)

		require.Equal(t, mono.Values, hier.Values)
		require.Equal(t, mono.Values, flat1.Values)
	})
}

func TestHierarchical1000Node_rejectsCrossLeafAndCrossRegionBackdoors(t *testing.T) {
	ctx := context.Background()
	net := buildHierarchicalNetwork1000(3104, func(rng *rand.Rand) float64 {
		return 1.0 + rng.Float64()*10.0
	})
	s := semiring.TropicalMinPlus{}
	guard := reducer.TropicalMinPlusGuard()

	var leafA, leafB graph.NodeID
	for node, sub := range net.regionGraphs[0].Subdomains {
		if sub == "r0_leaf0" && leafA == 0 {
			leafA = node
		}
		if sub == "r0_leaf1" && leafB == 0 {
			leafB = node
		}
	}
	netLeafLeak := net
	netLeafLeak.regionGraphs = append([]reducer.SemiringGraph[float64]{}, net.regionGraphs...)
	netLeafLeak.regionGraphs[0].Edges = append(
		append([]reducer.SemiringEdge[float64]{}, net.regionGraphs[0].Edges...),
		reducer.SemiringEdge[float64]{SourceNode: leafA, TargetNode: leafB, Weight: 1.0},
	)
	var bdErr *reducer.SemiringBackdoorEdgesError[float64]
	_, err := solveHierarchical(ctx, s, netLeafLeak, guard)
	require.ErrorAs(t, err, &bdErr)

	netRegLeak := net
	netRegLeak.busDirectEdges = append(
		append([]reducer.SemiringEdge[float64]{}, net.busDirectEdges...),
		reducer.SemiringEdge[float64]{
			SourceNode: net.regionGraphs[0].CapturingStates[0],
			TargetNode: net.regionGraphs[1].CapturingStates[0],
			Weight:     1.0,
		},
	)
	_, err = solveHierarchical(ctx, s, netRegLeak, guard)
	require.ErrorAs(t, err, &bdErr)
}

func BenchmarkHierarchical1000Node_TropicalMinPlus(b *testing.B) {
	ctx := context.Background()
	net := buildHierarchicalNetwork1000(3101, drawHierarchicalTropicalWeight)
	s := semiring.TropicalMinPlus{}
	guard := reducer.TropicalMinPlusGuard()

	b.Run("Monolithic_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Flat1Level4Regions_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, net.flatOneLevel, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Hierarchical2Level_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := solveHierarchical(ctx, s, net, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("MSourceDijkstra_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = dijkstraBoundaryMinPlus(net.monolithic)
		}
	})
}

func BenchmarkHierarchical1000Node_SumProduct(b *testing.B) {
	ctx := context.Background()
	net := buildHierarchicalNetwork1000(3102, drawSumProductBenchWeight)
	s := semiring.SumProduct{}
	guard := reducer.SumProductGuard()

	b.Run("Monolithic_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Flat1Level4Regions_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, net.flatOneLevel, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Hierarchical2Level_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := solveHierarchical(ctx, s, net, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkHierarchical1000Node_Boolean(b *testing.B) {
	ctx := context.Background()
	net := buildHierarchicalNetwork1000(3103, drawBooleanBenchWeight)
	s := semiring.Boolean{}
	guard := reducer.SemiringGuard[bool]{}

	b.Run("Monolithic_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Flat1Level4Regions_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, net.flatOneLevel, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Hierarchical2Level_1000nodes", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := solveHierarchical(ctx, s, net, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
}
