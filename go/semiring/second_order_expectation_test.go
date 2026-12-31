package semiring_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func drawSecondOrderEdge(rt *rapid.T, label string, maxProb float64) semiring.SecondOrderExpectationValue {
	p := rapid.Float64Range(0.0, maxProb).Draw(rt, label+"_p")
	u1 := rapid.Float64Range(-5.0, 5.0).Draw(rt, label+"_u1")
	u2 := rapid.Float64Range(-5.0, 5.0).Draw(rt, label+"_u2")
	return semiring.NewSecondOrderEdge(p, u1, u2)
}

func requireSecondOrderClose(rt require.TestingT, want, got semiring.SecondOrderExpectationValue, tol float64) {
	if h, ok := rt.(interface{ Helper() }); ok {
		h.Helper()
	}
	require.InDelta(rt, want.Probability(), got.Probability(), tol, "Probability mismatch")
	require.InDelta(rt, want.WeightedFirst(), got.WeightedFirst(), tol, "WeightedFirst mismatch")
	require.InDelta(rt, want.WeightedSecond(), got.WeightedSecond(), tol, "WeightedSecond mismatch")
	require.InDelta(rt, want.WeightedCross(), got.WeightedCross(), tol, "WeightedCross mismatch")
}

func TestSecondOrderExpectation_MUST_satisfy_semiring_laws(t *testing.T) {
	rig := semiring.SecondOrderExpectation{}
	const tol = 1e-7

	rapid.Check(t, func(rt *rapid.T) {
		a := drawSecondOrderEdge(rt, "a", 0.6)
		b := drawSecondOrderEdge(rt, "b", 0.6)
		c := drawSecondOrderEdge(rt, "c", 0.6)

		requireSecondOrderClose(rt, rig.Plus(rig.Plus(a, b), c), rig.Plus(a, rig.Plus(b, c)), tol)
		requireSecondOrderClose(rt, rig.Plus(a, b), rig.Plus(b, a), tol)
		requireSecondOrderClose(rt, a, rig.Plus(rig.Zero(), a), tol)
		requireSecondOrderClose(rt, a, rig.Plus(a, rig.Zero()), tol)

		requireSecondOrderClose(rt, rig.Times(rig.Times(a, b), c), rig.Times(a, rig.Times(b, c)), tol)
		requireSecondOrderClose(rt, rig.Times(a, b), rig.Times(b, a), tol)
		requireSecondOrderClose(rt, a, rig.Times(rig.One(), a), tol)
		requireSecondOrderClose(rt, a, rig.Times(a, rig.One()), tol)

		requireSecondOrderClose(rt, rig.Zero(), rig.Times(rig.Zero(), a), tol)
		requireSecondOrderClose(rt, rig.Zero(), rig.Times(a, rig.Zero()), tol)

		requireSecondOrderClose(rt, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)), tol)
		requireSecondOrderClose(rt, rig.Times(rig.Plus(a, b), c), rig.Plus(rig.Times(a, c), rig.Times(b, c)), tol)

		st := rig.Star(a)
		requireSecondOrderClose(rt, st, rig.Plus(rig.One(), rig.Times(a, st)), tol)
		requireSecondOrderClose(rt, st, rig.Plus(rig.One(), rig.Times(st, a)), tol)
	})
}

func TestSecondOrderExpectation_Star2x2_MUST_satisfy_left_and_right_fixed_points(t *testing.T) {
	rig := semiring.SecondOrderExpectation{}
	const tol = 1e-6

	rapid.Check(t, func(rt *rapid.T) {
		d00 := drawSecondOrderEdge(rt, "d00", 0.25)
		d01 := drawSecondOrderEdge(rt, "d01", 0.25)
		d10 := drawSecondOrderEdge(rt, "d10", 0.25)
		d11 := drawSecondOrderEdge(rt, "d11", 0.25)

		s00, s01, s10, s11 := semiring.Star2x2(rig, d00, d01, d10, d11)

		requireSecondOrderClose(rt, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(d00, s00), rig.Times(d01, s10))), tol)
		requireSecondOrderClose(rt, s01, rig.Plus(rig.Times(d00, s01), rig.Times(d01, s11)), tol)
		requireSecondOrderClose(rt, s10, rig.Plus(rig.Times(d10, s00), rig.Times(d11, s10)), tol)
		requireSecondOrderClose(rt, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(d10, s01), rig.Times(d11, s11))), tol)

		requireSecondOrderClose(rt, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(s00, d00), rig.Times(s01, d10))), tol)
		requireSecondOrderClose(rt, s01, rig.Plus(rig.Times(s00, d01), rig.Times(s01, d11)), tol)
		requireSecondOrderClose(rt, s10, rig.Plus(rig.Times(s10, d00), rig.Times(s11, d10)), tol)
		requireSecondOrderClose(rt, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(s10, d01), rig.Times(s11, d11))), tol)
	})
}

