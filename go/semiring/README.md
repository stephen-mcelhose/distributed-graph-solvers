# Go Semiring Dioid Catalog (`go/semiring`) - Enhanced Specification (v5)

This specification defines the `Semiring[T]` generic interface contract and provides fully documented Go code implementations for **all 11 fundamental semirings (dioids)**. Each implementation includes explicit Go docstring annotations detailing its **Value Domain**, **Primary Target Domain**, and **Special Algebraic Properties**.

---

## 1. Core Semiring Contract (`semiring.go`)

```go
package semiring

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
```

---

## 2. Graph & Network Optimization Semirings

### A. Tropical Min-Plus Semiring (`tropical.go`)

```go
package semiring

import "math"

// TropicalMinPlus implements the Min-Plus semiring (ℝ ∪ {+∞}, min, +, +∞, 0).
//
// Metadata & Domain Classification:
//   - Value Domain: ℝ ∪ {+∞} (Continuous extended non-negative/real values)
//   - Target Domain: Shortest path routing, Viterbi dynamic programming decoding, dynamic timing analysis.
//   - Special Properties:
//       * Idempotent Addition: Yes (min(a, a) = a).
//       * Additive Inverses: No (Semiring/Rig; subtraction undefined).
//       * Fundamental Form Shifting: Unsupported (no negative numbers or subtraction).
//       * Cycle Behavior: Negative cycle hazard (a < 0 returns -∞ in Star(a)).
type TropicalMinPlus struct{}

// Plus selects the path offering minimum accumulated cost: min(a, b).
func (s TropicalMinPlus) Plus(a, b float64) float64 {
	return math.Min(a, b)
}

// Times accumulates edge weights along concatenated path hops: a + b.
// Prevents NaN propagation by explicitly handling positive infinity boundaries.
func (s TropicalMinPlus) Times(a, b float64) float64 {
	if math.IsInf(a, 1) || math.IsInf(b, 1) {
		return math.Inf(1)
	}
	return a + b
}

// Zero returns the additive identity element (+∞), representing an unreachable path.
func (s TropicalMinPlus) Zero() float64 {
	return math.Inf(1)
}

// One returns the multiplicative identity element (0.0), representing a 0-cost identity transition.
func (s TropicalMinPlus) One() float64 {
	return 0.0
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
//   - If a >= 0: a* = 0.0 (0 hops yields cost 0.0; k hops yields k*a >= 0.0, so min is 0.0)
//   - If a < 0: a* = -∞ (unbounded negative weight cycle detected)
func (s TropicalMinPlus) Star(a float64) float64 {
	if a < 0 {
		return math.Inf(-1) // Unbounded negative weight cycle
	}
	return 0.0 // Identity element 1
}
```

### B. Tropical Max-Plus Semiring (`tropical.go`)

```go
package semiring

import "math"

// TropicalMaxPlus implements the Max-Plus semiring (ℝ ∪ {-∞}, max, +, -∞, 0).
//
// Metadata & Domain Classification:
//   - Value Domain: ℝ ∪ {-∞} (Continuous extended real values)
//   - Target Domain: Morphological signal/image processing (dilations/erosions), job scheduling, critical path analysis.
//   - Special Properties:
//       * Idempotent Addition: Yes (max(a, a) = a).
//       * Additive Inverses: No (Semiring/Rig; subtraction undefined).
//       * Fundamental Form Shifting: Unsupported.
//       * Cycle Behavior: Positive cycle hazard (a > 0 returns +∞ in Star(a)).
type TropicalMaxPlus struct{}

// Plus selects the path offering maximum weight / critical path delay: max(a, b).
func (s TropicalMaxPlus) Plus(a, b float64) float64 {
	return math.Max(a, b)
}

// Times accumulates path durations / morphological filter shifts: a + b.
// Prevents NaN propagation by explicitly handling negative infinity boundaries.
func (s TropicalMaxPlus) Times(a, b float64) float64 {
	if math.IsInf(a, -1) || math.IsInf(b, -1) {
		return math.Inf(-1)
	}
	return a + b
}

// Zero returns the additive identity element (-∞), representing an impossible path.
func (s TropicalMaxPlus) Zero() float64 {
	return math.Inf(-1)
}

// One returns the multiplicative identity element (0.0), representing a zero-delay transition.
func (s TropicalMaxPlus) One() float64 {
	return 0.0
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
//   - If a <= 0: a* = 0.0 (0 hops yields weight 0.0; k hops yields k*a <= 0.0, so max is 0.0)
//   - If a > 0: a* = +∞ (unbounded positive weight cycle hazard)
func (s TropicalMaxPlus) Star(a float64) float64 {
	if a > 0 {
		return math.Inf(1) // Unbounded positive weight cycle
	}
	return 0.0 // Identity element 1
}
```

