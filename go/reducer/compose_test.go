package reducer_test

import (
	"context"
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/reducer"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestSemiringReductionResultToEdges_Properties(t *testing.T) {
	t.Run("MUST reject nil semiring and malformed Values dimensions", func(t *testing.T) {
		res := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{0, 1}, {1, 0}},
		}
		_, err := reducer.SemiringReductionResultToEdges[float64](nil, res)
		require.ErrorContains(t, err, "semiring cannot be nil")

		badRows := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{0, 1}},
		}
		_, err = reducer.SemiringReductionResultToEdges(semiring.TropicalMinPlus{}, badRows)
		require.ErrorContains(t, err, "rows")

		badCols := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{1, 2},
			Values:          [][]float64{{0, 1}, {1}},
		}
		_, err = reducer.SemiringReductionResultToEdges(semiring.TropicalMinPlus{}, badCols)
		require.ErrorContains(t, err, "columns")
	})

	t.Run("MUST skip s.Zero() entries and preserve 0.0 weights and diagonal self-loops in TropicalMinPlus", func(t *testing.T) {
		inf := math.Inf(1)
		res := reducer.SemiringReductionResult[float64]{
			CapturingStates: graph.CapturingStates{10, 20},
			Values: [][]float64{
				{0.0, inf}, // (10,10)=0.0 is valid zero-cost self-loop; (10,20)=+Inf is s.Zero()
				{3.5, inf},
			},
		}
		edges, err := reducer.SemiringReductionResultToEdges(semiring.TropicalMinPlus{}, res)
		require.NoError(t, err)
		require.Equal(t, []reducer.SemiringEdge[float64]{
			{SourceNode: 10, TargetNode: 10, Weight: 0.0},
			{SourceNode: 20, TargetNode: 10, Weight: 3.5},
		}, edges)
	})
}

func TestMergeSemiringReductions_Properties(t *testing.T) {
	t.Run("MUST reject nil semiring or mismatched regionSubdomains length", func(t *testing.T) {
		_, err := reducer.MergeSemiringReductions[bool](nil, graph.CapturingStates{0}, nil, nil, nil)
		require.ErrorContains(t, err, "semiring cannot be nil")

		subs := []reducer.SemiringReductionResult[bool]{
			{CapturingStates: graph.CapturingStates{10}, Values: [][]bool{{true}}},
		}
		_, err = reducer.MergeSemiringReductions(
			semiring.Boolean{},
			graph.CapturingStates{0},
			subs,
			nil,
			[]graph.SubdomainID{"r0", "r1"},
		)
		require.ErrorContains(t, err, "regionSubdomains length")
	})

	t.Run("MUST tag non-top subsystem nodes with regionSubdomains and preserve direct edges", func(t *testing.T) {
		subs := []reducer.SemiringReductionResult[bool]{
			{CapturingStates: graph.CapturingStates{10, 11}, Values: [][]bool{{true, true}, {false, false}}},
			{CapturingStates: graph.CapturingStates{20}, Values: [][]bool{{true}}},
		}
		direct := []reducer.SemiringEdge[bool]{{SourceNode: 0, TargetNode: 10, Weight: true}}
		merged, err := reducer.MergeSemiringReductions(
			semiring.Boolean{},
			graph.CapturingStates{0, 1},
			subs,
			direct,
			[]graph.SubdomainID{"r0", "r1"},
		)
		require.NoError(t, err)
		require.Equal(t, graph.CapturingStates{0, 1}, merged.CapturingStates)
		require.Equal(t, graph.SubdomainID("r0"), merged.Subdomains[10])
		require.Equal(t, graph.SubdomainID("r0"), merged.Subdomains[11])
		require.Equal(t, graph.SubdomainID("r1"), merged.Subdomains[20])
		require.Len(t, merged.Edges, 4) // 1 direct + 2 from r0 + 1 from r1
	})
}

func TestMustComposeHelpers_Properties(t *testing.T) {
	t.Run("MUST return values on valid inputs and panic on invalid inputs", func(t *testing.T) {
		res := reducer.SemiringReductionResult[bool]{
			CapturingStates: graph.CapturingStates{10},
			Values:          [][]bool{{true}},
		}
		edges := reducer.MustSemiringReductionResultToEdges(semiring.Boolean{}, res)
		require.Len(t, edges, 1)

		sg := reducer.MustSemiringReductionResultToSemiringGraph(semiring.Boolean{}, res, nil)
		require.Len(t, sg.Edges, 1)

		merged := reducer.MustMergeSemiringReductions(
			semiring.Boolean{},
			graph.CapturingStates{0},
			[]reducer.SemiringReductionResult[bool]{res},
			nil,
			[]graph.SubdomainID{"r0"},
		)
		require.Len(t, merged.Edges, 1)

		require.Panics(t, func() {
			reducer.MustSemiringReductionResultToEdges[bool](nil, res)
		})
		require.Panics(t, func() {
			reducer.MustSemiringReductionResultToSemiringGraph[bool](nil, res, nil)
		})
		require.Panics(t, func() {
			reducer.MustMergeSemiringReductions[bool](nil, graph.CapturingStates{0}, nil, nil, nil)
		})
	})
}

