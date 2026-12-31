package semiring

import "math"

// Bottleneck implements the Max-Min capacity semiring (ℝ⁺ ∪ {+∞}, max, min, 0, +∞).
// Used for maximum bandwidth routing, network flow capacity, and widest-path optimization.
//   - Addition (⊕): max(a, b) (Choose route with maximum bottleneck capacity)
//   - Multiplication (⊗): min(a, b) (Path bottleneck is constrained by its narrowest link)
//   - Additive Identity (0): 0.0 (No capacity / disconnected)
//   - Multiplicative Identity (1): +∞ (Unconstrained capacity)
type Bottleneck struct{}

// Plus selects the route offering maximum throughput capacity: max(a, b).
func (s Bottleneck) Plus(a, b float64) float64 {
	return math.Max(a, b)
}

// Times computes the bottleneck capacity along concatenated edges: min(a, b).
func (s Bottleneck) Times(a, b float64) float64 {
	return math.Min(a, b)
}

// Zero returns the additive identity (0.0).
func (s Bottleneck) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity (+∞).
func (s Bottleneck) One() float64 {
	return math.Inf(1)
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
// For Bottleneck:
//   - a* = +∞ for any a (repeating a bottleneck route zero times yields unconstrained identity +∞)
func (s Bottleneck) Star(a float64) float64 {
	return math.Inf(1)
}
