# Adversarial Review: Core Paper & v5 Prototype Sketches

This document records the initial adversarial review of `docs/paper.md`, `sketches/python/sqlite_schur_test-v5.py`, `sketches/python/schur_microbenchmark.py`, and `sketches/go/sketch-v5.go`. Each critique is paired with an executable falsification test in `docs/falsifiable-claims.md` (`C-01`–`C-11`).

---

## Scope & Core Thesis Correction

- **Core thesis:** The paper's goal is **state reduction** — marginalizing out internal states $Y$ to obtain a reduced $M \times M$ operator $\mathbf{S}$ over pre-defined **Capturing States** $X$ ($M \le 12$), so downstream Detectors operate on the collapsed state space rather than the full $N \times N$ graph.
- **Retracted initial critique:** An earlier draft of this review faulted the paper for lacking a right-hand side $\mathbf{b}$ and back-substitution to solve $M\mathbf{x} = \mathbf{b}$. For state reduction (Kron reduction, Gaussian precision marginalization, absorbing/boundary Markov contraction, semiring path contraction), the reduced boundary operator $\mathbf{S}$ *is* the intended output.
- **Research notes acknowledged:**
  - Raw telemetry streams must first be converted into a coupled measurement matrix before reduction (`C-11`).
  - A **post-processing division step** is anticipated in the research for normalization/closure; its exact algebraic equivalence vs. approximation conditions are tracked under `C-07`.

---

## 1. Core Paper (`docs/paper.md`)

### 1.1 Fatal Bugs in the SQL Solver Template (§3)
- **Sparse fill-in is silently dropped (`LEFT JOIN`, `C-01`):**
  The final `SELECT` performs `FROM system_matrix_input target_block LEFT JOIN schur_path_updates`. In a sparse table where boundary pair $(i, j)$ has no pre-existing direct edge in $\mathbf{A}$, `target_block` has no row for $(i, j)$, so `LEFT JOIN` silently discards every induced boundary coupling computed by `schur_path_updates`. Must be `FULL OUTER JOIN` (or `UNION ALL` + `GROUP BY`).
- **Sparse `NULL` poisoning in `pivot_block_elements` (`C-02`):**
  When any of $(p_1, p_1), (p_1, p_2), (p_2, p_1), (p_2, p_2)$ is absent (implicit zero in sparse storage), `MAX(CASE ... END)` evaluates to `NULL`, making `det = NULL`, `inv_pivot_* = NULL`, and turning the entire elimination pass into a silent no-op (`COALESCE(NULL, 0.0) = 0.0`). Needs `COALESCE(MAX(...), 0.0)`.
- **Unindexed filtered cross join:**
  `inbound JOIN outbound ON (inbound.col_idx IN (:p1,:p2)) AND (outbound.row_idx IN (:p1,:p2))` has no join predicate between `inbound` and `outbound`, materializing a $d_{\text{in}} \times d_{\text{out}}$ Cartesian product per pass.
- **`REAL` precision mismatch (`C-10`):**
  `REAL` is 64-bit `float64` in SQLite/DuckDB but 32-bit `float4` (~7 digits) in PostgreSQL. The §8 verification errors ($\sim 10^{-15}$) require `DOUBLE PRECISION` in PostgreSQL.

### 1.2 Mathematical & Algebraic Gaps
- **Wrong operator for Markov, HMM, DAG, and semiring state reduction (`C-07`):**
  - The SQL template implements $\mathbf{S} = \mathbf{A} - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$ (field arithmetic over $\mathbb{R}$, appropriate for Gaussian precision / Laplacian / Kron reduction).
  - General semirings have no subtraction (`-`) or multiplicative inverse (`D^{-1}`).
  - Acyclic (DAG) adjacency matrices are strictly nilpotent ($\det(\mathbf{D}) = 0$, never invertible). Path/Markov state reduction eliminates $(\mathbf{I} - \mathbf{D})$, yielding $\mathbf{S} = \mathbf{A} + \mathbf{B}(\mathbf{I} - \mathbf{D})^{-1}\mathbf{C}$ (or Kleene star $\mathbf{A} \oplus \mathbf{B}\mathbf{D}^*\mathbf{C}$).
- **Scale-dependent conditioning guardrail (`C-06`):**
  §6.1 checks $|\det(\mathbf{D})| > \epsilon$. Determinant is scale-dependent and does not measure condition number $\kappa(\mathbf{D})$:
  - False positive: $\mathbf{D} = 10^{-6}\mathbf{I}_2$ has $\kappa_2 = 1.0$ yet $|\det| = 10^{-12} < 10^{-9}$.
  - False negative: $\mathbf{D} = \begin{pmatrix} 10^8 & 10^8 \\ 10^8 & 10^8 + 10^{-7} \end{pmatrix}$ has $|\det| = 10.0 > 10^{-9}$ yet $\kappa_2 \approx 4 \times 10^{15}$ (catastrophic cancellation).
- **Capturing States do not automatically guarantee pivot safety:**
  Choosing boundary nodes $X$ is topological; pivot non-singularity requires a structural matrix property (e.g., SPD, M-matrix, strict diagonal dominance) not stated as a precondition.
- **"Non-linear solvers" claim (Executive Summary):**
  Unsupported anywhere in the paper (no Newton-Raphson outer loop, Jacobian linearization, or fixed-point convergence).

