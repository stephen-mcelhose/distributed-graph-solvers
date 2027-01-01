# `Lexicographic[A, B]` — Priority-Ordered Multi-Objective & Trace Tie-Breaking

## Plain-English Operational Goal
Optimizes a primary objective `A` first, and whenever two paths tie on `A`, breaks ties deterministically using a secondary semiring `B`:
- **Primary + Secondary metric:** minimize Cost, break ties by fewest Hops (`routing.CostHopSolver`); maximize GoalGain, break ties by lowest Latency (`agent.GoalFitnessSolver`).
- **Primary metric + Exact path trace:** pair `TropicalMinPlus`/`TropicalMaxPlus` with `ShortLex` to recover the exact winning sequence of stages/hops/states in one pass (`pipeline.CriticalPathTraceSolver`, `routing.ShortestRouteTraceSolver`, `agent.MinTokenTrajectorySolver`, `viterbi.NegLogMAPPathSolver`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `Tuple[A, B]{First A; Second B}` (`comparable` when `A, B` are) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | Winner of `SemiringA.Plus(x.First, y.First)`; on exact tie (`a1 == a2`), `(a1, SemiringB.Plus(x.Second, y.Second))` / `(ZeroA, ZeroB)` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `(x.First ⊗_A y.First, x.Second ⊗_B y.Second)` (annihilates to `Zero()` if either operand is zero) / `(OneA, OneB)` |
| **`Star` ($a^*$)** | `(OneA, OneB)` when `a1* == OneA`; otherwise `(a1*, SemiringB.Star(a2))` (divergent cycle) |
| **Commutative / Idempotent?** | Commutative iff both `A, B` are; idempotent iff both are |
| **Lean 4 Class** | `StarSemiring LexMinPlusValue` (`lexicographicMinPlus`) + counterexample `bottleneck_lexicographic_fails_left_distrib` |
| **Guard / Precondition** | `LexicographicGuard(guardA, checkEdgeB)` (general) or `LexicographicMinPlusGuard()` (for `(TropicalMinPlus, TropicalMinPlus)`, also rejecting zero-primary negative-secondary cycles like `(0, -1)`) — **requires `A` to be selective AND strictly cancellative** (`TropicalMinPlus`, `TropicalMaxPlus`). |

## Known Hazards & Numerical Traps
- **Selectivity + cancellativity REQUIRED on `A`:** Using a non-cancellative primary like `Bottleneck` **breaks left-distributivity** (formally proved via `bottleneck_lexicographic_fails_left_distrib` in `formal/DGS/SemiringCatalog.lean`). Never use `Lexicographic[Bottleneck, *]`.
- **Half-zero tuple invariant:** Callers must ensure `First == ZeroA ⇔ Second == ZeroB` on input edges.
- **Float64 tie sensitivity:** Exact equality `x.First == y.First` uses IEEE-754 equality; mathematically equal paths differing by 1 ULP will not invoke `SemiringB.Plus`.

## Verified Primary References
- Mohri (2002), *Semiring Frameworks and Algorithms for Shortest-Distance Problems* — https://doi.org/10.25596/jalc-2002-321 (PDF: https://cs.nyu.edu/~mohri/pub/jalc.pdf)
- Lexicographic order — https://en.wikipedia.org/wiki/Lexicographic_order

## Implementation & Verification
- Go: `go/semiring/lexicographic.go`, `go/semiring/shortlex_test.go`, `go/reducer/guards.go` (`LexicographicGuard`, `LexicographicMinPlusGuard`)
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`lexicographicMinPlus`, `bottleneck_lexicographic_fails_left_distrib`)