### C. Bottleneck / Capacity Semiring (`bottleneck.go`)

```go
package semiring

import "math"

// Bottleneck implements the Max-Min capacity semiring (ℝ⁺ ∪ {+∞}, max, min, 0, +∞).
//
// Metadata & Domain Classification:
//   - Value Domain: ℝ⁺ ∪ {+∞} (Non-negative capacity values)
//   - Target Domain: Maximum bandwidth routing, network flow capacity, widest-path optimization.
//   - Special Properties:
//       * Idempotent Addition & Multiplication: Yes (both max and min are idempotent).
//       * Additive Inverses: No.
//       * Fundamental Form Shifting: Unsupported.
//       * Cycle Behavior: Unconstrained (+∞ for any a in Star(a)).
type Bottleneck struct{}

// Plus selects the route with the maximum overall bottleneck capacity: max(a, b).
func (s Bottleneck) Plus(a, b float64) float64 {
	return math.Max(a, b)
}

// Times computes the bottleneck capacity along concatenated links: min(a, b).
func (s Bottleneck) Times(a, b float64) float64 {
	return math.Min(a, b)
}

// Zero returns the additive identity element (0.0), representing a zero-capacity disconnected route.
func (s Bottleneck) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity element (+∞), representing an unconstrained infinite-capacity link.
func (s Bottleneck) One() float64 {
	return math.Inf(1)
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
// In Bottleneck algebra, repeating a capacity route 0 times yields the unconstrained identity (+∞).
func (s Bottleneck) Star(a float64) float64 {
	return math.Inf(1)
}
```

---

## 3. Scientific Computing & Matrix Reduction

### Linear Field Semiring (`field.go`)

```go
package semiring

import "math"

// LinearField implements the standard Field semiring over (ℝ, +, ×, 0, 1).
//
// Metadata & Domain Classification:
//   - Value Domain: ℝ (Full continuous real number line, including negative values)
//   - Target Domain: Equilibrium linear systems, Kron reduction of electrical networks, standard matrix Schur complements.
//   - Special Properties:
//       * Additive Inverses: Yes (Full Field structure; subtraction a - b and additive inverse -a are valid).
//       * Fundamental Form Shifting: Fully Supported (Shift to (I - M) and recover via (I - S)).
//       * Idempotent Addition: No (a + a = 2a).
//       * Resolvent / Star Behavior: Neumann series a* = 1 / (1 - a); diverges at singularity a = 1.0.
type LinearField struct{}

// Plus defines standard arithmetic addition: a + b.
func (s LinearField) Plus(a, b float64) float64 {
	return a + b
}

// Times defines standard arithmetic multiplication: a * b.
func (s LinearField) Times(a, b float64) float64 {
	return a * b
}

// Zero returns the additive identity element (0.0).
func (s LinearField) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity element (1.0).
func (s LinearField) One() float64 {
	return 1.0
}

// Star computes the Neumann series / resolvent closure: a* = ∑_{k=0}^∞ a^k = 1 / (1 - a).
//   - If a != 1.0: returns 1 / (1 - a)
//   - If a == 1.0: returns +∞ (singular system / non-invertible pivot boundary)
func (s LinearField) Star(a float64) float64 {
	denom := 1.0 - a
	if math.Abs(denom) < 1e-15 {
		return math.Inf(1) // Singularity / zero denominator
	}
	return 1.0 / denom
}
```

