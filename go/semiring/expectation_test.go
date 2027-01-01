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
	rig := semiring.Expectation{}
	const tol = 1e-9

	rapid.Check(t, func(rt *rapid.T) {
		a := drawExpectationValue(rt, "a", 0.8)
		b := drawExpectationValue(rt, "b", 0.8)
		c := drawExpectationValue(rt, "c", 0.8)

		// Additive commutative monoid
		requireExpectationClose(t, rig.Plus(rig.Plus(a, b), c), rig.Plus(a, rig.Plus(b, c)), tol)
		requireExpectationClose(t, rig.Plus(a, b), rig.Plus(b, a), tol)
		requireExpectationClose(t, rig.Plus(rig.Zero(), a), a, tol)
		requireExpectationClose(t, rig.Plus(a, rig.Zero()), a, tol)

		// Multiplicative commutative monoid
		requireExpectationClose(t, rig.Times(rig.Times(a, b), c), rig.Times(a, rig.Times(b, c)), tol)
		requireExpectationClose(t, rig.Times(a, b), rig.Times(b, a), tol)
		requireExpectationClose(t, rig.Times(rig.One(), a), a, tol)
		requireExpectationClose(t, rig.Times(a, rig.One()), a, tol)

		// Multiplicative annihilation by Zero
		requireExpectationClose(t, rig.Times(rig.Zero(), a), rig.Zero(), tol)
		requireExpectationClose(t, rig.Times(a, rig.Zero()), rig.Zero(), tol)

		// Two-sided distributivity
		requireExpectationClose(t, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)), tol)
		requireExpectationClose(t, rig.Times(rig.Plus(a, b), c), rig.Plus(rig.Times(a, c), rig.Times(b, c)), tol)

		// Left and right Kleene-star unfolding for convergent Probability in [0, 0.8]
		st := rig.Star(a)
		requireExpectationClose(t, st, rig.Plus(rig.One(), rig.Times(a, st)), tol)
		requireExpectationClose(t, st, rig.Plus(rig.One(), rig.Times(st, a)), tol)
	})
}

func TestExpectation_Star2x2_MUST_satisfy_left_and_right_fixed_points(t *testing.T) {
	rig := semiring.Expectation{}
	const tol = 1e-8

	rapid.Check(t, func(rt *rapid.T) {
		// Row sums <= 0.6 guarantee spectral radius rho(D_P) < 1.
		d00 := drawExpectationValue(rt, "d00", 0.3)
		d01 := drawExpectationValue(rt, "d01", 0.3)
		d10 := drawExpectationValue(rt, "d10", 0.3)
		d11 := drawExpectationValue(rt, "d11", 0.3)

		s00, s01, s10, s11 := semiring.Star2x2(rig, d00, d01, d10, d11)

		// Left unfolding: D* = I ⊕ D ⊗ D*
		requireExpectationClose(t, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(d00, s00), rig.Times(d01, s10))), tol)
		requireExpectationClose(t, s01, rig.Plus(rig.Times(d00, s01), rig.Times(d01, s11)), tol)
		requireExpectationClose(t, s10, rig.Plus(rig.Times(d10, s00), rig.Times(d11, s10)), tol)
		requireExpectationClose(t, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(d10, s01), rig.Times(d11, s11))), tol)

		// Right unfolding: D* = I ⊕ D* ⊗ D
		requireExpectationClose(t, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(s00, d00), rig.Times(s01, d10))), tol)
		requireExpectationClose(t, s01, rig.Plus(rig.Times(s00, d01), rig.Times(s01, d11)), tol)
		requireExpectationClose(t, s10, rig.Plus(rig.Times(s10, d00), rig.Times(s11, d10)), tol)
		requireExpectationClose(t, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(s10, d01), rig.Times(s11, d11))), tol)
	})
}

func TestNewExpectationEdge_MUST_preserve_conditional_mean_invariant(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		prob := rapid.Float64Range(1e-6, 1.0).Draw(rt, "probability")
		stepVal := rapid.Float64Range(-1e4, 1e4).Draw(rt, "step_value")

		edge := semiring.NewExpectationEdge(prob, stepVal)
		require.Equal(rt, prob, edge.Probability)
		require.InDelta(rt, prob*stepVal, edge.WeightedValue, 1e-9)
		require.InDelta(rt, stepVal, edge.ConditionalMean(), 1e-6)
	})

	require.Equal(t, 0.0, semiring.Expectation{}.Zero().ConditionalMean())
}

func TestExpectation_Star_MUST_return_positive_infinity_when_probability_at_least_one(t *testing.T) {
	rig := semiring.Expectation{}
	rapid.Check(t, func(rt *rapid.T) {
		prob := rapid.Float64Range(1.0, 1e6).Draw(rt, "divergent_probability")
		weightedVal := rapid.Float64Range(-1e4, 1e4).Draw(rt, "weighted_value")

		div := rig.Star(semiring.ExpectationValue{Probability: prob, WeightedValue: weightedVal})
		require.True(rt, math.IsInf(div.Probability, 1))
		require.True(rt, math.IsInf(div.WeightedValue, 1))
	})
}
