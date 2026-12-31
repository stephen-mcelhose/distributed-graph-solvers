package reducer

import (
	"context"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestReduceSemiringAcrossSubdomains_Properties(t *testing.T) {
	t.Run("MUST reject nil context", func(t *testing.T) {
		g := SemiringGraph[bool]{CapturingStates: graph.CapturingStates{0}}
		//nolint:staticcheck // intentionally testing nil context boundary rejection
		_, err := ReduceSemiringAcrossSubdomains(nil, semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "context cannot be nil")
	})

	t.Run("MUST reject nil semiring", func(t *testing.T) {
		g := SemiringGraph[bool]{CapturingStates: graph.CapturingStates{0}}
		_, err := ReduceSemiringAcrossSubdomains[bool](context.Background(), nil, g, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "semiring cannot be nil")
	})

	t.Run("MUST reject empty CapturingStates", func(t *testing.T) {
		g := SemiringGraph[bool]{}
		_, err := ReduceSemiringAcrossSubdomains(context.Background(), semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "capturing states cannot be empty")
	})

	t.Run("MUST reject duplicate CapturingStates", func(t *testing.T) {
		g := SemiringGraph[bool]{CapturingStates: graph.CapturingStates{1, 2, 1}}
		_, err := ReduceSemiringAcrossSubdomains(context.Background(), semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "duplicate capturing state")
	})

	t.Run("MUST reject internal nodes without an assigned subdomain", func(t *testing.T) {
		g := SemiringGraph[bool]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges:           []SemiringEdge[bool]{{SourceNode: 0, TargetNode: 10, Weight: true}},
			Subdomains:      map[graph.NodeID]graph.SubdomainID{},
		}
		_, err := ReduceSemiringAcrossSubdomains(context.Background(), semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "has no assigned subdomain")
	})

	t.Run("MUST reject non-zero edges crossing distinct subdomains with SemiringBackdoorEdgesError", func(t *testing.T) {
		g := SemiringGraph[bool]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[bool]{
				{SourceNode: 0, TargetNode: 10, Weight: true},
				{SourceNode: 10, TargetNode: 20, Weight: true},
				{SourceNode: 20, TargetNode: 1, Weight: true},
			},
			Subdomains: map[graph.NodeID]graph.SubdomainID{10: "subA", 20: "subB"},
		}
		var bdErr *SemiringBackdoorEdgesError[bool]
		_, err := ReduceSemiringAcrossSubdomains(context.Background(), semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorAs(t, err, &bdErr)
		require.Len(t, bdErr.Edges, 1)
		require.Equal(t, graph.SubdomainID("subA"), bdErr.Edges[0].SourceSubdomain)
		require.Equal(t, graph.SubdomainID("subB"), bdErr.Edges[0].TargetSubdomain)
	})

	t.Run("MUST ignore zero-weight edges and endpoints appearing only in zero-weight edges", func(t *testing.T) {
		g := SemiringGraph[bool]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[bool]{
				{SourceNode: 0, TargetNode: 10, Weight: false},
				{SourceNode: 10, TargetNode: 20, Weight: false},
				{SourceNode: 20, TargetNode: 1, Weight: false},
			},
			Subdomains: map[graph.NodeID]graph.SubdomainID{},
		}
		res, err := ReduceSemiringAcrossSubdomains(context.Background(), semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.NoError(t, err)
		require.False(t, res.Values[0][1])
		require.Equal(t, 0, res.EliminationPasses)
	})

	t.Run("MUST handle empty and boundary-only graphs with zero elimination passes", func(t *testing.T) {
		g := SemiringGraph[bool]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[bool]{
				{SourceNode: 0, TargetNode: 0, Weight: true},
				{SourceNode: 0, TargetNode: 1, Weight: true},
			},
		}
		res, err := ReduceSemiringAcrossSubdomains(context.Background(), semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.NoError(t, err)
		require.Equal(t, 0, res.EliminationPasses)
		require.True(t, res.Values[0][0])
		require.True(t, res.Values[0][1])
		require.False(t, res.Values[1][0])
	})

	t.Run("MUST preserve caller CapturingStates order in output and clone the slice", func(t *testing.T) {
		capStates := graph.CapturingStates{9, 2, 5}
		g := SemiringGraph[bool]{
			CapturingStates: capStates,
			Edges:           []SemiringEdge[bool]{{SourceNode: 9, TargetNode: 5, Weight: true}},
		}
		res, err := ReduceSemiringAcrossSubdomains(context.Background(), semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.NoError(t, err)
		require.Equal(t, graph.CapturingStates{9, 2, 5}, res.CapturingStates)
		require.True(t, res.Values[0][2])
		require.False(t, res.Values[2][0])

		res.CapturingStates[0] = 999
		require.Equal(t, graph.NodeID(9), capStates[0])
	})

	t.Run("MUST combine parallel edges via semiring Plus", func(t *testing.T) {
		s := semiring.TropicalMinPlus{}
		g := SemiringGraph[float64]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[float64]{
				{SourceNode: 0, TargetNode: 1, Weight: 12},
				{SourceNode: 0, TargetNode: 1, Weight: 4},
				{SourceNode: 0, TargetNode: 10, Weight: 9},
				{SourceNode: 0, TargetNode: 10, Weight: 2},
				{SourceNode: 10, TargetNode: 1, Weight: 1},
			},
			Subdomains: map[graph.NodeID]graph.SubdomainID{10: "subA"},
		}
		res, err := ReduceSemiringAcrossSubdomains(context.Background(), s, g, SemiringGuard[float64]{})
		require.NoError(t, err)
		require.InDelta(t, 3.0, res.Values[0][1], 1e-12)
	})

	t.Run("MUST abort and propagate context cancellation even with zero internal nodes", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		g := SemiringGraph[bool]{CapturingStates: graph.CapturingStates{0, 1}}
		_, err := ReduceSemiringAcrossSubdomains(ctx, semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("MUST propagate scalar and pair pivot guard errors from subdomain workers", func(t *testing.T) {
		s := semiring.MaxProduct{}
		guard := SemiringGuard[float64]{
			CheckPair:   checkMaxProductPivotPair,
			CheckScalar: checkMaxProductScalarPivot,
		}

		// Scalar guard (1 internal node)
		gScalar := SemiringGraph[float64]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[float64]{
				{SourceNode: 0, TargetNode: 10, Weight: 0.5},
				{SourceNode: 10, TargetNode: 10, Weight: 1.5},
				{SourceNode: 10, TargetNode: 1, Weight: 0.5},
			},
			Subdomains: map[graph.NodeID]graph.SubdomainID{10: "subA"},
		}
		var hazErr *CycleHazardError
		_, err := ReduceSemiringAcrossSubdomains(context.Background(), s, gScalar, guard)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, "max_product", hazErr.Domain)

		// Pair guard (2 internal nodes forming a 2-cycle > 1.0)
		gPair := SemiringGraph[float64]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[float64]{
				{SourceNode: 0, TargetNode: 10, Weight: 0.5},
				{SourceNode: 10, TargetNode: 11, Weight: 2.0},
				{SourceNode: 11, TargetNode: 10, Weight: 0.6},
				{SourceNode: 11, TargetNode: 1, Weight: 0.5},
			},
			Subdomains: map[graph.NodeID]graph.SubdomainID{10: "subA", 11: "subA"},
		}
		_, err = ReduceSemiringAcrossSubdomains(context.Background(), s, gPair, guard)
		require.ErrorAs(t, err, &hazErr)
		require.Equal(t, "max_product", hazErr.Domain)
	})
}

