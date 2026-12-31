package semiring

// Semiring defines scalar operations over an arbitrary dioid/algebraic structure.
// T represents the underlying scalar type (e.g., float64, bool, string, Tuple[A,B]).
type Semiring[T any] interface {
	// Plus defines the additive operator ⊕ (Path choice / relaxation / marginalization).
	Plus(a, b T) T

	// Times defines the multiplicative operator ⊗ (Path weight accumulation / concatenation / joint probability).
	Times(a, b T) T

	// Zero returns the additive identity 0 (⊕ identity element, representing unreachable / no path).
	Zero() T

	// One returns the multiplicative identity 1 (⊗ identity element, representing 0-cost / identity hop).
	One() T

	// Star computes the Kleene star closure a* = ⊕_{k=0}^∞ a^k (infinite path / loop closure).
	Star(a T) T
}
