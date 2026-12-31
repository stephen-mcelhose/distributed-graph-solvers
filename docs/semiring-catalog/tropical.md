# `TropicalMinPlus` & `TropicalMaxPlus` — Shortest Path & Critical Path

## Plain-English Operational Goal
Computes exact minimum-cost paths (`TropicalMinPlus`: latency, hops, surprisal $-\ln p$) or maximum-gain/longest-delay paths (`TropicalMaxPlus`: DAG critical path, goal fitness, log-likelihood $\ln p$) across boundary doors.
- **Domain solvers:**
  - `TropicalMinPlus`: `routing.ShortestPathSolver`, `routing.LowestCostSolver`, `routing.MinHopSolver`, `pipeline.BestCaseLatencySolver`, `agent.MinTokenPathSolver`, `viterbi.NegLogMAPTrellisSolver`.
  - `TropicalMaxPlus`: `pipeline.CriticalPathSolver`, `routing.WorstCaseDelaySolver`, `viterbi.LogMAPTrellisSolver`.

## Algebraic Contract & Preconditions
| Property | `TropicalMinPlus` | `TropicalMaxPlus` |
| :--- | :--- | :--- |
| **Carrier type (`T`)** | `float64` (`comparable`) | `float64` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `min(a, b)` / `+Inf` | `max(a, b)` / `-Inf` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `a + b` / `0.0` | `a + b` / `0.0` |
| **`Star` ($a^*$)** | `0.0` if $a \ge 0$, `-Inf` if $a < 0$ | `0.0` if $a \le 0$, `+Inf` if $a > 0$ |
| **Commutative / Idempotent?** | Commutative, idempotent ($\oplus$), selective & cancellative | Commutative, idempotent ($\oplus$), selective & cancellative |
| **Lean 4 Class** | `StarSemiring TropicalMinPlusValue` (`tropicalMinPlus`) | `StarSemiring TropicalMaxPlusValue` (`tropicalMaxPlus`) |
| **Guard / Precondition** | `TropicalMinPlusGuard()` (rejects negative-weight cycles & `NaN`/`-Inf`) | `TropicalMaxPlusGuard()` (rejects positive-weight cycles & `NaN`/`+Inf`; DAG-only for positive latencies) |

## Known Hazards & Numerical Traps
- **Negative / positive cycles:** A negative cycle in `TropicalMinPlus` (or a positive-latency/reward-hacking cycle in `TropicalMaxPlus`) diverges to $\mp\infty$; `TropicalMinPlusGuard` returns `*NegativeCycleError`, and `TropicalMaxPlusGuard` returns `*CycleHazardError`.
- **`Zero ⊗ ±Inf` and `NaN` propagation:** `NaN` inputs always propagate first; `Zero()` annihilates finite weights (`+Inf + x = +Inf`, `-Inf + x = -Inf`).
- **Selectivity + cancellativity:** Both tropical rigs are selective and strictly cancellative on finite reals, making them valid primaries for `Lexicographic[Tropical*, B]` (including `ShortLex` trace recovery).

## Verified Primary References
- Tropical semiring — https://en.wikipedia.org/wiki/Tropical_semiring
- Mohri (2002), *Semiring Frameworks and Algorithms for Shortest-Distance Problems* — https://doi.org/10.25596/jalc-2002-321 (PDF: https://cs.nyu.edu/~mohri/pub/jalc.pdf)
- Tarjan (1981), *A Unified Approach to Path Problems* — https://doi.org/10.1145/322261.322273

## Implementation & Verification
- Go: `go/semiring/tropical.go`, `go/semiring/nan_guard_test.go`, `go/reducer/guards.go` (`TropicalMinPlusGuard`, `TropicalMaxPlusGuard`)
- Python / SQLite: `src/dgs/solvers/semirings.py`, `src/dgs/solvers/sql_semiring.py`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`tropicalMinPlus`, `tropicalMaxPlus`) + `dgs-oracle` differential parity