func TestReduceSemiringAcrossSubdomains_Invariants(t *testing.T) {
	t.Run("MUST match sequential single-domain elimination for TropicalMinPlus", func(t *testing.T) {
		s := semiring.TropicalMinPlus{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 { return rapid.Float64Range(0.0, 50.0).Draw(rt, label) }
			assertParallelMatchesSequential(rt, s, draw, func(a, b float64) {
				assertFloatClose(rt, a, b, 1e-9)
			})
		})
	})

	t.Run("MUST match sequential single-domain elimination for TropicalMaxPlus", func(t *testing.T) {
		s := semiring.TropicalMaxPlus{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 { return rapid.Float64Range(-50.0, 0.0).Draw(rt, label) }
			assertParallelMatchesSequential(rt, s, draw, func(a, b float64) {
				assertFloatClose(rt, a, b, 1e-9)
			})
		})
	})

	t.Run("MUST match sequential single-domain elimination for Log", func(t *testing.T) {
		s := semiring.Log{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 { return rapid.Float64Range(-10.0, -2.5).Draw(rt, label) }
			assertParallelMatchesSequential(rt, s, draw, func(a, b float64) {
				assertFloatClose(rt, a, b, 1e-9)
			})
		})
	})

	t.Run("MUST match sequential single-domain elimination for Boolean", func(t *testing.T) {
		s := semiring.Boolean{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) bool { return rapid.Bool().Draw(rt, label) }
			assertParallelMatchesSequential(rt, s, draw, func(a, b bool) {
				require.Equal(rt, a, b)
			})
		})
	})

	t.Run("MUST match sequential single-domain elimination for Bottleneck", func(t *testing.T) {
		s := semiring.Bottleneck{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 { return rapid.Float64Range(0.0, 100.0).Draw(rt, label) }
			assertParallelMatchesSequential(rt, s, draw, func(a, b float64) {
				assertFloatClose(rt, a, b, 1e-12)
			})
		})
	})

	t.Run("MUST match sequential single-domain elimination for MaxProduct", func(t *testing.T) {
		s := semiring.MaxProduct{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 { return rapid.Float64Range(0.0, 1.0).Draw(rt, label) }
			assertParallelMatchesSequential(rt, s, draw, func(a, b float64) {
				assertFloatClose(rt, a, b, 1e-12)
			})
		})
	})

	t.Run("MUST match sequential single-domain elimination for SumProduct", func(t *testing.T) {
		s := semiring.SumProduct{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 { return rapid.Float64Range(0.0, 0.12).Draw(rt, label) }
			assertParallelMatchesSequential(rt, s, draw, func(a, b float64) {
				assertFloatClose(rt, a, b, 1e-9)
			})
		})
	})

	t.Run("MUST match sequential single-domain elimination for Product[MinPlus, Boolean]", func(t *testing.T) {
		s := semiring.Product[float64, bool]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.Boolean{},
		}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) semiring.Tuple[float64, bool] {
				return semiring.Tuple[float64, bool]{
					First:  rapid.Float64Range(0.0, 50.0).Draw(rt, label+"_cost"),
					Second: rapid.Bool().Draw(rt, label+"_reach"),
				}
			}
			assertParallelMatchesSequential(rt, s, draw, func(a, b semiring.Tuple[float64, bool]) {
				assertFloatClose(rt, a.First, b.First, 1e-9)
				require.Equal(rt, a.Second, b.Second)
			})
		})
	})
}

