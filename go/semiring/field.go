package semiring

import "math"

// LinearField implements the standard Field semiring over (ℝ, +, ×, 0, 1).
// Used for equilibrium linear systems, graph Laplacian Kron reduction, and standard Schur complements.
//   - Addition (⊕): a + b
//   - Multiplication (⊗): a * b
//   - Additive Identity (0): 0.0
//   - Multiplicative Identity (1): 1.0
type LinearField struct{}

// Plus defines standard scalar addition: a + b.
func (s LinearField) Plus(a, b float64) float64 {
	return a + b
}

// Times defines standard scalar multiplication: a * b.
// Preserves zero annihilation against ±Inf (0 * ±Inf = 0) while propagating NaN.
func (s LinearField) Times(a, b float64) float64 {
	return mulZeroAnnihilates(a, b)
}

// Zero returns the additive identity (0.0).
func (s LinearField) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity (1.0).
func (s LinearField) One() float64 {
	return 1.0
}

// Star computes the fundamental form / Neumann series closure: a* = ∑_{k=0}^∞ a^k = 1 / (1 - a).
// For Linear Field:
//   - If a != 1.0: a* = 1 / (1 - a) (resolvent of scalar transition a)
//   - If a == 1.0: +∞ (singular system / non-invertible boundary)
func (s LinearField) Star(a float64) float64 {
	denom := 1.0 - a
	if math.Abs(denom) < 1e-15 {
		return math.Inf(1) // Singularity / zero denominator
	}
	return 1.0 / denom
}
