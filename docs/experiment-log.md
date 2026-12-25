# Experiment Log (Layers 1–4)

Persistent record of empirical findings, measured benchmarks, gate decisions, and required revisions to `docs/paper.md` across Layers 1–4.

---

## Layer 1 — Persistence & Deterministic Fixtures (`main` @ `d8903cb`)
- **Built:** `migrations/0001_system_matrix.sql`, `migrations/0002_telemetry_schema.sql`, `src/dgs/db/migrator.py`, `src/dgs/db/loader.py`, `src/dgs/fixtures/generators.py` (`9 passed`).
- **Findings:**
  - **Genuine sparse fill-in requires explicit construction:** Random `S.T @ S` densifies 2-hop neighbors immediately, masking whether sparse fill-in works. `generate_sparse_fill_in_dataset` explicitly zeroes direct boundary off-diagonals ($A_{ij} = 0$) while wiring boundary → internal → boundary paths.
  - **Structural preventions baked in:** `dataset_capturing_states(position_idx, node_id)` + `load_matrix(..., ordered_nodes)` preserves caller boundary order (`C-05`); schema uses `DOUBLE PRECISION` rather than PostgreSQL-ambiguous `REAL` (`C-10`); `drop_intermediate_tables` validates identifiers with regex; generators use isolated `np.random.default_rng(seed)`.
- **Claims flipped:** None (persistence/fixtures only).

---

## Layer 2 — Baseline Operators & Preconditions (`feat/layer-2-operators` @ `a0a9a2f`)
- **Built:** `src/dgs/solvers/operators.py` (naive paper baseline, no toolbox tricks activated), `docs/math-toolbox.md` (`T-01`–`T-08`), `tests/claims/test_c06_c07_c08.py` (`16 passed`).
- **Empirical Findings:**
  - **`C-06` (`CONFIRMED`):** Baseline `|det(D)| > 1e-9` falsely rejected `1e-6 * I_2` ($\kappa_2 = 1.0$, `|det| = 1e-12`) and falsely accepted `[[1e8, 1e8], [1e8, 1e8 + 1e-7]]` ($\kappa_2 > 10^{14}$, `|det| = 10.0`).
  - **`C-07` (`CONFIRMED`):** Naive `A - B D^-1 C` raised `LinAlgError` on 6-node DAG (`det(D) = 0`) and broke row stochasticity on 8-node Markov chain. `A + B (I - D)^-1 C` succeeded on both (Markov rows sum to `1.0`). `post_process_row_division` restored exact conditional probabilities on leaky/substochastic chains (`p[2,:] *= 0.8`).
  - **`C-08` (`CONFIRMED` — Precondition):** Single cross-subdomain edge (`0.8`) between $Y_1$ and $Y_2$ violated `1e-11` exactness with observed `max_err = 8.41e-4`. Nuance: error attenuated geometrically with hop distance and diagonal dominance (`4.0`), making Neumann bounds (`T-05`) practical for weak distant leaks.
  - **Research note:** `log-sum-exp`/`slogdet` address exponent underflow/overflow (downstream Detectors), not subtractive cancellation in `ad - bc`. For cancellation-free Markov elimination with sticky states ($d_{kk} \approx 1$), **Grassmann–Taksar–Heyman (1985)** + **O'Cinneide (1993)** (`T-08`) is the exact reserve trick.
- **Gate Decision (Layer 2 → Layer 3):** **PROCEED.** `C-06`, `C-07`, and `C-08` are preconditions or guardrail bugs, not catastrophic failure of Schur state reduction. Three explicit preconditions documented in `docs/math-toolbox.md` §1.

---

## Layer 3 — Clean-Room SQLite State Reducer (`feat/layer-2-operators` @ `814a481`)
- **Built:** `src/dgs/solvers/sql_schur.py` (`SqliteSchurReducer`), `tests/claims/test_c01_c02_c03.py` (against frozen `v5`), `tests/unit/test_sql_schur.py` (`24 passed`).
- **Empirical Confirmations on Frozen `sketches/python/sqlite_schur_test-v5.py`:**
  - **`C-01` (`CONFIRMED`):** Sparse 4×4 matrix (no direct `(1,2)` edge, true `S[1,2] = -0.5`) produced `S[1,2] = 0.0` under `v5` `LEFT JOIN` (fill-in silently dropped).
  - **`C-02` (`CONFIRMED`):** Absent sparse pivot off-diagonals `(3,4)/(4,3)` returned `None` from `MAX(CASE ...)`, crashing `v5` with `TypeError`.
  - **`C-03` (`CONFIRMED`):** $N = 8, M = 5$ (3 internal nodes) returned a `6×6` matrix instead of `5×5`.
  - **`C-05` (`CONFIRMED`):** `capturing_states = [5, 1, 3]` returned nodes ordered `[1, 3, 5]` (`max_err > 1e-1`).
