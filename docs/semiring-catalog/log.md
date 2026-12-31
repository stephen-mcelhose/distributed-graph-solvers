# `Log` — Underflow-Safe Log-Space Marginalization

## Plain-English Operational Goal
Computes exact total probability mass across all paths (the same answer as `SumProduct`), but in log-space so deep trellises and long chains never underflow IEEE-754 `float64` to `0.0`.
- **Domain solvers:** `viterbi.LogForwardMarginalSolver` (`ReduceLogMarginals`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `float64` (`comparable`), representing $\ln p \in [-\infty, +\infty)$ |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | $\operatorname{logaddexp}(a, b) = \max(a, b) + \ln(1 + e^{-|a - b|})$ / `-Inf` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `a + b` / `0.0` |
| **`Star` ($a^*$)** | $-\ln(1 - e^a)$ for $a < 0$ (`0.0` when $a = -\infty$) |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), non-idempotent |
| **Lean 4 Class** | Isomorphic via $\exp / \ln$ to `sumProduct` (`StarSemiring NonNegRat`) |
| **Guard / Precondition** | `LogGuard()`: edge weights in $[-\infty, 0.0]$ (`!(w <= 0.0)` rejected, so positive weights, `NaN`, and `+Inf` are rejected) and divergent cycles ($a \ge 0$, i.e. $e^a \ge 1$) rejected. |

## Known Hazards & Numerical Traps
- **Log-sum-exp stability:** Always factor out $m = \max(a, b)$ and use `math.Log1p(math.Exp(-math.Abs(a - b)))` to avoid overflow; handle `(+Inf, +Inf)` and `(-Inf, -Inf)` explicitly before subtracting `m - m`.
- **Sign convention:** Uses standard **positive log-probability** ($\ln p \le 0$, higher is more likely, `Zero = -Inf`). Do not mix with negative log-likelihood / surprisal ($-\ln p \ge 0$, which uses `TropicalMinPlus`).
- **`Star(a)` near $a = 0^-$:** Uses `-math.Log(-math.Expm1(a))` for precision when $e^a$ is close to `1`.

## Verified Primary References
- Log semiring — https://en.wikipedia.org/wiki/Log_semiring
- Rabiner (1989), *A Tutorial on Hidden Markov Models* — https://doi.org/10.1109/5.18626

## Implementation & Verification
- Go: `go/semiring/log.go`, `go/semiring/nan_guard_test.go`, `go/reducer/guards.go` (`LogGuard`)
- Domain: `go/domain/viterbi/viterbi.go`, `go/domain/viterbi/solvers.go`
