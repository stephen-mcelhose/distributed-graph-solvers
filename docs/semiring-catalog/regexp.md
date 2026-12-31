# `Regexp` — Kleene Regular-Expression Path Language

## Plain-English Operational Goal
Summarizes **every** possible path between two boundary doors as a single regular expression (e.g., `a(b)*c`), implementing Kleene's theorem / Brzozowski-McCluskey state elimination directly inside the generic Schur reducer.
- **Domain solvers:** `netkat.PathRegexSolver` (`netkat.SynthesizePathExpressions`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `string` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `"(a\|b)"` (alternation) / `"∅"` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `"ab"` (concatenation) / `""` (empty string) |
| **`Star` ($a^*$)** | `""` if $a \in \{\text{"∅"}, \text{""}\}$, else `"(a)*"` |
| **Commutative / Idempotent?** | Commutative ($\oplus$) & idempotent ($\oplus$) modulo regular-language equivalence; **non-commutative** ($\otimes$) |
| **Lean 4 Class** | Kleene algebra (modulo regular-language equivalence) |
| **Guard / Precondition** | None — unconditionally terminates; `netkat.validateRuleLabels` rejects `"∅"` and regex metacharacters `\|()*` (while allowing `""` as an epsilon hop). |

## Known Hazards & Numerical Traps
- **Expression blowup:** Exact regular expressions can grow exponentially ($O(4^n)$) on dense cyclic graphs. Keep `Regexp` for compact policy/firewall automata (`netkat`), or use `ShortLex` when only one shortest path is needed.
- **Non-commutative concatenation:** `Times("a", "b") != Times("b", "a")`; elimination kernels strictly preserve `B ⊗ D* ⊗ C` order.
- **Sentinel exclusion:** User edge labels must not equal `"∅"` (`Zero`); `""` represents the empty-hop identity `One()`.

## Verified Primary References
- Kleene algebra — https://en.wikipedia.org/wiki/Kleene_algebra
- Anderson et al. (POPL 2014), *NetKAT: Semantic Foundations for Networks* — https://doi.org/10.1145/2535838.2535862

## Implementation & Verification
- Go: `go/semiring/regexp.go`, `go/domain/netkat/netkat.go`, `go/domain/netkat/solvers.go`
