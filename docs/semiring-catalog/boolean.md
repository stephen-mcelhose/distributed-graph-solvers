# `Boolean` — Reachability & Connectivity

## Plain-English Operational Goal
Answers binary yes/no reachability across any directed graph (cyclic or acyclic): *"Can traffic, a fault, or a packet reach boundary door $j$ from door $i$?"*
- **Domain solvers:** `pipeline.BlastRadiusSolver`, `routing.RouteReachabilitySolver`, `netkat.PolicyReachabilitySolver` (all zero-value safe).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `bool` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `a \|\| b` / `false` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `a && b` / `true` |
| **`Star` ($a^*$)** | `true` for all $a \in \{\text{false}, \text{true}\}$ |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), idempotent ($\oplus, \otimes$) |
| **Lean 4 Class** | `ConwayStarSemiring Bool` (`booleanConway` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | None — unconditionally convergent on all directed graphs (including arbitrary cycles). |

## Known Hazards & Numerical Traps
- **None numerically:** Exact discrete `bool` algebra; zero floating-point rounding or cycle divergence hazards.
- **Modeling trap:** Answers *existence* of a path, not path multiplicity or capacity. Use `SumProduct` for path counts/mass or `Bottleneck` for capacity.

## Verified Primary References
- Dolan (2013), *Fun with Semirings* — https://doi.org/10.1145/2500365.2500613
- Semiring overview — https://en.wikipedia.org/wiki/Semiring

## Implementation & Verification
- Go: `go/semiring/boolean.go`, `go/semiring/semiring_prop_test.go`
- Python / SQLite: `src/dgs/solvers/semirings.py`, `src/dgs/solvers/sql_semiring.py`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`booleanReachability`, `booleanConway`) + `dgs-oracle` differential parity
