package semiring_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
)

func TestFloatSemirings_Star_MUST_not_return_finite_identity_for_NaN(t *testing.T) {
	nan := math.NaN()
	cases := []struct {
		name string
		got  float64
	}{
		{"TropicalMinPlus", (semiring.TropicalMinPlus{}).Star(nan)},
		{"TropicalMaxPlus", (semiring.TropicalMaxPlus{}).Star(nan)},
		{"MaxProduct", (semiring.MaxProduct{}).Star(nan)},
		{"SumProduct", (semiring.SumProduct{}).Star(nan)},
		{"Log", (semiring.Log{}).Star(nan)},
		{"LinearField", (semiring.LinearField{}).Star(nan)},
		{"Bottleneck", (semiring.Bottleneck{}).Star(nan)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "Bottleneck" {
				// Bottleneck.Star is unconditionally One() (+Inf), already infinite.
				require.True(t, math.IsInf(tc.got, 1), "%s.Star(NaN) returned %v, expected +Inf", tc.name, tc.got)
				return
			}
			require.True(t, math.IsInf(tc.got, 0) || math.IsNaN(tc.got),
				"%s.Star(NaN) returned %v, expected ±Inf divergence sentinel or NaN", tc.name, tc.got)
		})
	}
}

func TestExpectation_Star_MUST_diverge_on_negative_or_NaN_probability(t *testing.T) {
	rig := semiring.Expectation{}

	neg := rig.Star(semiring.ExpectationValue{Probability: -1.0, WeightedValue: 2.0})
	require.True(t, math.IsInf(neg.Probability, 1), "expected +Inf Probability for p=-1, got %v", neg.Probability)
	require.True(t, math.IsInf(neg.WeightedValue, 1), "expected +Inf WeightedValue for p=-1, got %v", neg.WeightedValue)

	nanOut := rig.Star(semiring.ExpectationValue{Probability: math.NaN(), WeightedValue: 1.0})
	require.True(t, math.IsInf(nanOut.Probability, 1), "expected +Inf Probability for p=NaN, got %v", nanOut.Probability)
	require.True(t, math.IsInf(nanOut.WeightedValue, 1), "expected +Inf WeightedValue for p=NaN, got %v", nanOut.WeightedValue)
}

func TestMultiplicativeFloatSemirings_Times_MUST_annihilate_zero_against_inf_and_propagate_NaN(t *testing.T) {
	nan := math.NaN()
	posInf := math.Inf(1)
	negInf := math.Inf(-1)

	t.Run("SumProduct", func(t *testing.T) {
		rig := semiring.SumProduct{}
		negZero := math.Copysign(0.0, -1.0)
		require.Equal(t, 0.0, rig.Times(0.0, posInf))
		require.Equal(t, 0.0, rig.Times(negZero, posInf))
		require.Equal(t, 0.0, rig.Times(posInf, 0.0))
		require.Equal(t, 0.0, rig.Times(0.0, negInf))
		require.True(t, math.IsNaN(rig.Times(0.0, nan)))
		require.True(t, math.IsNaN(rig.Times(negZero, nan)))
		require.True(t, math.IsNaN(rig.Times(nan, 0.0)))

		// Decoupled 2x2 Star2x2 where node 1 diverges MUST NOT poison healthy node 0.
		s00, s01, s10, s11 := semiring.Star2x2(rig, 0.2, 0.0, 0.0, 1.0)
		require.InDelta(t, 1.25, s00, 1e-12)
		require.Equal(t, 0.0, s01)
		require.Equal(t, 0.0, s10)
		require.True(t, math.IsInf(s11, 1))
	})

	t.Run("LinearField", func(t *testing.T) {
		rig := semiring.LinearField{}
		require.Equal(t, 0.0, rig.Times(0.0, posInf))
		require.Equal(t, 0.0, rig.Times(posInf, 0.0))
		require.Equal(t, 0.0, rig.Times(0.0, negInf))
		require.True(t, math.IsNaN(rig.Times(0.0, nan)))
		require.True(t, math.IsNaN(rig.Times(nan, 0.0)))
	})

	t.Run("MaxProduct", func(t *testing.T) {
		rig := semiring.MaxProduct{}
		require.Equal(t, 0.0, rig.Times(0.0, posInf))
		require.Equal(t, 0.0, rig.Times(posInf, 0.0))
		require.Equal(t, 0.0, rig.Times(0.0, negInf))
		require.True(t, math.IsNaN(rig.Times(0.0, nan)))
		require.True(t, math.IsNaN(rig.Times(nan, 0.0)))
	})

	t.Run("Expectation", func(t *testing.T) {
		rig := semiring.Expectation{}
		zero := rig.Zero()
		div := semiring.ExpectationValue{Probability: posInf, WeightedValue: posInf}
		require.Equal(t, zero, rig.Times(zero, div))
		require.Equal(t, zero, rig.Times(div, zero))

		// Zero probability times +Inf weighted value MUST annihilate cleanly to (0, 0).
		zeroInf := semiring.ExpectationValue{Probability: 0.0, WeightedValue: posInf}
		require.Equal(t, zero, rig.Times(zeroInf, zeroInf))

		// Positive probability times +Inf weighted value stays +Inf (not NaN).
		healthy := semiring.ExpectationValue{Probability: 0.5, WeightedValue: 1.0}
		got := rig.Times(healthy, zeroInf)
		require.Equal(t, 0.0, got.Probability)
		require.True(t, math.IsInf(got.WeightedValue, 1))

		// NaN MUST still propagate.
		gotNaN := rig.Times(zero, semiring.ExpectationValue{Probability: nan, WeightedValue: 0.0})
		require.True(t, math.IsNaN(gotNaN.Probability))
	})
}