### 1.3 Distributed Systems, Complexity & Architecture
- **Block-diagonal separator assumption (`C-08`):**
  Parallel scatter-gather ($\mathbf{D} = \text{diag}(\mathbf{D}_1, \dots, \mathbf{D}_K)$) is exact **only** if Capturing States form a true vertex separator with zero cross-edges between $Y_i$ and $Y_j$. Appendix A's $\le 12$ Capturing States rule implicitly assumes bounded treewidth $\le 12$ at every hierarchy tier.
- **Latency & engine contradictions:**
  - Per-pass `CREATE TABLE system_matrix_step_k` DDL incurs catalog/WAL/planner overhead on every $2 \times 2$ pivot.
  - MapReduce (§4) batch shuffle latency (seconds–minutes) conflicts with §6.2's $10\text{–}100\text{ ms}$ telemetry control loop, and the diagram omits how $\mathbf{V}_i$ is computed and scheduled up the tree.
- **Telemetry → Detector → Calibration bridge (§5, `C-11`):**
  `telemetry_stream(timestamp, stream_id, node_id, metric_val)` records node-level scalars with no specified constructor mapping them into edge matrix `system_matrix(row_idx, col_idx, cell_value)`. Control mechanisms (ESC, Decentralized OCO, GP-MPC) are cited in the intro/glossary but not formulated, and closed-loop stability under `PENDING_APPROVAL` queue delays is unanalyzed.

---

## 2. Python Sketches

### 2.1 `sketches/python/sqlite_schur_test-v5.py`
- **Odd eliminable count silently leaves 1 internal node uneliminated (`C-03`, lines 118–124):**
  `while len(eliminable_nodes) >= 2:` stops with 1 node remaining when $N - M$ is odd, returning $(M+1)\times(M+1)$. All 3 test cases (`7-5=2`, `10-4=6`, `15-5=10`) were chosen even.
- **Dense loading masks SQL sparse bugs (line 26):**
  Inserts all $N^2$ entries including zeros, hiding the `LEFT JOIN` and `NULL` bugs.
- **Artificially SPD test matrices only (line 141):**
  `M = R.T @ R + np.eye(N) * 2.5` guarantees $\lambda_{\min} \ge 2.5$; never tests indefinite, non-symmetric, singular-subblock, or acyclic matrices.
- **No pivot reordering (lines 45–47):**
  Raises `ValueError` instead of reordering the candidate pivot queue as claimed in §6.1.
- **Silent permutation bug on unsorted `capturing_states` (`C-05`, lines 126–134 vs. 145–152):**
  `current_nodes` retains `all_nodes` order while `S_true` indexes by `capturing_states` order.
- **$O(N^3)$ intermediate table leak (lines 121–124):**
  `matrix_step_1 .. matrix_step_k` are never dropped.
- **Unparameterized SQL & `IN ({rem_sql})` scaling cliff (lines 23, 52–99).**

### 2.2 `sketches/python/schur_microbenchmark.py`
- **Synthetic micro-batch benchmark (`C-09`, lines 172–191):**
  Runs the same static $20 \times 20$ matrix 6 times and adds hardcoded `batch_overhead = (w / 1000.0) * 0.05` (5% of `window_ms`). Measures no actual telemetry ingestion, windowing, or lock contention.
- **Sparse graph immediately densified & forced SPD (lines 25–26, 42):**
  Converts `sparse.random` via `.toarray() + np.eye(num_nodes) * 3.5` and inserts all $N^2$ entries.
- **Dead `pivot_epsilon` guardrail (line 19):**
  Stored in `__init__` and never checked in either the $2\times 2$ or $1\times 1$ path.
- **Timer excludes I/O (lines 48, 145):**
  Starts after `CREATE TABLE` + $N^2$ `INSERT`s + `commit()`, and stops before reading `res_matrix` out.
- **Omits LAPACK baseline runtime (`C-09`, line 161):**
  Computes `np.linalg.inv(D_true)` for accuracy checks without timing or reporting it.
- **Docstring vs. reality:**
  Claims distributed execution and $N = 10\text{–}100$; actually single-threaded `:memory:` SQLite capped at $N = 60$, inheriting the `LEFT JOIN`, `NULL`, `capturing_states`-ordering, and table-leak bugs.

---

## 3. Go Sketch (`sketches/go/sketch-v5.go`)

- **Unmapped node IDs vs. compacted matrix indices (`C-04`, lines 103–115, 190–200):**
  `MapReduceEliminatePair` compacts `curr` to `0..K-3`, while `CascadeSolveCapturingStates` passes raw node IDs from `eliminable` as array indices. Only avoids panicking when `allNodes` is strictly sorted `0..N-1` popped from the tail; arbitrary/1-based/unsorted IDs panic (`index out of range`) or silently eliminate the wrong states. No bounds check on `p1, p2` or `p1 != p2`.
- **Same odd eliminable count bug (`C-03`, line 190):**
  `for len(eliminable) >= 2` leaves 1 internal state uneliminated when $N - M$ is odd.
- **Single-threaded "MapReduce" overhead (lines 125–165):**
  No goroutines, channels, workers, or partitioning; allocates a `map[MapKey][]MapValue` of $(K-2)^2$ entries and 2-element slices just to compute `S[i][j] = base - schurSum`.
- **Zero verification in `main()` (lines 204–236):**
  Prints `S` and `"EXECUTED SUCCESSFULLY"` with no reference comparison or unit tests.
- **Inherited gaps:** dense `[][]float64` only, real field arithmetic only, hardcoded `math.Abs(det) < 1e-9` without pivot reordering.
