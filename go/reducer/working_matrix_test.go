package reducer

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/graph"
	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
)

func TestWorkingMatrix_Properties(t *testing.T) {
	t.Run("MUST restore zero entries and activeCount on Reset without reallocating", func(t *testing.T) {
		nodes := []graph.NodeID{1, 2, 3}
		m := newWorkingMatrix(nodes, false)
		backingPtr := &m.values[0]

		m.Set(0, 1, true)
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

	t.Run("reducesBooleanReachabilityVia2x2And1x1Elimination", func(t *testing.T) {
		s := semiring.Boolean{}
		isZero := func(v bool) bool { return !v }
		// Capturing: {0, 1}; Internal: {2, 3, 4}
		// Path: 0 -> 2 -> 3 -> 4 -> 1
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
		// Capturing: {0, 1}; Internal: {2}
		// 0 -a-> 2, 2 -b-> 2, 2 -c-> 1  =>  a(b)*c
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
		// Capturing: {0, 1}; Internal: {2, 3}
		// Direct 0 -> 1 has cost 10; via 2 -> 3 has cost 2 + 3 + 1 = 6.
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
