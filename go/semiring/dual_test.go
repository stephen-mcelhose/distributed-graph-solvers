package semiring_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func requireDualFloatClose(rt require.TestingT, want, got semiring.DualValue[float64], tol float64) {
	if h, ok := rt.(interface{ Helper() }); ok {
		h.Helper()
	}
	if math.IsInf(want.Primary, 1) {
		require.True(rt, math.IsInf(got.Primary, 1), "Primary: want +Inf, got %v", got.Primary)
	} else if math.IsInf(want.Primary, -1) {
		require.True(rt, math.IsInf(got.Primary, -1), "Primary: want -Inf, got %v", got.Primary)
	} else {
		require.InDelta(rt, want.Primary, got.Primary, tol, "Primary mismatch: want=%+v got=%+v", want, got)
	}
	if math.IsInf(want.Derivative, 1) {
		require.True(rt, math.IsInf(got.Derivative, 1), "Derivative: want +Inf, got %v", got.Derivative)
	} else if math.IsInf(want.Derivative, -1) {
		require.True(rt, math.IsInf(got.Derivative, -1), "Derivative: want -Inf, got %v", got.Derivative)
	} else {
		require.InDelta(rt, want.Derivative, got.Derivative, tol, "Derivative mismatch: want=%+v got=%+v", want, got)
	}
}

func checkDualFloatSemiringLaws(
	t *testing.T,
	rig semiring.Dual[float64],
	draw func(rt *rapid.T, label string) semiring.DualValue[float64],
	tol float64,
) {
	t.Helper()
	rapid.Check(t, func(rt *rapid.T) {
		a := draw(rt, "a")
		b := draw(rt, "b")
		c := draw(rt, "c")

		// Additive commutative monoid
		requireDualFloatClose(rt, rig.Plus(rig.Plus(a, b), c), rig.Plus(a, rig.Plus(b, c)), tol)
		requireDualFloatClose(rt, rig.Plus(a, b), rig.Plus(b, a), tol)
		requireDualFloatClose(rt, rig.Plus(rig.Zero(), a), a, tol)
		requireDualFloatClose(rt, rig.Plus(a, rig.Zero()), a, tol)

		// Multiplicative monoid
		requireDualFloatClose(rt, rig.Times(rig.Times(a, b), c), rig.Times(a, rig.Times(b, c)), tol)
		requireDualFloatClose(rt, rig.Times(rig.One(), a), a, tol)
		requireDualFloatClose(rt, rig.Times(a, rig.One()), a, tol)

		// Zero annihilation
		requireDualFloatClose(rt, rig.Times(rig.Zero(), a), rig.Zero(), tol)
		requireDualFloatClose(rt, rig.Times(a, rig.Zero()), rig.Zero(), tol)

		// Two-sided distributivity
		requireDualFloatClose(rt, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)), tol)
		requireDualFloatClose(rt, rig.Times(rig.Plus(a, b), c), rig.Plus(rig.Times(a, c), rig.Times(b, c)), tol)

		// Left and right Kleene-star unfolding
		st := rig.Star(a)
		requireDualFloatClose(rt, st, rig.Plus(rig.One(), rig.Times(a, st)), tol)
		requireDualFloatClose(rt, st, rig.Plus(rig.One(), rig.Times(st, a)), tol)
	})
}

