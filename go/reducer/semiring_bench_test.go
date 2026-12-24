package reducer_test

import (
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

// buildSeededMultiSubdomainGraph constructs a deterministic graph with capCount
// Capturing States and subCount disjoint subdomains (nodesPerSub internal nodes each).
func buildSeededMultiSubdomainGraph[T comparable](
	seed uint64,
	capCount, subCount, nodesPerSub int,
	drawWeight func(rng *rand.Rand) T,
) reducer.SemiringGraph[T] {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	capStates := make(graph.CapturingStates, capCount)
	for i := range capCount {
		capStates[i] = graph.NodeID(i)
	}

	subdomains := make(map[graph.NodeID]graph.SubdomainID, subCount*nodesPerSub)
	var edges []reducer.SemiringEdge[T]

	// Direct boundary-to-boundary edges (sparse).
	for i := range capCount {
		j := (i + 1) % capCount
		edges = append(edges, reducer.SemiringEdge[T]{
			SourceNode: capStates[i],
			TargetNode: capStates[j],
			Weight:     drawWeight(rng),
		})
	}

	nextID := graph.NodeID(100)
	for sIdx := range subCount {
		subID := graph.SubdomainID(fmt.Sprintf("sub_%02d", sIdx))
		subNodes := make([]graph.NodeID, nodesPerSub)
		for k := range nodesPerSub {
			subNodes[k] = nextID
			subdomains[nextID] = subID
			nextID++
		}
		// Connect boundary <-> subdomain and sparse internal ring + chords.
		for k, u := range subNodes {
			if k < capCount {
				edges = append(edges,
					reducer.SemiringEdge[T]{SourceNode: capStates[k%capCount], TargetNode: u, Weight: drawWeight(rng)},
					reducer.SemiringEdge[T]{SourceNode: u, TargetNode: capStates[(k+1)%capCount], Weight: drawWeight(rng)},
				)
			}
			v := subNodes[(k+1)%nodesPerSub]
			edges = append(edges, reducer.SemiringEdge[T]{SourceNode: u, TargetNode: v, Weight: drawWeight(rng)})
			if k+2 < nodesPerSub {
				edges = append(edges, reducer.SemiringEdge[T]{SourceNode: u, TargetNode: subNodes[k+2], Weight: drawWeight(rng)})
			}
		}
	}

	return reducer.SemiringGraph[T]{
		CapturingStates: capStates,
		Edges:           edges,
		Subdomains:      subdomains,
	}
}

func TestReduceSemiring_crossSubdomainIntegrationParity(t *testing.T) {
	ctx := context.Background()

	t.Run("TropicalMinPlus_104nodes_4subdomains", func(t *testing.T) {
		g := buildSeededMultiSubdomainGraph(42, 8, 4, 24, func(rng *rand.Rand) float64 {
			return 1.0 + rng.Float64()*20.0
		})
		seq, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.TropicalMinPlus{}, g, reducer.TropicalMinPlusGuard())
		require.NoError(t, err)
		par, err := reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.TropicalMinPlus{}, g, reducer.TropicalMinPlusGuard())
		require.NoError(t, err)
		for r := range len(g.CapturingStates) {
			for c := range len(g.CapturingStates) {
				if math.IsInf(seq.Values[r][c], 1) {
					require.True(t, math.IsInf(par.Values[r][c], 1))
				} else {
					require.InDelta(t, seq.Values[r][c], par.Values[r][c], 1e-9)
				}
			}
		}
	})

	t.Run("Boolean_104nodes_4subdomains", func(t *testing.T) {
		g := buildSeededMultiSubdomainGraph(43, 8, 4, 24, func(rng *rand.Rand) bool {
			return rng.IntN(3) != 0
		})
		seq, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.Boolean{}, g, reducer.SemiringGuard[bool]{})
		require.NoError(t, err)
		par, err := reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.Boolean{}, g, reducer.SemiringGuard[bool]{})
		require.NoError(t, err)
		require.Equal(t, seq.Values, par.Values)
	})

	t.Run("SumProduct_104nodes_4subdomains", func(t *testing.T) {
		g := buildSeededMultiSubdomainGraph(44, 8, 4, 24, func(rng *rand.Rand) float64 {
			return 0.05 + rng.Float64()*0.15
		})
		seq, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.SumProduct{}, g, reducer.SumProductGuard())
		require.NoError(t, err)
		par, err := reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.SumProduct{}, g, reducer.SumProductGuard())
		require.NoError(t, err)
		for r := range len(g.CapturingStates) {
			for c := range len(g.CapturingStates) {
				require.InDelta(t, seq.Values[r][c], par.Values[r][c], 1e-9)
			}
		}
	})

	t.Run("MaxProduct_104nodes_4subdomains", func(t *testing.T) {
		g := buildSeededMultiSubdomainGraph(45, 8, 4, 24, func(rng *rand.Rand) float64 {
			return 0.1 + rng.Float64()*0.8
		})
		seq, err := reducer.ReduceSemiringToCapturingStates(ctx, semiring.MaxProduct{}, g, reducer.MaxProductGuard())
		require.NoError(t, err)
		par, err := reducer.ReduceSemiringAcrossSubdomains(ctx, semiring.MaxProduct{}, g, reducer.MaxProductGuard())
		require.NoError(t, err)
		for r := range len(g.CapturingStates) {
			for c := range len(g.CapturingStates) {
				require.InDelta(t, seq.Values[r][c], par.Values[r][c], 1e-12)
			}
		}
	})
}

