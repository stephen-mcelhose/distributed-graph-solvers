# Falsifiable Claims Matrix

Every critique, boundary, and capability claim in this repository is formulated below as an **executable, falsifiable claim** with a concrete pass/fail threshold and a runnable command. Nothing is accepted on trust—each claim's status is updated only after running its executable test or benchmark.

### Status Legend
| Status Token | Meaning |
| :--- | :--- |
| `CONFIRMED (<target>)` | A **critique / failure-mode claim** was empirically reproduced on `<target>` (e.g., frozen `v5` sketch or naive formula). |
| `FIXED (<target>)` | The reproduced failure mode was fixed in `<target>` and is now covered by regression / `rapid` tests. |
| `VERIFIED (<target>)` | A **positive behavioral, equivalence, or performance claim** passed its executable test/benchmark against its falsification threshold on `<target>` (and has not been falsified). |
| `RESOLVED (<method>)` | An open specification gap was resolved by defining and testing a concrete contract. |
| `CONFIRMED (PRECONDITION)` / `CONFIRMED (DOCUMENTED BOUNDARY)` | The failure mode is inherent to the math when a precondition is violated; enforced by a runtime audit/guard or documented algebraic boundary. |
| `FALSIFIED` | The claim failed its executable pass/fail threshold. |

| ID | Target | Short Name | Status |
| :--- | :--- | :--- | :--- |
| `C-01` | `docs/paper.md` §3, `v5.py` | Sparse fill-in dropped by SQL `LEFT JOIN` | `CONFIRMED (v5) / FIXED (dgs)` |
| `C-02` | `docs/paper.md` §3, `v5.py` | Sparse absent pivot entries poison inverse with `NULL` | `CONFIRMED (v5) / FIXED (dgs)` |
| `C-03` | `v5.py`, `sketch-v5.go` | Odd eliminable node count leaves 1 internal state uneliminated | `CONFIRMED (v5) / FIXED (dgs)` |
| `C-04` | `sketch-v5.go` | Unmapped node IDs panic or corrupt compacted matrix indices | `FIXED (go)` |
| `C-05` | `v5.py`, `schur_microbenchmark.py` | Unsorted `capturing_states` causes silent row/col permutation mismatch | `CONFIRMED (v5) / FIXED (dgs)` |
| `C-06` | `docs/paper.md` §6.1, `v5.py`, `sketch-v5.go` | `|det(D)| > eps` both rejects $\kappa=1$ blocks and accepts $\kappa \approx 10^{15}$ blocks | `CONFIRMED (v5) / FIXED (dgs)` |
| `C-07` | `docs/paper.md` §1/§3/§5 | `A - B D^-1 C` fails on DAG & Markov state reduction; test `(I - D)^-1` & post-processing division | `CONFIRMED (v5) / FIXED (dgs)` |
| `C-08` | `docs/paper.md` §2, App. A | Cross-subdomain edges break independent scatter-gather exactness | `CONFIRMED (PRECONDITION)` |
| `C-09` | `schur_microbenchmark.py` | Micro-batch sweep is synthetic (`w * 0.05`); SQLite lags LAPACK & leaks $O(N^3)$ tables | `CONFIRMED (v5)` |
| `C-10` | `docs/paper.md` §3/§8 | `REAL` (`float32` in PostgreSQL) violates $10^{-15}$ verification accuracy | `CONFIRMED (float32)` |
| `C-11` | `docs/paper.md` §5 | Telemetry stream → measurement matrix contract is undefined | `RESOLVED (Ridge + Markov)` |
| `C-12` | `go/semiring/schur.go`, `src/dgs/solvers/` | Naive idempotent `Star2x2` double-counts cycles on non-idempotent semirings | `CONFIRMED (naive) / FIXED (dgs + go)` |
| `C-13` | `go/reducer/guards.go`, `sql_semiring.py` | Unguarded Kleene-star diverges on negative/spectral-$\ge 1$ cycles; guarded Python/SQLite/Go parity | `CONFIRMED (unguarded) / FIXED (guards) / VERIFIED (Python + SQLite + Go)` |
| `C-14` | `go/reducer/guards.go` | `checkMaxProductPivotPair` checks `p01*p10 <= 1.0`, admitting off-diagonal weights `> 1.0` outside `[0, 1]` | `CONFIRMED (go) / FIXED (go)` |
| `C-15` | `go/semiring/{regexp,provenance}.go` | Go `string` equality on `Regexp`/`Provenance` fails commutativity & distributivity syntactically; laws hold only modulo language/polynomial equivalence | `CONFIRMED (DOCUMENTED BOUNDARY)` |
| `C-16` | `go/streaming/` | Streaming `SubdomainWorker` + `BoundaryCoordinator` matches batch reduction across semirings | `VERIFIED (go)` |
| `C-17` | `go/streaming/` | Single-subdomain streaming update ($N_k=60, K=8, M=12$) is $\ge 5\times$ faster than full batch | `VERIFIED (go)` |
| `C-18` | `go/streaming/` | 10,000 sequential updates + `+1e6` spike stay drift-free via exact full gather (`T-12` reserve) | `VERIFIED (go)` |
| `C-19` | `go/streaming/` | Out-of-order, skipped, and duplicate `SubdomainDelta`s never corrupt coordinator state | `VERIFIED (go)` |
| `C-20` | `go/semiring/dual.go`, `second_order_expectation.go` | Single-pass `Dual[T]`, `VectorDual4[T]`, and `SecondOrderExpectation` match analytical moments, 4-pass `Expectation`, and Kron $\partial L_{\text{red}}/\partial g_e$ | `VERIFIED (go)` |

