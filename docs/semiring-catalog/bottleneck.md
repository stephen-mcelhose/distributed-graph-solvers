# `Bottleneck` — Widest Path / Max-Min Capacity

## Plain-English Operational Goal
Computes the maximum sustainable capacity of a single un-splittable stream between boundary doors: every path is capped by its narrowest link ($\min$), and parallel paths compete by taking the widest alternative ($\max$).
- **Domain solvers:** `routing.WidestPathSolver`, `routing.MaxLinkSLASolver`, `pipeline.PipelineThroughputSolver` (all zero-value safe); Pass 1 of `ComputeMaxFlowSemiring` (`learn/internal/maxflow/maxflow.go`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `float64` (`comparable`) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | `max(a, b)` / `0.0` (over $\mathbb{R}_{\ge 0} \cup \{+\infty\}$) |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | `min(a, b)` / `+Inf` |
| **`Star` ($a^*$)** | `+Inf` (empty walk has unbounded capacity) |
| **Commutative / Idempotent?** | Commutative ($\oplus, \otimes$), idempotent ($\oplus, \otimes$) |
| **Lean 4 Class** | `StarSemiring BottleneckCapacity` (`bottleneckCapacity` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | Unconditionally convergent for non-negative weights ($w \ge 0$); reject negative or `NaN` edge weights at public boundary. |

## Known Hazards & Numerical Traps
- **Not splittable Max-Flow:** `Bottleneck` routes a *single* un-splittable stream. Splittable multi-path flow violates distributivity because pushing flow consumes residual capacity; see `learn/internal/maxflow/` for the 2-pass `Bottleneck` + `ShortLex` residual loop.
- **Not lexicographically left-distributive:** Pairing `Bottleneck` as primary in `Lexicographic[Bottleneck, B]` fails left-distributivity (`bottleneck_lexicographic_fails_left_distrib` proved in `formal/DGS/SemiringCatalog.lean`).
- **Bit-exact IEEE-754 preservation:** `Bottleneck` performs zero float arithmetic (comparisons/copies only), so returned capacities are bit-for-bit exact input edge values.

## Verified Primary References
- Gondran & Minoux (2008), *Graphs, Dioids and Semirings* — https://link.springer.com/book/10.1007/978-0-387-75450-5
- Mohri (2002), *Semiring Frameworks and Algorithms for Shortest-Distance Problems* — https://doi.org/10.25596/jalc-2002-321 (PDF: https://cs.nyu.edu/~mohri/pub/jalc.pdf)

## Implementation & Verification
- Go: `go/semiring/bottleneck.go`, `go/semiring/semiring_prop_test.go`
- Python / SQLite: `src/dgs/solvers/semirings.py`, `src/dgs/solvers/sql_semiring.py`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`bottleneckCapacity`, `bottleneck_lexicographic_fails_left_distrib`)