func TestDual_MUST_satisfy_semiring_laws_across_base_rigs(t *testing.T) {
	t.Run("SumProduct", func(t *testing.T) {
		rig := semiring.Dual[float64]{Base: semiring.SumProduct{}}
		checkDualFloatSemiringLaws(t, rig, func(rt *rapid.T, label string) semiring.DualValue[float64] {
			return semiring.DualValue[float64]{
				Primary:    rapid.Float64Range(0.0, 0.75).Draw(rt, label+"_p"),
				Derivative: rapid.Float64Range(-10.0, 10.0).Draw(rt, label+"_d"),
			}
		}, 1e-8)
	})

	t.Run("LinearField", func(t *testing.T) {
		rig := semiring.Dual[float64]{Base: semiring.LinearField{}}
		checkDualFloatSemiringLaws(t, rig, func(rt *rapid.T, label string) semiring.DualValue[float64] {
			return semiring.DualValue[float64]{
				Primary:    rapid.Float64Range(-0.75, 0.75).Draw(rt, label+"_p"),
				Derivative: rapid.Float64Range(-10.0, 10.0).Draw(rt, label+"_d"),
			}
		}, 1e-8)
	})

	t.Run("Log", func(t *testing.T) {
		rig := semiring.Dual[float64]{Base: semiring.Log{}}
		checkDualFloatSemiringLaws(t, rig, func(rt *rapid.T, label string) semiring.DualValue[float64] {
			p := rapid.Float64Range(-8.0, -0.25).Draw(rt, label+"_p")
			d := rapid.Float64Range(-8.0, -0.25).Draw(rt, label+"_d")
			if rapid.Bool().Draw(rt, label+"_zero_d") {
				d = math.Inf(-1)
			}
			return semiring.DualValue[float64]{Primary: p, Derivative: d}
		}, 1e-8)
	})

	t.Run("TropicalMinPlus_including_negative_upgrades", func(t *testing.T) {
		rig := semiring.Dual[float64]{Base: semiring.TropicalMinPlus{}}
		checkDualFloatSemiringLaws(t, rig, func(rt *rapid.T, label string) semiring.DualValue[float64] {
			p := rapid.Float64Range(0.0, 20.0).Draw(rt, label+"_p")
			if rapid.Bool().Draw(rt, label+"_inf_p") {
				p = math.Inf(1)
			}
			// Derivative may be negative (1-upgrade) or +Inf (no upgrade) while Primary >= 0.
			d := rapid.Float64Range(-10.0, 20.0).Draw(rt, label+"_d")
			if rapid.Bool().Draw(rt, label+"_inf_d") {
				d = math.Inf(1)
			}
			return semiring.DualValue[float64]{Primary: p, Derivative: d}
		}, 1e-9)
	})

	t.Run("Boolean", func(t *testing.T) {
		rig := semiring.Dual[bool]{Base: semiring.Boolean{}}
		rapid.Check(t, func(rt *rapid.T) {
			drawBool := func(label string) semiring.DualValue[bool] {
				return semiring.DualValue[bool]{
					Primary:    rapid.Bool().Draw(rt, label+"_p"),
					Derivative: rapid.Bool().Draw(rt, label+"_d"),
				}
			}
			a, b, c := drawBool("a"), drawBool("b"), drawBool("c")

			require.Equal(rt, rig.Plus(rig.Plus(a, b), c), rig.Plus(a, rig.Plus(b, c)))
			require.Equal(rt, rig.Plus(a, b), rig.Plus(b, a))
			require.Equal(rt, a, rig.Plus(rig.Zero(), a))
			require.Equal(rt, a, rig.Plus(a, rig.Zero()))
			require.Equal(rt, rig.Times(rig.Times(a, b), c), rig.Times(a, rig.Times(b, c)))
			require.Equal(rt, a, rig.Times(rig.One(), a))
			require.Equal(rt, a, rig.Times(a, rig.One()))
			require.Equal(rt, rig.Zero(), rig.Times(rig.Zero(), a))
			require.Equal(rt, rig.Zero(), rig.Times(a, rig.Zero()))
			require.Equal(rt, rig.Times(a, rig.Plus(b, c)), rig.Plus(rig.Times(a, b), rig.Times(a, c)))
			require.Equal(rt, rig.Times(rig.Plus(a, b), c), rig.Plus(rig.Times(a, c), rig.Times(b, c)))

			st := rig.Star(a)
			require.Equal(rt, st, rig.Plus(rig.One(), rig.Times(a, st)))
			require.Equal(rt, st, rig.Plus(rig.One(), rig.Times(st, a)))
		})
	})

	t.Run("NonCommutative_Regexp_preserves_multiplication_and_star_order", func(t *testing.T) {
		base := semiring.Regexp{}
		rig := semiring.Dual[string]{Base: base}

		a := semiring.DualValue[string]{Primary: "a", Derivative: "x"}
		b := semiring.DualValue[string]{Primary: "b", Derivative: "y"}

		// Non-commutative Leibniz rule: (a*b, (a*y) | (x*b)) — NOT (y*a | b*x).
		prod := rig.Times(a, b)
		require.Equal(t, base.Times("a", "b"), prod.Primary)
		require.Equal(t, base.Plus(base.Times("a", "y"), base.Times("x", "b")), prod.Derivative)

		// Non-commutative Star: (k*, k* ⊗ d ⊗ k*) — NOT k* ⊗ k* ⊗ d.
		st := rig.Star(a)
		kStar := base.Star("a")
		require.Equal(t, kStar, st.Primary)
		require.Equal(t, base.Times(base.Times(kStar, "x"), kStar), st.Derivative)
	})
}