---

## Gate Decision: Layer 2 → Layer 3

- **Decision:** **PROCEED to Layer 3 (`SqliteSchurReducer`).**
- **Rationale:** Layer 2 confirmed `C-06`, `C-07`, and `C-08`, and classified all three as **preconditions or guardrail bugs rather than catastrophic failure of Schur state reduction**:
  - `C-08` is an explicit modeling precondition (Capturing States $X$ must separate parallel subdomains; enforce with a pre-flight separator audit).
  - `C-07` is a modeling-family declaration (Equilibrium/Precision `A - B D^-1 C` vs. Transition/Markov/DAG via `I - M` shift `T-02`); the inner SQL elimination engine is identical for both.
  - `C-06` is a bug in the `|det| > eps` guardrail, cleanly replaced by scale-invariant $\kappa_F$ (`T-01`).
- **Tricks activated in Layer 3 (each justified by a confirmed claim):** `T-01` ($\kappa_F$ conditioning), `T-02` (`I - M` shift for DAG/Markov), and `T-06` (sparse `COALESCE` + `UNION ALL / GROUP BY` fill-in preservation + 1×1 odd-count pass + intermediate table cleanup). `T-04` (semiring Kleene star), `T-05` (Woodbury), and `T-08` (GTH) remain dormant until triggered by empirical failure.

---

## Detailed Claims & Falsification Tests

### `C-01` — Sparse Fill-In Dropped by SQL `LEFT JOIN`
- **Critique Claim:** When only non-zero entries are stored in `system_matrix` (sparse representation) and boundary nodes $(i, j) \in X \times X$ have no direct edge ($A_{ij} = 0$) but connect through eliminated pivots $(p_1, p_2)$, the Section 3 `LEFT JOIN` omits $(i, j)$ from the output table completely.
- **Falsified If:** Sparse-loaded SQL elimination produces the exact non-zero entry $S_{ij} = -(B D^{-1} C)_{ij}$ with `max_abs_err < 1e-11`.
- **Minimal Test:** $4 \times 4$ SPD matrix with $X = \{1, 2\}$, $Y = \{3, 4\}$, $A = \text{diag}(4, 4)$ (no $(1,2)$ or $(2,1)$ rows inserted), $B_{1,3} = 1, C_{3,2} = 1$, $D = \text{diag}(2, 2)$. True $S_{1,2} = -0.5$.
- **Expected Failure Mode:** Output table has no row for `(1, 2)`; reconstructed $S_{1,2} = 0.0$, `max_abs_err = 0.5`.