- **Verified Fixes in `SqliteSchurReducer` (all `atol = 1e-11`, zero leaked tables):**
  - `COALESCE(MAX(CASE ...), 0.0)` + `UNION ALL` / `GROUP BY` (`T-06`) — fixes `C-01`, `C-02`.
  - `1×1` tail pass alongside `2×2` pass + caller-order readout + `finally` table cleanup — fixes `C-03`, `C-05`, table leaks.
  - Scale-invariant $\kappa_F = \|\mathbf{D}\|_F^2 / |\det(\mathbf{D})|$ (`T-01`) — fixes `C-06`.
  - `(I - M)` SQL pre/post shift (`T-02`) — fixes `C-07` for `DAG_PATH` and `MARKOV_ABSORBING` using the exact same SQL elimination passes.

---

## Layer 4 — Honest SQL vs. LAPACK Benchmarks & Precision (`feat/layer-2-operators` @ `a19883c`)
- **Built:** `benchmarks/seed_db.py`, `benchmarks/run_bench.py`, `tests/claims/test_c09_c10.py` (`27 passed`).
- **Claims Confirmed:**
  - **`C-09` (`CONFIRMED`):** Frozen `schur_microbenchmark.py` adds hardcoded `window_ms * 0.05` (no real I/O). File-backed SQLite (WAL) lags DB-Read+LAPACK by **9.1×–151.1×**.
  - **`C-10` (`CONFIRMED`):** `float32` (PostgreSQL `REAL`) on $N = 15, M = 5$ degrades `max_err` past `1e-6` (violating `1e-15` / `1e-11` verification claim).

### Measured Benchmark Table (File-Backed SQLite WAL, 3 Repeats, Seed `42`)

| Dataset | N | M | nnz | SQL med (ms) | SQL p95 (ms) | DB+LAP (ms) | Pure LAP (ms) | SQL / DB+LAP | `max_err` |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `dense_spd_n10_m2` | 10 | 2 | 100 | 1.21 | 1.92 | 0.133 | 0.050 | 9.1× | `8.88e-16` |
| `dense_spd_n20_m4` | 20 | 4 | 400 | 4.18 | 4.26 | 0.353 | 0.065 | 11.9× | `7.11e-15` |
| `dense_spd_n40_m8` | 40 | 8 | 1600 | 24.04 | 24.34 | 1.242 | 0.136 | 19.4× | `1.60e-14` |
| `dense_spd_n60_m12` | 60 | 12 | 3600 | 82.19 | 84.79 | 2.650 | 0.169 | 31.0× | `2.13e-14` |
| `dense_spd_n100_m12` | 100 | 12 | 10000 | 363.04 | 363.19 | 7.608 | 0.239 | 47.7× | `7.11e-14` |
| `sparse_spd_n10_m2` | 10 | 2 | 40 | 0.93 | 1.07 | 0.102 | 0.052 | 9.1× | `4.44e-16` |
| `sparse_spd_n20_m4` | 20 | 4 | 102 | 1.75 | 1.75 | 0.122 | 0.040 | 14.4× | `1.73e-18` |
| `sparse_spd_n40_m8` | 40 | 8 | 200 | 6.61 | 6.61 | 0.260 | 0.098 | 25.4× | `4.44e-16` |
| `sparse_spd_n60_m12` | 60 | 12 | 348 | 17.66 | 17.69 | 0.402 | 0.146 | 43.9× | `4.44e-16` |
| `sparse_spd_n100_m12` | 100 | 12 | 558 | 87.14 | 89.73 | 0.577 | 0.196 | 151.1× | `4.44e-16` |
| `markov_n20_m4` | 20 | 4 | 136 | 2.83 | 2.95 | 0.167 | 0.059 | 16.9× | `2.22e-16` |
| `markov_n60_m12` | 60 | 12 | 974 | 61.50 | 62.30 | 0.792 | 0.153 | 77.7× | `3.61e-16` |

