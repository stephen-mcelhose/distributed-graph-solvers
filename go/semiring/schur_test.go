package semiring_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestStar2x2_Properties(t *testing.T) {
	type testCase struct {
		name  string
		check func(rt *rapid.T)
	}

	testCases := []testCase{
		{
			name: "MUST satisfy left and right Kleene fixed-point identities for LinearField",
			check: func(rt *rapid.T) {
				s := semiring.LinearField{}
				m := drawSubStochasticSignedMatrix4x4(rt, 0.75)
				d := [2][2]float64{{m[0][0], m[0][1]}, {m[1][0], m[1][1]}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for SumProduct",
			check: func(rt *rapid.T) {
				s := semiring.SumProduct{}
				m := drawSubStochasticNonNegativeMatrix4x4(rt, 0.75)
				d := [2][2]float64{{m[0][0], m[0][1]}, {m[1][0], m[1][1]}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for TropicalMinPlus",
			check: func(rt *rapid.T) {
				s := semiring.TropicalMinPlus{}
				draw := func(label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_inf") == 0 {
						return s.Zero()
					}
					return rapid.Float64Range(0.0, 50.0).Draw(rt, label)
				}
				d := [2][2]float64{{draw("d00"), draw("d01")}, {draw("d10"), draw("d11")}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-12)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for Boolean",
			check: func(rt *rapid.T) {
				s := semiring.Boolean{}
				d := [2][2]bool{
					{rapid.Bool().Draw(rt, "d00"), rapid.Bool().Draw(rt, "d01")},
					{rapid.Bool().Draw(rt, "d10"), rapid.Bool().Draw(rt, "d11")},
				}
				assertStar2x2FixedPoint(rt, s, d, func(a, b bool) {
					require.Equal(rt, a, b)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for Bottleneck",
			check: func(rt *rapid.T) {
				s := semiring.Bottleneck{}
				d := [2][2]float64{
					{rapid.Float64Range(0.0, 100.0).Draw(rt, "d00"), rapid.Float64Range(0.0, 100.0).Draw(rt, "d01")},
					{rapid.Float64Range(0.0, 100.0).Draw(rt, "d10"), rapid.Float64Range(0.0, 100.0).Draw(rt, "d11")},
				}
				assertStar2x2FixedPoint(rt, s, d, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-12)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for TropicalMaxPlus",
			check: func(rt *rapid.T) {
				s := semiring.TropicalMaxPlus{}
				draw := func(label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_inf") == 0 {
						return s.Zero()
					}
					return rapid.Float64Range(-50.0, 0.0).Draw(rt, label)
				}
				d := [2][2]float64{{draw("d00"), draw("d01")}, {draw("d10"), draw("d11")}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-12)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for MaxProduct",
			check: func(rt *rapid.T) {
				s := semiring.MaxProduct{}
				draw := func(label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					return rapid.Float64Range(0.0, 1.0).Draw(rt, label)
				}
				d := [2][2]float64{{draw("d00"), draw("d01")}, {draw("d10"), draw("d11")}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-12)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for Log",
			check: func(rt *rapid.T) {
				s := semiring.Log{}
				draw := func(label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					return rapid.Float64Range(-10.0, -1.5).Draw(rt, label)
				}
				d := [2][2]float64{{draw("d00"), draw("d01")}, {draw("d10"), draw("d11")}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for Product[MinPlus, Boolean]",
			check: func(rt *rapid.T) {
				s := semiring.Product[float64, bool]{
					SemiringA: semiring.TropicalMinPlus{},
					SemiringB: semiring.Boolean{},
				}
				draw := func(label string) semiring.Tuple[float64, bool] {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					return semiring.Tuple[float64, bool]{
						First:  rapid.Float64Range(0.0, 50.0).Draw(rt, label+"_cost"),
						Second: rapid.Bool().Draw(rt, label+"_reach"),
					}
				}
				d := [2][2]semiring.Tuple[float64, bool]{{draw("d00"), draw("d01")}, {draw("d10"), draw("d11")}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b semiring.Tuple[float64, bool]) {
					assertTupleEqual(rt, a, b, 1e-12)
				})
			},
		},
		{
			name: "MUST satisfy the Kleene fixed-point identity D* = I ⊕ (D ⊗ D*) for Lexicographic[MinPlus, MinPlus]",
			check: func(rt *rapid.T) {
				s := semiring.Lexicographic[float64, float64]{
					SemiringA: semiring.TropicalMinPlus{},
					SemiringB: semiring.TropicalMinPlus{},
				}
				draw := func(label string) semiring.Tuple[float64, float64] {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					return semiring.Tuple[float64, float64]{
						First:  float64(rapid.IntRange(1, 10).Draw(rt, label+"_cost")),
						Second: 1.0,
					}
				}
				d := [2][2]semiring.Tuple[float64, float64]{{draw("d00"), draw("d01")}, {draw("d10"), draw("d11")}}
				assertStar2x2FixedPoint(rt, s, d, func(a, b semiring.Tuple[float64, float64]) {
					assertTupleEqual(rt, a, b, 1e-9)
				})
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rapid.Check(t, tc.check)
		})
	}
}

func assertStar2x2FixedPoint[T any](
	rt *rapid.T,
	s semiring.Semiring[T],
	d [2][2]T,
	assertEq func(expected, actual T),
) {
	s00, s01, s10, s11 := semiring.Star2x2(s, d[0][0], d[0][1], d[1][0], d[1][1])
	star := [2][2]T{{s00, s01}, {s10, s11}}
	one, zero := s.One(), s.Zero()
	id := [2][2]T{{one, zero}, {zero, one}}

	for i := range 2 {
		for j := range 2 {
			leftProd := s.Plus(s.Times(d[i][0], star[0][j]), s.Times(d[i][1], star[1][j]))
			assertEq(star[i][j], s.Plus(id[i][j], leftProd))

			rightProd := s.Plus(s.Times(star[i][0], d[0][j]), s.Times(star[i][1], d[1][j]))
			assertEq(star[i][j], s.Plus(id[i][j], rightProd))
		}
	}
}

func TestStar2x2_matchesTropicalMinPlusHelper(t *testing.T) {
	s := semiring.TropicalMinPlus{}
	rapid.Check(t, func(rt *rapid.T) {
		draw := func(label string) float64 {
			if rapid.IntRange(0, 4).Draw(rt, label+"_inf") == 0 {
				return s.Zero()
			}
			return rapid.Float64Range(0.0, 50.0).Draw(rt, label)
		}
		d00, d01, d10, d11 := draw("d00"), draw("d01"), draw("d10"), draw("d11")
		s00, s01, s10, s11 := semiring.Star2x2(s, d00, d01, d10, d11)

		e00, e01, e10, e11, ok := s.Star2x2(d00, d01, d10, d11)
		require.True(rt, ok)
		assertFloatEqual(rt, e00, s00, 1e-12)
		assertFloatEqual(rt, e01, s01, 1e-12)
		assertFloatEqual(rt, e10, s10, 1e-12)
		assertFloatEqual(rt, e11, s11, 1e-12)
	})
}

func TestStar2x2_matchesSequentialBlockElimination(t *testing.T) {
	s := semiring.SumProduct{}
	rapid.Check(t, func(rt *rapid.T) {
		m := drawSubStochasticNonNegativeMatrix4x4(rt, 0.75)

		seq := eliminateNode(s, eliminateNode(s, m, 2), 3)
		s00, s01, s10, s11 := semiring.Star2x2(s, m[2][2], m[2][3], m[3][2], m[3][3])

		for _, i := range []int{0, 1} {
			for _, j := range []int{0, 1} {
				b0, b1 := m[i][2], m[i][3]
				c0, c1 := m[2][j], m[3][j]
				u0 := s.Plus(s.Times(b0, s00), s.Times(b1, s10))
				u1 := s.Plus(s.Times(b0, s01), s.Times(b1, s11))
				got := s.Plus(m[i][j], s.Plus(s.Times(u0, c0), s.Times(u1, c1)))
				assertFloatEqual(rt, seq[i][j], got, 1e-9)
			}
		}
	})
}