### `C-02` — Sparse Absent Pivot Entries Poison Inverse with `NULL`
- **Critique Claim:** In sparse storage where off-diagonal pivot edges $(p_1, p_2)$ or $(p_2, p_1)$ are absent (implicit `0.0`), `MAX(CASE ... END)` returns `NULL`, making `det = NULL`, `inv_pivot_* = NULL`, and turning the Schur update into a silent no-op (`S == A`).
- **Falsified If:** Sparse-loaded $D = \text{diag}(2, 2)$ (only `(3,3)` and `(4,4)` inserted) computes `inv_pivot_00 = 0.5, inv_pivot_11 = 0.5` and matches `S_true` within `1e-11`.
- **Minimal Test:** Same $4 \times 4$ sparse matrix as `C-01` with `(3,4)` and `(4,3)` omitted.
- **Expected Failure Mode:** `pivot_block_elements` yields `pivot_01 = NULL`, `schur_path_updates` yields `NULL`, `COALESCE` zeroes the update, `S_sql == A`.

### `C-03` — Odd Eliminable Node Count Leaves 1 Internal State Uneliminated
- **Critique Claim:** Both `sketches/python/sqlite_schur_test-v5.py` (`cascade_solve`) and `sketches/go/sketch-v5.go` (`CascadeSolveCapturingStates`) terminate when `len(eliminable) < 2`, silently returning an $(M+1)\times(M+1)$ matrix whenever $N - M$ is odd.
- **Falsified If:** Given $N = 8, M = 5$ ($3$ internal nodes), both solvers return a $5 \times 5$ matrix matching `S_true` within `1e-11`.
- **Minimal Test:** $8 \times 8$ SPD matrix, `capturing_states = [1, 2, 3, 4, 5]` (Python) / `[0, 1, 2, 3, 4]` (Go).
- **Expected Failure Mode:** Returned matrix shape is `(6, 6)` instead of `(5, 5)`.

### `C-04` — Unmapped Index Compaction Panic / Silent Corruption in `sketch-v5.go`
- **Critique Claim:** `CascadeSolveCapturingStates` passes raw node IDs from `allNodes` as slice indices into progressively compacted `curr.Elements`, causing an out-of-bounds panic or silent wrong-node elimination whenever `allNodes` is not strictly sorted `0..N-1` (or when `p1, p2` sit above previously compacted indices).
- **Falsified If:** `CascadeSolveCapturingStates` succeeds and matches NumPy `S_true` within `1e-11` for:
  1. 1-based `allNodes = [1, 2, 3, 4, 5, 6, 7]`, `capturing = [1, 2, 3, 4, 5]`
  2. Reversed `allNodes = [6, 5, 4, 3, 2, 1, 0]`, `capturing = [0, 1, 2, 3, 4]` (2+ passes with $N=9$).
- **Expected Failure Mode:** Runtime panic `index out of range [7] with length 7` on case (1); wrong indices eliminated on case (2).

### `C-05` — Unsorted `capturing_states` Permutation Mismatch in Python Sketches
- **Critique Claim:** Passing `capturing_states` in any order other than ascending `all_nodes` order causes `S_sql` to be indexed by ascending node ID while reference `S_true` is indexed by `capturing_states` order.
- **Falsified If:** `capturing_states = [5, 1, 3]` on a $7 \times 7$ non-symmetric SPD-shifted matrix returns `S_sql` aligned to `[5, 1, 3]` with `max_abs_err < 1e-11`.
- **Expected Failure Mode:** `max_abs_err >> 1e-1` due to row/column permutation mismatch.

### `C-06` — `|det(D)| > eps` Conditioning Check Fails Both Ways
- **Critique Claim:** Using $|\det(\mathbf{D})| > \epsilon$ ($\epsilon = 10^{-9}$) as a conditioning guardrail both:
  1. **False positive:** Rejects $\mathbf{D} = 10^{-6}\mathbf{I}_2$ despite $\kappa_2(\mathbf{D}) = 1.0$.
  2. **False negative:** Accepts $\mathbf{D} = \begin{pmatrix} 10^8 & 10^8 \\ 10^8 & 10^8 + 10^{-7} \end{pmatrix}$ ($|\det| = 10.0 > 10^{-9}$) despite $\kappa_2(\mathbf{D}) \approx 4 \times 10^{15}$, producing severe numerical error in $\mathbf{S}$.
