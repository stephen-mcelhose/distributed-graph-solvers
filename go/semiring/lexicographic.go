package semiring

// Lexicographic implements the coupled lexicographic product semiring over a primary
// selective, cancellative semiring Semiring[A] (such as TropicalMinPlus or TropicalMaxPlus,
// NOT Bottleneck) and a secondary tie-breaking semiring Semiring[B].
//   - Addition (⊕): selects the entire Tuple winning on First; resolves exact ties via B.Plus
//   - Multiplication (⊗): component-wise (A.Times, B.Times) with Zero() annihilation
//   - Additive Identity (0): (A.Zero(), B.Zero())
//   - Multiplicative Identity (1): (A.One(), B.One())
//
// Both SemiringA and SemiringB must be non-nil; prefer NewLexicographic or MustNewLexicographic
// over struct literals. Calling methods on a zero-value Lexicographic[A, B]{} panics.
type Lexicographic[A comparable, B any] struct {
	SemiringA Semiring[A]
	SemiringB Semiring[B]
}

// NewLexicographic validates and constructs a Lexicographic combinator over non-nil base semirings.
// This constructor validates non-nil base rigs only; callers remain responsible for ensuring
// semiringA is selective and cancellative (e.g., TropicalMinPlus or TropicalMaxPlus, not Bottleneck).
func NewLexicographic[A comparable, B any](semiringA Semiring[A], semiringB Semiring[B]) (Lexicographic[A, B], error) {
	if err := validateBaseRig("NewLexicographic", "SemiringA", semiringA); err != nil {
		return Lexicographic[A, B]{}, err
	}
	if err := validateBaseRig("NewLexicographic", "SemiringB", semiringB); err != nil {
		return Lexicographic[A, B]{}, err
	}
	return Lexicographic[A, B]{SemiringA: semiringA, SemiringB: semiringB}, nil
}

// MustNewLexicographic constructs a Lexicographic combinator or panics immediately if either base is nil.
func MustNewLexicographic[A comparable, B any](semiringA Semiring[A], semiringB Semiring[B]) Lexicographic[A, B] {
	rig, err := NewLexicographic(semiringA, semiringB)
	if err != nil {
		panic("MustNewLexicographic: " + err.Error())
	}
	return rig
}

func (l Lexicographic[A, B]) validateRig() error {
	_, err := NewLexicographic(l.SemiringA, l.SemiringB)
	return err
}

// Plus compares primary weights using SemiringA.
//   - If either First operand is NaN: propagates NaN symmetrically (both argument orders).
//   - If a.First != b.First: returns the entire Tuple whose First element wins under SemiringA.Plus.
//   - If a.First == b.First: retains the tied First value and resolves the tie using SemiringB.Plus(a.Second, b.Second).
func (l Lexicographic[A, B]) Plus(a, b Tuple[A, B]) Tuple[A, B] {
	// Propagate NaN symmetrically (Go's != is true for NaN != NaN).
	if a.First != a.First {
		return a
	}
	if b.First != b.First {
		return b
	}
	if a.First == b.First {
		return Tuple[A, B]{
			First:  a.First,
			Second: l.SemiringB.Plus(a.Second, b.Second),
		}
	}
	winFirst := l.SemiringA.Plus(a.First, b.First)
	if winFirst == a.First {
		return a
	}
	return b
}

// Times accumulates path weights component-wise across concatenated transitions:
// (A.Times(a.First, b.First), B.Times(a.Second, b.Second)).
// Propagates Zero() annihilation if either operand is the additive identity.
func (l Lexicographic[A, B]) Times(a, b Tuple[A, B]) Tuple[A, B] {
	zeroA := l.SemiringA.Zero()
	if a.First == zeroA || b.First == zeroA {
		return l.Zero()
	}
	return Tuple[A, B]{
		First:  l.SemiringA.Times(a.First, b.First),
		Second: l.SemiringB.Times(a.Second, b.Second),
	}
}

// Zero returns the lexicographic additive identity: (A.Zero(), B.Zero()).
func (l Lexicographic[A, B]) Zero() Tuple[A, B] {
	return Tuple[A, B]{
		First:  l.SemiringA.Zero(),
		Second: l.SemiringB.Zero(),
	}
}

// One returns the lexicographic multiplicative identity: (A.One(), B.One()).
func (l Lexicographic[A, B]) One() Tuple[A, B] {
	return Tuple[A, B]{
		First:  l.SemiringA.One(),
		Second: l.SemiringB.One(),
	}
}

// Star computes the lexicographic Kleene closure: a* = ⊕_{k=0}^∞ a^k.
//   - Case 1 (a.First == A.Zero()): 0 hops yields One() = (A.One(), B.One()).
//   - Case 2 (a.First == A.One()): Every k-step loop has identical primary weight A.One(),
//     so all loop iterations tie on First and accumulate via B.Star(a.Second).
//   - Case 3 (a.First != A.One()): Zero-hop path (A.One(), B.One()) strictly beats any k >= 1
//     loop in non-negative selective dioids; if a.First has an unbounded cycle hazard (e.g., < 0
//     in Min-Plus), returns (A.Star(a.First), B.Star(a.Second)).
func (l Lexicographic[A, B]) Star(a Tuple[A, B]) Tuple[A, B] {
	oneA := l.SemiringA.One()
	if a.First == oneA {
		return Tuple[A, B]{
			First:  oneA,
			Second: l.SemiringB.Star(a.Second),
		}
	}
	starA := l.SemiringA.Star(a.First)
	if starA == oneA {
		return l.One()
	}
	return Tuple[A, B]{
		First:  starA,
		Second: l.SemiringB.Star(a.Second),
	}
}
