package reducer_test

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"testing"

	"golang.org/x/sync/errgroup"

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

	// Shared bus backbone ring + chords.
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

	nextID := graph.NodeID(100)
	for r := range numRegions {
		regionIDs[r] = graph.SubdomainID(fmt.Sprintf("region_%d", r))
		borderNodes := make(graph.CapturingStates, borderPerReg)
		for b := range borderPerReg {
			borderNodes[b] = nextID
			nextID++
		}

		// Connect this region's border nodes to 2 shared-bus nodes (strictly separated by X_bus).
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

		// Regional border ring inside this region.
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
				nextID++
			}
			// Mostly internal traffic (ring + 2-hop chords inside each 60-node leaf)
			// plus sparse attachment to this region's 8 border nodes.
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
	}
}

// solveHierarchical executes the 2-level reduction:
//   - Level 1: 4 regions reduced in parallel (each scattering across its 4 leaf networks)
//   - Lift & Merge: reducer.MergeSemiringReductions builds the 40-node higher-order graph
//   - Level 2: ReduceSemiringAcrossSubdomains eliminates the 32 regional nodes onto X_bus
func solveHierarchical[T comparable](
	ctx context.Context,
	s semiring.Semiring[T],
	net hierarchicalNetwork1000[T],
	guard reducer.SemiringGuard[T],
) (reducer.SemiringReductionResult[T], error) {
	regionResults := make([]reducer.SemiringReductionResult[T], len(net.regionGraphs))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(max(1, runtime.GOMAXPROCS(0)))

	for r, regGraph := range net.regionGraphs {
		group.Go(func() error {
			res, err := reducer.ReduceSemiringAcrossSubdomains(groupCtx, s, regGraph, guard)
			if err != nil {
				return err
			}
			regionResults[r] = res
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return reducer.SemiringReductionResult[T]{}, err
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

func TestHierarchical1000Node_matchesMonolithicSolve(t *testing.T) {
	ctx := context.Background()

	t.Run("TropicalMinPlus_includingZeroCostLinks", func(t *testing.T) {
		net := buildHierarchicalNetwork1000(3101, func(rng *rand.Rand) float64 {
			if rng.IntN(10) == 0 {
				return 0.0 // real zero-cost edge, MUST NOT be dropped as s.Zero()
			}
			return 1.0 + rng.Float64()*20.0
		})
		s := semiring.TropicalMinPlus{}
		guard := reducer.TropicalMinPlusGuard()

		hier, err := solveHierarchical(ctx, s, net, guard)
		require.NoError(t, err)
		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard)
		require.NoError(t, err)

		for r := range len(net.busStates) {
			for c := range len(net.busStates) {
				if math.IsInf(mono.Values[r][c], 1) {
					require.True(t, math.IsInf(hier.Values[r][c], 1))
				} else {
					require.InDelta(t, mono.Values[r][c], hier.Values[r][c], 1e-9)
				}
			}
		}
	})

	t.Run("SumProduct_preservingCyclicSelfLoops", func(t *testing.T) {
		net := buildHierarchicalNetwork1000(3102, func(rng *rand.Rand) float64 {
			return 0.05 + rng.Float64()*0.15
		})
		s := semiring.SumProduct{}
		guard := reducer.SumProductGuard()

		hier, err := solveHierarchical(ctx, s, net, guard)
		require.NoError(t, err)
		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard)
		require.NoError(t, err)

		for r := range len(net.busStates) {
			for c := range len(net.busStates) {
				require.InDelta(t, mono.Values[r][c], hier.Values[r][c], 1e-9)
			}
		}
	})

	t.Run("Boolean_exactReachability", func(t *testing.T) {
		net := buildHierarchicalNetwork1000(3103, func(rng *rand.Rand) bool {
			return rng.IntN(3) != 0
		})
		s := semiring.Boolean{}
		guard := reducer.SemiringGuard[bool]{}

		hier, err := solveHierarchical(ctx, s, net, guard)
		require.NoError(t, err)
		mono, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard)
		require.NoError(t, err)
		require.Equal(t, mono.Values, hier.Values)
	})
}

func TestHierarchical1000Node_rejectsCrossLeafAndCrossRegionBackdoors(t *testing.T) {
	ctx := context.Background()
	net := buildHierarchicalNetwork1000(3104, func(rng *rand.Rand) float64 {
		return 1.0 + rng.Float64()*10.0
	})
	s := semiring.TropicalMinPlus{}
	guard := reducer.TropicalMinPlusGuard()

	// 1. Cross-leaf backdoor inside Region 0 (caught at Level 1).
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

	// 2. Cross-region backdoor bypassing X_bus (caught at Level 2).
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
	net := buildHierarchicalNetwork1000(3101, func(rng *rand.Rand) float64 {
		return 1.0 + rng.Float64()*20.0
	})
	s := semiring.TropicalMinPlus{}
	guard := reducer.TropicalMinPlusGuard()

	b.Run("Monolithic_1000nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Hierarchical2Level_1000nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := solveHierarchical(ctx, s, net, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkHierarchical1000Node_SumProduct(b *testing.B) {
	ctx := context.Background()
	net := buildHierarchicalNetwork1000(3102, func(rng *rand.Rand) float64 {
		return 0.05 + rng.Float64()*0.15
	})
	s := semiring.SumProduct{}
	guard := reducer.SumProductGuard()

	b.Run("Monolithic_1000nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, net.monolithic, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Hierarchical2Level_1000nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := solveHierarchical(ctx, s, net, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
}