func BenchmarkReduceSemiring_TropicalMinPlus(b *testing.B) {
	ctx := context.Background()
	g := buildSeededMultiSubdomainGraph(42, 8, 4, 24, func(rng *rand.Rand) float64 {
		return 1.0 + rng.Float64()*20.0
	})
	s := semiring.TropicalMinPlus{}
	guard := reducer.TropicalMinPlusGuard()

	b.Run("Sequential_104nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, g, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Parallel4Subdomains_104nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, g, guard); err != nil {
				b.Fatal(err)
			}
		}
	})

	gLarge := buildSeededMultiSubdomainGraph(44, 8, 4, 64, func(rng *rand.Rand) float64 {
		return 0.05 + rng.Float64()*0.15
	})
	b.Run("Sequential_264nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, gLarge, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Parallel4Subdomains_264nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, gLarge, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkReduceSemiring_Boolean(b *testing.B) {
	ctx := context.Background()
	g := buildSeededMultiSubdomainGraph(43, 8, 4, 24, func(rng *rand.Rand) bool {
		return rng.IntN(3) != 0
	})
	s := semiring.Boolean{}
	guard := reducer.SemiringGuard[bool]{}

	b.Run("Sequential_104nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, g, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Parallel4Subdomains_104nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, g, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkReduceSemiring_SumProduct(b *testing.B) {
	ctx := context.Background()
	g := buildSeededMultiSubdomainGraph(44, 8, 4, 24, func(rng *rand.Rand) float64 {
		return 0.05 + rng.Float64()*0.15
	})
	s := semiring.SumProduct{}
	guard := reducer.SumProductGuard()

	b.Run("Sequential_104nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, g, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Parallel4Subdomains_104nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, g, guard); err != nil {
				b.Fatal(err)
			}
		}
	})

	gLarge := buildSeededMultiSubdomainGraph(44, 8, 4, 64, func(rng *rand.Rand) float64 {
		return 0.05 + rng.Float64()*0.15
	})
	b.Run("Sequential_264nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringToCapturingStates(ctx, s, gLarge, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Parallel4Subdomains_264nodes", func(b *testing.B) {
		for b.Loop() {
			if _, err := reducer.ReduceSemiringAcrossSubdomains(ctx, s, gLarge, guard); err != nil {
				b.Fatal(err)
			}
		}
	})
}