### Layer 4 Feasibility Verdict
- **Not catastrophic / not pedagogical-only:** Completely feasible for real systems once the overstated in-SQL timing claim is dropped.
- **Operating envelope:**
  - **Pure SQLite:** Practical for small sparse subdomains ($N \le 60 \implies 0.9\text{–}17.7\text{ ms}$) or zero-BLAS batch analytics.
  - **Hybrid (SQL telemetry + scatter-gather over $M \le 12$, Go/LAPACK local elimination):** `< 0.6 ms` at sparse $N = 100$ (including SQLite read), easily meeting $10\text{–}100\text{ ms}$ real-time control loops.

---

## Layer 4c — Flat In-Place `[]float64` Working Matrix (`exp/flat-slice-reducer`, Issue #7)
- **Hypothesis:** Replacing nested `map[NodeID]map[NodeID]float64` + per-pass deep copies inside `eliminateInternalNodes` with a single contiguous row-major `flatWorkingMatrix` (`[CapturingStates..., InternalNodes...]`, eliminated in-place from the tail) cuts allocations from $O(N^2)$ to $O(1)$ and beats Python `DB+LAPACK` across all 12 datasets in pure Go (zero CGO, zero BLAS).
- **Measured on identical `data/dgs.db` (SQLite WAL, Seed `42`, Apple M1 Pro, Go 1.27, `-benchtime=300ms`):**

| Dataset | Before Go Pure (ms) | **After Go Pure (ms)** | Speedup | Allocs/op (Before → After) | B/op (Before → After) | **After Go DB+Reduce (ms)** | Py DB+LAP (ms) |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `dense_spd_n10_m2` | 0.0226 | **0.0032** | 7.0× | 113 → **10** | 10.7 KB → **1.5 KB** | **0.0762** | 0.200 |
| `dense_spd_n20_m4` | 0.2114 | **0.0132** | 16.0× | 684 → **17** | 94.9 KB → **5.3 KB** | **0.1845** | 0.443 |
| `dense_spd_n40_m8` | 1.633 | **0.0558** | 29.3× | 3,424 → **23** | 736 KB → **18.2 KB** | **0.6049** | 1.267 |
| `dense_spd_n60_m12` | 5.549 | **0.1397** | 39.7× | 8,371 → **30** | 2.25 MB → **40.0 KB** | **1.278** | 2.854 |
| `dense_spd_n100_m12` | 24.30 | **0.4352** | **55.8×** | 26,653 → **32** | 10.0 MB → **92.2 KB** | **3.605** | 7.488 |
| `sparse_spd_n10_m2` | 0.0090 | **0.0018** | 5.1× | 83 → **10** | 7.4 KB → **1.5 KB** | **0.0561** | 0.118 |
| `sparse_spd_n20_m4` | 0.0448 | **0.0051** | 8.8× | 286 → **17** | 28.8 KB → **5.3 KB** | **0.0768** | 0.128 |
| `sparse_spd_n40_m8` | 0.3686 | **0.0136** | 27.2× | 1,592 → **23** | 203 KB → **18.2 KB** | **0.1221** | 0.214 |
| `sparse_spd_n60_m12` | 1.137 | **0.0318** | 35.8× | 3,918 → **30** | 549 KB → **40.0 KB** | **0.1940** | 0.401 |
| `sparse_spd_n100_m12` | 6.182 | **0.0835** | **74.0×** | 13,559 → **32** | 2.86 MB → **92.2 KB** | **0.3141** | 0.626 |
| `markov_n20_m4` | 0.1237 | **0.0070** | 17.8× | 567 → **22** | 62.5 KB → **5.5 KB** | **0.1030** | 0.220 |
| `markov_n60_m12` | 4.174 | **0.0673** | **62.0×** | 8,127 → **43** | 1.82 MB → **41.4 KB** | **0.4449** | 0.907 |