- **Falsified If:** Guardrail accepts case (1) with relative error $< 10^{-12}$ and rejects case (2) before catastrophic cancellation occurs.
- **Minimal Test:** Direct unit test against `check_pivot_conditioning` (Python) and `Invert2x2WithGuardrail` (Go).

### `C-07` — State Reduction Operator Mismatch (DAG / Markov / Semiring) & Post-Processing Division
- **Critique Claim:**
  1. On an acyclic DAG adjacency matrix $\mathbf{W}$ (strictly upper triangular), $\mathbf{A} - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$ fails ($\det(\mathbf{D}) = 0$), whereas $\mathbf{A} + \mathbf{B}(\mathbf{I} - \mathbf{D})^{-1}\mathbf{C}$ yields exact boundary path sums.
  2. On a row-stochastic Markov transition matrix $\mathbf{P}$ over $X \cup Y$, $\mathbf{A} - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$ produces invalid non-stochastic entries, whereas $\mathbf{P}_X = \mathbf{A} + \mathbf{B}(\mathbf{I} - \mathbf{D})^{-1}\mathbf{C}$ preserves row sums $= 1$ and exact hitting/return probabilities on Capturing States $X$.
  3. **Post-processing division hypothesis (to test):** Evaluate whether splitting reduction into an additive/multiplicative pass followed by a post-processing division/normalization step reproduces exact $\mathbf{P}_X$ (and identify the exact algebraic condition under which post-pass division is exact vs. approximate).
- **Falsified If:** Section 3 SQL (`A - B D^-1 C`) directly reduces a DAG or row-stochastic Markov matrix to exact boundary path/transition weights without reformulating around $(\mathbf{I} - \mathbf{D})$ or Kleene star $\mathbf{D}^*$.

### `C-08` — Block-Diagonal Separator Violation Breaks Scatter-Gather Exactness
- **Critique Claim:** When internal sub-domains $Y_1, Y_2$ have a non-zero cross-edge $D_{12} \neq 0$ (not routed through Capturing States $X$), independent parallel scatter-gather $\mathbf{S}_{\text{local}} = \mathbf{A}_X - \mathbf{B}_1 \mathbf{D}_1^{-1} \mathbf{C}_1 - \mathbf{B}_2 \mathbf{D}_2^{-1} \mathbf{C}_2$ diverges from exact global $\mathbf{S}_{\text{global}} = \mathbf{A}_X - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$.
- **Falsified If:** `max_abs_err(S_local, S_global) < 1e-11` when $D_{12} \neq 0$.
- **Minimal Test:** $6 \times 6$ SPD matrix with $X = \{1, 2\}$, $Y_1 = \{3, 4\}$, $Y_2 = \{5, 6\}$, and single cross-edge $D_{4,5} = D_{5,4} = 0.8$ (0-indexed `(3, 4)` and `(4, 3)`).
- **How to Reproduce (`C-01`–`C-08`):** `uv run pytest tests/claims/test_c01_c02_c03.py tests/claims/test_c06_c07_c08.py` and `cd go && go test -race ./reducer`.

### `C-09` — Synthetic Micro-Batch Benchmark, Unmeasured LAPACK Baseline, and $O(N^3)$ Table Leak
- **Critique Claim:**
  1. In `schur_microbenchmark.py`, `total_pipeline_latency_ms - solver_latency_ms == window_ms * 0.05` (synthetic formula, no telemetry ingestion).
  2. On $N = 60$, SQLite multi-pass reduction is substantially slower (`> 5×` vs. LAPACK including DB read in `test_c09_c10.py`; `> 100×` vs. pure in-memory LAPACK at larger $N$).
  3. After running `N = 60`, SQLite retains all intermediate `matrix_step_1 .. matrix_step_k` tables (~$O(N^3)$ total rows).