func TestNewSecondOrderEdge_MUST_handle_zero_probability_and_preserve_moments(t *testing.T) {
	// Zero probability MUST short-circuit so 0 * +Inf (e.g., -ln(0)) never produces NaN.
	zeroEdge := semiring.NewSecondOrderEdge(0.0, math.Inf(1), math.Inf(-1))
	require.Equal(t, semiring.SecondOrderExpectation{}.Zero(), zeroEdge)
	require.Equal(t, 0.0, zeroEdge.Probability())
	require.Equal(t, 0.0, zeroEdge.MeanFirst())
	require.Equal(t, 0.0, zeroEdge.MeanSecond())
	require.Equal(t, 0.0, zeroEdge.Covariance())
	require.Equal(t, 0.0, zeroEdge.Variance())

	rapid.Check(t, func(rt *rapid.T) {
		p := rapid.Float64Range(1e-5, 1.0).Draw(rt, "p")
		u1 := rapid.Float64Range(-1e3, 1e3).Draw(rt, "u1")
		u2 := rapid.Float64Range(-1e3, 1e3).Draw(rt, "u2")
		edge := semiring.NewSecondOrderEdge(p, u1, u2)
		require.InDelta(rt, p, edge.Probability(), 1e-12)
		require.InDelta(rt, u1, edge.MeanFirst(), 1e-6)
		require.InDelta(rt, u2, edge.MeanSecond(), 1e-6)
		// Single deterministic edge has zero covariance.
		require.InDelta(rt, 0.0, edge.Covariance(), 1e-5)
	})
}

func TestSecondOrderExpectation_Star_cyclic_loop_variance(t *testing.T) {
	rig := semiring.SecondOrderExpectation{}
	// A self-loop with probability p and step cost 1.0 generates a geometric number
	// of loop traversals N ~ Geom(1 - p) on {0, 1, 2, ...} with:
	//   E[N] = p / (1 - p),  Var(N) = p / (1 - p)^2.
	rapid.Check(t, func(rt *rapid.T) {
		p := rapid.Float64Range(0.05, 0.85).Draw(rt, "p")
		loop := semiring.NewSecondOrderEdge(p, 1.0, 1.0)
		exit := semiring.NewSecondOrderEdge(1.0-p, 0.0, 0.0)

		total := rig.Times(rig.Star(loop), exit)
		require.InDelta(rt, 1.0, total.Probability(), 1e-10)
		require.InDelta(rt, p/(1.0-p), total.MeanFirst(), 1e-9)
		require.InDelta(rt, p/((1.0-p)*(1.0-p)), total.Variance(), 1e-8)
	})
}

func TestSecondOrderExpectation_Covariance_MUST_preserve_negative_and_Variance_MUST_clamp(t *testing.T) {
	rig := semiring.SecondOrderExpectation{}

	// Two equiprobable paths with opposite-signed (R, S): (1, 10) and (5, 2).
	// E[R] = 3, E[S] = 6, E[RS] = (10 + 10)/2 = 10 => Cov(R, S) = 10 - 18 = -8.
	pathA := semiring.NewSecondOrderEdge(0.5, 1.0, 10.0)
	pathB := semiring.NewSecondOrderEdge(0.5, 5.0, 2.0)
	combined := rig.Plus(pathA, pathB)
	require.InDelta(t, -8.0, combined.Covariance(), 1e-12)

	// Degenerate constant variable R = 1e6 + 0.1 across parallel paths: Variance() MUST stay >= 0.0.
	c1 := semiring.NewSecondOrderEdge(0.3, 1e6+0.1, 1e6+0.1)
	c2 := semiring.NewSecondOrderEdge(0.7, 1e6+0.1, 1e6+0.1)
	constant := rig.Plus(c1, c2)
	require.GreaterOrEqual(t, constant.Variance(), 0.0)
}
