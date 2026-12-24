package semiring_test

import (
	"testing"

	"github.com/stephen-mcelhose/distributed-graph-solvers/go/semiring"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestMatrixElimination_Properties(t *testing.T) {
	type testCase struct {
		name  string
		check func(rt *rapid.T)
	}

	testCases := []testCase{
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for TropicalMinPlus",
			check: func(rt *rapid.T) {
				s := semiring.TropicalMinPlus{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_inf") == 0 {
						return s.Zero()
					}
					return rapid.Float64Range(1.0, 50.0).Draw(rt, label)
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for Log semiring",
			check: func(rt *rapid.T) {
				s := semiring.Log{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					// Keep log-probabilities sufficiently negative so sub-stochastic cycles converge
					return rapid.Float64Range(-10.0, -1.5).Draw(rt, label)
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for Bottleneck",
			check: func(rt *rapid.T) {
				s := semiring.Bottleneck{}
				draw := func(rt *rapid.T, label string) float64 {
					return rapid.Float64Range(0.0, 100.0).Draw(rt, label)
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-12)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for Boolean",
			check: func(rt *rapid.T) {
				s := semiring.Boolean{}
				draw := func(rt *rapid.T, label string) bool {
					return rapid.Bool().Draw(rt, label)
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b bool) {
					require.Equal(rt, a, b)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for Lexicographic[MinPlus, MinPlus]",
			check: func(rt *rapid.T) {
				s := semiring.Lexicographic[float64, float64]{
					SemiringA: semiring.TropicalMinPlus{},
					SemiringB: semiring.TropicalMinPlus{},
				}
				draw := func(rt *rapid.T, label string) semiring.Tuple[float64, float64] {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					return semiring.Tuple[float64, float64]{
						First:  float64(rapid.IntRange(1, 10).Draw(rt, label+"_cost")),
						Second: 1.0,
					}
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b semiring.Tuple[float64, float64]) {
					assertTupleEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 Neumann resolvent boundary operator regardless of internal elimination order for LinearField",
			check: func(rt *rapid.T) {
				s := semiring.LinearField{}
				m := drawSubStochasticSignedMatrix4x4(rt, 0.75)
				assertMatrixEliminationOrderInvariance(rt, s, m, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 expected visit count boundary operator regardless of internal elimination order for SumProduct",
			check: func(rt *rapid.T) {
				s := semiring.SumProduct{}
				m := drawSubStochasticNonNegativeMatrix4x4(rt, 0.80)
				assertMatrixEliminationOrderInvariance(rt, s, m, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for TropicalMaxPlus",
			check: func(rt *rapid.T) {
				s := semiring.TropicalMaxPlus{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_inf") == 0 {
						return s.Zero()
					}
					return rapid.Float64Range(-50.0, 0.0).Draw(rt, label)
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-9)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for MaxProduct",
			check: func(rt *rapid.T) {
				s := semiring.MaxProduct{}
				draw := func(rt *rapid.T, label string) float64 {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					return rapid.Float64Range(0.0, 1.0).Draw(rt, label)
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b float64) {
					assertFloatEqual(rt, a, b, 1e-12)
				})
			},
		},
		{
			name: "MUST produce identical 2x2 boundary operator regardless of internal elimination order for Product[MinPlus, Boolean]",
			check: func(rt *rapid.T) {
				s := semiring.Product[float64, bool]{
					SemiringA: semiring.TropicalMinPlus{},
					SemiringB: semiring.Boolean{},
				}
				draw := func(rt *rapid.T, label string) semiring.Tuple[float64, bool] {
					if rapid.IntRange(0, 4).Draw(rt, label+"_zero") == 0 {
						return s.Zero()
					}
					return semiring.Tuple[float64, bool]{
						First:  rapid.Float64Range(1.0, 50.0).Draw(rt, label+"_cost"),
						Second: rapid.Bool().Draw(rt, label+"_reach"),
					}
				}
				assertEliminationOrderInvariance(rt, s, draw, func(a, b semiring.Tuple[float64, bool]) {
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

// assertEliminationOrderInvariance builds a 4-node graph (2 boundary nodes {0, 1},
// 2 internal nodes {2, 3}) and verifies that eliminating 2 then 3 yields the exact
// same reduced 2x2 boundary matrix as eliminating 3 then 2.
func assertEliminationOrderInvariance[T any](
	rt *rapid.T,
	s semiring.Semiring[T],
	draw func(*rapid.T, string) T,
	assertEq func(expected, actual T),
) {
	var m [4][4]T
	for i := range 4 {
		for j := range 4 {
			m[i][j] = draw(rt, "edge")
		}
	}

	// Order 1: Eliminate node 2, then node 3 -> remaining boundary {0, 1}
	m2 := eliminateNode(s, m, 2)
	b23 := eliminateNode(s, m2, 3)

	// Order 2: Eliminate node 3, then node 2 -> remaining boundary {0, 1}
	m3 := eliminateNode(s, m, 3)
	b32 := eliminateNode(s, m3, 2)

	for _, i := range []int{0, 1} {
		for _, j := range []int{0, 1} {
			assertEq(b23[i][j], b32[i][j])
		}
	}
}

// eliminateNode performs a single scalar Schur-complement / Kleene elimination step:
// M'[i][j] = M[i][j] ⊕ (M[i][k] ⊗ (M[k][k])* ⊗ M[k][j]).
func eliminateNode[T any](s semiring.Semiring[T], m [4][4]T, k int) [4][4]T {
	next := m
	dStar := s.Star(m[k][k])
	for i := range 4 {
		if i == k {
			continue
		}
		ikStar := s.Times(m[i][k], dStar)
		for j := range 4 {
			if j == k {
				continue
			}
			viaK := s.Times(ikStar, m[k][j])
			next[i][j] = s.Plus(m[i][j], viaK)
		}
	}
	return next
}

// drawSubStochasticNonNegativeMatrix4x4 generates a 4x4 matrix M >= 0 with strict
// row-sum bound maxRowSum < 1.0, guaranteeing convergent Neumann series M* = (I - M)^(-1)
// across all pivot elimination orders in SumProduct.
func drawSubStochasticNonNegativeMatrix4x4(rt *rapid.T, maxRowSum float64) [4][4]float64 {
	var m [4][4]float64
	for i := range 4 {
		targetSum := rapid.Float64Range(0.1, maxRowSum).Draw(rt, "rowSum")
		var raw [4]float64
		var total float64
		for j := range 4 {
			if rapid.IntRange(0, 3).Draw(rt, "sparseZero") == 0 {
				continue
			}
			raw[j] = rapid.Float64Range(0.05, 1.0).Draw(rt, "rawEntry")
			total += raw[j]
		}
		if total == 0 {
			continue
		}
		scale := targetSum / total
		for j := range 4 {
			m[i][j] = raw[j] * scale
		}
	}
	return m
}

// drawSubStochasticSignedMatrix4x4 generates a 4x4 real matrix M with strict infinity-norm
// ||M||_inf <= maxRowAbsSum < 1.0 (equivalent to shifting a strictly diagonally dominant
// matrix via M = I - D^(-1)A), ensuring non-singular pivots in LinearField.
func drawSubStochasticSignedMatrix4x4(rt *rapid.T, maxRowAbsSum float64) [4][4]float64 {
	m := drawSubStochasticNonNegativeMatrix4x4(rt, maxRowAbsSum)
	for i := range 4 {
		for j := range 4 {
			if m[i][j] != 0 && rapid.Bool().Draw(rt, "negSign") {
				m[i][j] = -m[i][j]
			}
		}
	}
	return m
}

// assertMatrixEliminationOrderInvariance verifies that eliminating internal node 2 then 3
// yields the exact same 2x2 boundary operator on {0, 1} as eliminating 3 then 2.
func assertMatrixEliminationOrderInvariance[T any](
	rt *rapid.T,
	s semiring.Semiring[T],
	m [4][4]T,
	assertEq func(expected, actual T),
) {
	b23 := eliminateNode(s, eliminateNode(s, m, 2), 3)
	b32 := eliminateNode(s, eliminateNode(s, m, 3), 2)

	for _, i := range []int{0, 1} {
		for _, j := range []int{0, 1} {
			assertEq(b23[i][j], b32[i][j])
		}
	}
}
