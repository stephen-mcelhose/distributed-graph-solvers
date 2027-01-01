package semiring

import (
	"errors"
	"fmt"
)

// ErrNilBaseSemiring is returned by combinator constructors (NewProduct,
// NewLexicographic, NewDual, NewVectorDual4) when a required base Semiring is nil.
var ErrNilBaseSemiring = errors.New("semiring: nil base semiring")

// validatableRig is implemented by combinator rigs so nested zero-value combinators
// (e.g., NewDual(Dual[float64]{})) are caught at construction time with zero hot-path cost.
type validatableRig interface {
	validateRig() error
}

func validateBaseRig[T any](constructor, field string, base Semiring[T]) error {
	if base == nil {
		return fmt.Errorf("%s: %s: %w", constructor, field, ErrNilBaseSemiring)
	}
	if validatable, ok := any(base).(validatableRig); ok {
		if err := validatable.validateRig(); err != nil {
			return fmt.Errorf("%s: %s: %w", constructor, field, err)
		}
	}
	return nil
}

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
