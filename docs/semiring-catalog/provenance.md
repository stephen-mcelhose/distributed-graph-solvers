# `Provenance` — Symbolic Derivation & Data Lineage

## Plain-English Operational Goal
Preserves the exact symbolic formula showing *which combinations* of upstream edges, services, or citations contribute to each boundary connection (e.g., `(a · b) + c`), like a source-map for folded graphs.
- **Domain solvers:** `pipeline.LineageSolver` (zero-value safe); planned citation-trail backbone for Knowledge Graph compilation (Issue `#91`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `string` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `"(a + b)"` (with identity simplification) / `"0"` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `"(a · b)"` (with identity/zero simplification) / `"1"` |
| **`Star` ($a^*$)** | `"1"` if $a \in \{\text{"0"}, \text{"1"}\}$, else `"(a)*"` |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$) modulo polynomial equivalence, **non-idempotent** ($\mathbb{N}[X]$: `Plus("a", "a") == "(a + a)"`) |
| **Lean 4 Class** | Symbolic free expression algebra (axioms hold modulo polynomial equivalence) |
| **Guard / Precondition** | None — unconditionally terminates; avoid raw `"0"` / `"1"` sentinel strings as user edge labels. |

## Known Hazards & Numerical Traps
- **Exponential expression blowup:** On dense or heavily cyclic graphs, symbolic provenance strings grow exponentially with elimination steps. Use `Provenance` on sparse/small-to-medium subgraphs; for single-path recovery at scale, use `ShortLex` instead.
- **Syntactic vs. semantic equality:** `"(a + b)" != "(b + a)"` as Go strings even though they denote the same provenance polynomial. `BoundaryCoordinator` sorts `SubdomainID`s so snapshot strings are deterministic.
- **Sentinel collision:** `"0"` and `"1"` are reserved identities; do not pass them as raw tag names.

## Verified Primary References
- Green, Karvounarakis & Tannen (PODS 2007), *Provenance Semirings* — https://doi.org/10.1145/1265530.1265535 (PDF: https://web.cs.ucdavis.edu/~green/papers/pods07.pdf)

## Implementation & Verification
- Go: `go/semiring/provenance.go`, `go/streaming/streaming_test.go`, `go/domain/pipeline/solvers.go`