---

## 4. Probabilistic Graphical Models & Inference

### A. Max-Product Probability Semiring (`maxproduct.go`)

```go
package semiring

import "math"

// MaxProduct implements the Max-Product semiring (, max, ×, 0.0, 1.0).
//
// Metadata & Domain Classification:
//   - Value Domain: (Bounded probability interval)
//   - Target Domain: Viterbi Maximum A Posteriori (MAP) path likelihood decoding and most reliable route search.
//   - Special Properties:
//       * Idempotent Addition: Yes (max(a, a) = a).
//       * Additive Inverses: No.
//       * Fundamental Form Shifting: Unsupported.
//       * Cycle Behavior: Star(a) = 1.0 for valid probabilities a <= 1.0; diverges to +∞ if a > 1.0 (amplification hazard).
type MaxProduct struct{}

// Plus selects the candidate path with the higher probability likelihood: max(a, b).
func (s MaxProduct) Plus(a, b float64) float64 {
	return math.Max(a, b)
}

// Times computes joint likelihood across sequential state transitions: a * b.
func (s MaxProduct) Times(a, b float64) float64 {
	return a * b
}

// Zero returns the additive identity element (0.0), representing impossible transitions.
func (s MaxProduct) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity element (1.0), representing absolute certainty.
func (s MaxProduct) One() float64 {
	return 1.0
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
//   - If a <= 1.0: a* = 1.0 (0 steps gives probability 1.0; k steps gives a^k <= 1.0)
//   - If a > 1.0: +∞ (invalid probability amplification hazard)
func (s MaxProduct) Star(a float64) float64 {
	if a > 1.0 {
		return math.Inf(1) // Probability amplification hazard (> 1.0)
	}
	return 1.0
}
```

### B. Sum-Product Semiring (`sumproduct.go`)

```go
package semiring

import "math"

// SumProduct implements the Sum-Product semiring ([0, ∞), +, ×, 0.0, 1.0).
//
// Metadata & Domain Classification:
//   - Value Domain: [0, ∞) (Non-negative likelihood masses and factor potentials)
//   - Target Domain: Variable elimination, belief propagation, and marginal likelihood summation in factor graphs / Bayesian networks.
//   - Special Properties:
//       * Additive Inverses: No (Semiring/Rig; non-negative probabilities forbid subtraction).
//       * Fundamental Form Shifting: Unsupported (no negative numbers).
//       * Idempotent Addition: No (a + a = 2a).
//       * Resolvent / Star Behavior: Absorbing probability closure a* = 1 / (1 - a) for a < 1.0; +∞ for a >= 1.0.
type SumProduct struct{}

// Plus sums marginal likelihood masses across alternative execution branches: a + b.
func (s SumProduct) Plus(a, b float64) float64 {
	return a + b
}

// Times multiplies joint factor potentials along connected factor graph edges: a * b.
func (s SumProduct) Times(a, b float64) float64 {
	return a * b
}

// Zero returns the additive identity element (0.0), representing zero probability mass.
func (s SumProduct) Zero() float64 {
	return 0.0
}

// One returns the multiplicative identity element (1.0), representing unit factor potential.
func (s SumProduct) One() float64 {
	return 1.0
}

// Star computes the absorbing probability resolvent: a* = ∑_{k=0}^∞ a^k = 1 / (1 - a).
//   - If a < 1.0: returns 1 / (1 - a)
//   - If a >= 1.0: returns +∞ (divergent probability accumulation)
func (s SumProduct) Star(a float64) float64 {
	if a >= 1.0 {
		return math.Inf(1)
	}
	return 1.0 / (1.0 - a)
}
```

