# `Product[A, B]` — Independent Two-Channel Combinator

## Plain-English Operational Goal
Runs two independent semirings `A` and `B` side by side in a **single** elimination pass over the same graph topology (for example, computing minimum latency and widest bandwidth simultaneously without factoring the graph twice).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `Tuple[A, B]{First A; Second B}` (`comparable` when `A, B` are) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `(A.Plus(x.First, y.First), B.Plus(x.Second, y.Second))` / `(ZeroA, ZeroB)` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `(A.Times(x.First, y.First), B.Times(x.Second, y.Second))` / `(OneA, OneB)` |
| **`Star` ($a^*$)** | `(A.Star(x.First), B.Star(x.Second))` |
| **Commutative / Idempotent?** | Commutative iff both `A, B` are; idempotent iff both are |
| **Lean 4 Class** | `StarSemiring (α × β)` (`productSemiring` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | Both component guards must hold independently (no cross-channel coupling). |

## Known Hazards & Numerical Traps
- **Not tie-breaking:** `Product[A, B]` optimizes `First` and `Second` **independently** — the winning `First` value and winning `Second` value may come from *different* paths! When you need a single winning path broken by ties (or a metric + its exact path trace), use `Lexicographic[A, B]` instead.
- **Independent zero channels:** Unlike `Lexicographic`, `(ZeroA, nonZeroB)` is a valid element of `Product` because the two channels are algebraically independent.

## Verified Primary References
- Dolan (2013), *Fun with Semirings* — https://doi.org/10.1145/2500365.2500613
- Direct product of algebraic structures — https://en.wikipedia.org/wiki/Direct_product

## Implementation & Verification
- Go: `go/semiring/product.go`, `go/semiring/semiring_prop_test.go`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`productSemiring`)
