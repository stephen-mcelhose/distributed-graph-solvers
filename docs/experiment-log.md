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
> *Historical development log — superseded by the single-session Apple M2 publication run under [Issue #40](#issue-40--single-session-hardened-benchmarks-apple-m2-darwinarm64-8-cores) below (`repeats=30`, `-count=10`, split `-cpu=1/4/8`).*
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
> *Historical development log (Apple M1 Pro, Go 1.27) — superseded by the single-session Apple M2 publication run under [Issue #40](#issue-40--single-session-hardened-benchmarks-apple-m2-darwinarm64-8-cores) below.*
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
> *Historical development log (Apple M1 Pro, Go 1.27) — superseded by the single-session Apple M2 publication run under [Issue #40](#issue-40--single-session-hardened-benchmarks-apple-m2-darwinarm64-8-cores) below.*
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

> **Benchmarking Philosophy:** These tables characterize different implementations across their operating regimes — not to claim one engine "beats" another universally, but to show honest I/O vs. compute splits, single-core (`-cpu=1`) vs. multi-core (`-cpu=4,8`) scaling, cumulative `B/op` (not peak live heap), Mann-Whitney U `p`-values, and regressions alongside wins.

- **Single-Session Environment Metadata & Raw Archive:**
  - **Raw Archive (tracked in git):** `benchmarks/results/m2-7119e2a/` (`python_sqlite.json`, `go_sqlite.txt`, `go_reducer_cpu1.txt`, `go_reducer_cpu4.txt`, `go_reducer_cpu8.txt`, `benchstat_summary.txt`).
  - **Host & Provenance:** Apple M2 (`darwin/arm64`, 8 cores), Go archive at clean git SHA `7119e2a` (`git_dirty=false`), Python/SQLite archive at clean git SHA `7b0bee7` (`git_dirty=false`, identical Go code; updated for symmetric pre-sliced `pure_lapack` and strict `>= 200 ms` batching), BLAS backend `openblas64 0.3.23.dev`, all 6 BLAS thread vars pinned to `1` (`OMP_NUM_THREADS`, `OPENBLAS_NUM_THREADS`, `VECLIB_MAXIMUM_THREADS`, `MKL_NUM_THREADS`, `BLIS_NUM_THREADS`, `NUMEXPR_NUM_THREADS`).
  - **Python/SQLite:** Python `3.12.0`, NumPy `1.26.4`, SciPy `1.12.0`, SQLite `3.42.0` (enforced `PRAGMA journal_mode=wal`, `synchronous=2`, `cache_size=-2000`, `temp_store=0`, `foreign_keys=1`, `wal_autocheckpoint=1000`), `repeats=30`, `warmup=3`, once-per-engine calibrated fixed batching (`48/48` series median batch duration `>= 200.0 ms`), external wall-clock timing wrapping `DROP TABLE` + `commit()`, `--no-record` (zero mid-loop DB writes), enforced finite parity (`<= 1e-9`) on SQLite, LAPACK, and SciPy.
  - **Go:** `go1.26.5`, `-count=10 -benchmem`, `b.ReportAllocs()`, `for b.Loop()` (DCE-safe), split into separate `-cpu=1`, `-cpu=4`, and `-cpu=8` `go test` processes (eliminating Go 1.26's multi-`-cpu` `GOMAXPROCS` bleed), pre-flight independent dense Gauss-Jordan Schur parity (`<= 1e-9`) on all 12 SQLite datasets, strictly sequential execution.
  - **Expected Runtime (`make bench-paper`, sequential on Apple M2):** **`~25–28 minutes` total** — `~6 min` Python/SQLite (`repeats=30`, `min_sample_ms=200`), `~7–8 min` Go `sqliteadapter` (`36` sub-benchmarks × `-count=10`), and `~12–13 min` Go `reducer` (`22` sub-benchmarks × `-count=10` × 3 isolated `-cpu=1/4/8` runs). For fast daily iteration (`< 30 s` each), use `make bench`, `make go-bench`, and `make go-bench-reducer`.

### 1. SQLite vs. Pure Go (`workingMatrix`) vs. Python/LAPACK/SciPy (Same Host, Same Session)

| Dataset | N | M | nnz | SQLite med ± IQR (p95) ms | Py DB+LAP med ± IQR ms | Py Pure LAP med ± IQR ms | Py Pure SciPy med ± IQR ms | Go DBRead med ms | Go DB+Red med ± IQR ms (B/op; allocs) | Go Pure med ± IQR ms (B/op; allocs) | SQL/PyDB | SQL/GoDB | `max_err` |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `dense_spd_n10_m2` | 10 | 2 | 100 | 1.07 ± 0.04 (1.15) | 0.079 ± 0.002 | 0.003 ± 0.000 | 0.009 ± 0.000 | 0.076 | 0.081 ± 0.000 (14,424; 407) | 0.0030 ± 0.0000 (1,464; 10) | 13.6× | 13.3× | `4.44e-15` |
| `dense_spd_n20_m4` | 20 | 4 | 400 | 4.11 ± 0.10 (4.39) | 0.265 ± 0.005 | 0.005 ± 0.000 | 0.011 ± 0.000 | 0.163 | 0.183 ± 0.000 (46,252; 1,318) | 0.0125 ± 0.0001 (5,296; 17) | 15.5× | 22.5× | `1.78e-14` |
| `dense_spd_n40_m8` | 40 | 8 | 1600 | 24.60 ± 0.50 (26.77) | 1.000 ± 0.009 | 0.010 ± 0.000 | 0.018 ± 0.000 | 0.502 | 0.567 ± 0.002 (200,027; 4,931) | 0.0505 ± 0.0003 (18,224; 23) | 24.6× | 43.3× | `3.20e-14` |
| `dense_spd_n60_m12` | 60 | 12 | 3600 | 82.35 ± 2.12 (84.84) | 2.317 ± 0.042 | 0.018 ± 0.000 | 0.028 ± 0.000 | 1.067 | 1.214 ± 0.006 (457,976; 10,945) | 0.1299 ± 0.0009 (39,960; 30) | 35.5× | 67.8× | `4.97e-14` |
| `dense_spd_n100_m12` | 100 | 12 | 10000 | 372.75 ± 12.16 (398.32) | 6.731 ± 0.128 | 0.049 ± 0.001 | 0.064 ± 0.001 | 2.902 | 3.334 ± 0.028 (1,526,038; 30,151) | 0.4107 ± 0.0026 (92,184; 32) | 55.4× | 111.8× | `1.49e-13` |
| `sparse_spd_n10_m2` | 10 | 2 | 40 | 0.90 ± 0.02 (0.92) | 0.044 ± 0.001 | 0.003 ± 0.000 | 0.019 ± 0.000 | 0.055 | 0.057 ± 0.000 (9,402; 226) | 0.0016 ± 0.0001 (1,464; 10) | 20.4× | 15.7× | `0.00e+00` |
| `sparse_spd_n20_m4` | 20 | 4 | 102 | 1.87 ± 0.07 (1.99) | 0.084 ± 0.002 | 0.005 ± 0.000 | 0.022 ± 0.000 | 0.078 | 0.085 ± 0.002 (18,357; 422) | 0.0048 ± 0.0000 (5,296; 17) | 22.2× | 21.9× | `4.44e-16` |
| `sparse_spd_n40_m8` | 40 | 8 | 200 | 6.72 ± 0.22 (7.22) | 0.155 ± 0.004 | 0.010 ± 0.000 | 0.038 ± 0.001 | 0.108 | 0.127 ± 0.000 (40,554; 727) | 0.0120 ± 0.0001 (18,224; 23) | 43.3× | 52.9× | `8.88e-16` |
| `sparse_spd_n60_m12` | 60 | 12 | 348 | 17.84 ± 0.40 (18.33) | 0.262 ± 0.005 | 0.018 ± 0.000 | 0.061 ± 0.002 | 0.152 | 0.190 ± 0.002 (79,491; 1,184) | 0.0267 ± 0.0003 (39,960; 30) | 68.0× | 93.8× | `4.44e-16` |
| `sparse_spd_n100_m12` | 100 | 12 | 558 | 87.17 ± 1.98 (96.60) | 0.453 ± 0.008 | 0.048 ± 0.001 | 0.139 ± 0.008 | 0.212 | 0.303 ± 0.001 (158,909; 1,817) | 0.0749 ± 0.0010 (92,184; 32) | 192.4× | 287.5× | `8.88e-16` |
| `markov_n20_m4` | 20 | 4 | 136 | 2.86 ± 0.06 (3.16) | 0.108 ± 0.001 | 0.005 ± 0.000 | 0.022 ± 0.000 | 0.089 | 0.098 ± 0.000 (25,737; 530) | 0.0059 ± 0.0000 (5,520; 22) | 26.6× | 29.1× | `3.33e-16` |
| `markov_n60_m12` | 60 | 12 | 974 | 62.45 ± 1.30 (65.30) | 0.654 ± 0.013 | 0.018 ± 0.001 | 0.067 ± 0.002 | 0.330 | 0.400 ± 0.003 (154,174; 3,077) | 0.0549 ± 0.0003 (41,400; 43) | 95.5× | 156.0× | `6.73e-16` |

- **Honest I/O vs. Compute Takeaways:**
  - **Pure compute (symmetric pre-extracted blocks for LAPACK & SciPy):** On dense $N \ge 40$, BLAS/LAPACK DGESV (`0.010–0.049 ms`) is **`5.08×–8.41×` faster** and SciPy dense Cholesky (`assume_a="pos"`, `0.018–0.064 ms`) is **`2.78×–6.43×` faster** than Pure Go (`0.0505–0.4107 ms`). On sparse datasets, `Py Pure SciPy` uses pre-built CSC SuperLU (`spsolve`, not Cholesky), which trails dense LAPACK at $N \le 100$ (`0.019–0.139 ms`) because symbolic LU overhead exceeds tiny dense BLAS. Pure Go beats pre-sliced LAPACK only on tiny sparse graphs ($N \le 20$ sparse SPD: `0.0016–0.0048 ms` vs `0.003–0.005 ms`), while LAPACK wins on $N \ge 40$ sparse (`0.010–0.048 ms` vs `0.0120–0.0749 ms`) and `markov_n60_m12` (`0.018 ms` vs `0.0549 ms`).
  - **End-to-end DB+Reduce:** Direct `Go DBRead` measurement confirms SQLite row scanning accounts for **`70.0%–96.1%` of Go's `DBReadAndReduce` time** (and subtracted `(DB+LAP - PureLAP) / DB+LAP` accounts for **`89.3%–99.3%` of Python's `DB+LAP`**, which includes both SQLite row scanning and `np.ix_` block partitioning). Go's `DBReadAndReduce` advantage at $N \ge 40$ is primarily faster typed row scanning than Python's `fetchall()` + `dict` loop, not faster linear algebra.
  - **Pure SQLite (with full cleanup + WAL commit):** Practical for small sparse subdomains ($N \le 60 \implies 0.90\text{–}17.84\text{ ms}$), lagging `Py DB+LAP` by `13.6×–192.4×` (`35.5×–192.4×` at $N \ge 60$) and `Go DB+Red` by `13.3×–287.5×` (`67.8×–287.5×` at $N \ge 60$).

### 2. Generic Semiring Scatter-Gather Deconfounded (`go/reducer/semiring_bench_test.go`, `-count=10`, split `-cpu=1`, `-cpu=4`, `-cpu=8`)

Total work scales as $K \cdot O((N/K)^3) = O(N^3 / K^2)$ vs. $O(N^3)$ monolithic (per-worker critical-path span is $O((N/K)^3)$). `p`-values are exact two-sided Mann-Whitney U (`-cpu=1` vs. `-cpu=8`, `n = 10` per series; non-overlapping series have exact `p = 1.08e-5`, shown as `<0.0001`).

| Semiring | Variant | `-cpu=1` med ± IQR ms | `-cpu=4` med ± IQR ms | `-cpu=8` med ± IQR ms | `p` (1 vs 8) | Cumulative `B/op` (`-cpu=1`) | `allocs/op` (`-cpu=1`) | vs Sequential (`-cpu=1` / `-cpu=4` / `B/op` / `allocs`) |
| :--- | :--- | ---: | ---: | ---: | ---: | ---: | ---: | :--- |
| `TropicalMinPlus` | Sequential (`104`) | 0.0983 ± 0.0012 | 0.0952 ± 0.0006 | 0.0960 ± 0.0008 | `<0.0001` | 99,408 | 26 | baseline |
| `TropicalMinPlus` | Parallel (4 sub) (`104`) | 0.0845 ± 0.0007 | 0.0938 ± 0.0003 | 0.0949 ± 0.0003 | `<0.0001` | 53,968 | 129 | 1.16× / 1.02× / -45.7% B/op / 5.0× allocs |
| `TropicalMinPlus` | Sequential (`264`) | 0.4635 ± 0.0037 | 0.4585 ± 0.0029 | 0.4711 ± 0.0039 | `<0.0001` | 598,800 | 30 | baseline |
| `TropicalMinPlus` | Parallel (4 sub) (`264`) | 0.2480 ± 0.0023 | 0.2038 ± 0.0022 | 0.2128 ± 0.0014 | `<0.0001` | 248,336 | 137 | 1.87× / 2.25× / -58.5% B/op / 4.6× allocs |
| `Boolean` | Sequential (`104`) | 0.0515 ± 0.0018 | 0.0486 ± 0.0002 | 0.0486 ± 0.0004 | `0.0001` | 19,728 | 26 | baseline |
| `Boolean` | Parallel (4 sub) (`104`) | 0.0583 ± 0.0003 | 0.0651 ± 0.0006 | 0.0654 ± 0.0004 | `<0.0001` | 23,088 | 131 | **0.88× / 0.75× / +17.0% B/op regression** / 5.0× allocs |
| `Boolean` | Sequential (`264`) | 0.2360 ± 0.0017 | 0.2327 ± 0.0033 | 0.2325 ± 0.0016 | `0.0232` | 106,832 | 30 | baseline |
| `Boolean` | Parallel (4 sub) (`264`) | 0.1564 ± 0.0016 | 0.1507 ± 0.0008 | 0.1521 ± 0.0005 | `<0.0001` | 71,024 | 139 | 1.51× / 1.54× / -33.5% B/op / 4.6× allocs |
| `SumProduct` | Sequential (`104`) | 0.0689 ± 0.0007 | 0.0669 ± 0.0008 | 0.0687 ± 0.0014 | `0.7394` | 99,408 | 26 | baseline |
| `SumProduct` | Parallel (4 sub) (`104`) | 0.0741 ± 0.0009 | 0.0837 ± 0.0007 | 0.0856 ± 0.0005 | `<0.0001` | 53,968 | 129 | **0.93× / 0.80×** / -45.7% B/op / 5.0× allocs |
| `SumProduct` | Sequential (`264`) | 0.3279 ± 0.0083 | 0.3193 ± 0.0028 | 0.3305 ± 0.0026 | `0.0753` | 598,800 | 30 | baseline |
| `SumProduct` | Parallel (4 sub) (`264`) | 0.2049 ± 0.0009 | 0.1897 ± 0.0005 | 0.1976 ± 0.0008 | `<0.0001` | 248,336 | 137 | 1.60× / 1.68× / -58.5% B/op / 4.6× allocs |

### 3. 1,000-Node 2-Level Hierarchical vs. Flat 1-Level vs. Monolithic vs. $M$-Source Dijkstra (`go/reducer/hierarchical_test.go`, `-count=10`, split `-cpu=1`, `-cpu=4`, `-cpu=8`)

Eliminated nested `errgroup` oversubscription (`4×4 = 16` workers on 8 cores), added `Flat1Level4Regions` and exact $M$-source absorbing-boundary `MSourceDijkstra` baselines, and included `0.0` zero-cost edges.

| Semiring | Variant | `-cpu=1` med ± IQR ms | `-cpu=4` med ± IQR ms | `-cpu=8` med ± IQR ms | `p` (1 vs 8) | Cumulative `B/op` (`-cpu=1`) | `allocs/op` (`-cpu=1`) | vs Monolithic (`-cpu=1` / `-cpu=8` / `B/op` / `allocs`) |
| :--- | :--- | ---: | ---: | ---: | ---: | ---: | ---: | :--- |
| `TropicalMinPlus` | `Monolithic` | 6.954 ± 0.350 | 6.860 ± 0.361 | 6.585 ± 0.282 | `0.0039` | 8,132,008 | 39 | baseline |
| `TropicalMinPlus` | `Flat1Level4Regions` | 2.097 ± 0.032 | 1.086 ± 0.023 | 1.093 ± 0.009 | `<0.0001` | 2,285,952 | 152 | 3.32× / 6.02× / -71.9% B/op / 3.9× allocs |
| `TropicalMinPlus` | `Hierarchical2Level` | 1.013 ± 0.015 | 0.857 ± 0.005 | 0.885 ± 0.005 | `<0.0001` | 906,232 | 673 | 6.87× / 7.44× / -88.9% B/op / 17.3× allocs |
| `TropicalMinPlus` | `MSourceDijkstra` | 0.330 ± 0.003 | 0.307 ± 0.010 | 0.302 ± 0.002 | `<0.0001` | 272,312 | 7,459 | 21.09× / 21.80× / -96.7% B/op / 191.3× allocs |
| `SumProduct` | `Monolithic` | 4.447 ± 0.205 | 4.624 ± 0.130 | 4.351 ± 0.111 | `0.1051` | 8,132,008 | 39 | baseline |
| `SumProduct` | `Flat1Level4Regions` | 1.533 ± 0.044 | 0.927 ± 0.009 | 0.935 ± 0.009 | `<0.0001` | 2,285,952 | 152 | 2.90× / 4.65× / -71.9% B/op / 3.9× allocs |
| `SumProduct` | `Hierarchical2Level` | 0.845 ± 0.011 | 0.806 ± 0.003 | 0.818 ± 0.007 | `<0.0001` | 906,232 | 673 | 5.26× / 5.32× / -88.9% B/op / 17.3× allocs |
| `Boolean` | `Monolithic` | 3.073 ± 0.033 | 3.020 ± 0.015 | 3.019 ± 0.022 | `<0.0001` | 1,102,824 | 39 | baseline |
| `Boolean` | `Flat1Level4Regions` | 1.141 ± 0.012 | 0.711 ± 0.010 | 0.716 ± 0.005 | `<0.0001` | 448,736 | 154 | 2.69× / 4.22× / -59.3% B/op / 3.9× allocs |
| `Boolean` | `Hierarchical2Level` | 0.651 ± 0.006 | 0.654 ± 0.003 | 0.659 ± 0.004 | `0.0011` | 308,504 | 683 | 4.72× / 4.58× / -72.0% B/op / 17.5× allocs |

- **Honest Operating-Regime Verdict:**
  - **Decomposition + L1 cache fit (`-cpu=1`) drives most of the hierarchical gain** (`4.72×–6.87×` speedup and `-72.0%` to `-88.9%` cumulative `B/op`, at the cost of `17.3×–17.5×` as many small allocations/op).
  - **For static single-machine shortest paths (`TropicalMinPlus`), $M$-source Dijkstra (`0.302 ms` at `-cpu=8`, `0.330 ms` at `-cpu=1`) is `2.9×–3.1×` faster** than 2-Level Hierarchical (`0.885 ms` at `-cpu=8`, `1.013 ms` at `-cpu=1`) — even with stdlib `container/heap` boxing (`7,459 allocs/op`). Hierarchical semiring reduction earns its keep when you need **non-Dijkstra semirings** (cyclic `SumProduct`, `LinearField`, `Kron`, `Boolean`, `Regexp`, `Provenance`) or **decoupled subsystem summarization** where leaf networks only publish compact `8×8` boundary operators without exposing internal topologies.