---

## 5. Formal Verification & Discrete Logic

### A. Boolean Semiring (`boolean.go`)

```go
package semiring

// Boolean implements the Boolean semiring ({false, true}, ∨, ∧, false, true).
//
// Metadata & Domain Classification:
//   - Value Domain: {false, true} (Discrete 2-element Boolean algebra)
//   - Target Domain: Transitive closure (Roy-Warshall), graph reachability, and NetKAT packet forwarding policy verification.
//   - Special Properties:
//       * Idempotent Addition & Multiplication: Yes (a || a = a, a && a = a).
//       * Additive Inverses: No.
//       * Fundamental Form Shifting: Unsupported.
//       * Star Behavior: Star(a) is always true (0 hops = true).
type Boolean struct{}

// Plus evaluates path reachability via logical OR: a || b.
func (s Boolean) Plus(a, b bool) bool {
	return a || b
}

// Times evaluates path continuity via logical AND: a && b.
func (s Boolean) Times(a, b bool) bool {
	return a && b
}

// Zero returns the additive identity element (false), representing an unreachable route.
func (s Boolean) Zero() bool {
	return false
}

// One returns the multiplicative identity element (true), representing a connected link.
func (s Boolean) One() bool {
	return true
}

// Star computes the Kleene closure: a* = ⊕_{k=0}^∞ a^k.
// In Boolean algebra, 0 hops yields true (false* = true, true* = true).
func (s Boolean) Star(a bool) bool {
	return true
}
```

### B. Regular Expression Semiring (`regexp.go`)

```go
package semiring

import "fmt"

// Regexp implements the formal language / Regular Expression semiring over string patterns.
//
// Metadata & Domain Classification:
//   - Value Domain: Regular Expressions / Formal string patterns over alphabet Σ.
//   - Target Domain: State elimination (Kleene's algorithm) to synthesize regular expressions from state transition graphs.
//   - Special Algebraic Properties:
//       * Additive Identity Zero(): "∅" (or null/unreachable state sentinel). Represents the empty language ∅.
//           Satisfies: a ⊕ ∅ = a (Language union with empty set) and a ⊗ ∅ = ∅ (Annihilation).
//       * Multiplicative Identity One(): "" (Empty string ε). Represents the 0-symbol transition.
//           Satisfies: a ⊗ "" = a (Concatenation with empty string yields string a unchanged).
//       * Idempotent Addition: Yes (Language union: a | a = a).
//       * Additive Inverses: No (Rig structure).
//       * Fundamental Form Shifting: Unsupported.
//       * Star Behavior: Computes regular Kleene star closure (a)*.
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
```

---

## 6. Database Lineage & Provenance

### Provenance Polynomial Semiring (`provenance.go`)

```go
package semiring

import "fmt"

// Provenance implements the K-relation provenance semiring over symbolic expression strings.
//
// Metadata & Domain Classification:
//   - Value Domain: Symbolic Polynomial Expressions / Annotation tokens
//   - Target Domain: Relational database provenance tracking (K-relations), tuple lineage, security clearance level derivation, and confidence scoring across SQL joins.
//   - Special Properties:
//       * Additive Inverses: No.
//       * Fundamental Form Shifting: Unsupported.
//       * Idempotent Addition: Configurable depending on underlying provenance semiring (e.g., PosBool vs. N[X]).
//       * Star Behavior: Symbolic loop derivation (a)*.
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
func (s Provenance) Star(a string) string {
	if a == "0" {
		return "1"
	}
	return fmt.Sprintf("(%s)*", a)
}
```

---

## 7. Product & Tuple Semirings

### Product / Pairwise Lexicographic Semiring (`product.go`)

```go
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
//       * Inherits algebraic properties (idempotency, inverses, cycle hazards) component-wise from sub-semirings SemiringA and SemiringB.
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
```
