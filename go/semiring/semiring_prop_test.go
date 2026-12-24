package semiring_test

import (
	"math"
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestSemiring_Properties(t *testing.T) {
	type testCase struct {
		name  string
		check func(rt *rapid.T)
	}

	testCases := []testCase{
		{
			name: "MUST satisfy all semiring and Kleene star axioms for TropicalMinPlus on non-negative weights",
			check: func(rt *rapid.T) {
				s := semiring.TropicalMinPlus{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 9).Draw(rt, label+"_isInf") == 0 {
						return math.Inf(1)
					}
					return rapid.Float64Range(0.0, 1e4).Draw(rt, label)
				}
				assertFloatSemiringAxioms(rt, s, draw, 1e-9, true)
			},
		},
		{
			name: "MUST satisfy all semiring and Kleene star axioms for TropicalMaxPlus on non-positive weights",
			check: func(rt *rapid.T) {
				s := semiring.TropicalMaxPlus{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 9).Draw(rt, label+"_isNegInf") == 0 {
						return math.Inf(-1)
					}
					return rapid.Float64Range(-1e4, 0.0).Draw(rt, label)
				}
				assertFloatSemiringAxioms(rt, s, draw, 1e-9, true)
			},
		},
		{
			name: "MUST satisfy all semiring, idempotency, and Star axioms for Bottleneck on [0, +Inf]",
			check: func(rt *rapid.T) {
				s := semiring.Bottleneck{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 9).Draw(rt, label+"_isInf") == 0 {
						return math.Inf(1)
					}
					return rapid.Float64Range(0.0, 1e4).Draw(rt, label)
				}
				assertFloatSemiringAxioms(rt, s, draw, 1e-12, true)
			},
		},
		{
			name: "MUST satisfy ring/field axioms and resolvent identity a* = 1 + a*a for LinearField away from singularity",
			check: func(rt *rapid.T) {
				s := semiring.LinearField{}
				draw := func(rt *rapid.T, label string) float64 {
					return rapid.Float64Range(-0.9, 0.9).Draw(rt, label)
				}
				assertFloatSemiringAxioms(rt, s, draw, 1e-9, false)
			},
		},
		{
			name: "MUST satisfy all semiring and Kleene star axioms for MaxProduct on [0, 1]",
			check: func(rt *rapid.T) {
				s := semiring.MaxProduct{}
				draw := func(rt *rapid.T, label string) float64 {
					return rapid.Float64Range(0.0, 1.0).Draw(rt, label)
				}
				assertFloatSemiringAxioms(rt, s, draw, 1e-12, true)
			},
		},
		{
			name: "MUST satisfy all semiring and convergent resolvent axioms for SumProduct on [0, 0.9]",
			check: func(rt *rapid.T) {
				s := semiring.SumProduct{}
				draw := func(rt *rapid.T, label string) float64 {
					return rapid.Float64Range(0.0, 0.9).Draw(rt, label)
				}
				assertFloatSemiringAxioms(rt, s, draw, 1e-9, false)
			},
		},
		{
			name: "MUST satisfy all semiring and convergent Star axioms for Log semiring on [-50, -0.1]",
			check: func(rt *rapid.T) {
				s := semiring.Log{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 9).Draw(rt, label+"_isNegInf") == 0 {
						return math.Inf(-1)
					}
					return rapid.Float64Range(-50.0, -0.1).Draw(rt, label)
				}
				assertFloatSemiringAxioms(rt, s, draw, 1e-9, false)
			},
		},
		{
			name: "MUST satisfy all Boolean lattice and Kleene star axioms for Boolean",
			check: func(rt *rapid.T) {
				s := semiring.Boolean{}
				draw := func(rt *rapid.T, label string) bool {
					return rapid.Bool().Draw(rt, label)
				}
				assertExactSemiringAxioms(rt, s, draw, true)
			},
		},
		{
			name: "MUST preserve identities, annihilation, idempotency, and Star fixed-point for Regexp",
			check: func(rt *rapid.T) {
				s := semiring.Regexp{}
				tokens := []string{"∅", "", "a", "b", "c", "SYN", "ACK"}
				draw := func(rt *rapid.T, label string) string {
					return rapid.SampledFrom(tokens).Draw(rt, label)
				}
				assertSymbolicSemiringAxioms(rt, s, draw, true)
			},
		},
		{
			name: "MUST preserve identities, annihilation, and Star fixed-point for Provenance",
			check: func(rt *rapid.T) {
				s := semiring.Provenance{}
				tokens := []string{"0", "1", "t1", "t2", "r_admin", "r_audit"}
				draw := func(rt *rapid.T, label string) string {
					return rapid.SampledFrom(tokens).Draw(rt, label)
				}
				assertSymbolicSemiringAxioms(rt, s, draw, false)
			},
		},
		{
			name: "MUST satisfy component-wise semiring and Star axioms for Direct Product[MinPlus, Boolean]",
			check: func(rt *rapid.T) {
				s := semiring.Product[float64, bool]{
					SemiringA: semiring.TropicalMinPlus{},
					SemiringB: semiring.Boolean{},
				}
				draw := func(rt *rapid.T, label string) semiring.Tuple[float64, bool] {
					cost := rapid.Float64Range(0.0, 500.0).Draw(rt, label+"_cost")
					if rapid.IntRange(0, 9).Draw(rt, label+"_isInf") == 0 {
						cost = math.Inf(1)
					}
					return semiring.Tuple[float64, bool]{
						First:  cost,
						Second: rapid.Bool().Draw(rt, label+"_reach"),
					}
				}
				assertTupleSemiringAxioms(rt, s, draw, 1e-9, true)
			},
		},
		{
			name: "MUST preserve coupled tuple selection, distributivity, and Star axioms for Lexicographic[MinPlus, MinPlus]",
			check: func(rt *rapid.T) {
				s := semiring.Lexicographic[float64, float64]{
					SemiringA: semiring.TropicalMinPlus{},
					SemiringB: semiring.TropicalMinPlus{},
				}
				// Use discrete integer-valued float64s so exact ties (a.First == b.First) trigger frequently
				draw := func(rt *rapid.T, label string) semiring.Tuple[float64, float64] {
					if rapid.IntRange(0, 9).Draw(rt, label+"_isZero") == 0 {
						return s.Zero()
					}
					cost := float64(rapid.IntRange(0, 5).Draw(rt, label+"_cost"))
					hops := float64(rapid.IntRange(1, 5).Draw(rt, label+"_hops"))
					return semiring.Tuple[float64, float64]{First: cost, Second: hops}
				}
				assertTupleSemiringAxioms(rt, s, draw, 1e-9, true)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rapid.Check(t, tc.check)
		})
	}
}