- **Verdict:** **Hypothesis CONFIRMED (exceeded predictions).**
  - Pure-Go `PureReduce` sped up **5.1×–74.0×** (`sparse_spd_n100_m12`: `6.182 ms → 0.0835 ms`, `13,559 → 32 allocs/op`; `dense_spd_n100_m12`: `24.30 ms → 0.4352 ms`, `26,653 → 32 allocs/op`).
  - End-to-end pure-Go `DBReadAndReduce` now **beats Python `DB+LAPACK` by ~2× on all 12 datasets** (including `N = 100` dense and sparse) with zero CGO and zero BLAS/LAPACK dependencies.
  - All unit tests, 400 `rapid` property checks, and `golangci-lint` (`0 issues.`) pass unchanged.

---

## Layer 4b — Go `sqliteadapter` & 3-Way Benchmarks (SQLite vs. Pure Go vs. Python/LAPACK)
- **Built:** `go/internal/sqliteadapter` (`modernc.org/sqlite` pure-Go driver, zero CGO) + `BenchmarkReduceSeededDatasets` (`make go-bench`).
- **Measured on identical `data/dgs.db` (SQLite WAL, Seed `42`, Apple M1 Pro, Go 1.27, `-benchtime=500ms`):**

| Dataset | N | M | nnz | SQLite (ms) | Go DB+Reduce (ms) | Go Pure (ms) | Py DB+LAP (ms) | Py Pure LAP (ms) | Go vs. SQLite |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `dense_spd_n10_m2` | 10 | 2 | 100 | 1.60 | **0.104** | **0.024** | 0.200 | 0.098 | 15.3× faster |
| `dense_spd_n20_m4` | 20 | 4 | 400 | 4.38 | **0.402** | 0.212 | 0.443 | 0.118 | 10.9× faster |
| `dense_spd_n40_m8` | 40 | 8 | 1600 | 24.35 | 2.262 | 1.718 | **1.267** | 0.147 | 10.8× faster |
| `dense_spd_n60_m12` | 60 | 12 | 3600 | 88.22 | 6.828 | 5.445 | **2.854** | 0.190 | 12.9× faster |
| `dense_spd_n100_m12` | 100 | 12 | 10000 | 361.56 | 28.56 | 24.89 | **7.488** | 0.238 | 12.7× faster |
| `sparse_spd_n10_m2` | 10 | 2 | 40 | 1.08 | **0.066** | **0.009** | 0.118 | 0.061 | 16.4× faster |
| `sparse_spd_n20_m4` | 20 | 4 | 102 | 1.84 | **0.128** | **0.047** | 0.128 | 0.046 | 14.4× faster |
| `sparse_spd_n40_m8` | 40 | 8 | 200 | 6.57 | 0.515 | 0.379 | **0.214** | 0.064 | 12.8× faster |
| `sparse_spd_n60_m12` | 60 | 12 | 348 | 17.27 | 1.383 | 1.154 | **0.401** | 0.153 | 12.5× faster |
| `sparse_spd_n100_m12` | 100 | 12 | 558 | 88.63 | 6.687 | 6.288 | **0.626** | 0.201 | 13.3× faster |
| `markov_n20_m4` | 20 | 4 | 136 | 3.48 | 0.222 | 0.127 | **0.220** | 0.093 | 15.7× faster |
| `markov_n60_m12` | 60 | 12 | 974 | 63.98 | 4.664 | 4.236 | **0.907** | 0.182 | 13.7× faster |

- **Empirical Findings:**
  1. **Go `StateReducer` beats in-SQLite reduction by 10.8×–16.4× across every dataset** while requiring zero CGO and zero BLAS/LAPACK runtime dependencies (single static binary).
  2. **At $N \le 20$, Go `DBReadAndReduce` beats Python `DB+LAPACK`** (`0.066 ms` vs `0.118 ms` on sparse $N=10$; `0.104 ms` vs `0.200 ms` on dense $N=10$) by avoiding Python/NumPy interpreter dispatch overhead.
  3. **At $N \ge 40$, BLAS/LAPACK overtakes Go's map-keyed sparse working matrix** (`0.63 ms` vs `6.69 ms` on sparse $N=100$; `7.49 ms` vs `28.56 ms` on dense $N=100$) because nested `map[NodeID]map[NodeID]float64` allocates `13.6k–26.7k` objects/op vs. contiguous SIMD `float64` arrays.
  4. **Operating envelope confirmed:** Pure-Go `StateReducer` stays `< 1.4 ms` at sparse $N = 60$ and `< 6.7 ms` at sparse $N = 100$ (including SQLite read), comfortably inside $10\text{–}100\text{ ms}$ control loops. Contiguous flat-slice indexing inside `eliminateInternalNodes` is a clean future optimization if dense $N \ge 100$ is ever needed in pure Go.

