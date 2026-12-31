# `SecondOrderExpectation` — Probability, Mean & Variance in One Pass

## Plain-English Operational Goal
Extends `Expectation` with a second-moment accumulator so a single elimination pass returns **completion probability**, **conditional mean latency/cost**, and **exact variance / standard deviation** across cyclic retry loops—quantifying jitter/spread without Monte Carlo simulation.
- **Domain solvers:** `pipeline.SLAVarianceSolver`, `agent.RetryLoopSolver` (`AnalyzeRetryLoop`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `SecondOrderExpectationValue` — 4-tuple `(p, r, s, t)` backed by `DualValue[DualValue[float64]]` (`Dual(Dual(SumProduct))`), accessed via `Probability()`, `WeightedFirst()`, `WeightedSecond()`, `WeightedCross()` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | Component-wise addition / `(0, 0, 0, 0)` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `(p1·p2, p1·r2 + p2·r1, p1·s2 + p2·s1, p1·t2 + r1·s2 + s1·r2 + p2·t1)` / `(1, 0, 0, 0)` |
| **`Star` ($a^*$)** | Nested `Dual.Star` over `SumProduct` (exact closed-form series in $(1-p)^{-1}, (1-p)^{-2}, (1-p)^{-3}$ for $p < 1$) |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), non-idempotent |
| **Lean 4 Class** | Certified via nested `dualStarSemiring (dualStarSemiring exactRationalField)` (`T-13` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | `SecondOrderExpectationGuard()`: $p \ge 0$, finite moments, $\rho(D_P) < 1$ on internal subgraphs (rejects closed absorbing traps). |

## Known Hazards & Numerical Traps
- **Not p95 / p99 tail quantiles:** Raw quantiles violate distributivity and cannot be folded in a single pass. `SecondOrderExpectation` computes exact **mean + covariance/variance** via `MeanFirst()`, `MeanSecond()`, `Covariance()`, and `Variance()`; use Chebyshev/Cantelli bounds for distribution-free tail bounds.
- **Catastrophic cancellation in variance:** When $\mathbb{E}[X^2] \approx (\mathbb{E}[X])^2$, float64 subtraction can yield tiny negative values (`-1e-15`); `Variance()` clamps negative rounding noise to `0.0`.
- **Constructor discipline:** Build edges with `NewSecondOrderEdge(probability, firstVal, secondVal)` (pass `(p, x, x)` for single-metric variance; propagates `NaN` cleanly, verified in `go/semiring/nan_guard_test.go`).

## Verified Primary References
- Li & Eisner (EMNLP 2009), *First- and Second-Order Expectation Semirings with Applications to Minimum-Risk Training on Translation Forests* — https://aclanthology.org/D09-1005/

## Implementation & Verification
- Go: `go/semiring/second_order_expectation.go`, `go/semiring/nan_guard_test.go`, `go/reducer/guards.go` (`SecondOrderExpectationGuard`), `go/domain/agent/agent.go`