func assertParallelMatchesSequential[T comparable](
	rt *rapid.T,
	s semiring.Semiring[T],
	draw func(string) T,
	assertEq func(expected, actual T),
) {
	capStates := graph.CapturingStates{0, 1}
	// Mix odd (3 nodes) and even (2 nodes) subdomains to exercise 2x2 + 1x1 tail passes.
	subA := []graph.NodeID{10, 11, 12}
	subB := []graph.NodeID{20, 21}
	internal := []graph.NodeID{10, 11, 12, 20, 21}
	subdomains := map[graph.NodeID]graph.SubdomainID{
		10: "subA", 11: "subA", 12: "subA",
		20: "subB", 21: "subB",
	}

	var edges []SemiringEdge[T]
	addBlock := func(sources, targets []graph.NodeID, label string) {
		for _, src := range sources {
			for _, dst := range targets {
				if rapid.IntRange(0, 2).Draw(rt, label+"_skip") == 0 {
					continue
				}
				edges = append(edges, SemiringEdge[T]{SourceNode: src, TargetNode: dst, Weight: draw(label)})
			}
		}
	}
	addBlock(capStates, capStates, "AA")
	addBlock(capStates, subA, "XA")
	addBlock(subA, capStates, "AX")
	addBlock(subA, subA, "DA")
	addBlock(capStates, subB, "XB")
	addBlock(subB, capStates, "BX")
	addBlock(subB, subB, "DB")

	g := SemiringGraph[T]{
		CapturingStates: capStates,
		Edges:           edges,
		Subdomains:      subdomains,
	}

	got, err := ReduceSemiringAcrossSubdomains(context.Background(), s, g, SemiringGuard[T]{})
	require.NoError(rt, err)

	zero := s.Zero()
	isZero := func(v T) bool { return v == zero }
	allNodes := append(append([]graph.NodeID{}, capStates...), internal...)
	idxByNode := make(map[graph.NodeID]int, len(allNodes))
	for i, n := range allNodes {
		idxByNode[n] = i
	}
	seqMat := newWorkingMatrix(allNodes, zero)
	for _, e := range edges {
		seqMat.Accumulate(idxByNode[e.SourceNode], idxByNode[e.TargetNode], e.Weight, s)
	}
	for range len(internal) {
		eliminateSemiringScalarPivotInPlace(&seqMat, s, isZero)
	}
	expected := projectOntoCapturingStates(seqMat, capStates)

	for r := range len(capStates) {
		for c := range len(capStates) {
			assertEq(expected[r][c], got.Values[r][c])
		}
	}
}

