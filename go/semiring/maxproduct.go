package semiring

import "math"

// MaxProduct implements the Max-Product semiring ([0, 1], max, ×, 0.0, 1.0).
// Used for Viterbi Maximum A Posteriori (MAP) path likelihood decoding and most reliable route search.
//   - Addition (⊕): max(a, b) (Select path with highest cumulative probability)
//   - Multiplication (⊗): a * b (Chain independent state transition probabilities)
//   - Additive Identity (0): 0.0 (Zero probability / impossible transition)
//   - Multiplicative Identity (1): 1.0 (Certain transition / identity state)
type MaxProduct struct{}

// Plus selects the path with the higher probability score: max(a, b).
func (s MaxProduct) Plus(a, b float64) float64 {
	return math.Max(a, b)
}

// Times chains sequential likelihoods together: a * b.
// Preserves zero annihilation against ±Inf (0 * ±Inf = 0) while propagating NaN.
func (s MaxProduct) Times(a, b float64) float64 {
	return mulZeroAnnihilates(a, b)
}

// Zero returns the additive identity (0.0).
func (s MaxProduct) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity (1.0).
func (s MaxProduct) One() float64 {
	return 1.0
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
// For Max-Product:
//   - If a <= 1.0: a* = 1.0 (taking 0 steps yields probability 1.0, taking k steps yields a^k <= 1.0)
//   - If a > 1.0: +∞ (invalid probability amplification hazard)
func (s MaxProduct) Star(a float64) float64 {
	if !(0.0 <= a && a <= 1.0) {
		return math.Inf(1) // Out-of-domain probability amplification hazard or NaN
	}
	return 1.0
}
