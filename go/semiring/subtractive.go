package semiring

// SubtractiveSemiring is an optional capability interface for semirings whose
// additive structure supports subtraction (a ⊕ b) - b = a (e.g., LinearField,
// Expectation).
//
// Following the Go stdlib capability pattern (io.Copy -> io.WriterTo), engines
// such as go/streaming.BoundaryCoordinator accept plain Semiring[T] and detect
// SubtractiveSemiring[T] once at construction via type assertion to enable the
// O(M^2) incremental delta fast path without multiplying public entry points.
type SubtractiveSemiring[T any] interface {
	Semiring[T]
	Sub(a, b T) T
}

// Sub computes exact additive difference a - b for LinearField.
func (LinearField) Sub(a, b float64) float64 {
	return a - b
}

// Sub computes component-wise additive difference (p1 - p2, v1 - v2) for
// incremental streaming deltas in Expectation.
func (Expectation) Sub(a, b ExpectationValue) ExpectationValue {
	return ExpectationValue{
		Probability:   a.Probability - b.Probability,
		WeightedValue: a.WeightedValue - b.WeightedValue,
	}
}
