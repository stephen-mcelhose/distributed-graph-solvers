# `ShortLex` — Shortlex-Ordered Free Monoid (Shortest Path / Trace Recovery)

## Plain-English Operational Goal
Recovers the **shortest** (fewest-hop, lexicographically smallest tie-broken) exact node/edge sequence between boundary doors in a single elimination pass without storing parent pointers or blowing up into exponential expressions:
- **Standalone:** Unweighted shortest-hop path reconstruction (used in Pass 2 of `ComputeMaxFlowSemiring` in `learn/internal/maxflow/maxflow.go`).
- **Paired via `Lexicographic[Tropical*, ShortLex]`:** Recovers the exact winning stage trace, router hop trace, agent step trajectory, or Viterbi hidden-state sequence alongside the optimal scalar cost (`pipeline.CriticalPathTraceSolver`, `pipeline.BestCaseTraceSolver`, `routing.ShortestRouteTraceSolver`, `agent.MinTokenTrajectorySolver`, `viterbi.NegLogMAPPathSolver`).

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | `string` (`comparable`), fixed-width 16-byte lowercase hex token streams (`ShortLexTokenWidth = 16`) via `EncodeShortLexToken` / `DecodeShortLexTokens` |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | Shorter string wins; lexicographic `<` breaks equal-length ties / `"∅"` |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | String concatenation `a + b` (annihilates on `"∅"`) / `""` |
| **`Star` ($a^*$)** | `""` (empty walk is strictly shortest) |
| **Commutative / Idempotent?** | Commutative ($\oplus$), **non-commutative** ($\otimes$), idempotent ($\oplus$) |
| **Lean 4 Class** | `ConwayStarSemiring ShortLexValue` (`shortLex` + `shortLexConway` in `formal/DGS/SemiringCatalog.lean`) |
| **Guard / Precondition** | None — unconditionally convergent; input alphabet must exclude the `"∅"` sentinel (always true for `EncodeShortLexToken` 16-byte ASCII hex streams). |

## Known Hazards & Numerical Traps
- **Sentinel `"∅"` exclusion:** `"∅"` is 3 UTF-8 bytes (`\xe2\x88\x85`). Arbitrary byte strings that concatenate to `"∅"` would collide with `Zero()`. Always use `EncodeShortLexToken(int64)` (`fmt.Sprintf("%016x", uint64(id) ^ (1 << 63))` — fixed 16-byte lowercase hex with sign bit flipped so signed `int64` order matches lexicographic byte order, including negative IDs).
- **Non-commutative concatenation:** `B ⊗ D* ⊗ C` order is strictly preserved by `go/reducer/working_matrix.go`.
- **No exponential blowup:** Unlike `Regexp` or `Provenance`, `ShortLex` keeps only one winning string per `(i, j)` pair, bounding string length to $O(|V|)$.

## Verified Primary References
- Sims (1994), *Computation with Finitely Presented Groups* — https://doi.org/10.1017/CBO9780511574702
- Shortlex order — https://en.wikipedia.org/wiki/Shortlex_order
- Mohri (2002), *Semiring Frameworks and Algorithms for Shortest-Distance Problems* — https://doi.org/10.25596/jalc-2002-321 (PDF: https://cs.nyu.edu/~mohri/pub/jalc.pdf)

## Implementation & Verification
- Go: `go/semiring/shortlex.go`, `go/semiring/shortlex_test.go`, `learn/internal/maxflow/maxflow.go`
- Lean 4: `formal/DGS/SemiringCatalog.lean` (`shortLex`, `shortLexConway`)