---

## Layer 5 — Telemetry → Measurement Matrix (`feat/layer-2-operators`)
- **Built:** `src/dgs/measurements/builder.py` (`RidgePrecisionBuilder` + `MarkovTransitionBuilder`), `tests/unit/test_measurements.py` (`31 passed`).
- **Empirical Proofs (`C-11`):**
  1. **Ridge Precision:** 40 correlated samples × 8 nodes → `RidgePrecisionBuilder(ridge_lambda=0.2)` → `SqliteMatrixRepository` → `SqliteSchurReducer` reproduces exact Gaussian marginal precision $(\Sigma_{\text{ridge}}[X, X])^{-1}$ within `atol = 1e-10`.
  2. **Markov Transitions:** Directed microservice span counts (`TransitionEvent`) → `MarkovTransitionBuilder` → `SqliteMatrixRepository` → `SqliteSchurReducer(MARKOV_ABSORBING)` reproduces Meyer's (1989) stochastic complement $\mathbf{P}_X = \mathbf{A} + \mathbf{B}(\mathbf{I}-\mathbf{D})^{-1}\mathbf{C}$ within `atol = 1e-11`, preserving both row sums $= 1$ and directed asymmetry ($P_X[0,1] \neq P_X[1,0]$).
- **Schema & data-hygiene findings for `docs/paper.md` §5:**
  - `telemetry_stream` (single-node scalars) only supports undirected precision matrices; directed Markov/HMM/Viterbi pipelines require an explicit edge-event table (`transition_stream(event_ts, stream_id, from_node, to_node, weight)`).
  - Continuous covariance requires Ridge shrinkage ($\lambda > 0$) on short windows ($n_{\text{samples}} \lesssim N$) and time-bucket alignment across asynchronous nodes.
  - `RidgePrecisionBuilder` produces dense $\Theta$ (`82 ms` at $N=60$ in SQLite), while `MarkovTransitionBuilder` produces sparse $\mathbf{P}$ (`18–61 ms` at $N=60$).
  - Added pre-flight diagnostic tool `src/dgs/measurements/diagnostics.py` (`diagnose_telemetry_window`, `recommend_solver_engine`) to detect ragged timestamps, rank-deficient windows needing Ridge shrinkage, and the in-SQLite vs. hybrid LAPACK/Go crossover automatically.

---

## Pending `docs/paper.md` Revision Checklist (Apply Post-Experiments)

1. **Executive Summary & Appendix A:** Remove overstated "sub-millisecond SQL elimination" and "non-linear solvers" claims; frame the hybrid SQL scatter-gather + local Go/BLAS operating envelope using the Layer 4 table.
2. **§1 (Mathematical Foundation):** Explicitly split into two declared operator families: Equilibrium/Precision (`A - B D^-1 C`) and Transition/Path (Markov/DAG via `(I - M)` shift `T-02`); note semirings (Tropical Min-Plus) require Kleene-star closure (`T-04`), not field division; document the `1×1` odd-count tail pass.
3. **§2 (Scatter-Gather):** State the vertex-separator precondition explicitly and add the 1-query pre-flight separator audit (`C-08`).
4. **§3 (SQL Template):** Replace `LEFT JOIN` with `UNION ALL` + `GROUP BY` (`C-01`), add `COALESCE(..., 0.0)` to `pivot_block_elements` (`C-02`), specify `DOUBLE PRECISION` instead of `REAL` (`C-10`), and drop intermediate step tables.
5. **§6.1 (Operational Guardrails):** Replace $|\det(\mathbf{D})| > \epsilon$ with scale-invariant $\kappa_F(\mathbf{D}) = \|\mathbf{D}\|_F^2 / |\det(\mathbf{D})| < \kappa_{\max}$ (`C-06`).
6. **§8 (Verification Matrix) & New Risks Section:** Replace tiny dense-only table with the 12-row measured table above (dense, sparse, Markov up to $N = 100$); add explicit **Risks** section covering `float32` precision drift (`C-10`), pivot ill-conditioning (`C-06`), sticky Markov states / GTH (`T-08`), and separator drift (`C-08`).
7. **New Section — Modeling Requirements & Constraints (Practitioner Guide):** Teach readers how to model a real system so state reduction is valid:
   - Declare the operator family upfront (Equilibrium/Precision/Laplacian vs. Transition/Markov/DAG) based on what edge weights physically mean.
   - Design Capturing States $X$ as true vertex separators between subdomains; treat $|X| \le 12$ as a **SHOULD** (a domain-modeling smell signaling "you probably don't understand your domain boundary well enough yet" rather than a hard math cap). Run the pre-flight separator audit and re-model or promote leaking nodes when cross-edges appear.
   - Satisfy structural invertibility preconditions (SPD / diagonally dominant for Equilibrium; no closed trapping loops inside $Y$, $\rho(\mathbf{D}) < 1$, for Markov; acyclic for DAGs).
   - Map raw telemetry streams into well-posed measurement matrices (`C-11`) before invoking state reduction, and choose post-processing row division only when conditioning on survival/absorption into $X$.

