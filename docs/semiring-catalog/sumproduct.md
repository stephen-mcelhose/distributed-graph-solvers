# `SumProduct` — Total Path Probability Mass & Marginalization

## Plain-English Operational Goal
Sums the total probability mass (or weighted path count) across **all** paths connecting boundary doors, multiplying weights along each path ($\times$) and summing across parallel alternatives ($+$).
- **Domain solvers:** `pipeline.CompletionProbabilitySolver`, `agent.ResolutionProbabilitySolver`, `factor.MarginalizeSolver` (`factor.MarginalizeInterior`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `float64` (`comparable`), representing $w \ge 0$ |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `a + b` / `0.0` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `a * b` (with `0 * ±Inf = 0`, `NaN` propagated) / `1.0` |
| **`Star` ($a^*$)** | `1 / (1 - a)` for $0 \le a < 1$ |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), non-idempotent |
| **Lean 4 Class** | `StarSemiring NonNegRat` (`sumProduct` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | `SumProductGuard()`: finite non-negative weights ($w \ge 0$), internal spectral radius $\rho(D) < 1$ (rejects closed absorbing traps where $1 - a \le 0$). |

## Known Hazards & Numerical Traps
- **Spectral radius $\rho(D) < 1$:** Even if every individual edge has $w < 1$, a cycle or strongly connected cluster whose loop gain $\ge 1$ diverges (`1 / (1 - a)` blows up); `SumProductGuard` rejects non-convergent pivots.
- **`0 * ±Inf` annihilation:** Standard IEEE-754 gives `0 * Inf = NaN`; both Go (`go/semiring/sumproduct.go`) and Python (`src/dgs/solvers/semirings.py`) explicitly return `0.0` when either operand is `0.0` (while still propagating `NaN`).
- **Deep underflow:** On long probabilistic trellises, prefer `Log` (`viterbi.LogForwardMarginalSolver`).

## Verified Primary References
- Kschischang, Frey & Loeliger (2001), *Factor Graphs and the Sum-Product Algorithm* — https://doi.org/10.1109/18.910572
- Neumann series ($\rho(D) < 1$) — https://en.wikipedia.org/wiki/Neumann_series

## Implementation & Verification
- Go: `go/semiring/sumproduct.go`, `go/reducer/guards.go` (`SumProductGuard`), `go/domain/factor/`
- Python / SQLite: `src/dgs/solvers/semirings.py`, `src/dgs/solvers/sql_semiring.py`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`sumProduct`) + `dgs-oracle` differential parity (`MarkovAbsorbing`)