- **Falsified If:** Micro-batch sweep measures real buffered ingestion, SQLite is within `5×` of LAPACK (including DB read) at $N = 60$, and intermediate tables are cleaned up ($O(N^2)$ peak rows).
- **How to Reproduce:** `uv run pytest tests/claims/test_c09_c10.py` (and full single-session benchmark via `make bench-paper`).

### `C-10` — `float32` (`REAL` in PostgreSQL) Precision Drift
- **Critique Claim:** Executing the Section 3 $2 \times 2$ Schur reduction in `float32` (PostgreSQL `REAL`) on the paper's $15 \times 15$ verification test degrades `max_abs_err` from $\sim 5 \times 10^{-15}$ to $> 10^{-6}$.
- **Falsified If:** `float32` reduction achieves `max_abs_err < 1e-11` on $N = 15$.
- **How to Reproduce:** `uv run pytest tests/claims/test_c09_c10.py`.

### `C-11` — Telemetry Stream → Measurement Matrix Contract (Spec Needed)
- **Critique Claim:** `telemetry_stream(timestamp, stream_id, node_id, metric_val)` has no defined mathematical mapping to `system_matrix(row_idx, col_idx, cell_value)`.
- **Resolution Criterion:** Define and test a concrete measurement constructor (e.g., windowed empirical precision matrix $\Theta = \Sigma^{-1}$, span-trace transition counts → stochastic matrix $\mathbf{P}$, or weighted graph Laplacian $\mathbf{L}$) that turns raw telemetry events into a well-posed `system_matrix` suitable for state reduction onto Capturing States $X$.
- **How to Reproduce:** `uv run pytest tests/unit/test_measurements.py` and `cd go && go test -race ./measurement`.

### `C-12` — Non-Idempotent `Star2x2` Cycle Double-Counting
- **Critique Claim:** Computing the bottom-right entry of a 2×2 Kleene star as $s_{11} = (d_{11} \oplus d_{10} \otimes s_{00} \otimes d_{01})^*$ double-counts excursions through $d_{11}$ whenever $\oplus$ is non-idempotent (`SumProduct`, `LinearField`), diverging from exact $(\mathbf{I} - \mathbf{D})^{-1}$.
- **Falsified If:** Naive $s_{11}$ matches exact $(\mathbf{I} - \mathbf{D})^{-1}$ on cyclic non-idempotent blocks, or exact $s_{11} = d_{11}^* \oplus (s_{10} \otimes d_{01} \otimes d_{11}^*)$ diverges by $\ge 10^{-11}$.
- **Resolution (`T-04`):** Using $s_{11} = d_{11}^* \oplus (s_{10} \otimes d_{01} \otimes d_{11}^*)$ satisfies both left and right Kleene fixed points (proved in `formal/DGS/BlockStar2x2.lean`) and matches $(\mathbf{I} - \mathbf{D})^{-1}$ across Python, SQLite, and Go.
- **How to Reproduce:** `uv run pytest tests/claims/test_c12_c13_semirings.py` (Python + SQLite), `cd go && go test -race ./semiring`, and `make integration-check` (Go↔SQLite parity).

### `C-13` — Semiring Divergence Guardrails & Cross-Engine Parity
- **Critique Claim:** Unguarded Kleene-star elimination silently diverges on negative cycles in `TropicalMinPlus` and spectral-radius $\ge 1$ cycles in `SumProduct`.
- **Falsified If:** Any guard accepts a negative tropical cycle or $\rho(D) \ge 1$ `SumProduct` cycle, or valid cyclic graphs diverge by $\ge 10^{-11}$ across Python, SQLite, and Go.
- **Resolution:** Pre-pivot hazard guards (`go/reducer/guards.go`, `src/dgs/solvers/semirings.py`, `src/dgs/solvers/sql_semiring.py`) reject negative/amplifying cycles before inversion, while valid cyclic graphs match across Python, SQLite, and Go.
- **How to Reproduce:** `uv run pytest tests/claims/test_c12_c13_semirings.py` (Python + SQLite), `cd go && go test -race -run TestPivotGuards ./reducer` (Go guards), and `make integration-check` (Go↔SQLite parity).

