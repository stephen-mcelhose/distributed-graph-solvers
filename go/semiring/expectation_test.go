package semiring_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func drawExpectationValue(rt *rapid.T, label string, maxProb float64) semiring.ExpectationValue {
	prob := rapid.Float64Range(0.0, maxProb).Draw(rt, label+"_probability")
	weightedVal := rapid.Float64Range(-10.0, 10.0).Draw(rt, label+"_weighted_value")
	return semiring.ExpectationValue{Probability: prob, WeightedValue: weightedVal}
}

func requireExpectationClose(t testing.TB, want, got semiring.ExpectationValue, tol float64) {
	t.Helper()
	require.InDelta(t, want.Probability, got.Probability, tol, "Probability mismatch: want=%+v got=%+v", want, got)
	require.InDelta(t, want.WeightedValue, got.WeightedValue, tol, "WeightedValue mismatch: want=%+v got=%+v", want, got)
}

func TestExpectation_MUST_satisfy_semiring_laws(t *testing.T) {
	s := semiring.Expectation{}
	const tol = 1e-9

	rapid.Check(t, func(rt *rapid.T) {
		a := drawExpectationValue(rt, "a", 0.8)
		b := drawExpectationValue(rt, "b", 0.8)
		c := drawExpectationValue(rt, "c", 0.8)

		// Additive commutative monoid
		requireExpectationClose(t, s.Plus(s.Plus(a, b), c), s.Plus(a, s.Plus(b, c)), tol)
		requireExpectationClose(t, s.Plus(a, b), s.Plus(b, a), tol)
		requireExpectationClose(t, s.Plus(s.Zero(), a), a, tol)
		requireExpectationClose(t, s.Plus(a, s.Zero()), a, tol)

		// Multiplicative commutative monoid
		requireExpectationClose(t, s.Times(s.Times(a, b), c), s.Times(a, s.Times(b, c)), tol)
		requireExpectationClose(t, s.Times(a, b), s.Times(b, a), tol)
		requireExpectationClose(t, s.Times(s.One(), a), a, tol)
		requireExpectationClose(t, s.Times(a, s.One()), a, tol)

		// Multiplicative annihilation by Zero
		requireExpectationClose(t, s.Times(s.Zero(), a), s.Zero(), tol)
		requireExpectationClose(t, s.Times(a, s.Zero()), s.Zero(), tol)

		// Two-sided distributivity
		requireExpectationClose(t, s.Times(a, s.Plus(b, c)), s.Plus(s.Times(a, b), s.Times(a, c)), tol)
		requireExpectationClose(t, s.Times(s.Plus(a, b), c), s.Plus(s.Times(a, c), s.Times(b, c)), tol)

		// Left and right Kleene-star unfolding for convergent P in [0, 0.8]
		st := s.Star(a)
		requireExpectationClose(t, st, s.Plus(s.One(), s.Times(a, st)), tol)
		requireExpectationClose(t, st, s.Plus(s.One(), s.Times(st, a)), tol)
	})
}

func TestExpectation_Star2x2_MUST_satisfy_left_and_right_fixed_points(t *testing.T) {
	s := semiring.Expectation{}
	const tol = 1e-8

	rapid.Check(t, func(rt *rapid.T) {
		// Row sums <= 0.6 guarantee spectral radius rho(D_P) < 1.
		d00 := drawExpectationValue(rt, "d00", 0.3)
		d01 := drawExpectationValue(rt, "d01", 0.3)
		d10 := drawExpectationValue(rt, "d10", 0.3)
		d11 := drawExpectationValue(rt, "d11", 0.3)

		s00, s01, s10, s11 := semiring.Star2x2(s, d00, d01, d10, d11)

		// Left unfolding: D* = I ⊕ D ⊗ D*
		requireExpectationClose(t, s00, s.Plus(s.One(), s.Plus(s.Times(d00, s00), s.Times(d01, s10))), tol)
		requireExpectationClose(t, s01, s.Plus(s.Times(d00, s01), s.Times(d01, s11)), tol)
		requireExpectationClose(t, s10, s.Plus(s.Times(d10, s00), s.Times(d11, s10)), tol)
		requireExpectationClose(t, s11, s.Plus(s.One(), s.Plus(s.Times(d10, s01), s.Times(d11, s11))), tol)

		// Right unfolding: D* = I ⊕ D* ⊗ D
		requireExpectationClose(t, s00, s.Plus(s.One(), s.Plus(s.Times(s00, d00), s.Times(s01, d10))), tol)
		requireExpectationClose(t, s01, s.Plus(s.Times(s00, d01), s.Times(s01, d11)), tol)
		requireExpectationClose(t, s10, s.Plus(s.Times(s10, d00), s.Times(s11, d10)), tol)
		requireExpectationClose(t, s11, s.Plus(s.One(), s.Plus(s.Times(s10, d01), s.Times(s11, d11))), tol)
	})
}

func TestExpectation_HelpersAndDivergenceSentinel(t *testing.T) {
	e := semiring.NewExpectationEdge(0.25, 12.0)
	require.InDelta(t, 0.25, e.Probability, 1e-12)
	require.InDelta(t, 3.0, e.WeightedValue, 1e-12)
	require.InDelta(t, 12.0, e.ConditionalMean(), 1e-12)

	zero := semiring.Expectation{}.Zero()
	require.Equal(t, 0.0, zero.ConditionalMean())

	div := semiring.Expectation{}.Star(semiring.ExpectationValue{Probability: 1.0, WeightedValue: 2.0})
	require.True(t, math.IsInf(div.Probability, 1))
	require.True(t, math.IsInf(div.WeightedValue, 1))
}
