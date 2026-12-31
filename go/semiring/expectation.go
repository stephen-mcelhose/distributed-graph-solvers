package semiring

import "math"

// ExpectationValue represents a first-order expectation pair in R>=0 x R
// (Eisner 2002; Li & Eisner, EMNLP 2009), where:
//   - Probability is the accumulated path probability / weight (>= 0), and
//   - WeightedValue is the probability-weighted expectation accumulator (initialized
//     on an edge with transition probability p and step value v as p * v).
//
// ExpectationValue is comparable, so it works directly with go/reducer/compose.go
// lifting helpers and ReduceSemiringAcrossSubdomains.
type ExpectationValue struct {
	Probability   float64
	WeightedValue float64
}

// NewExpectationEdge constructs an edge weight (probability, probability * stepValue)
// from a transition probability and per-edge cost, latency, reward, or dwell time.
func NewExpectationEdge(probability, stepValue float64) ExpectationValue {
	return ExpectationValue{
		Probability:   probability,
		WeightedValue: probability * stepValue,
	}
}

// ConditionalMean returns WeightedValue / Probability when Probability > 0 (and 0.0
// when Probability == 0), recovering the conditional expected path value E[value | path].
func (e ExpectationValue) ConditionalMean() float64 {
	if e.Probability == 0.0 {
		return 0.0
	}
	return e.WeightedValue / e.Probability
}

// Expectation implements the first-order Expectation (dual-number) star-semiring
// over (R>=0 x R, +, *, (0, 0), (1, 0)):
//   - Addition (⊕): (p1 + p2, v1 + v2)
//   - Multiplication (⊗): (p1 * p2, p1 * v2 + p2 * v1) (Leibniz product rule)
//   - Kleene Star (a*): (1 / (1 - p), v / (1 - p)^2) for 0 <= p < 1
//
// Eliminating interior states over Expectation computes BOTH absorbing boundary
// probabilities (SumProduct) AND expected interior latency, cost, or dwell time
// (sojourn time) in one pass.
// Because ⊕ is non-idempotent, 2x2 elimination uses our exact non-idempotent
// Star2x2 formula (T-04, C-12) and requires reducer.ExpectationGuard() to enforce
// spectral radius rho(D_P) < 1.
type Expectation struct{}

// Plus sums path probabilities and probability-weighted expectations across
// parallel branches: (p1 + p2, v1 + v2).
func (Expectation) Plus(a, b ExpectationValue) ExpectationValue {
	return ExpectationValue{
		Probability:   a.Probability + b.Probability,
		WeightedValue: a.WeightedValue + b.WeightedValue,
	}
}

// Times chains sequential edges via the Leibniz product rule:
// (p1 * p2, p1 * v2 + p2 * v1). Preserves zero annihilation against ±Inf while propagating NaN.
func (Expectation) Times(a, b ExpectationValue) ExpectationValue {
	return ExpectationValue{
		Probability:   mulZeroAnnihilates(a.Probability, b.Probability),
		WeightedValue: mulZeroAnnihilates(a.Probability, b.WeightedValue) + mulZeroAnnihilates(b.Probability, a.WeightedValue),
	}
}

// Zero returns the additive identity (0.0, 0.0), representing an absent edge.
func (Expectation) Zero() ExpectationValue {
	return ExpectationValue{Probability: 0.0, WeightedValue: 0.0}
}

// One returns the multiplicative identity (1.0, 0.0), representing a zero-cost
// unit-probability passthrough.
func (Expectation) One() ExpectationValue {
	return ExpectationValue{Probability: 1.0, WeightedValue: 0.0}
}

// Star computes the exact Kleene-star closure (p, v)* = (1/(1-p), v/(1-p)^2)
// for 0 <= p < 1. Returns (+Inf, +Inf) when Probability is outside [0, 1) or NaN
// (guarded by reducer.ExpectationGuard).
func (Expectation) Star(a ExpectationValue) ExpectationValue {
	if !(0.0 <= a.Probability && a.Probability < 1.0) {
		return ExpectationValue{Probability: math.Inf(1), WeightedValue: math.Inf(1)}
	}
	inv := 1.0 / (1.0 - a.Probability)
	return ExpectationValue{
		Probability:   inv,
		WeightedValue: a.WeightedValue * inv * inv,
	}
}