### `C-14` — `MaxProduct` Off-Diagonal Probability Carrier Violation (Surfaced by Lean 4 Audit)
- **Critique Claim:** Checking `0.0 <= p01 && 0.0 <= p10 && p01*p10 <= 1.0` in `checkMaxProductPivotPair` (`go/reducer/guards.go`) accepts invalid off-diagonal weights outside `[0, 1]` (e.g., `p01 = 2.0, p10 = 0.5`, where `p01*p10 = 1.0`), breaking the `[0, 1]` probability carrier enforced on diagonals (`p00`, `p11`).
- **Falsified If:** `MaxProductGuard().CheckPair` accepts any pivot entry outside `[0, 1]`.
- **Resolution:** Tightened `checkMaxProductPivotPair` to require `0.0 <= p01 && p01 <= 1.0` and `0.0 <= p10 && p10 <= 1.0` (which automatically guarantees `0.0 <= p01*p10 <= 1.0` and rejects `NaN`/`Inf`).
- **How to Reproduce:** `cd go && go test -race -run TestPivotGuards_rejectHazards/maxProductAmplificationHazards ./reducer`.

### `C-15` — Syntactic String Non-Equivalence & `Provenance` Star Boundary (Surfaced by Lean 4 Audit)
- **Critique Claim:** In Go (`go/semiring/regexp.go`, `go/semiring/provenance.go`), `Plus` and `Times` concatenate literal strings (`"(a|b)" != "(b|a)"`, `"a(b|c)" != "(ab|ac)"`), so raw Go `string` equality `==` fails associativity, commutativity, distributivity, and Kleene-star unfolding syntactically. Furthermore, `Provenance.Star("1") = "1"` satisfies `1* = 1 ⊕ 1 ⊗ 1*` **only** when `1 ⊕ 1 = 1` (idempotent/absorptive provenance such as `PosBool[X]`); for non-idempotent bag provenance ($\mathbb{N}[X]$), `1 + 1 = 2 ≠ 1` contradicts `1* = 1` and polynomials are not closed under Kleene star.
- **Resolution (Documented Algebraic Boundary — no runtime fix intended):**
  - `Regexp` is a valid `ConwayStarSemiring` / Kleene algebra **modulo regular-language equivalence** $\mathcal{L}(e_1) = \mathcal{L}(e_2)$ (excluding literal `"∅"`).
  - `Provenance` is a valid **semiring** for acyclic/DAG lineage over $\mathbb{N}[X]$ (modulo commutative polynomial equivalence) and a valid **`StarSemiring`** under `Star("1") = "1"` only under idempotent/absorptive provenance semantics (cyclic non-idempotent bag provenance requires formal power series $\mathbb{N}^\infty[[X]]$ with $1^* = \infty$).
  - Documented explicitly in `go/semiring/README.md`, `formal/README.md`, and `formal/DGS/StarSemiring.lean`.

### `C-16` — Streaming Batch–Stream Equivalence (`go/streaming/`)
- **Status:** `VERIFIED (go)`
- **Claim:** Feeding any sequence of live `EdgeUpdate[T]` observations into $K$ isolated `SubdomainWorker[T]`s and applying emitted `SubdomainDelta[T]`s to `BoundaryCoordinator[T]` produces the exact same $M \times M$ boundary operator as batch `ReduceSemiringToCapturingStates` on the final edge set.
- **Falsified If:** `max_abs_err(S_stream, S_batch) >= 1e-11` on `LinearField`, `TropicalMinPlus`, or `ExpectationValue.Probability`; `>= 1e-10` on `ExpectationValue.WeightedValue`; or any entry differs on `Boolean`.
- **How to Reproduce:** `cd go && go test -v -race -run TestStreaming_MUST_match_batch_reduction_across_semirings ./streaming` (400 randomized `rapid` tests in `go/streaming/streaming_test.go`).