---

## Issue #40 — Single-Session Hardened Benchmarks (Apple M2, `darwin/arm64`, 8 Cores)

> **Benchmarking Philosophy:** These tables characterize different implementations across their operating regimes — not to claim one engine "beats" another universally, but to show honest I/O vs. compute splits, single-core (`-cpu=1`) vs. multi-core (`-cpu=4,8`) scaling, cumulative `B/op` (not peak live heap), and regressions alongside wins.

- **Single-Session Environment Metadata:**
  - **Host:** Apple M2 (`darwin/arm64`, 8 cores), git SHA `6bf28c0`, single-threaded BLAS (`OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1 VECLIB_MAXIMUM_THREADS=1`).
  - **Python/SQLite:** Python `3.12.0`, NumPy `1.26.4`, SciPy `1.12.0`, SQLite `3.42.0` (`journal_mode=wal`, `synchronous=2`, `cache_size=-2000`, `temp_store=0`), `repeats=10`, `warmup=3`, external wall-clock timing wrapping `DROP TABLE` + `commit()`, sub-ms batching (`>= 5 ms`), zero mid-loop `reduction_runs` writes.
  - **Go:** `go1.26.5`, `-count=5 -benchmem`, `b.ReportAllocs()`, `for b.Loop()` (DCE-safe), strictly sequential execution (zero CPU contention between Python and Go sweeps).

### 1. SQLite vs. Pure Go (`workingMatrix`) vs. Python/LAPACK/SciPy (Same Host, Same Session)

| Dataset | N | M | nnz | SQLite med ± IQR (ms) | Go DB+Red med (ms) | Go Pure med (ms) | Py DB+LAP med (ms) | Py Pure LAP (ms) | Py SciPy (ms) | `max_err` |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `dense_spd_n10_m2` | 10 | 2 | 100 | `1.17 ± 0.13` | `0.0818` | `0.0030` | `0.077` | `0.015` | `0.021` | `4.44e-15` |
| `dense_spd_n20_m4` | 20 | 4 | 400 | `4.04 ± 0.05` | `0.1841` | `0.0126` | `0.264` | `0.018` | `0.025` | `1.78e-14` |
| `dense_spd_n40_m8` | 40 | 8 | 1,600 | `23.84 ± 0.33` | `0.5824` | `0.0505` | `0.977` | `0.028` | `0.037` | `3.20e-14` |
| `dense_spd_n60_m12` | 60 | 12 | 3,600 | `79.52 ± 0.73` | `1.2147` | `0.1309` | `2.297` | `0.044` | `0.054` | `4.97e-14` |
| `dense_spd_n100_m12` | 100 | 12 | 10,000 | `358.98 ± 1.78` | `3.3000` | `0.4113` | `6.680` | `0.103` | `0.118` | `1.49e-13` |
| `sparse_spd_n10_m2` | 10 | 2 | 40 | `0.97 ± 0.04` | `0.0581` | `0.0016` | `0.043` | `0.015` | `0.072` | `0.00e+00` |
| `sparse_spd_n20_m4` | 20 | 4 | 102 | `1.95 ± 0.12` | `0.0857` | `0.0048` | `0.083` | `0.019` | `0.080` | `4.44e-16` |
| `sparse_spd_n40_m8` | 40 | 8 | 200 | `6.70 ± 0.25` | `0.1285` | `0.0121` | `0.152` | `0.029` | `0.108` | `8.88e-16` |
| `sparse_spd_n60_m12` | 60 | 12 | 348 | `17.48 ± 0.21` | `0.1914` | `0.0265` | `0.254` | `0.044` | `0.155` | `4.44e-16` |
| `sparse_spd_n100_m12` | 100 | 12 | 558 | `85.35 ± 1.24` | `0.3059` | `0.0741` | `0.442` | `0.104` | `0.299` | `8.88e-16` |
| `markov_n20_m4` | 20 | 4 | 136 | `2.93 ± 0.12` | `0.1001` | `0.0060` | `0.107` | `0.020` | `0.082` | `3.33e-16` |
| `markov_n60_m12` | 60 | 12 | 974 | `61.12 ± 0.86` | `0.4081` | `0.0553` | `0.648` | `0.047` | `0.171` | `6.73e-16` |

