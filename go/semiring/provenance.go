package semiring

import "fmt"

// Provenance implements the K-relation provenance semiring over symbolic expression strings.
//
// Metadata & Domain Classification:
//   - Value Domain: Symbolic Polynomial Expressions / Annotation tokens
//   - Target Domain: Relational database provenance tracking (K-relations), tuple lineage, security clearance level derivation, and confidence scoring across SQL joins.
//   - Special Properties:
//   - Additive Inverses: No.
//   - Fundamental Form Shifting: Unsupported.
//   - Idempotent Addition: Configurable depending on underlying provenance semiring (e.g., PosBool vs. N[X]).
//   - Star Behavior: Symbolic loop derivation (a)*.
type Provenance struct{}

// Plus combines alternative query derivation paths: (a + b).
func (s Provenance) Plus(a, b string) string {
	if a == "0" {
		return b
	}
	if b == "0" {
		return a
	}
	return fmt.Sprintf("(%s + %s)", a, b)
}

// Times joins interdependent query derivation steps: (a · b).
func (s Provenance) Times(a, b string) string {
	if a == "0" || b == "0" {
		return "0"
	}
	if a == "1" {
		return b
	}
	if b == "1" {
		return a
	}
	return fmt.Sprintf("(%s · %s)", a, b)
}

// Zero returns the additive identity element ("0"), representing no derivation.
func (s Provenance) Zero() string {
	return "0"
}

// One returns the multiplicative identity element ("1"), representing a ground truth tuple.
func (s Provenance) One() string {
	return "1"
}

// Star computes the recursive derivation closure: (a)*.
//   - Star("0") == "1" (0 derivations of zero yield ground identity 1)
//   - Star("1") == "1" (0 or more derivations of ground identity 1 yield 1)
func (s Provenance) Star(a string) string {
	if a == "0" || a == "1" {
		return "1"
	}
	return fmt.Sprintf("(%s)*", a)
}