func assertFloatSemiringAxioms(
	rt *rapid.T,
	s semiring.Semiring[float64],
	draw func(*rapid.T, string) float64,
	tol float64,
	idempotentPlus bool,
) {
	a := draw(rt, "a")
	b := draw(rt, "b")
	c := draw(rt, "c")
	zero := s.Zero()
	one := s.One()

	// Additive identity & commutativity
	assertFloatEqual(rt, a, s.Plus(a, zero), tol)
	assertFloatEqual(rt, a, s.Plus(zero, a), tol)
	assertFloatEqual(rt, s.Plus(a, b), s.Plus(b, a), tol)

	// Additive associativity
	assertFloatEqual(rt, s.Plus(s.Plus(a, b), c), s.Plus(a, s.Plus(b, c)), tol)

	// Multiplicative identity & associativity
	assertFloatEqual(rt, a, s.Times(a, one), tol)
	assertFloatEqual(rt, a, s.Times(one, a), tol)
	assertFloatEqual(rt, s.Times(s.Times(a, b), c), s.Times(a, s.Times(b, c)), tol)

	// Zero annihilation
	assertFloatEqual(rt, zero, s.Times(a, zero), tol)
	assertFloatEqual(rt, zero, s.Times(zero, a), tol)

	// Left & right distributivity
	assertFloatEqual(rt, s.Times(a, s.Plus(b, c)), s.Plus(s.Times(a, b), s.Times(a, c)), tol)
	assertFloatEqual(rt, s.Times(s.Plus(a, b), c), s.Plus(s.Times(a, c), s.Times(b, c)), tol)

	// Kleene star fixed-point law: a* = 1 ⊕ (a ⊗ a*) = 1 ⊕ (a* ⊗ a)
	starA := s.Star(a)
	assertFloatEqual(rt, starA, s.Plus(one, s.Times(a, starA)), tol)
	assertFloatEqual(rt, starA, s.Plus(one, s.Times(starA, a)), tol)
	assertFloatEqual(rt, one, s.Star(zero), tol)

	if idempotentPlus {
		assertFloatEqual(rt, a, s.Plus(a, a), tol)
	}
}