- **Honest I/O vs. Compute Takeaways:**
  - **Pure compute:** On dense $N \ge 40$, BLAS/LAPACK (`0.028–0.103 ms`) is **`1.8×–4.0×` faster** and SciPy Cholesky (`0.037–0.118 ms`) is **`1.4×–3.5×` faster** than Pure Go (`0.0505–0.4113 ms`). On small/sparse SPD matrices ($N \le 100$ sparse SPD, $N \le 20$ dense/Markov), Pure Go (`0.0016–0.0741 ms`) is faster than Python/LAPACK (`0.015–0.104 ms`) because Python/NumPy dispatch overhead dominates tiny solves (except `markov_n60_m12`, where Pure Go `0.0553 ms` is `1.17×` slower than LAPACK `0.047 ms`).
  - **End-to-end DB+Reduce:** SQLite row scanning accounts for **`76%–97%` of Go's time** and **`65%–98.5%` of Python's time**. Go's `DBReadAndReduce` advantage at $N \ge 40$ is primarily faster typed row scanning than Python's `fetchall()` + `dict` loop, not faster linear algebra.
  - **Pure SQLite (with full cleanup + WAL commit):** Practical for small sparse subdomains ($N \le 60 \implies 0.97\text{–}17.48\text{ ms}$), lagging `Py DB+LAP` by `15.2×–193.2×`.

### 2. Generic Semiring Scatter-Gather Deconfounded (`go/reducer/semiring_bench_test.go`, `-count=5 -cpu=1,4,8`)

Total work scales as $K \cdot O((N/K)^3) = O(N^3 / K^2)$ vs. $O(N^3)$ monolithic (per-worker critical-path span is $O((N/K)^3)$).

| Semiring | Nodes | Mode | `-cpu=1` med (ms) | `-cpu=4` med (ms) | `-cpu=8` med (ms) | Cumulative `B/op` | `allocs/op` | `-cpu=1` / `-cpu=4` Speedup & `B/op` Delta |
| :--- | ---: | --- | ---: | ---: | ---: | ---: | ---: | --- |
| `TropicalMinPlus` | 104 | Sequential | `0.0979` | `0.0963` | `0.0968` | `99,408` | `26` | baseline |
| `TropicalMinPlus` | 104 | Parallel (4 sub) | `0.0861` | `0.0959` | `0.0969` | `53,968` | `129` | `1.14×` / `1.00×`, `-45.7%` B/op (`+5.0×` allocs) |
| `TropicalMinPlus` | 264 | Sequential | `0.4830` | `0.4655` | `0.4641` | `598,800` | `30` | baseline |
| `TropicalMinPlus` | 264 | Parallel (4 sub) | `0.2640` | `0.2089` | `0.2243` | `248,336` | `137` | **`1.83×` / `2.23×`**, `-58.5%` B/op (`+4.6×` allocs) |
| `Boolean` | 104 | Sequential | `0.0501` | `0.0503` | `0.0498` | `19,728` | `26` | baseline |
| `Boolean` | 104 | Parallel (4 sub) | `0.0589` | `0.0653` | `0.0653` | `23,088` | `131` | **`0.85×` / `0.77×`**, **`+17.0%` B/op regression** |
| `Boolean` | 264 | Sequential | `0.2338` | `0.2327` | `0.2332` | `106,832` | `30` | baseline |
| `Boolean` | 264 | Parallel (4 sub) | `0.1569` | `0.1510` | `0.1524` | `71,024` | `139` | **`1.49×` / `1.54×`**, `-33.5%` B/op (`+4.6×` allocs) |
| `SumProduct` | 104 | Sequential | `0.0692` | `0.0684` | `0.0691` | `99,408` | `26` | baseline |
| `SumProduct` | 104 | Parallel (4 sub) | `0.0766` | `0.0851` | `0.0862` | `53,968` | `129` | `0.90×` / `0.80×`, `-45.7%` B/op (`+5.0×` allocs) |
| `SumProduct` | 264 | Sequential | `0.3301` | `0.3196` | `0.3325` | `598,800` | `30` | baseline |
| `SumProduct` | 264 | Parallel (4 sub) | `0.2080` | `0.1898` | `0.2001` | `248,336` | `137` | **`1.59×` / `1.68×`**, `-58.5%` B/op (`+4.6×` allocs) |

