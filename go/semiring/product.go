package semiring

// Tuple represents a pair of values from two distinct semirings (e.g., Cost + Hop Count).
type Tuple[A, B any] struct {
	First  A
	Second B
}

// Product implements the direct Cartesian product semiring over Semiring[A] and Semiring[B].
// Used for simultaneous independent multi-attribute tracking in a single elimination pass.
//   - Addition (⊕): (A.Plus(a1, b1), B.Plus(a2, b2))
//   - Multiplication (⊗): (A.Times(a1, b1), B.Times(a2, b2))
//   - Additive Identity (0): (A.Zero(), B.Zero())
//   - Multiplicative Identity (1): (A.One(), B.One())
//
// Both SemiringA and SemiringB must be non-nil; calling methods on a zero-value Product[A, B]{} panics.
type Product[A, B any] struct {
	SemiringA Semiring[A]
	SemiringB Semiring[B]
}

// Plus applies sub-semiring addition pairwise: (A.Plus(a1, b1), B.Plus(a2, b2)).
func (p Product[A, B]) Plus(a, b Tuple[A, B]) Tuple[A, B] {
	return Tuple[A, B]{
		First:  p.SemiringA.Plus(a.First, b.First),
		Second: p.SemiringB.Plus(a.Second, b.Second),
	}
}

// Times applies sub-semiring multiplication pairwise: (A.Times(a1, b1), B.Times(a2, b2)).
func (p Product[A, B]) Times(a, b Tuple[A, B]) Tuple[A, B] {
	return Tuple[A, B]{
		First:  p.SemiringA.Times(a.First, b.First),
		Second: p.SemiringB.Times(a.Second, b.Second),
	}
}

// Zero returns the pairwise additive identity: (A.Zero(), B.Zero()).
func (p Product[A, B]) Zero() Tuple[A, B] {
	return Tuple[A, B]{
		First:  p.SemiringA.Zero(),
		Second: p.SemiringB.Zero(),
	}
}

// One returns the pairwise multiplicative identity: (A.One(), B.One()).
func (p Product[A, B]) One() Tuple[A, B] {
	return Tuple[A, B]{
		First:  p.SemiringA.One(),
		Second: p.SemiringB.One(),
	}
}

// Star applies sub-semiring Kleene star closure pairwise: (A.Star(a1), B.Star(a2)).
func (p Product[A, B]) Star(a Tuple[A, B]) Tuple[A, B] {
	return Tuple[A, B]{
		First:  p.SemiringA.Star(a.First),
		Second: p.SemiringB.Star(a.Second),
	}
}
