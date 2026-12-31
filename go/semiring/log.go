package semiring

import "math"

// Log implements the Log-Semiring (ℝ ∪ {-∞}, logaddexp, +, -∞, 0.0).
// Used for numerically stable forward-backward marginalization and partition functions.
//   - Addition (⊕): ln(exp(a) + exp(b)) via shifted log1p
//   - Multiplication (⊗): a + b
//   - Additive Identity (0): -∞ (zero probability)
//   - Multiplicative Identity (1): 0.0 (probability 1.0)
type Log struct{}

// Plus combines log-space probabilities via logaddexp: ln(exp(a) + exp(b)).
// Shifts by the larger operand to avoid floating-point overflow and underflow,
// propagating NaN symmetrically.
func (s Log) Plus(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	if math.IsInf(a, 1) || math.IsInf(b, 1) {
		return math.Inf(1)
	}
	if math.IsInf(a, -1) {
		return b
	}
	if math.IsInf(b, -1) {
		return a
	}
	if a > b {
		return a + math.Log1p(math.Exp(b-a))
	}
	return b + math.Log1p(math.Exp(a-b))
}

// Times multiplies probabilities in log space via addition: a + b.
// Propagates NaN before zero annihilation (-∞ + x = -∞).
func (s Log) Times(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	if math.IsInf(a, -1) || math.IsInf(b, -1) {
		return math.Inf(-1)
	}
	return a + b
}

// Zero returns the additive identity (-∞), representing zero probability.
func (s Log) Zero() float64 {
	return math.Inf(-1)
}

// One returns the multiplicative identity (0.0), representing probability 1.0 (ln(1) = 0).
func (s Log) One() float64 {
	return 0.0
}

// Star computes the log-space geometric series closure: a* = -ln(1 - exp(a)).
//   - If a == -∞: returns 0.0 (ln(1) = 0).
//   - If a < 0.0: returns -ln(1 - exp(a)) using expm1 for precision near 0.
//   - If a >= 0.0: returns +∞ (divergent loop probability >= 1.0).
func (s Log) Star(a float64) float64 {
	if !(a < 0.0) {
		return math.Inf(1) // Divergent loop probability >= 1.0 or NaN
	}
	if math.IsInf(a, -1) {
		return 0.0
	}
	return -math.Log(-math.Expm1(a))
}
