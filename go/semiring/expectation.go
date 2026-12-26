package semiring

import "math"

// ExpectationValue represents a first-order expectation pair (P, V) in R>=0 x R
// (Eisner 2002; Li & Eisner, EMNLP 2009), where:
//   - P is the accumulated path probability / weight (P >= 0), and
//   - V is the probability-weighted expected cost / sojourn accumulator (initialized
//     on an edge with probability p and cost c as V = p * c).
//
// ExpectationValue is comparable, so it works directly with go/reducer/compose.go
// lifting helpers and ReduceSemiringAcrossSubdomains.
type ExpectationValue struct {
	P float64
	V float64
}

// NewExpectationEdge constructs an edge weight (p, p * cost) from transition
// probability p and per-edge cost or dwell time c.
func NewExpectationEdge(prob, cost float64) ExpectationValue {
	return ExpectationValue{P: prob, V: prob * cost}
}

// ConditionalMean returns V / P when P > 0 (and 0.0 when P == 0), recovering
// the conditional expected path cost E[cost | path].
func (e ExpectationValue) ConditionalMean() float64 {
	if e.P == 0.0 {
		return 0.0
	}
	return e.V / e.P
}

// Expectation implements the first-order Expectation (dual-number) star-semiring
// over (R>=0 x R, +, *, (0, 0), (1, 0)):
//   - Addition (⊕): (p1 + p2, v1 + v2)
//   - Multiplication (⊗): (p1 * p2, p1 * v2 + p2 * v1) (Leibniz product rule)
//   - Kleene Star (a*): (1 / (1 - p), v / (1 - p)^2) for 0 <= p < 1
//
// Eliminating interior states over Expectation computes BOTH absorbing boundary
// probabilities (SumProduct) AND expected interior cost/sojourn in one pass.
// Because ⊕ is non-idempotent, 2x2 elimination uses our exact non-idempotent
// Star2x2 formula (T-04, C-12) and requires reducer.ExpectationGuard() to enforce
// spectral radius rho(D_P) < 1.
type Expectation struct{}

// Plus sums path probabilities and probability-weighted expectations across
// parallel branches: (p1 + p2, v1 + v2).
func (Expectation) Plus(a, b ExpectationValue) ExpectationValue {
	return ExpectationValue{
		P: a.P + b.P,
		V: a.V + b.V,
	}
}

// Times chains sequential edges via the Leibniz product rule:
// (p1 * p2, p1 * v2 + p2 * v1).
func (Expectation) Times(a, b ExpectationValue) ExpectationValue {
	return ExpectationValue{
		P: a.P * b.P,
		V: a.P*b.V + b.P*a.V,
	}
}

// Zero returns the additive identity (0.0, 0.0), representing an absent edge.
func (Expectation) Zero() ExpectationValue {
	return ExpectationValue{P: 0.0, V: 0.0}
}

// One returns the multiplicative identity (1.0, 0.0), representing a zero-cost
// unit-probability passthrough.
func (Expectation) One() ExpectationValue {
	return ExpectationValue{P: 1.0, V: 0.0}
}

// Star computes the exact Kleene-star closure (p, v)* = (1/(1-p), v/(1-p)^2)
// for 0 <= p < 1. Returns (+Inf, +Inf) when p >= 1.0 (guarded by reducer.ExpectationGuard).
func (Expectation) Star(a ExpectationValue) ExpectationValue {
	if a.P >= 1.0 {
		return ExpectationValue{P: math.Inf(1), V: math.Inf(1)}
	}
	inv := 1.0 / (1.0 - a.P)
	return ExpectationValue{
		P: inv,
		V: a.V * inv * inv,
	}
}