### 3. 1,000-Node 2-Level Hierarchical vs. Flat 1-Level vs. Monolithic vs. $M$-Source Dijkstra (`go/reducer/hierarchical_test.go`, `-count=5 -cpu=1,4,8`)

Eliminated nested `errgroup` oversubscription (`4×4 = 16` workers on 8 cores), added `Flat1Level4Regions` and exact $M$-source absorbing-boundary `MSourceDijkstra` baselines, and included `0.0` zero-cost edges.

| Semiring | Mode | `-cpu=1` med (ms) | `-cpu=4` med (ms) | `-cpu=8` med (ms) | Cumulative `B/op` | `allocs/op` | vs. Monolithic (`-cpu=1` / `-cpu=4`) |
| :--- | --- | ---: | ---: | ---: | ---: | ---: | --- |
| `TropicalMinPlus` | Monolithic 1,000-node | `6.872` | `6.691` | `6.520` | `8,132,008` | `39` | baseline |
| `TropicalMinPlus` | Flat 1-Level (4 regions) | `2.098` | `1.104` | `1.097` | `2,285,952` | `152` | `3.28×` / `6.06×`, `-71.9%` B/op |
| `TropicalMinPlus` | **2-Level Hierarchical** | `1.016` | `0.861` | `0.892` | `906,232` | `673` | **`6.76×` / `7.77×`**, `-88.9%` B/op (`17.3×` allocs) |
| `TropicalMinPlus` | **$M$-Source Dijkstra** | `0.332` | **`0.305`** | **`0.305`** | `272,312` | `7,459` | **`20.7×` / `21.9×`** (`2.8×` faster than 2-Level) |
| `SumProduct` | Monolithic 1,000-node | `4.526` | `4.577` | `4.204` | `8,132,008` | `39` | baseline |
| `SumProduct` | Flat 1-Level (4 regions) | `1.534` | `0.947` | `0.935` | `2,285,952` | `152` | `2.95×` / `4.83×`, `-71.9%` B/op |
| `SumProduct` | **2-Level Hierarchical** | `0.841` | `0.825` | `0.830` | `906,232` | `673` | **`5.38×` / `5.55×`**, `-88.9%` B/op (`17.3×` allocs) |
| `Boolean` | Monolithic 1,000-node | `3.071` | `3.054` | `3.045` | `1,102,824` | `39` | baseline |
| `Boolean` | Flat 1-Level (4 regions) | `1.133` | `0.716` | `0.729` | `448,736` | `154` | `2.71×` / `4.27×`, `-59.3%` B/op |
| `Boolean` | **2-Level Hierarchical** | `0.652` | `0.661` | `0.663` | `308,504` | `683` | **`4.71×` / `4.62×`**, `-72.0%` B/op (`17.5×` allocs) |

- **Honest Operating-Regime Verdict:**
  - **Decomposition + L1 cache fit (`-cpu=1`) drives most of the hierarchical gain** (`4.71×–6.76×` speedup and `-72.0%` to `-88.9%` cumulative `B/op`, at the cost of `17.3×–17.5×` more small allocations/op).
  - **For static single-machine shortest paths (`TropicalMinPlus`), $M$-source Dijkstra (`0.305 ms`) is `2.8×` faster** than 2-Level Hierarchical (`0.861 ms`). Hierarchical semiring reduction earns its keep when you need **non-Dijkstra semirings** (cyclic `SumProduct`, `LinearField`, `Kron`, `Boolean`, `Regexp`, `Provenance`) or **decoupled subsystem summarization** where leaf networks only publish compact `8×8` boundary operators without exposing internal topologies.