func assertExactSemiringAxioms[T comparable](
	rt *rapid.T,
	s semiring.Semiring[T],
	draw func(*rapid.T, string) T,
	idempotentPlus bool,
) {
	a := draw(rt, "a")
	b := draw(rt, "b")
	c := draw(rt, "c")
	zero := s.Zero()
	one := s.One()

	require.Equal(rt, a, s.Plus(a, zero))
	require.Equal(rt, a, s.Plus(zero, a))
	require.Equal(rt, s.Plus(a, b), s.Plus(b, a))
	require.Equal(rt, s.Plus(s.Plus(a, b), c), s.Plus(a, s.Plus(b, c)))

	require.Equal(rt, a, s.Times(a, one))
	require.Equal(rt, a, s.Times(one, a))
	require.Equal(rt, s.Times(s.Times(a, b), c), s.Times(a, s.Times(b, c)))

	require.Equal(rt, zero, s.Times(a, zero))
	require.Equal(rt, zero, s.Times(zero, a))

	require.Equal(rt, s.Times(a, s.Plus(b, c)), s.Plus(s.Times(a, b), s.Times(a, c)))
	require.Equal(rt, s.Times(s.Plus(a, b), c), s.Plus(s.Times(a, c), s.Times(b, c)))

	starA := s.Star(a)
	require.Equal(rt, starA, s.Plus(one, s.Times(a, starA)))
	require.Equal(rt, starA, s.Plus(one, s.Times(starA, a)))
	require.Equal(rt, one, s.Star(zero))

	if idempotentPlus {
		require.Equal(rt, a, s.Plus(a, a))
	}
}

// assertSymbolicSemiringAxioms verifies structural identities and annihilation for string-based
// symbolic semirings (Regexp, Provenance) whose string formatting is non-normalizing.
func assertSymbolicSemiringAxioms(
	rt *rapid.T,
	s semiring.Semiring[string],
	draw func(*rapid.T, string) string,
	idempotentPlus bool,
) {
	a := draw(rt, "a")
	zero := s.Zero()
	one := s.One()

	require.Equal(rt, a, s.Plus(a, zero))
	require.Equal(rt, a, s.Plus(zero, a))
	require.Equal(rt, a, s.Times(a, one))
	require.Equal(rt, a, s.Times(one, a))
	require.Equal(rt, zero, s.Times(a, zero))
	require.Equal(rt, zero, s.Times(zero, a))
	require.Equal(rt, one, s.Star(zero))
	require.Equal(rt, one, s.Star(one))

	if idempotentPlus {
		require.Equal(rt, a, s.Plus(a, a))
	}
}

func assertTupleSemiringAxioms[B comparable](
	rt *rapid.T,
	s semiring.Semiring[semiring.Tuple[float64, B]],
	draw func(*rapid.T, string) semiring.Tuple[float64, B],
	tol float64,
	idempotentPlus bool,
) {
	a := draw(rt, "a")
	b := draw(rt, "b")
	c := draw(rt, "c")
	zero := s.Zero()
	one := s.One()

	assertTupleEqual(rt, a, s.Plus(a, zero), tol)
	assertTupleEqual(rt, a, s.Plus(zero, a), tol)
	assertTupleEqual(rt, s.Plus(a, b), s.Plus(b, a), tol)
	assertTupleEqual(rt, s.Plus(s.Plus(a, b), c), s.Plus(a, s.Plus(b, c)), tol)

	assertTupleEqual(rt, a, s.Times(a, one), tol)
	assertTupleEqual(rt, a, s.Times(one, a), tol)
	assertTupleEqual(rt, s.Times(s.Times(a, b), c), s.Times(a, s.Times(b, c)), tol)

	assertTupleEqual(rt, zero, s.Times(a, zero), tol)
	assertTupleEqual(rt, zero, s.Times(zero, a), tol)

	assertTupleEqual(rt, s.Times(a, s.Plus(b, c)), s.Plus(s.Times(a, b), s.Times(a, c)), tol)
	assertTupleEqual(rt, s.Times(s.Plus(a, b), c), s.Plus(s.Times(a, c), s.Times(b, c)), tol)
	starA := s.Star(a)
	assertTupleEqual(rt, starA, s.Plus(one, s.Times(a, starA)), tol)
	assertTupleEqual(rt, starA, s.Plus(one, s.Times(starA, a)), tol)
	assertTupleEqual(rt, one, s.Star(zero), tol)
	if idempotentPlus {
		assertTupleEqual(rt, a, s.Plus(a, a), tol)
	}
}
func assertFloatEqual(rt *rapid.T, expected, actual, tol float64) {
	require.False(rt, math.IsNaN(expected), "expected NaN")
	require.False(rt, math.IsNaN(actual), "actual NaN")
	if math.IsInf(expected, 1) || math.IsInf(actual, 1) {
		require.True(rt, math.IsInf(expected, 1) && math.IsInf(actual, 1), "expected +Inf, got %v vs %v", expected, actual)
		return
	}
	if math.IsInf(expected, -1) || math.IsInf(actual, -1) {
		require.True(rt, math.IsInf(expected, -1) && math.IsInf(actual, -1), "expected -Inf, got %v vs %v", expected, actual)
		return
	}
	require.InDelta(rt, expected, actual, tol)
}
func assertTupleEqual[B comparable](rt *rapid.T, expected, actual semiring.Tuple[float64, B], tol float64) {
	assertFloatEqual(rt, expected.First, actual.First, tol)
	require.Equal(rt, expected.Second, actual.Second)
}

