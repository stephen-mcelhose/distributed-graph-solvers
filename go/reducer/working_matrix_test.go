package reducer

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
)

func TestWorkingMatrix_Properties(t *testing.T) {
	t.Run("MUST initialize all entries to zero with activeCount equal to node count", func(t *testing.T) {
		m := newWorkingMatrix([]graph.NodeID{1, 2, 3}, "∅")
		require.Equal(t, 3, m.stride)
		require.Equal(t, 3, m.activeCount)
		for r := range 3 {
			for c := range 3 {
				require.Equal(t, "∅", m.Get(r, c))
			}
		}

		empty := newWorkingMatrix(nil, false)
		require.Equal(t, 0, empty.stride)
		require.Equal(t, 0, empty.activeCount)
		empty.Reset(false)
		require.Equal(t, 0, empty.activeCount)
	})

	t.Run("MUST round-trip Set and Get and combine via semiring Plus on Accumulate", func(t *testing.T) {
		s := semiring.Regexp{}
		m := newWorkingMatrix([]graph.NodeID{1, 2}, s.Zero())
		m.Set(0, 1, "a")
		require.Equal(t, "a", m.Get(0, 1))

		m.Accumulate(0, 1, "b", s)
		require.Equal(t, "(a|b)", m.Get(0, 1))
	})

	t.Run("MUST restore entries to zero and activeCount to stride on Reset without reallocating", func(t *testing.T) {
		nodes := []graph.NodeID{1, 2, 3}
		m := newWorkingMatrix(nodes, false)
		backingPtr := &m.values[0]

		m.Set(0, 1, true)
		m.Set(2, 2, true)
		m.activeCount = 1
		m.Reset(false)

		require.Equal(t, len(nodes), m.activeCount)
		require.Same(t, backingPtr, &m.values[0])
		for r := range len(nodes) {
			for c := range len(nodes) {
				require.False(t, m.Get(r, c))
			}
		}
	})

	t.Run("MUST return an independent M x M copy from projectOntoCapturingStates", func(t *testing.T) {
		m := newWorkingMatrix([]graph.NodeID{10, 20, 30}, 0.0)
		m.Set(0, 1, 7.0)
		out := projectOntoCapturingStates(m, graph.CapturingStates{10, 20})
		require.Len(t, out, 2)
		require.InDelta(t, 7.0, out[0][1], 1e-12)

		out[0][1] = 99.0
		require.InDelta(t, 7.0, m.Get(0, 1), 1e-12)
	})
}

func TestWorkingMatrix_examples(t *testing.T) {
	t.Run("reducesBooleanReachabilityVia2x2And1x1Elimination", func(t *testing.T) {
		s := semiring.Boolean{}
		isZero := func(v bool) bool { return !v }
		m := newWorkingMatrix([]graph.NodeID{0, 1, 2, 3, 4}, s.Zero())
		m.Set(0, 2, true)
		m.Set(2, 3, true)
		m.Set(3, 4, true)
		m.Set(4, 1, true)

		eliminateSemiringPivotPairInPlace(&m, s, isZero)
		require.Equal(t, 3, m.activeCount)
		eliminateSemiringScalarPivotInPlace(&m, s, isZero)
		require.Equal(t, 2, m.activeCount)

		out := projectOntoCapturingStates(m, graph.CapturingStates{0, 1})
		require.False(t, out[0][0])
		require.True(t, out[0][1])
		require.False(t, out[1][0])
		require.False(t, out[1][1])
	})

	t.Run("eliminatesRegexpInternalStateWithSelfLoop", func(t *testing.T) {
		s := semiring.Regexp{}
		isZero := func(v string) bool { return v == s.Zero() }
		m := newWorkingMatrix([]graph.NodeID{0, 1, 2}, s.Zero())
		m.Set(0, 2, "a")
		m.Set(2, 2, "b")
		m.Set(2, 1, "c")

		eliminateSemiringScalarPivotInPlace(&m, s, isZero)
		require.Equal(t, 2, m.activeCount)

		out := projectOntoCapturingStates(m, graph.CapturingStates{0, 1})
		require.Equal(t, "a(b)*c", out[0][1])
		require.Equal(t, s.Zero(), out[1][0])
	})

	t.Run("eliminatesTupleValuesWithProductSemiring", func(t *testing.T) {
		s := semiring.Product[float64, bool]{
			SemiringA: semiring.TropicalMinPlus{},
			SemiringB: semiring.Boolean{},
		}
		isZero := func(v semiring.Tuple[float64, bool]) bool {
			return v.First == s.SemiringA.Zero() && !v.Second
		}
		m := newWorkingMatrix([]graph.NodeID{0, 1, 2, 3}, s.Zero())
		m.Accumulate(0, 1, semiring.Tuple[float64, bool]{First: 10, Second: true}, s)
		m.Set(0, 2, semiring.Tuple[float64, bool]{First: 2, Second: true})
		m.Set(2, 3, semiring.Tuple[float64, bool]{First: 3, Second: true})
		m.Set(3, 1, semiring.Tuple[float64, bool]{First: 1, Second: true})

		eliminateSemiringPivotPairInPlace(&m, s, isZero)
		require.Equal(t, 2, m.activeCount)

		out := projectOntoCapturingStates(m, graph.CapturingStates{0, 1})
		require.InDelta(t, 6.0, out[0][1].First, 1e-12)
		require.True(t, out[0][1].Second)
		require.Equal(t, s.Zero(), out[1][0])
	})
}
