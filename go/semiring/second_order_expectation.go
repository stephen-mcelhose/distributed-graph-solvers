package semiring

import "math"

// SecondOrderExpectationValue carries accumulated path probability, first-order
// weighted moments, and second-order cross-moment (p, r, s, t) in a 32-byte
// comparable value backed by DualValue[DualValue[float64]] (Li & Eisner, EMNLP 2009).
type SecondOrderExpectationValue struct {
	raw DualValue[DualValue[float64]]
}

// NewSecondOrderEdge constructs a second-order expectation edge weight from a
// transition probability and two per-edge measurements (firstVal, secondVal).
// Propagates NaN inputs before short-circuiting probability == 0.0 to zero so
// 0 * ±Inf annihilates cleanly while NaN is never silently swallowed.
func NewSecondOrderEdge(probability, firstVal, secondVal float64) SecondOrderExpectationValue {
	if math.IsNaN(probability) || math.IsNaN(firstVal) || math.IsNaN(secondVal) {
		nan := math.NaN()
		return SecondOrderExpectationValue{
			raw: DualValue[DualValue[float64]]{
				Primary:    DualValue[float64]{Primary: nan, Derivative: nan},
				Derivative: DualValue[float64]{Primary: nan, Derivative: nan},
			},
		}
	}
	if probability == 0.0 {
		return SecondOrderExpectationValue{}
	}
	return SecondOrderExpectationValue{
		raw: DualValue[DualValue[float64]]{
			Primary: DualValue[float64]{
				Primary:    probability,
				Derivative: probability * firstVal,
			},
			Derivative: DualValue[float64]{
				Primary:    probability * secondVal,
				Derivative: probability * firstVal * secondVal,
			},
		},
	}
}

// Probability returns the accumulated path probability p.
func (e SecondOrderExpectationValue) Probability() float64 {
	return e.raw.Primary.Primary
}

// WeightedFirst returns the probability-weighted first measurement accumulator r = E[R * 1_path].
func (e SecondOrderExpectationValue) WeightedFirst() float64 {
	return e.raw.Primary.Derivative
}

// WeightedSecond returns the probability-weighted second measurement accumulator s = E[S * 1_path].
func (e SecondOrderExpectationValue) WeightedSecond() float64 {
	return e.raw.Derivative.Primary
}

// WeightedCross returns the probability-weighted product accumulator t = E[R * S * 1_path].
func (e SecondOrderExpectationValue) WeightedCross() float64 {
	return e.raw.Derivative.Derivative
}

// MeanFirst returns the conditional expectation E[R | path] = r / p (or 0.0 if p == 0).
func (e SecondOrderExpectationValue) MeanFirst() float64 {
	p := e.raw.Primary.Primary
	if p == 0.0 {
		return 0.0
	}
	return e.raw.Primary.Derivative / p
}

// MeanSecond returns the conditional expectation E[S | path] = s / p (or 0.0 if p == 0).
func (e SecondOrderExpectationValue) MeanSecond() float64 {
	p := e.raw.Primary.Primary
	if p == 0.0 {
		return 0.0
	}
	return e.raw.Derivative.Primary / p
}

// Covariance returns the unclamped conditional covariance Cov(R, S | path) = E[R*S] - E[R]*E[S]
// (or 0.0 if p == 0). May be negative when R and S are negatively correlated.
func (e SecondOrderExpectationValue) Covariance() float64 {
	p := e.raw.Primary.Primary
	if p == 0.0 {
		return 0.0
	}
	m1 := e.raw.Primary.Derivative / p
	m2 := e.raw.Derivative.Primary / p
	return (e.raw.Derivative.Derivative / p) - (m1 * m2)
}

// Variance returns Var(R | path) clamped to >= 0.0 against tiny negative IEEE-754 rounding error.
// Call only when firstVal == secondVal on all edges.
func (e SecondOrderExpectationValue) Variance() float64 {
	return math.Max(0.0, e.Covariance())
}

// SecondOrderExpectation implements the second-order expectation star-semiring
// by delegating all five Semiring operations to Dual[DualValue[float64]]{Base: Dual[float64]{Base: SumProduct{}}}.
type SecondOrderExpectation struct{}

var secondOrderBase = Dual[DualValue[float64]]{
	Base: Dual[float64]{Base: SumProduct{}},
}

// Plus delegates to nested Dual(Dual(SumProduct)).Plus.
func (SecondOrderExpectation) Plus(a, b SecondOrderExpectationValue) SecondOrderExpectationValue {
	return SecondOrderExpectationValue{raw: secondOrderBase.Plus(a.raw, b.raw)}
}

// Times delegates to nested Dual(Dual(SumProduct)).Times.
func (SecondOrderExpectation) Times(a, b SecondOrderExpectationValue) SecondOrderExpectationValue {
	return SecondOrderExpectationValue{raw: secondOrderBase.Times(a.raw, b.raw)}
}

// Zero delegates to nested Dual(Dual(SumProduct)).Zero.
func (SecondOrderExpectation) Zero() SecondOrderExpectationValue {
	return SecondOrderExpectationValue{raw: secondOrderBase.Zero()}
}

// One delegates to nested Dual(Dual(SumProduct)).One.
func (SecondOrderExpectation) One() SecondOrderExpectationValue {
	return SecondOrderExpectationValue{raw: secondOrderBase.One()}
}

// Star delegates to nested Dual(Dual(SumProduct)).Star.
func (SecondOrderExpectation) Star(a SecondOrderExpectationValue) SecondOrderExpectationValue {
	return SecondOrderExpectationValue{raw: secondOrderBase.Star(a.raw)}
}
