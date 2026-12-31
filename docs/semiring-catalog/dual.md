# `Dual[T]` & `VectorDual4[T]` — Forward-Mode Sensitivity & 4-Channel Multi-Metric Probing

## Plain-English Operational Goal
Carries first-order derivatives (automatic differentiation) or 4 simultaneous additive metrics through a **single** graph-reduction pass, avoiding repeated factorizations:
- **`Dual[T]` (`a + bε`, $\varepsilon^2 = 0$):** Computes boundary value $f(x)$ and exact sensitivity $\partial f / \partial \theta$ in one pass (used by `kron.ReduceGridWithSensitivity`).
- **`VectorDual4[T]` (`Primary` + `[4]T` tangent channels):** Computes primary probability/mass plus 4 simultaneous step metrics (e.g., latency, hops, token cost, surprisal) in one pass (`pipeline.MultiMetricPipelineSolver`, `agent.MultiMetricSolver`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `DualValue[T]{Primary, Derivative T}` / `VectorDual4Value[T]{Primary T; Derivatives [4]T}` (`comparable` when `T` is) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | Component-wise `Base.Plus` / `(Base.Zero(), Base.Zero())` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | Product rule: `(a·c, a·d ⊕ b·c)` / `(Base.One(), Base.Zero())` |
| **`Star` ($a^*$)** | `(a*, a* · b · a*)` (exact non-commutative derivative of $a^*$) |
| **Commutative / Idempotent?** | Inherits commutativity and additive idempotency of `Base` (e.g., additively idempotent over `Boolean`, `TropicalMinPlus`, `Bottleneck`; multiplicatively idempotent only over `Boolean`) |
| **Lean 4 Class** | `StarSemiring (Dual α)` (`dualStarSemiring`), `ConwayStarSemiring (Dual α)` (`dualConway`) |
| **Guard / Precondition** | `DualSumProductGuard`, `DualLinearFieldGuard`, `DualLogGuard`, `DualTropicalMinPlusGuard`, `VectorDual4SumProductGuard`, `VectorDual4LinearFieldGuard` |

## Known Hazards & Numerical Traps
- **Non-commutative `Star` order:** Must compute `a* ⊗ b ⊗ a*` (NOT `b ⊗ (a*)²`) so `Dual[Base]` remains sound over non-commutative base rigs.
- **Half-zero dual elements:** `(0, d)` (`0 + dε`) is a valid non-zero dual element (its additive zero is `(0, 0)`, which annihilates all `x` cleanly). However, when encoding probabilistic expectation edges, a zero-probability edge should carry zero tangent mass `(0, 0)`.
- **Conditional expectation division:** Over `SumProduct`, `Derivatives[k]` accumulates probability-weighted metric mass $\sum_\pi P(\pi) M_k(\pi)$; divide by `Primary` ($P_{\text{total}}$) at the boundary to obtain conditional means.

## Verified Primary References
- Dual numbers & forward-mode AD — https://en.wikipedia.org/wiki/Dual_number
- Eisner (2002), *Parameter Estimation for Probabilistic Finite-State Transducers* — https://aclanthology.org/P02-1001/

## Implementation & Verification
- Go: `go/semiring/dual.go`, `go/semiring/dual_test.go`, `go/reducer/guards.go`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`dualStarSemiring`, `dualConway`, `dual_star_unfolds_left`, `dual_star_sum`, `dual_star_product`)