func assertFloatClose(rt *rapid.T, expected, actual, tol float64) {
	if math.IsInf(expected, 1) || math.IsInf(actual, 1) {
		require.True(rt, math.IsInf(expected, 1) && math.IsInf(actual, 1), "expected %v, got %v", expected, actual)
		return
	}
	if math.IsInf(expected, -1) || math.IsInf(actual, -1) {
		require.True(rt, math.IsInf(expected, -1) && math.IsInf(actual, -1), "expected %v, got %v", expected, actual)
		return
	}
	require.InDelta(rt, expected, actual, tol)
}

func TestReduceSemiringAcrossSubdomains_examples(t *testing.T) {
	t.Run("twoDisjointTropicalSubdomains", func(t *testing.T) {
		s := semiring.TropicalMinPlus{}
		g := SemiringGraph[float64]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[float64]{
				{SourceNode: 0, TargetNode: 1, Weight: 10},
				{SourceNode: 0, TargetNode: 10, Weight: 2},
				{SourceNode: 10, TargetNode: 11, Weight: 3},
				{SourceNode: 11, TargetNode: 1, Weight: 1},
				{SourceNode: 0, TargetNode: 20, Weight: 4},
				{SourceNode: 20, TargetNode: 1, Weight: 1},
			},
			Subdomains: map[graph.NodeID]graph.SubdomainID{10: "subA", 11: "subA", 20: "subB"},
		}
		res, err := ReduceSemiringAcrossSubdomains(
			context.Background(),
			s,
			g,
			SemiringGuard[float64]{
				CheckPair:   checkTropicalMinPlusPivotPair,
				CheckScalar: checkTropicalMinPlusScalarPivot,
			},
		)
		require.NoError(t, err)
		require.InDelta(t, 5.0, res.Values[0][1], 1e-12)
		require.True(t, math.IsInf(res.Values[1][0], 1))
		require.Equal(t, 2, res.EliminationPasses)
	})

	t.Run("disjointRegexpSubdomains", func(t *testing.T) {
		s := semiring.Regexp{}
		g := SemiringGraph[string]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[string]{
				{SourceNode: 0, TargetNode: 10, Weight: "a"},
				{SourceNode: 10, TargetNode: 1, Weight: "b"},
				{SourceNode: 0, TargetNode: 20, Weight: "c"},
				{SourceNode: 20, TargetNode: 1, Weight: "d"},
			},
			Subdomains: map[graph.NodeID]graph.SubdomainID{10: "subA", 20: "subB"},
		}
		res, err := ReduceSemiringAcrossSubdomains(context.Background(), s, g, SemiringGuard[string]{})
		require.NoError(t, err)
		require.Equal(t, "(ab|cd)", res.Values[0][1])
		require.Equal(t, s.Zero(), res.Values[1][0])
	})
}

func TestReduceSemiringToCapturingStates_Properties(t *testing.T) {
	t.Run("MUST reject nil context, nil semiring, and empty CapturingStates", func(t *testing.T) {
		g := SemiringGraph[bool]{CapturingStates: graph.CapturingStates{0}}
		//nolint:staticcheck // intentionally testing nil context boundary rejection
		_, err := ReduceSemiringToCapturingStates(nil, semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "context cannot be nil")

		_, err = ReduceSemiringToCapturingStates[bool](context.Background(), nil, g, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "semiring cannot be nil")

		_, err = ReduceSemiringToCapturingStates(context.Background(), semiring.Boolean{}, SemiringGraph[bool]{}, SemiringGuard[bool]{})
		require.ErrorContains(t, err, "capturing states cannot be empty")
	})

	t.Run("MUST abort on canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		g := SemiringGraph[bool]{CapturingStates: graph.CapturingStates{0}}
		_, err := ReduceSemiringToCapturingStates(ctx, semiring.Boolean{}, g, SemiringGuard[bool]{})
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("MUST reduce single-domain graphs without requiring Subdomains", func(t *testing.T) {
		s := semiring.TropicalMinPlus{}
		g := SemiringGraph[float64]{
			CapturingStates: graph.CapturingStates{0, 1},
			Edges: []SemiringEdge[float64]{
				{SourceNode: 0, TargetNode: 10, Weight: 2},
				{SourceNode: 10, TargetNode: 11, Weight: 3},
				{SourceNode: 11, TargetNode: 1, Weight: 1},
			},
		}
		res, err := ReduceSemiringToCapturingStates(context.Background(), s, g, TropicalMinPlusGuard())
		require.NoError(t, err)
		require.InDelta(t, 6.0, res.Values[0][1], 1e-12)
		require.Equal(t, 1, res.EliminationPasses)
	})
}
