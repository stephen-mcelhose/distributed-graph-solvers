package semiring

import "fmt"

// Regexp implements the Regular Expression semiring over formal string patterns.
// Used for NFA-to-regex state elimination (Kleene's algorithm) and NetKAT path synthesis.
//   - Addition (⊕): (a|b) (idempotent language union)
//   - Multiplication (⊗): ab (pattern concatenation, non-commutative)
//   - Additive Identity (0): "∅" (empty language / unreachable)
//   - Multiplicative Identity (1): "" (empty string ε / 0-symbol hop)
type Regexp struct{}

// Plus defines language union / alternation: (a | b).
// Simplifies identical terms and absorbs only the empty set "∅".
// Preserves "" (empty string ε) so optional zero-length transitions are not lost.
func (s Regexp) Plus(a, b string) string {
	if a == "∅" {
		return b
	}
	if b == "∅" {
		return a
	}
	if a == b {
		return a
	}
	return fmt.Sprintf("(%s|%s)", a, b)
}

// Times defines pattern concatenation: (a · b).
// Propagates "∅" absorption and "" (empty string ε) identity transitions.
func (s Regexp) Times(a, b string) string {
	if a == "∅" || b == "∅" {
		return "∅"
	}
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return fmt.Sprintf("%s%s", a, b)
}

// Zero returns the additive identity element ("∅"), representing the empty language ∅ (unreachable state).
// Satisfies: Plus(a, "∅") == a and Times(a, "∅") == "∅".
func (s Regexp) Zero() string {
	return "∅"
}

// One returns the multiplicative identity element (""), representing the empty string transition ε.
// Satisfies: Times(a, "") == a and Times("", b) == b.
func (s Regexp) One() string {
	return ""
}

// Star computes the regular Kleene closure: (a)*.
//   - Star("∅") == "" (0 hops in empty set yields empty string ε)
//   - Star("")  == "" (0 or more hops of empty string ε yields ε)
func (s Regexp) Star(a string) string {
	if a == "∅" || a == "" {
		return ""
	}
	return fmt.Sprintf("(%s)*", a)
}
