package semiring

// Boolean implements the Boolean semiring ({false, true}, ∨, ∧, false, true).
// Used for transitive closure (Roy-Warshall), graph reachability, and NetKAT packet policy verification.
//   - Addition (⊕): a || b (Logical OR: Path exists via option A or option B)
//   - Multiplication (⊗): a && b (Logical AND: Continuous path across connected links)
//   - Additive Identity (0): false (No connection / unreachable)
//   - Multiplicative Identity (1): true (Connected / identity hop)
type Boolean struct{}

// Plus checks path reachability via logical OR: a || b.
func (s Boolean) Plus(a, b bool) bool {
	return a || b
}

// Times checks path continuity via logical AND: a && b.
func (s Boolean) Times(a, b bool) bool {
	return a && b
}

// Zero returns the additive identity (false).
func (s Boolean) Zero() bool {
	return false
}

// One returns the multiplicative identity (true).
func (s Boolean) One() bool {
	return true
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
// For Boolean algebra:
//   - false* = true (0 steps = true)
//   - true* = true (true || true || ... = true)
func (s Boolean) Star(a bool) bool {
	return true
}
