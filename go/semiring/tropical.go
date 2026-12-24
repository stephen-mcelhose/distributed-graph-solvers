package semiring

import "math"

// TropicalMinPlus implements the Min-Plus semiring (ℝ ∪ {+∞}, min, +, +∞, 0).
//   - Addition (⊕): min(a, b)
//   - Multiplication (⊗): a + b
//   - Additive Identity (0): +∞
//   - Multiplicative Identity (1): 0
type TropicalMinPlus struct{}

// Plus defines path optimization: min(a, b).
func (s TropicalMinPlus) Plus(a, b float64) float64 {
	return math.Min(a, b)
}

// Times defines path accumulation: a + b.
func (s TropicalMinPlus) Times(a, b float64) float64 {
	// Handle boundary (+∞ + x = +∞) to avoid NaN propagation
	if math.IsInf(a, 1) || math.IsInf(b, 1) {
		return math.Inf(1)
	}
	return a + b
}

// Zero returns the additive identity (+∞).
func (s TropicalMinPlus) Zero() float64 {
	return math.Inf(1)
}

// One returns the multiplicative identity (0.0).
func (s TropicalMinPlus) One() float64 {
	return 0.0
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
// For Min-Plus:
//   - If a >= 0: a* = 0 (taking 0 steps yields cost 0, taking k steps yields k*a >= 0)
//   - If a < 0: a* = -∞ (negative weight cycle)
func (s TropicalMinPlus) Star(a float64) float64 {
	if a < 0 {
		return math.Inf(-1) // Unbounded negative cycle
	}
	return 0.0 // Identity element 1
}

// Star2x2 computes the exact closed-form 2x2 Kleene closure matrix D* over Min-Plus.
func (s TropicalMinPlus) Star2x2(d00, d01, d10, d11 float64) (s00, s01, s10, s11 float64, ok bool) {
	// 1. Pivot closures for diagonal entries
	star11 := s.Star(d11)
	if math.IsInf(star11, -1) {
		return 0, 0, 0, 0, false // Negative cycle detected
	}

	// s00 = (d00 ⊕ (d01 ⊗ star11 ⊗ d10))*
	loop00 := s.Plus(d00, s.Times(d01, s.Times(star11, d10)))
	s00 = s.Star(loop00)
	if math.IsInf(s00, -1) {
		return 0, 0, 0, 0, false // Negative cycle detected
	}

	// 2. Off-diagonal paths
	s01 = s.Times(s00, s.Times(d01, star11))
	s10 = s.Times(star11, s.Times(d10, s00))

	// s11 = (d11 ⊕ (d10 ⊗ s00 ⊗ d01))*
	loop11 := s.Plus(d11, s.Times(d10, s.Times(s00, d01)))
	s11 = s.Star(loop11)
	if math.IsInf(s11, -1) {
		return 0, 0, 0, 0, false
	}

	return s00, s01, s10, s11, true
}

// TropicalMaxPlus implements the Max-Plus semiring (ℝ ∪ {-∞}, max, +, -∞, 0).
// Used for morphological signal/image processing (dilations/erosions), job scheduling, and critical path analysis.
//   - Addition (⊕): max(a, b)
//   - Multiplication (⊗): a + b
//   - Additive Identity (0): -∞
//   - Multiplicative Identity (1): 0.0
type TropicalMaxPlus struct{}

// Plus defines path optimization / maximum weight selection: max(a, b).
func (s TropicalMaxPlus) Plus(a, b float64) float64 {
	return math.Max(a, b)
}

// Times defines path weight accumulation: a + b.
func (s TropicalMaxPlus) Times(a, b float64) float64 {
	// Handle boundary (-∞ + x = -∞) to prevent NaN propagation
	if math.IsInf(a, -1) || math.IsInf(b, -1) {
		return math.Inf(-1)
	}
	return a + b
}

// Zero returns the additive identity (-∞).
func (s TropicalMaxPlus) Zero() float64 {
	return math.Inf(-1)
}

// One returns the multiplicative identity (0.0).
func (s TropicalMaxPlus) One() float64 {
	return 0.0
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
// For Max-Plus:
//   - If a <= 0: a* = 0.0 (0 steps gives cost 0, taking k steps gives k*a <= 0)
//   - If a > 0: a* = +∞ (unbounded positive weight cycle)
func (s TropicalMaxPlus) Star(a float64) float64 {
	if a > 0 {
		return math.Inf(1) // Unbounded positive cycle
	}
	return 0.0 // Identity element 1
}