func TestDual_MUST_match_Expectation_on_convergent_SumProduct(t *testing.T) {
	dualRig := semiring.Dual[float64]{Base: semiring.SumProduct{}}
	expRig := semiring.Expectation{}
	const tol = 1e-12

	rapid.Check(t, func(rt *rapid.T) {
		a := drawExpectationValue(rt, "a", 0.85)
		b := drawExpectationValue(rt, "b", 0.85)
		da := semiring.DualValue[float64]{Primary: a.Probability, Derivative: a.WeightedValue}
		db := semiring.DualValue[float64]{Primary: b.Probability, Derivative: b.WeightedValue}

		plusE := expRig.Plus(a, b)
		plusD := dualRig.Plus(da, db)
		requireDualFloatClose(rt, semiring.DualValue[float64]{Primary: plusE.Probability, Derivative: plusE.WeightedValue}, plusD, tol)

		timesE := expRig.Times(a, b)
		timesD := dualRig.Times(da, db)
		requireDualFloatClose(rt, semiring.DualValue[float64]{Primary: timesE.Probability, Derivative: timesE.WeightedValue}, timesD, tol)

		starE := expRig.Star(a)
		starD := dualRig.Star(da)
		requireDualFloatClose(rt, semiring.DualValue[float64]{Primary: starE.Probability, Derivative: starE.WeightedValue}, starD, 1e-9)
	})
}

type nanStarRig struct{ semiring.SumProduct }

func (nanStarRig) Star(float64) float64 { return math.NaN() }

func TestDual_Star_MUST_avoid_zero_times_inf_NaN_and_propagate_NaN(t *testing.T) {
	// 1. When kStar == +Inf and Derivative == Zero(), Star MUST short-circuit Derivative to Zero() (not NaN).
	rig := semiring.Dual[float64]{Base: semiring.SumProduct{}}
	infOut := rig.Star(semiring.DualValue[float64]{Primary: 1.0, Derivative: 0.0})
	require.True(t, math.IsInf(infOut.Primary, 1))
	require.Equal(t, 0.0, infOut.Derivative)
	require.False(t, math.IsNaN(infOut.Derivative))

	// 2. When kStar is NaN and Derivative == Zero(), NaN MUST propagate to Derivative (not be masked).
	nanRig := semiring.Dual[float64]{Base: nanStarRig{}}
	nanOut := nanRig.Star(semiring.DualValue[float64]{Primary: 0.5, Derivative: 0.0})
	require.True(t, math.IsNaN(nanOut.Primary))
	require.True(t, math.IsNaN(nanOut.Derivative))
}

