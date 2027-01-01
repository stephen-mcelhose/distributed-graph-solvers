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
// Both SemiringA and SemiringB must be non-nil; prefer NewProduct or MustNewProduct
// over struct literals. Calling methods on a zero-value Product[A, B]{} panics.
type Product[A, B any] struct {
	SemiringA Semiring[A]
	SemiringB Semiring[B]
}

// NewProduct validates and constructs a Product combinator over non-nil base semirings.
func NewProduct[A, B any](semiringA Semiring[A], semiringB Semiring[B]) (Product[A, B], error) {
	if err := validateBaseRig("NewProduct", "SemiringA", semiringA); err != nil {
		return Product[A, B]{}, err
	}
	if err := validateBaseRig("NewProduct", "SemiringB", semiringB); err != nil {
		return Product[A, B]{}, err
	}
	return Product[A, B]{SemiringA: semiringA, SemiringB: semiringB}, nil
}

// MustNewProduct constructs a Product combinator or panics immediately if either base is nil.
func MustNewProduct[A, B any](semiringA Semiring[A], semiringB Semiring[B]) Product[A, B] {
	rig, err := NewProduct(semiringA, semiringB)
	if err != nil {
		panic("MustNewProduct: " + err.Error())
	}
	return rig
}

func (p Product[A, B]) validateRig() error {
	_, err := NewProduct(p.SemiringA, p.SemiringB)
	return err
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
