package semiring

// Tuple represents a pair of values from two distinct semirings (e.g., Cost + Hop Count).
type Tuple[A, B any] struct {
	First  A
	Second B
}

// Product implements the direct product semiring over two sub-semirings Semiring[A] and Semiring[B].
//
// Metadata & Domain Classification:
//   - Value Domain: Tuple[A, B] (Cartesian product of scalar domains A × B)
//   - Target Domain: Multi-objective optimization (e.g., Shortest path weight + Hop sequence tracing simultaneously in a single matrix elimination pass).
//   - Special Properties:
//   - Inherits algebraic properties (idempotency, inverses, cycle hazards) component-wise from sub-semirings SemiringA and SemiringB.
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