func TestVectorDual4_MUST_satisfy_semiring_laws_and_match_four_Dual_channels(t *testing.T) {
	vecRig := semiring.VectorDual4[float64]{Base: semiring.SumProduct{}}
	dualRig := semiring.Dual[float64]{Base: semiring.SumProduct{}}
	const tol = 1e-8

	drawVec := func(rt *rapid.T, label string) semiring.VectorDual4Value[float64] {
		var d [4]float64
		for i := range 4 {
			d[i] = rapid.Float64Range(-10.0, 10.0).Draw(rt, label+"_d")
		}
		return semiring.VectorDual4Value[float64]{
			Primary:     rapid.Float64Range(0.0, 0.75).Draw(rt, label+"_p"),
			Derivatives: d,
		}
	}

	requireVecClose := func(rt require.TestingT, want, got semiring.VectorDual4Value[float64]) {
		if h, ok := rt.(interface{ Helper() }); ok {
			h.Helper()
		}
		require.InDelta(rt, want.Primary, got.Primary, tol)
		for i := range 4 {
			require.InDelta(rt, want.Derivatives[i], got.Derivatives[i], tol)
		}
	}

	rapid.Check(t, func(rt *rapid.T) {
		a := drawVec(rt, "a")
		b := drawVec(rt, "b")
		c := drawVec(rt, "c")

		// Semiring laws + Star unfolding
		requireVecClose(rt, vecRig.Plus(vecRig.Plus(a, b), c), vecRig.Plus(a, vecRig.Plus(b, c)))
		requireVecClose(rt, vecRig.Plus(a, b), vecRig.Plus(b, a))
		requireVecClose(rt, a, vecRig.Plus(vecRig.Zero(), a))
		requireVecClose(rt, a, vecRig.Plus(a, vecRig.Zero()))
		requireVecClose(rt, vecRig.Times(vecRig.Times(a, b), c), vecRig.Times(a, vecRig.Times(b, c)))
		requireVecClose(rt, a, vecRig.Times(vecRig.One(), a))
		requireVecClose(rt, a, vecRig.Times(a, vecRig.One()))
		requireVecClose(rt, vecRig.Zero(), vecRig.Times(vecRig.Zero(), a))
		requireVecClose(rt, vecRig.Zero(), vecRig.Times(a, vecRig.Zero()))
		requireVecClose(rt, vecRig.Times(a, vecRig.Plus(b, c)), vecRig.Plus(vecRig.Times(a, b), vecRig.Times(a, c)))
		requireVecClose(rt, vecRig.Times(vecRig.Plus(a, b), c), vecRig.Plus(vecRig.Times(a, c), vecRig.Times(b, c)))

		st := vecRig.Star(a)
		requireVecClose(rt, st, vecRig.Plus(vecRig.One(), vecRig.Times(a, st)))
		requireVecClose(rt, st, vecRig.Plus(vecRig.One(), vecRig.Times(st, a)))

		// Each channel i MUST equal an independent Dual[float64] evaluation.
		for i := range 4 {
			da := semiring.DualValue[float64]{Primary: a.Primary, Derivative: a.Derivatives[i]}
			db := semiring.DualValue[float64]{Primary: b.Primary, Derivative: b.Derivatives[i]}
			prodD := dualRig.Times(da, db)
			prodV := vecRig.Times(a, b)
			require.InDelta(rt, prodD.Derivative, prodV.Derivatives[i], tol)
			starD := dualRig.Star(da)
			require.InDelta(rt, starD.Derivative, st.Derivatives[i], tol)
		}
	})

	// Zero derivative short-circuit on +Inf kStar
	infOut := vecRig.Star(semiring.VectorDual4Value[float64]{Primary: 1.0, Derivatives: [4]float64{0, 0, 0, 0}})
	require.True(t, math.IsInf(infOut.Primary, 1))
	for i := range 4 {
		require.Equal(t, 0.0, infOut.Derivatives[i])
	}

	// NaN propagation on VectorDual4.Star
	nanVecRig := semiring.VectorDual4[float64]{Base: nanStarRig{}}
	nanOut := nanVecRig.Star(semiring.VectorDual4Value[float64]{Primary: 0.5, Derivatives: [4]float64{0, 0, 0, 0}})
	require.True(t, math.IsNaN(nanOut.Primary))
	for i := range 4 {
		require.True(t, math.IsNaN(nanOut.Derivatives[i]))
	}

	// Non-commutative Regexp order preservation in VectorDual4
	regBase := semiring.Regexp{}
	regVec := semiring.VectorDual4[string]{Base: regBase}
	ra := semiring.VectorDual4Value[string]{Primary: "a", Derivatives: [4]string{"x0", "x1", "x2", "x3"}}
	rb := semiring.VectorDual4Value[string]{Primary: "b", Derivatives: [4]string{"y0", "y1", "y2", "y3"}}
	rProd := regVec.Times(ra, rb)
	require.Equal(t, regBase.Times("a", "b"), rProd.Primary)
	for i := range 4 {
		require.Equal(t, regBase.Plus(regBase.Times("a", rb.Derivatives[i]), regBase.Times(ra.Derivatives[i], "b")), rProd.Derivatives[i])
	}
}

func TestDual_Star2x2_MUST_satisfy_left_and_right_fixed_points(t *testing.T) {
	rig := semiring.Dual[float64]{Base: semiring.SumProduct{}}
	const tol = 1e-7

	draw := func(rt *rapid.T, label string) semiring.DualValue[float64] {
		return semiring.DualValue[float64]{
			Primary:    rapid.Float64Range(0.0, 0.3).Draw(rt, label+"_p"),
			Derivative: rapid.Float64Range(-10.0, 10.0).Draw(rt, label+"_d"),
		}
	}

	rapid.Check(t, func(rt *rapid.T) {
		d00, d01 := draw(rt, "d00"), draw(rt, "d01")
		d10, d11 := draw(rt, "d10"), draw(rt, "d11")

		s00, s01, s10, s11 := semiring.Star2x2(rig, d00, d01, d10, d11)

		requireDualFloatClose(rt, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(d00, s00), rig.Times(d01, s10))), tol)
		requireDualFloatClose(rt, s01, rig.Plus(rig.Times(d00, s01), rig.Times(d01, s11)), tol)
		requireDualFloatClose(rt, s10, rig.Plus(rig.Times(d10, s00), rig.Times(d11, s10)), tol)
		requireDualFloatClose(rt, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(d10, s01), rig.Times(d11, s11))), tol)

		requireDualFloatClose(rt, s00, rig.Plus(rig.One(), rig.Plus(rig.Times(s00, d00), rig.Times(s01, d10))), tol)
		requireDualFloatClose(rt, s01, rig.Plus(rig.Times(s00, d01), rig.Times(s01, d11)), tol)
		requireDualFloatClose(rt, s10, rig.Plus(rig.Times(s10, d00), rig.Times(s11, d10)), tol)
		requireDualFloatClose(rt, s11, rig.Plus(rig.One(), rig.Plus(rig.Times(s10, d01), rig.Times(s11, d11))), tol)
	})
}