func TestCompose_Invariants(t *testing.T) {
	t.Run("MUST round-trip arbitrary M x M matrices losslessly without emitting s.Zero() edges for TropicalMinPlus", func(t *testing.T) {
		s := semiring.TropicalMinPlus{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 {
				switch rapid.IntRange(0, 4).Draw(rt, label+"_kind") {
				case 0:
					return s.Zero() // +Inf
				case 1:
					return 0.0 // real zero-cost edge
				default:
					return rapid.Float64Range(0.1, 50.0).Draw(rt, label)
				}
			}
			assertComposeRoundTrip(rt, s, draw, func(a, b float64) {
				if math.IsInf(a, 1) {
					require.True(rt, math.IsInf(b, 1))
				} else {
					require.InDelta(rt, a, b, 1e-12)
				}
			})
		})
	})

	t.Run("MUST round-trip arbitrary M x M matrices losslessly without emitting s.Zero() edges for SumProduct", func(t *testing.T) {
		s := semiring.SumProduct{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) float64 {
				if rapid.IntRange(0, 3).Draw(rt, label+"_zero") == 0 {
					return s.Zero()
				}
				return rapid.Float64Range(0.01, 1.0).Draw(rt, label)
			}
			assertComposeRoundTrip(rt, s, draw, func(a, b float64) {
				require.InDelta(rt, a, b, 1e-12)
			})
		})
	})

	t.Run("MUST round-trip arbitrary M x M matrices losslessly without emitting s.Zero() edges for Boolean", func(t *testing.T) {
		s := semiring.Boolean{}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) bool { return rapid.Bool().Draw(rt, label) }
			assertComposeRoundTrip(rt, s, draw, func(a, b bool) {
				require.Equal(rt, a, b)
			})
		})
	})

	t.Run("MUST round-trip arbitrary M x M matrices losslessly without emitting s.Zero() edges for Regexp", func(t *testing.T) {
		s := semiring.Regexp{}
		tokens := []string{"∅", "", "a", "b", "c"}
		rapid.Check(t, func(rt *rapid.T) {
			draw := func(label string) string { return rapid.SampledFrom(tokens).Draw(rt, label) }
			assertComposeRoundTrip(rt, s, draw, func(a, b string) {
				require.Equal(rt, a, b)
			})
		})
	})

	t.Run("MUST clone CapturingStates defensively and MUST NOT tag topCapturingStates in MergeSemiringReductions", func(t *testing.T) {
		s := semiring.Boolean{}
		rapid.Check(t, func(rt *rapid.T) {
			top := graph.CapturingStates{1, 2}
			sub0 := reducer.SemiringReductionResult[bool]{
				CapturingStates: graph.CapturingStates{1, 10, 11}, // overlaps top node 1
				Values: [][]bool{
					{true, false, true},
					{false, true, false},
					{true, false, false},
				},
			}
			merged, err := reducer.MergeSemiringReductions(
				s, top,
				[]reducer.SemiringReductionResult[bool]{sub0},
				nil,
				[]graph.SubdomainID{"r0"},
			)
			require.NoError(rt, err)

			// Top node 1 MUST NOT appear in Subdomains even though it was in sub0.CapturingStates.
			_, topTagged := merged.Subdomains[1]
			require.False(rt, topTagged)
			require.Equal(rt, graph.SubdomainID("r0"), merged.Subdomains[10])
			require.Equal(rt, graph.SubdomainID("r0"), merged.Subdomains[11])

			// Defensive clone check.
			merged.CapturingStates[0] = 999
			require.Equal(rt, graph.NodeID(1), top[0])
		})
	})
}

func assertComposeRoundTrip[T comparable](
	rt *rapid.T,
	s semiring.Semiring[T],
	draw func(string) T,
	assertEq func(expected, actual T),
) {
	m := rapid.IntRange(1, 5).Draw(rt, "m")
	caps := make(graph.CapturingStates, m)
	for i := range m {
		caps[i] = graph.NodeID(100 - i*7) // arbitrary unsorted IDs
	}
	vals := make([][]T, m)
	for r := range m {
		vals[r] = make([]T, m)
		for c := range m {
			vals[r][c] = draw("cell")
		}
	}

	res := reducer.SemiringReductionResult[T]{CapturingStates: caps, Values: vals}
	sg, err := reducer.SemiringReductionResultToSemiringGraph(s, res, nil)
	require.NoError(rt, err)

	zero := s.Zero()
	for _, e := range sg.Edges {
		require.NotEqual(rt, zero, e.Weight, "lifted edges must never include s.Zero()")
	}

	// Re-reducing a 0-internal-node graph MUST reconstruct the exact M x M matrix.
	rebuilt, err := reducer.ReduceSemiringToCapturingStates(context.Background(), s, sg, reducer.SemiringGuard[T]{})
	require.NoError(rt, err)
	require.Equal(rt, caps, rebuilt.CapturingStates)
	for r := range m {
		for c := range m {
			assertEq(vals[r][c], rebuilt.Values[r][c])
		}
	}
}
