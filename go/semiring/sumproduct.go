package semiring

import "math"

// SumProduct implements the Sum-Product semiring ([0, 1], +, ×, 0.0, 1.0).
// Used for variable elimination, belief propagation, and marginal likelihood summation in factor graphs.
//   - Addition (⊕): a + b (Sum marginal probabilities across alternative state branches)
//   - Multiplication (⊗): a * b (Multiply joint factor potentials)
//   - Additive Identity (0): 0.0 (Zero probability mass)
//   - Multiplicative Identity (1): 1.0 (Unit potential multiplier)
type SumProduct struct{}

// Plus sums marginal likelihood masses across alternative execution branches: a + b.
func (s SumProduct) Plus(a, b float64) float64 {
	return a + b
}

// Times multiplies joint factor potentials along connected factor graph edges: a * b.
// Preserves zero annihilation against ±Inf (0 * ±Inf = 0) while propagating NaN.
func (s SumProduct) Times(a, b float64) float64 {
	return mulZeroAnnihilates(a, b)
}

func mulZeroAnnihilates(a, b float64) float64 {
	if (a == 0.0 && b == b) || (b == 0.0 && a == a) {
		return 0.0
	}
	return a * b
}

// Zero returns the additive identity element (0.0), representing zero probability mass.
func (s SumProduct) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity element (1.0), representing unit factor potential.
func (s SumProduct) One() float64 {
	return 1.0
}

// Star computes the absorbing probability resolvent: a* = ∑_{k=0}^∞ a^k = 1 / (1 - a).
//   - If a < 1.0: returns 1 / (1 - a)
//   - If a >= 1.0: returns +∞ (divergent probability accumulation)
func (s SumProduct) Star(a float64) float64 {
	if !(0.0 <= a && a < 1.0) {
		return math.Inf(1) // Divergent accumulation or NaN
	}
	return 1.0 / (1.0 - a)
}