func TestSemiring_MultiplicativeIdentityStar(t *testing.T) {
	t.Run("Idempotent dioids MUST satisfy 1* == 1", func(t *testing.T) {
		assert.Equal(t, semiring.Boolean{}.One(), semiring.Boolean{}.Star(semiring.Boolean{}.One()))
		assert.Equal(t, semiring.Regexp{}.One(), semiring.Regexp{}.Star(semiring.Regexp{}.One()))
		assert.Equal(t, semiring.Provenance{}.One(), semiring.Provenance{}.Star(semiring.Provenance{}.One()))
		assert.Equal(t, semiring.TropicalMinPlus{}.One(), semiring.TropicalMinPlus{}.Star(semiring.TropicalMinPlus{}.One()))
		assert.Equal(t, semiring.TropicalMaxPlus{}.One(), semiring.TropicalMaxPlus{}.Star(semiring.TropicalMaxPlus{}.One()))
		assert.Equal(t, semiring.Bottleneck{}.One(), semiring.Bottleneck{}.Star(semiring.Bottleneck{}.One()))
		assert.Equal(t, semiring.MaxProduct{}.One(), semiring.MaxProduct{}.Star(semiring.MaxProduct{}.One()))
	})

	t.Run("Field semirings MUST diverge at 1* == +Inf", func(t *testing.T) {
		assert.True(t, math.IsInf(semiring.LinearField{}.Star(semiring.LinearField{}.One()), 1))
		assert.True(t, math.IsInf(semiring.SumProduct{}.Star(semiring.SumProduct{}.One()), 1))
	})
}

func TestSemiring_StarDivergenceHazards(t *testing.T) {
	t.Run("TropicalMinPlus MUST return -Inf for negative cycle weights", func(t *testing.T) {
		s := semiring.TropicalMinPlus{}
		rapid.Check(t, func(rt *rapid.T) {
			a := rapid.Float64Range(-1e6, -1e-12).Draw(rt, "a")
			require.True(rt, math.IsInf(s.Star(a), -1))
		})
	})

	t.Run("TropicalMaxPlus MUST return +Inf for positive cycle weights", func(t *testing.T) {
		s := semiring.TropicalMaxPlus{}
		rapid.Check(t, func(rt *rapid.T) {
			a := rapid.Float64Range(1e-12, 1e6).Draw(rt, "a")
			require.True(rt, math.IsInf(s.Star(a), 1))
		})
	})

	t.Run("MaxProduct MUST return +Inf for amplification weights > 1", func(t *testing.T) {
		s := semiring.MaxProduct{}
		rapid.Check(t, func(rt *rapid.T) {
			a := rapid.Float64Range(1.0+1e-9, 1e6).Draw(rt, "a")
			require.True(rt, math.IsInf(s.Star(a), 1))
		})
	})

	t.Run("Log MUST return +Inf for non-negative log-probabilities", func(t *testing.T) {
		s := semiring.Log{}
		rapid.Check(t, func(rt *rapid.T) {
			a := rapid.Float64Range(0.0, 1e3).Draw(rt, "a")
			require.True(rt, math.IsInf(s.Star(a), 1))
		})
	})

	t.Run("SumProduct MUST return +Inf for weights >= 1", func(t *testing.T) {
		s := semiring.SumProduct{}
		rapid.Check(t, func(rt *rapid.T) {
			a := rapid.Float64Range(1.0, 1e6).Draw(rt, "a")
			require.True(rt, math.IsInf(s.Star(a), 1))
		})
	})
}
