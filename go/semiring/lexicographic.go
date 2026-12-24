package semiring

// Lexicographic implements the lexicographic product semiring over a primary selective
// semiring Semiring[A] and a secondary tie-breaking semiring Semiring[B].
//
// Metadata & Domain Classification:
//   - Value Domain: Tuple[A, B] (Ordered pairs over domains A × B where A is comparable)
//   - Target Domain: Multi-criteria path optimization with coupled tie-breaking (e.g., shortest path cost first, tie-broken by minimum hop count or path witness tracing).
//   - Special Properties:
//   - Selectivity & Cancellativity Requirement: SemiringA MUST be selective (a ⊕ b ∈ {a, b}) and cancellative under ⊗ (such as TropicalMinPlus or TropicalMaxPlus, NOT Bottleneck) so distributivity holds across tied tuples.
//   - Coupled Path Preservation: Unlike direct Product[A, B], Plus selects the winning Tuple as an atomic unit, preventing phantom combinations of First from one path and Second from another.
//   - Idempotent Addition: Yes, when both SemiringA and SemiringB are idempotent.
//   - Additive Inverses: No (Selective semirings lack additive inverses).
//   - Fundamental Form Shifting: Unsupported.
//   - Star Behavior: Evaluates closure on First; if a.First == SemiringA.One() (0-cost cycle), accumulates loop iterations via SemiringB.Star(a.Second).
type Lexicographic[A comparable, B any] struct {
	SemiringA Semiring[A]
	SemiringB Semiring[B]
}

// Plus compares primary weights using SemiringA.
//   - If a.First != b.First: returns the entire Tuple whose First element wins under SemiringA.Plus.
//   - If a.First == b.First: retains the tied First value and resolves the tie using SemiringB.Plus(a.Second, b.Second).
func (l Lexicographic[A, B]) Plus(a, b Tuple[A, B]) Tuple[A, B] {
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
