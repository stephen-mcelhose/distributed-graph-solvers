package semiring

import "math"

// Divisibility implements the (gcd, lcm, 0, 1) divisibility lattice Conway
// star-semiring over uint64 (N_0 = {0, 1, 2, ...}):
//   - Addition (Plus, ⊕):       gcd(a, b) — parallel base clock / common resolution
//   - Multiplication (Times, ⊗): lcm(a, b) — serial hyperperiod (lcm(a, 0) = 0)
//   - Additive identity (Zero):  0         — absent edge / unreachable path
//   - Multiplicative identity:   1         — unit-period passthrough
//   - Kleene Star (a*):          1         — unconditionally convergent (gcd(1, a) = 1)
//
// Every positive integer decomposes uniquely into prime powers, making
// (gcd, lcm) isomorphic to a direct product of (min, max) bottleneck lattices —
// one per prime factor. Both operations are associative, commutative, and
// idempotent, and Star satisfies Conway's sum-star and product-star axioms
// unconditionally (no cycle divergence, order-invariant elimination).
//
// Overflow precondition: lcm(a, b) = (a / gcd(a, b)) * b can overflow uint64
// when a / gcd(a, b) > math.MaxUint64 / b. Use WillLCMOverflow to pre-check
// pairs, or ensure all input periods divide a common macro-hyperperiod <= 2^64-1.
type Divisibility struct{}

// Plus returns the greatest common divisor gcd(a, b) across parallel branches.
func (Divisibility) Plus(a, b uint64) uint64 {
	return gcdUint64(a, b)
}

// Times returns the least common multiple lcm(a, b) along sequential edges,
// with lcm(a, 0) = lcm(0, b) = 0.
func (Divisibility) Times(a, b uint64) uint64 {
	return lcmUint64(a, b)
}

// Zero returns 0, the additive identity (gcd(a, 0) = a) and multiplicative
// annihilator (lcm(a, 0) = 0), representing an absent edge.
func (Divisibility) Zero() uint64 {
	return 0
}

// One returns 1, the multiplicative identity (lcm(a, 1) = a), representing a
// unit-period passthrough edge.
func (Divisibility) One() uint64 {
	return 1
}

// Star returns 1 unconditionally because gcd(1, lcm(a, 1)) = gcd(1, a) = 1.
func (Divisibility) Star(uint64) uint64 {
	return 1
}

// DualDivisibility implements the dual (lcm, gcd, 1, 0) divisibility lattice
// Conway star-semiring over uint64 (N_0), where 0 acts as the divisibility top
// element (since every n divides 0):
//   - Addition (Plus, ⊕):       lcm(a, b) — parallel barrier hyperperiod (lcm(a, 0) = 0)
//   - Multiplication (Times, ⊗): gcd(a, b) — serial common alignment
//   - Additive identity (Zero):  1         — absent edge (lcm(a, 1) = a, gcd(a, 1) = 1)
//   - Multiplicative identity:   0         — divisibility top / passthrough (gcd(a, 0) = a)
//   - Kleene Star (a*):          0         — unconditionally convergent (lcm(0, a) = 0)
//
// Pairing Divisibility and DualDivisibility via Product[uint64, uint64] computes
// exact lower (gcd) and upper (lcm) divisibility bounds in a single integer pass.
//
// Overflow precondition: Plus computes lcm(a, b), which can overflow uint64
// when WillLCMOverflow(a, b) is true. Ensure all input periods divide a common
// macro-hyperperiod <= 2^64-1.
type DualDivisibility struct{}

// Plus returns the least common multiple lcm(a, b) across parallel branches,
// with lcm(a, 0) = lcm(0, b) = 0 (divisibility top element absorbs).
func (DualDivisibility) Plus(a, b uint64) uint64 {
	return lcmUint64(a, b)
}

// Times returns the greatest common divisor gcd(a, b) along sequential edges.
func (DualDivisibility) Times(a, b uint64) uint64 {
	return gcdUint64(a, b)
}

// Zero returns 1, the additive identity (lcm(a, 1) = a) and multiplicative
// annihilator (gcd(a, 1) = 1), representing an absent edge.
func (DualDivisibility) Zero() uint64 {
	return 1
}

// One returns 0, the divisibility top element and multiplicative identity
// (gcd(a, 0) = a), representing an unconstrained passthrough edge.
func (DualDivisibility) One() uint64 {
	return 0
}

// Star returns 0 unconditionally because lcm(0, gcd(a, 0)) = lcm(0, a) = 0.
func (DualDivisibility) Star(uint64) uint64 {
	return 0
}

// WillLCMOverflow reports whether lcm(a, b) exceeds math.MaxUint64.
// Returns false whenever a == 0 or b == 0 (since lcm(a, 0) = 0).
func WillLCMOverflow(a, b uint64) bool {
	if a == 0 || b == 0 {
		return false
	}
	return a/gcdUint64(a, b) > math.MaxUint64/b
}

func gcdUint64(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func lcmUint64(a, b uint64) uint64 {
	if a == 0 || b == 0 {
		return 0
	}
	return (a / gcdUint64(a, b)) * b
}