func TestLexicographic_Plus_MUST_propagate_NaN_commutatively(t *testing.T) {
	rig := semiring.Lexicographic[float64, float64]{
		SemiringA: semiring.TropicalMinPlus{},
		SemiringB: semiring.TropicalMinPlus{},
	}
	nanTuple := semiring.Tuple[float64, float64]{First: math.NaN(), Second: 1.0}
	finiteTuple := semiring.Tuple[float64, float64]{First: 5.0, Second: 2.0}

	ab := rig.Plus(nanTuple, finiteTuple)
	ba := rig.Plus(finiteTuple, nanTuple)

	require.True(t, math.IsNaN(ab.First), "Plus(NaN, 5) must preserve NaN, got %+v", ab)
	require.True(t, math.IsNaN(ba.First), "Plus(5, NaN) must preserve NaN, got %+v", ba)
}

func TestTropicalAndLogSemirings_MUST_propagate_NaN_before_infinity_annihilation(t *testing.T) {
	nan := math.NaN()
	posInf := math.Inf(1)
	negInf := math.Inf(-1)

	t.Run("TropicalMinPlus", func(t *testing.T) {
		rig := semiring.TropicalMinPlus{}
		require.True(t, math.IsInf(rig.Times(posInf, negInf), 1))
		require.True(t, math.IsInf(rig.Times(negInf, posInf), 1))
		require.True(t, math.IsNaN(rig.Times(nan, posInf)))
		require.True(t, math.IsNaN(rig.Times(posInf, nan)))
	})

	t.Run("TropicalMaxPlus", func(t *testing.T) {
		rig := semiring.TropicalMaxPlus{}
		require.True(t, math.IsInf(rig.Times(negInf, posInf), -1))
		require.True(t, math.IsInf(rig.Times(posInf, negInf), -1))
		require.True(t, math.IsNaN(rig.Times(nan, negInf)))
		require.True(t, math.IsNaN(rig.Times(negInf, nan)))
	})

	t.Run("Log", func(t *testing.T) {
		rig := semiring.Log{}
		require.True(t, math.IsInf(rig.Times(negInf, posInf), -1))
		require.True(t, math.IsInf(rig.Times(posInf, negInf), -1))
		require.True(t, math.IsNaN(rig.Times(nan, negInf)))
		require.True(t, math.IsNaN(rig.Times(negInf, nan)))
		require.True(t, math.IsNaN(rig.Plus(nan, posInf)))
		require.True(t, math.IsNaN(rig.Plus(posInf, nan)))
	})

	t.Run("NewSecondOrderEdge", func(t *testing.T) {
		soNaN := semiring.NewSecondOrderEdge(0.0, nan, 1.0)
		require.True(t, math.IsNaN(soNaN.Probability()))
		soInf := semiring.NewSecondOrderEdge(0.0, posInf, negInf)
		require.Equal(t, 0.0, soInf.Probability())
		require.Equal(t, 0.0, soInf.WeightedCross())
	})
}