### `C-17` — Sub-Millisecond Single-Subdomain Streaming Update Latency (`go/streaming/`)
- **Status:** `VERIFIED (go)`
- **Claim:** Updating 1 active subdomain ($N_k = 60, M = 12$) inside a $K = 8$ subdomain system ($N_{\text{total}} = 492$) is $\ge 5\times$ faster than full batch `ReduceSemiringAcrossSubdomains` across all 8 subdomains.
- **Falsified If:** Single-subdomain streaming latency is $> 1\text{ ms}$ or speedup vs. full batch is $< 5\times$.
- **Measured Evidence (Apple M2):** `33.2 µs/op` (`68.6 KB/op`, `77 allocs/op`) vs. `365.2 µs/op` (`503 KB/op`, `288 allocs/op`) at `-cpu=1` (**`11.0×` faster**, **`-86.4%` B/op**), and `32.5 µs/op` vs. `339.3 µs/op` at `-cpu=8` (**`10.4×` faster**).
- **How to Reproduce:** `cd go && go test -run='^$' -bench=BenchmarkStreamingUpdate_vs_BatchReduce -benchmem -cpu=1,8 ./streaming` (`go/streaming/benchmark_test.go`).

### `C-18` — Zero Unbounded Drift Over Long Streaming Runs (`go/streaming/`)
- **Status:** `VERIFIED (go)`
- **Claim:** Over `10,000` sequential updates to the same subdomain including alternating `+1e6` magnitude spikes, `BoundaryCoordinator.Snapshot()` stays within `1e-14` of a fresh batch solve (zero cancellation drift because exact gather recomputes $\mathbf{A} \oplus \bigoplus_k \mathbf{V}_k$ from cached contributions).
- **Falsified If:** `max_abs_err(Snapshot(), S_batch) >= 1e-14` after 10,000 updates.
- **How to Reproduce:** `cd go && go test -v -race -run TestStreaming_MUST_have_zero_unbounded_drift_over_10000_updates ./streaming`.

### `C-19` — Out-of-Order & Duplicate Delta Safety (`go/streaming/`)
- **Status:** `VERIFIED (go)`
- **Claim:** Delivering `SubdomainDelta[T]` messages out of order, with skipped sequences, duplicated, or interleaved across subdomains never corrupts `BoundaryCoordinator[T]` state; stale/duplicate sequences (`Sequence <= lastSeq`) are dropped idempotently and skipped sequences fall back to exact re-sum.
- **Falsified If:** Any stale/duplicate delta returns `applied == true`, or out-of-order/interleaved delivery differs from clean in-order delivery by `>= 1e-12`.
- **How to Reproduce:** `cd go && go test -v -race -run TestStreaming_MUST_handle_out_of_order_and_duplicate_deltas ./streaming` (`rapid`).

### `C-20` — Single-Pass Multi-Measurement & Forward-Mode Autodiff Equivalence (`go/semiring/dual.go`, `second_order_expectation.go`)
- **Status:** `VERIFIED (go)`
- **Claim:** Lifting any base `Semiring[T]` via `Dual[T]` / `VectorDual4[T]` and running a single `ReduceSemiringToCapturingStates` or `ReduceSemiringAcrossSubdomains` pass produces:
  1. Exact parity between `Dual(SumProduct)` and `Expectation` (`< 1e-9`) and between `VectorDual4(SumProduct)` and 4 independent `Expectation` reductions (`< 1e-9`).
  2. Exact cyclic geometric variance $p / (1 - p)^2$ and agent retry-loop variance via `SecondOrderExpectation` (`Dual(Dual(SumProduct))`) within `1e-6`.
  3. Exact Kron sensitivity $\partial \mathbf{L}_{\text{red}} / \partial g_e$ via `Dual(LinearField)` over Fundamental Form $M(\varepsilon) = (I - L) + \varepsilon(-\dot{L})$ within `1e-10`.
- **Falsified If:** Any `rapid` property check exceeds its tolerance, `Star` turns `0 * +Inf` into `NaN`, or scatter-gather differs from monolithic reduction.
- **How to Reproduce:** `cd go && go test -v -race -run 'TestDual|TestVectorDual4|TestSecondOrder' ./semiring ./reducer`.
