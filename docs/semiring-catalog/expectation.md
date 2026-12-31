# `Expectation` — Probability Mass & Expected Dwell / Cost

## Plain-English Operational Goal
Computes both **total transition probability** $p$ and **probability-weighted expected step metric** $v = \mathbb{E}[X \cdot \mathbb{1}_{\text{reach}}]$ across cyclic retry loops in a single elimination pass. Dividing `v / p` (`ConditionalMean()`) yields exact conditional mean SLA dwell time, token burn, retry amplification, or Mean First Passage Time (MFPT).
- **Domain solvers:** `pipeline.SLADwellSolver`, `pipeline.PipelineCostSolver`, `pipeline.RetryAmplificationSolver`, `routing.ExpectedRouteLatencySolver`, `agent.ExpectedTokenBurnSolver`, `agent.ExpectedToolCallsSolver`, `viterbi.ExpectedStateDwellTrellisSolver`.

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `ExpectationValue{Probability, WeightedValue float64}` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `(p1 + p2, v1 + v2)` / `(0, 0)` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `(p1·p2, p1·v2 + p2·v1)` / `(1, 0)` |
| **`Star` ($a^*$)** | `(1/(1-p), v/(1-p)^2)` for $p < 1$ |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), non-idempotent |
| **Lean 4 Class** | `StarSemiring ExpectationRat` (`expectationSemiring` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | `ExpectationGuard()`: edge probabilities $p \ge 0$, finite `WeightedValue`, spectral radius $\rho(D_P) < 1$ on internal subgraphs (rejects closed absorbing traps where $1 - p \le 0$). |

## Known Hazards & Numerical Traps
- **Constructor discipline:** Always build edges with `NewExpectationEdge(p, stepValue)` (stores `(p, p * stepValue)`), NOT raw `(p, stepValue)`.
- **Closed internal loops ($p \ge 1$):** `(1 - p)^2` in `Star` diverges as $p \to 1^-$; `ExpectationGuard` rejects non-convergent pivots.
- **Unconditional vs. conditional mean:** When paths can leak/timeout outside `CapturingStates` ($p < 1$), `WeightedValue` is the *unconditional* contribution; call `ConditionalMean()` (`WeightedValue / Probability`) for the mean conditioned on reaching that boundary state.

## Verified Primary References
- Eisner (2002), *Parameter Estimation for Probabilistic Finite-State Transducers* — https://aclanthology.org/P02-1001/
- Absorbing Markov chains (expected steps / MFPT) — https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps

## Implementation & Verification
- Go: `go/semiring/expectation.go`, `go/semiring/expectation_test.go`, `go/reducer/expectation_test.go`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`expectationSemiring`), `formal/DGS/FundamentalForm.lean` (`expected_sojourn_is_unique_and_nonnegative`)
