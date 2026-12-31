# `MaxProduct` — Most Reliable Path / MAP Decoding

## Plain-English Operational Goal
Finds the single highest-probability path between boundary doors when edge success probabilities are independent: multiplies probabilities along a path ($\times$) and chooses the highest-likelihood alternative ($\max$).
- **Domain solvers:** `routing.MostReliableRouteSolver`, `viterbi.MAPTrellisSolver`, `agent.MostLikelyTrajectorySolver`, `factor.MaxMarginalsSolver`.

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `float64` (`comparable`), representing $p \in [0, 1]$ |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `max(a, b)` / `0.0` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `a * b` (with `0 * ±Inf = 0`, `NaN` propagated) / `1.0` |
| **`Star` ($a^*$)** | `1.0` when $0 \le a \le 1$, else `+Inf` (`!(0.0 <= a && a <= 1.0)`) |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), idempotent ($\oplus$ only) |
| **Lean 4 Class** | `StarSemiring UnitProb` (`maxProduct` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | `MaxProductGuard()`: edge probabilities in $[0, 1]$ (rejects $p < 0$, $p > 1$, `NaN`, `+Inf`). |

## Known Hazards & Numerical Traps
- **Deep-path underflow:** Products of hundreds of probabilities underflow IEEE-754 `float64` below $10^{-308}$ to `0.0`. For long chains/trellises, switch to `TropicalMaxPlus` with $\ln p \le 0$ (`viterbi.LogMAPTrellisSolver`) or `TropicalMinPlus` with $-\ln p \ge 0$ (`viterbi.NegLogMAPPathSolver`).
- **Cycle gain $> 1$:** Any cycle with product $> 1$ diverges to `+Inf`; `MaxProductGuard` enforces $0 \le p \le 1$.
- **Independence assumption:** Multiplying edge reliabilities assumes link failures are statistically independent.

## Verified Primary References
- Rabiner (1989), *A Tutorial on Hidden Markov Models* — https://doi.org/10.1109/5.18626
- Kschischang, Frey & Loeliger (2001), *Factor Graphs and the Sum-Product Algorithm* — https://doi.org/10.1109/18.910572

## Implementation & Verification
- Go: `go/semiring/maxproduct.go`, `go/reducer/guards.go` (`MaxProductGuard`), `go/domain/viterbi/`
- Python / SQLite: `src/dgs/solvers/semirings.py`, `src/dgs/solvers/sql_semiring.py`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`maxProduct`)
