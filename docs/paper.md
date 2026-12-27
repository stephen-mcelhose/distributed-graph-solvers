# Distributed Graph Solvers: Schur-Complement State Reduction & Telemetry-to-Measurement Calibration

## Executive Architecture Summary

This paper presents a practical architectural framework for **algebraic state reduction** over large operational graphs—to include, but not limited to, microservice meshes, **agentic workflows**, electrical microgrids, Gaussian graphical models & Markov networks, and telemetry-monitored control front ends—using **block Schur complements**.

Rather than running downstream **Detectors** (Viterbi path decoders, HMM Forward-Backward trellises, Recursive Least Squares, Gaussian Process MPC) directly over a full $N \times N$ system graph, internal states $Y$ are marginalized out onto a small, expert-chosen set of observable **Capturing States** $X$ ($M \times M$, where $M \ll N$). Downstream Detectors then operate exclusively on the collapsed $M \times M$ boundary operator $\mathbf{S}$.

Building on foundational work in Schur complement reduction ([Levitt 2021](https://www.imo.universite-paris-saclay.fr/~antoine.levitt/blog/schur/article.pdf)), Kron reduction ([Dörfler & Bullo 2013](https://arxiv.org/abs/1102.2950)), stochastic complementation of Markov chains ([Meyer 1989](https://doi.org/10.1137/1031050)), semiring dynamic programming ([Goodman 1999](https://aclanthology.org/J99-4004/)), and provenance semirings ([Green et al. 2007](https://web.cs.ucdavis.edu/~green/papers/pods07.pdf); [Abo Khamis et al. 2016](https://arxiv.org/abs/1504.04044)), we demonstrate two empirically validated deployment modes:

1. **Pure In-Database SQL Reduction (SQLite / PostgreSQL / DuckDB):** Using sparse-safe `UNION ALL` + `GROUP BY` passes with closed-form $2 \times 2$ and $1 \times 1$ pivots, relational SQL achieves `0.0` to `1.5e-13` max absolute error against LAPACK on well-conditioned SPD and Markov fixtures ($N \le 100$) with zero BLAS dependency. On file-backed SQLite (WAL, including full table cleanup and WAL commit), sparse SPD fixtures ($\text{nnz} \le 348$, $9.7\%$ density at $N = 60$) reduce in **`0.90–17.84 ms`** (denser sparse Markov fixtures at $N = 60$, $\text{nnz} = 974$, take `62.45 ms`).
2. **Hybrid Operating Envelope (SQL Telemetry + Scatter-Gather, Local Go/LAPACK Elimination):** For larger or denser graphs ($N \ge 60$ dense or $N \ge 100$ sparse) targeting $10\text{–}100\text{ ms}$ real-time control loops, reading sparse edges from SQLite and reducing locally runs in **`0.303 ms` in Go** (**67.8×–287.5× faster** than multi-pass SQL DDL across $N \ge 60$) or **`0.453 ms` in Python/LAPACK** (**35.5×–192.4× faster** across $N \ge 60$) at sparse $N = 100$, while SQL remains the durable telemetry store and scatter-gather boundary coordinator over $X$.

---

## 1. Mathematical Foundation: State Reduction & Operator Families

Consider an $N \times N$ `system_matrix` partitioned into observable **Capturing States** ($X$, size $M$) and internal eliminated states ($Y$, size $N - M$):

$$\text{system\_matrix} = \begin{pmatrix} \mathbf{A} & \mathbf{B} \\ \mathbf{C} & \mathbf{D} \end{pmatrix}$$

* **$\mathbf{A}$ ($M \times M$):** Direct couplings among Capturing States $X$.
* **$\mathbf{B}$ ($M \times (N-M)$):** Couplings from Capturing States $X$ into internal states $Y$.
* **$\mathbf{C}$ ($(N-M) \times M$):** Couplings from internal states $Y$ back to Capturing States $X$.
* **$\mathbf{D}$ ($(N-M) \times (N-M)$):** Internal submatrix to be eliminated.

### Two Declared Operator Families
State reduction is **not** one-size-fits-all; the algebraic formula depends on what each matrix entry $M_{ij}$ physically represents. Callers **must** declare which family applies:

#### Family A — Equilibrium, Precision, and Laplacian Models (`LINEAR_SCHUR`)
Applies to Gaussian graphical model precision matrices ($\Theta = \Sigma^{-1}$), electrical admittance / graph Laplacians (Kron reduction, [Dörfler & Bullo 2013](https://arxiv.org/abs/1102.2950)), and linear equilibrium networks:

$$\mathbf{S} = \mathbf{A} - \mathbf{B} \mathbf{D}^{-1} \mathbf{C}$$

* **Gaussian marginalization identity:** When $\Theta = \Sigma^{-1}$, eliminating $Y$ via $\Theta_{XX} - \Theta_{XY}\Theta_{YY}^{-1}\Theta_{YX}$ yields the exact marginal precision $(\Sigma_{XX})^{-1}$ over Capturing States $X$ ([Wikipedia: Schur complement](https://en.wikipedia.org/wiki/Schur_complement)).
* **Structural preconditions:** Unpivoted sequential $2 \times 2$ / $1 \times 1$ elimination requires every Schur-updated pivot block along the elimination order to remain nonsingular—guaranteed without pivoting for symmetric positive definite (SPD) and strictly diagonally dominant matrices, **not** for general indefinite invertible $\mathbf{D}$ (which requires [Bunch–Kaufman 1977](https://doi.org/10.1090/S0025-5718-1977-0428694-0) pivot swapping). For ungrounded graph Laplacians ($\mathbf{L}\mathbf{1}=\mathbf{0}$), $\mathbf{L}_{YY}$ is invertible **iff** every connected component contains at least one Capturing State in $X$.

#### Family B — Transition and Path Models (`MARKOV_ABSORBING`, `DAG_PATH`)
Applies to directed row-stochastic Markov transition matrices $\mathbf{P}$ and acyclic directed graphs (DAGs) with path weights $\mathbf{W}$. Applying $\mathbf{D}^{-1}$ directly fails on DAGs ($\det(\mathbf{D}) = 0$) and destroys Markov row sums. Instead, state reduction eliminates $(\mathbf{I} - \mathbf{D})$ ([Meyer 1989](https://doi.org/10.1137/1031050)):

$$\mathbf{P}_X = \mathbf{A} + \mathbf{B} (\mathbf{I} - \mathbf{D})^{-1} \mathbf{C}$$

* **Unification via the $(\mathbf{I} - \mathbf{M})$ shift:** Forming $\mathbf{L} = \mathbf{I} - \mathbf{M}$ and running the **exact same** Family A linear Schur complement on $\mathbf{L}$ yields:
  $$\mathbf{S}_{\mathbf{L}} = (\mathbf{I} - \mathbf{A}) - (-\mathbf{B})(\mathbf{I} - \mathbf{D})^{-1}(-\mathbf{C}) = \mathbf{I} - \bigl(\mathbf{A} + \mathbf{B}(\mathbf{I} - \mathbf{D})^{-1}\mathbf{C}\bigr) \implies \mathbf{P}_X = \mathbf{I} - \mathbf{S}_{\mathbf{L}}$$
  One pre-shift before SQL elimination and one post-shift afterward unify Equilibrium, DAG, and Markov reduction in a single SQL engine.
* **Structural precondition:** Internal states $Y$ must have spectral radius $\rho(\mathbf{D}) < 1$ (no closed communicating class wholly inside $Y$; DAGs satisfy $\rho(\mathbf{D}) = 0$ unconditionally, and note that `DAG_PATH` computes first-hitting weights over paths whose intermediate nodes lie in $Y$).
* **Post-processing row division:** When internal states are substochastic / leaky (e.g., requests can time out or drop inside $Y$), dividing each non-zero row of $\mathbf{P}_X$ by its row sum yields the exact conditional first-return distribution on $X$ *given survival to $X$*. This post-pass division is exact on genuine (sub)stochastic $\mathbf{P}$, **not** on raw unnormalized edge-count graphs.

#### Semiring Boundary (Tropical Min-Plus, Boolean, Max-Min)
General semirings $(R, \oplus, \otimes, \bar{0}, \bar{1})$ lack subtraction (`-`) and multiplicative inverses (`D^{-1}`). Supporting Viterbi / shortest-path (`tropical_min_plus`) or reachability (`boolean`) inside SQL requires replacing field inversion with closed-form $2 \times 2$ **Kleene-star closure** $\mathbf{D}^*$ ($\mathbf{S} = \mathbf{A} \oplus (\mathbf{B} \otimes \mathbf{D}^* \otimes \mathbf{C})$), rather than reusing real-field division.

### Closed-Form $2 \times 2$ and $1 \times 1$ Pivot Elimination
Eliminating internal pairs $(p_1, p_2)$ uses closed-form scalar inversion:

$$\mathbf{D}_{2\times 2}^{-1} = \frac{1}{p_{00} p_{11} - p_{01} p_{10}} \begin{pmatrix} p_{11} & -p_{01} \\ -p_{10} & p_{00} \end{pmatrix}$$

When the number of internal nodes $N - M$ is **odd**, a final $1 \times 1$ scalar pivot pass ($d_{00}^{-1} = 1 / p_{00}$) eliminates the remaining internal node so the output dimension is always exactly $M \times M$.

---

## 2. Distributed Scatter-Gather & Boundary Separation

Large graphs can be partitioned into $K$ internal subdomains ($Y_1, Y_2, \dots, Y_K$) interacting strictly through shared Capturing States $X$ ([Tarjan 1981](https://collaborate.princeton.edu/en/publications/a-unified-approach-to-path-problems)).

### Precondition: No Backdoor Edges Between Subdomains
Independent parallel reduction is guaranteed exact **if** every edge connecting $Y_i$ and $Y_j$ ($i \neq j$) passes through Capturing States $X$ (formally, $X$ is a *vertex separator* of the graph; for generic non-zero weights this condition is both necessary and sufficient). Under that condition, $\mathbf{D}$ is block-diagonal:

$$\mathbf{D} = \operatorname{diag}(\mathbf{D}_1, \mathbf{D}_2, \dots, \mathbf{D}_K) \implies \mathbf{S} = \mathbf{A}_X - \sum_{i=1}^K \mathbf{B}_i \mathbf{D}_i^{-1} \mathbf{C}_i$$

* **Scatter Phase:** Each worker $i \in \{1 \dots K\}$ computes its local update $\mathbf{V}_i = \mathbf{B}_i \mathbf{D}_i^{-1} \mathbf{C}_i$ (in SQL for small sparse subdomains, or locally in Go/BLAS for larger subdomains) with zero inter-worker communication.
* **Gather Phase:** Boundary updates accumulate at $(i, j) \in X \times X$ via a single SQL `GROUP BY row_idx, col_idx` query ([Green et al. 2007](https://web.cs.ucdavis.edu/~green/papers/pods07.pdf)).
* **Boundary Drift Audit (1-Query Enforcement):** If a single backdoor edge leaks directly between $Y_1$ and $Y_2$ (e.g., a microservice bypassing an API gateway), parallel scatter-gather silently diverges from the global Schur complement (empirically measured at `8.41e-4` error on a single 5-hop leak). Before parallel scatter, run:

```sql
-- Pre-flight Boundary Drift Audit: must return 0 rows for exact parallel scatter-gather
-- (Assumes every node in dataset_id is assigned to a subdomain in node_subdomains.)
SELECT e.row_idx, e.col_idx, e.cell_value
FROM system_matrix e
JOIN node_subdomains u ON e.dataset_id = u.dataset_id AND e.row_idx = u.node_id
JOIN node_subdomains v ON e.dataset_id = v.dataset_id AND e.col_idx = v.node_id
WHERE e.dataset_id = :dataset_id
  AND e.cell_value != 0.0
  AND u.subdomain_id != v.subdomain_id
  AND e.row_idx NOT IN (SELECT node_id FROM dataset_capturing_states WHERE dataset_id = :dataset_id)
  AND e.col_idx NOT IN (SELECT node_id FROM dataset_capturing_states WHERE dataset_id = :dataset_id);
```

### Hierarchical Tree Reduction (Nested Dissection)
For balanced-separator hierarchies (bounded treewidth), organizing elimination as a binary tree ([George 1973](https://doi.org/10.1137/0710032)) reduces parallel depth to $O(\log N)$ tree tiers, while each tier's root work scales as $O(M^3)$ in its boundary separator size $M$.

---

## 3. Sparse-Safe Relational SQL Solver Template

Represent `system_matrix` using 64-bit **`DOUBLE PRECISION`** (never PostgreSQL `REAL`, which is 32-bit `float4` and degrades accuracy past $10^{-6}$):

```sql
CREATE TABLE system_matrix (
    dataset_id TEXT NOT NULL,
    row_idx INTEGER NOT NULL,
    col_idx INTEGER NOT NULL,
    cell_value DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (dataset_id, row_idx, col_idx)
);
CREATE INDEX idx_system_matrix_col ON system_matrix (dataset_id, col_idx, row_idx);
```

Two critical SQL rules prevent silent corruption on sparse matrices:
1. **Use `COALESCE(MAX(...), 0.0)`** when reading pivot entries so absent sparse zeros never poison `det` with `NULL`.
2. **Use `UNION ALL` + `GROUP BY` (never `LEFT JOIN`)** so newly induced boundary fill-in edges $(i, j)$ are emitted even when no direct $(i, j)$ edge existed in $\mathbf{A}$.

```sql
-- Sparse-Safe 2x2 Schur Elimination Pass (after app-level kappa_F check & inversion)
-- Drop previous working table after each pass to keep peak storage O(nnz_filled), not O(N^3).
-- Note: For sparse (I - M) shifts, materialize all N diagonal entries (1 - M_kk) before pass 1.
INSERT INTO _dgs_work_next (row_idx, col_idx, cell_value)
WITH combined AS (
    -- 1. Retained entries in remaining nodes (A)
    SELECT row_idx, col_idx, cell_value AS delta
    FROM _dgs_work_curr
    WHERE row_idx NOT IN (:p1, :p2) AND col_idx NOT IN (:p1, :p2)

    UNION ALL

    -- 2. Negated Schur updates (-B * D^-1 * C), preserving new fill-in edges
    SELECT
        inbound.row_idx AS row_idx,
        outbound.col_idx AS col_idx,
        -(
            inbound.cell_value *
            CASE
                WHEN inbound.col_idx = :p1 AND outbound.row_idx = :p1 THEN :inv00
                WHEN inbound.col_idx = :p1 AND outbound.row_idx = :p2 THEN :inv01
                WHEN inbound.col_idx = :p2 AND outbound.row_idx = :p1 THEN :inv10
                WHEN inbound.col_idx = :p2 AND outbound.row_idx = :p2 THEN :inv11
            END *
            outbound.cell_value
        ) AS delta
    FROM _dgs_work_curr inbound
    JOIN _dgs_work_curr outbound
        ON inbound.col_idx IN (:p1, :p2)
       AND outbound.row_idx IN (:p1, :p2)
    WHERE inbound.row_idx NOT IN (:p1, :p2)
      AND outbound.col_idx NOT IN (:p1, :p2)
)
SELECT row_idx, col_idx, SUM(delta) AS cell_value
FROM combined
GROUP BY row_idx, col_idx
HAVING SUM(delta) != 0.0;
```

For odd internal node counts ($N - M$ odd), the final `1×1` pass uses the identical `UNION ALL` + `GROUP BY` shape with `-(inbound.cell_value * :inv00 * outbound.cell_value)` where `inbound.col_idx = :p1 AND outbound.row_idx = :p1`. Output projection reads rows into an $M \times M$ array strictly in caller-specified `capturing_states` order.

---

## 4. Distributed MapReduce & Hybrid Gather Pipeline

In batch analytics engines (Spark, Hadoop, Dataflow), local workers compute $\mathbf{V}_i = \mathbf{B}_i \mathbf{D}_i^{-1} \mathbf{C}_i$ per subdomain and emit key-value updates `(row_idx, col_idx) -> -V_i[row, col]` alongside base boundary entries `A[row, col]`, reducing via `SUM` per key.

```
LOCAL WORKERS (Go / BLAS / SQLite for small sparse subdomains)
  Worker i: computes V_i = B_i * D_i^-1 * C_i  -> emits (row_idx, col_idx) -> -V_i
  Base:     reads A_X                           -> emits (row_idx, col_idx) -> +A_X
                                    |
                                    v
GATHER / REDUCE (SQL GROUP BY or MapReduce Shuffle)
  Key (row_idx, col_idx) in X x X  ->  S_{i,j} = A_{i,j} - sum_k (V_k)_{i,j}
```

Batch MapReduce frameworks incur seconds-to-minutes shuffle latency and are suited for offline/analytical graph reduction; real-time $10\text{–}100\text{ ms}$ loops should use the hybrid SQL-gather + in-process Go/LAPACK worker pattern.

---

## 5. Telemetry Streams to Measurement Matrices & Detectors

Raw telemetry cannot be fed directly into Schur elimination; it must first be constructed into a well-posed `system_matrix`. Crucially, **single-node scalar telemetry** and **directed transition telemetry** require separate schemas and constructors:

```sql
-- 1a. Continuous Node Telemetry (feeds Ridge Precision Builder -> Family A)
CREATE TABLE telemetry_stream (
    event_id INTEGER PRIMARY KEY AUTOINCREMENT,
    stream_id TEXT NOT NULL,
    event_ts TEXT NOT NULL DEFAULT (datetime('now')),
    node_id INTEGER NOT NULL,
    metric_name TEXT NOT NULL,
    metric_val DOUBLE PRECISION NOT NULL
);

-- 1b. Directed Transition / Span Telemetry (feeds Markov Transition Builder -> Family B)
CREATE TABLE transition_stream (
    event_id INTEGER PRIMARY KEY AUTOINCREMENT,
    stream_id TEXT NOT NULL,
    event_ts TEXT NOT NULL DEFAULT (datetime('now')),
    from_node INTEGER NOT NULL,
    to_node INTEGER NOT NULL,
    weight DOUBLE PRECISION NOT NULL DEFAULT 1.0
);

-- 2. Registered Detector Decoders & Calibration Queue
CREATE TABLE detector_decoders (
    detector_id TEXT PRIMARY KEY,
    operator_kind TEXT NOT NULL, -- 'equilibrium_linear_schur', 'markov_absorbing', 'dag_path', 'tropical_min_plus'
    dataset_id TEXT
);

CREATE TABLE suggested_optimizations (
    opt_id INTEGER PRIMARY KEY AUTOINCREMENT,
    detector_id TEXT NOT NULL,
    target_knob TEXT NOT NULL,
    suggested_delta DOUBLE PRECISION NOT NULL,
    calibration_status TEXT NOT NULL DEFAULT 'PENDING_APPROVAL'
);
```

### Two Verified Measurement Constructors
1. **Sparse Precision / Admittance Builder (Continuous Node Metrics → Family A):**
   Aligns asynchronous `telemetry_stream` readings into complete timestamp buckets, standardizes heterogeneous metrics, and constructs an SPD precision matrix $\Theta$. For identity verification on small windows, Ridge shrinkage $\Sigma_{\text{ridge}} = \hat{\Sigma} + \lambda \mathbf{I}$ ($\lambda > 0$, [Ledoit & Wolf 2004](https://doi.org/10.1016/S0047-259X(03)00096-4); [scikit-learn Shrunk Covariance](https://scikit-learn.org/stable/modules/covariance.html#shrunk-covariance)) with $\Theta = \Sigma_{\text{ridge}}^{-1}$ verifies that Schur reduction equals $(\Sigma_{\text{ridge}}[X, X])^{-1}$. In production, Schur reduction on $\Theta$ is computationally non-redundant when $\Theta$ is constructed directly as a **sparse** precision or physical admittance matrix (e.g., graphical lasso, local conditional models, or network Laplacian) rather than by inverting a dense $N \times N$ covariance matrix.
2. **Markov Transition Builder (Directed Spans/Events → Family B):**
   Aggregates directed `transition_stream` counts $C_{ij}$ over $T_{\text{window}}$ and row-normalizes $P_{ij} = C_{ij} / \sum_k C_{ik}$ (skipping zero-outdegree rows to avoid $0/0$). Schur reduction of $(\mathbf{I} - \mathbf{P})$ onto Capturing States $X$ yields Meyer's exact censored Markov chain $\mathbf{P}_X$ ([Meyer 1989](https://doi.org/10.1137/1031050)), preserving directed asymmetry ($P_X[i,j] \neq P_X[j,i]$).

### Telemetry-to-Reduction Domain Mapping

| Domain | Raw Telemetry | Matrix & Operator Family | Capturing States ($X$) | Reduced Operator ($\mathbf{S}$ or $\mathbf{P}_X$) |
| :--- | :--- | :--- | :--- | :--- |
| **Microservice Meshes** | Directed request spans (`transition_stream`: `from_node, to_node, weight`) | Row-stochastic routing matrix $\mathbf{P}$ (`MARKOV_ABSORBING`, Family B) | Ingress/egress API gateways (+ explicit `ERROR/DROP` sink if leaky) | Exact gateway-to-gateway routing probabilities after absorbing internal service hops ([Meyer 1989](https://doi.org/10.1137/1031050); verified §9) |
| **Agentic Workflows** | Directed tool-call & sub-agent handoff traces (`transition_stream`) | Row-stochastic $\mathbf{P}$ (`MARKOV_ABSORBING`) or acyclic $\mathbf{W}$ (`DAG_PATH`, Family B) | User milestones, human-in-the-loop checkpoints, terminal states (`SUCCESS`, `ABORT`, `ESCALATE`) | Exact milestone-to-outcome probabilities absorbing internal tool retries and sub-agent loops (requires $\rho(\mathbf{D}) < 1$, no infinite internal trap) |
| **Electrical Microgrids** | Edge conductance / admittance measurements across bus lines | Weighted graph Laplacian / admittance $\mathbf{L}$ (`LINEAR_SCHUR`, Family A) | Generator buses, tie-line bus couplers, PCC nodes ($\ge 1$ in $X$ per connected component) | Kron-reduced effective admittance preserving boundary voltage-current relations and effective resistance ([Dörfler & Bullo 2013](https://arxiv.org/abs/1102.2950)) |
| **Gaussian Graphical Models** | Time-aligned continuous node metrics (`telemetry_stream`) or local conditional precision weights | Sparse SPD precision matrix $\Theta$ (`LINEAR_SCHUR`, Family A; Ridge-verified §9) | Observable target variables retained for inference | Exact marginal precision $\Sigma_{XX}^{-1}$ after integrating out latent variables $Y$ ([Wikipedia](https://en.wikipedia.org/wiki/Schur_complement); verified §9) |
| **Control Front Ends** | Windowed sensor streams (`telemetry_stream`) or mode transitions (`transition_stream`) | Sparse SPD information matrix $\Theta$ (Family A) or mode matrix $\mathbf{P}$ (Family B) | Observable / controllable boundary states exposed to downstream estimators | Collapsed $M \times M$ state-estimation operator feeding Detectors (closed-loop actuation stability validated separately, §7.3) |

---

## 6. Modeling Requirements & Constraints (Practitioner Guide)

Every mathematical technique in this solver corresponds to a concrete domain-modeling discipline. Practitioners **must** enforce these rules before trusting reduced outputs:

| Math Technique / Guardrail | Why It Is Needed | How to Enforce in Domain Modeling |
| :--- | :--- | :--- |
| **Operator Family Declaration** (`LINEAR_SCHUR` vs. `I - M` shift) | Raw `A - B D^-1 C` crashes on DAGs (`det(D)=0`) and breaks Markov row sums. | Decide upfront what $M_{ij}$ means (precision/admittance vs. transition probability/path weight) and **declare `operator_kind` / `OperatorFamily` explicitly at ingestion — never auto-detect from raw matrix values**. For Markov models, verify internal states $Y$ have no closed trapping loops ($\rho(\mathbf{D}) < 1$). |
| **Capturing States $X$ & Boundary Drift Audit** (No Backdoor Edges) | Parallel scatter-gather diverges silently if subdomains share direct cross-edges bypassing $X$. | Treat $|X| \le 12$ as a **SHOULD** (a modeling smell signaling *"you probably don't understand your domain boundary well enough yet"*). Run the 1-query Boundary Drift Audit on every topology change; route backdoor calls through $X$ or promote an endpoint into $X$. |
| **Scale-Invariant $\kappa_F$ Conditioning** | Raw $|\det(\mathbf{D})| > \epsilon$ breaks under unit rescaling (rejects $10^{-6}\mathbf{I}_2$, accepts $\kappa > 10^{14}$). | Keep node metrics in consistent physical units or standardize before covariance. Treat $\kappa_F > \kappa_{\max}$ as a signal of redundant/collinear internal states that should be merged in the model. |
| **Post-Processing Row Division** | Leaky internal states (timeouts, errors, drops) make $\mathbf{P}_X$ row sums $< 1$. | Either add an explicit `ERROR / DROP` Capturing State to $X$ (keeping row sums exact $= 1$), or apply post-processing row division explicitly to condition on survival to $X$. |
| **Ridge Shrinkage ($\lambda > 0$) & Time-Bucket Alignment** | Short windows ($n_{\text{samples}} \lesssim N$) produce singular $\hat{\Sigma}$; async arrivals yield empty rows. | Size $T_{\text{window}}$ so $n_{\text{samples}} > N$ where possible, bin async timestamps before pivoting, and run pre-flight hygiene diagnostics (`diagnose_telemetry_window`) to select $\lambda > 0$ and the execution engine (`sqlite_in_db` vs. `hybrid_local_lapack`). |
| **GTH Subtraction-Free Elimination** (Reserve, $1\times 1$ scalar) | Sticky Markov states ($p_{kk} \approx 1$, e.g., fast polling loops) lose relative precision in $1 - p_{kk}$. | Choose sampling cadences that avoid 99.9999% self-loops, or activate $1\times 1$ Grassmann–Taksar–Heyman elimination ($1 - p_{kk} = \sum_{j \neq k} p_{kj}$, [Grassmann et al. 1985](https://doi.org/10.1287/opre.33.5.1107); [O'Cinneide 1993](https://doi.org/10.1007/BF01385743)). Requires strictly row-stochastic $\mathbf{P}$ (add an explicit absorbing `DROP` state if chains are leaky, otherwise $1 - p_{kk} = \sum_{j \neq k} p_{kj} + \ell_k$). |

### 6.1 Choosing the Right Operator Family & Sojourn Model

State reduction is **lossless on the Capturing-State boundary $X \times X$** for the declared algebra, and **intentionally lossy on internal node trajectories inside $Y$**. Put a node in $X$ if you ever need to name it in an alert, audit log, or root-cause report; put a node in $Y$ only when you care about its net effect between milestones.

| If Your Downstream Decision Needs... | Choose | Losslessness & Caveats |
| :--- | :--- | :--- |
| **Conditional dependence / equilibrium coupling** across continuous sensors | `equilibrium_linear_schur` | Lossless marginal precision $\Theta_X$ on $X \times X$ (requires SPD precision $\Theta$, not raw covariance $\Sigma$). |
| **Total probability across all paths** (including suboptimal retries/fallbacks) | `markov_absorbing` | Lossless first-return probability $\mathbf{P}_X$ on $X \times X$ ([Meyer 1989](https://doi.org/10.1137/1031050)); lossy on internal path sequence inside $Y$. |
| **Sum of weighted paths** on an acyclic workflow | `dag_path` | Lossless path-weight sum on $X \times X$; every pivot of $\mathbf{I} - \mathbf{D}$ has $\det = 1$ for any choice of $X$. |
| **Cheapest / fastest / best single-path cost** (SLA budgets, coarse Viterbi over $X$) | `tropical_min_plus` *(Experimental)* | Lossless minimum cost on $X \times X$ over $Y$-internal paths ([Lehmann 1977](https://doi.org/10.1016/0304-3975(77)90056-1); [Tarjan 1981](https://doi.org/10.1145/322261.322272)), provided $Y$ has no negative-weight cycles; **lossy on which internal nodes in $Y$ achieved the minimum** (no backpointers). `0.0` is a real zero-cost edge; missing edges are $+\infty$. |
| **Exact internal step-by-step path** (*which* internal node in $Y$ won) | **Do not eliminate those nodes** (or two-stage drill-down) | Run continuous reduction on $X \times X$, then run local shortest-path with backpointers only inside the single subdomain $Y_k$ whose boundary cost spikes. |

When your system cares about **sojourn / dwell times**, match the duration question to the right solver rather than forcing everything into one family:

| Sojourn Question | Right Model |
| :--- | :--- |
| **Average (expected) dwell time** across random retries/loops ($\mathbb{E}[\text{time}]$) | **`markov_absorbing`** (+ companion reward vector reduction) |
| **Best-case (minimum) or worst-case (critical-path) duration** | **`tropical_min_plus`** *(Experimental)* — edge weights are durations directly (or `(max, +)` on DAGs) |
| **Full duration distribution** (*"normal is `60 ± 10 min`, so `240 min` is a 99.8% stall"*) | **Upstream semi-Markov / HSMM** (or unroll duration buckets into states) — static reduction captures a single summary number (mean or min/max), not variance or tail shape. |

---

## 7. Operational Guardrails & Risks

### 1. Scale-Invariant Pivot Conditioning Check
Instead of scale-dependent $|\det(\mathbf{D})| > \epsilon$ ([Higham 2021](https://nhigham.com/2021/06/22/what-is-the-determinant-of-a-matrix/)), compute the exact $O(1)$ Frobenius condition number of each $2 \times 2$ pivot block ([Higham 2020](https://nhigham.com/2020/03/19/what-is-a-condition-number/)):

$$\kappa_F(\mathbf{D}) = \|\mathbf{D}\|_F \|\mathbf{D}^{-1}\|_F = \frac{p_{00}^2 + p_{01}^2 + p_{10}^2 + p_{11}^2}{|p_{00} p_{11} - p_{01} p_{10}|} < \kappa_{\max} \quad (\text{range } [2, \infty), \text{ with } \det \neq 0)$$

Because $\kappa_F(\alpha \mathbf{D}) = \kappa_F(\mathbf{D})$, this check is invariant to unit scaling (rescale by $\max|p_{ij}|$ if entries approach `float64` exponent limits) and catches near-singular cancellation before division. For the **$1 \times 1$ tail pivot**, $\kappa_F([p_{00}]) \equiv 1$ for any $p_{00} \neq 0$, so guard $1 \times 1$ division separately with a relative-magnitude check ($|p_{00}| > \epsilon_{\text{rel}} \|\mathbf{M}\|_F$).

### 2. Telemetry Micro-Batching & Engine Selection
Buffer high-frequency telemetry into discrete windows $T_{\text{window}}$. Use pre-flight hygiene diagnostics to pick the execution path based on matrix density (`nnz`), fill-in, and dimension:
* **In-SQLite (`sqlite_in_db`):** Sparse SPD $N \le 60$ ($\text{nnz} \le 348$, `0.90–17.84 ms`), dense $N \le 20$ (`1.07–4.11 ms`), or offline analytics.
* **Hybrid Local Worker (`hybrid_local_lapack`):** Dense $N > 20$, denser sparse graphs (e.g., `markov_n60_m12` with `nnz=974` takes `62.45 ms` in SQLite vs. `0.654 ms` in Python DB-read+LAPACK and `0.400 ms` in Go), or $N > 60$ (`0.303 ms` Go / `0.453 ms` Python at sparse $N = 100$ including SQLite read).

### 3. Production Risks
* **Floating-Point Precision (`float32` Risk):** Executing $2 \times 2$ Schur elimination in 32-bit `float32` (PostgreSQL `REAL`) degrades $N = 15$ accuracy from $\sim 10^{-15}$ to $> 10^{-6}$. `DOUBLE PRECISION` (`float64`) is mandatory.
* **Subtractive Cancellation vs. Underflow:** `log-sum-exp` / `slogdet` protect downstream HMM/Viterbi Detectors against exponent underflow, **not** against subtractive cancellation in $ad - bc$. Pivot conditioning ($\kappa_F$) or subtraction-free GTH elimination is required for elimination stability.
* **Boundary Drift:** Topology changes in live microservice meshes can introduce backdoor edges silently violating block-diagonal decoupling; automate the Boundary Drift Audit in CI/CD or pre-solve hooks.
* **Closed-Loop Control Stability:** Applying `suggested_optimizations` back to the live system introduces feedback delays (especially with human-in-the-loop `PENDING_APPROVAL` queues). Closed-loop stability analysis ([Ariyur & Krstic 2003](https://doi.org/10.1002/0471669784)) is outside the scope of algebraic state reduction and must be validated separately per controller.

---

## 8. Architectural Glossary

* **Capturing States ($X$):** Expert-defined observable boundary nodes isolating subdomains and forming the target state space ($M \times M$) for downstream Detectors.
* **State Reduction:** Algebraically marginalizing internal states $Y$ into an equivalent $M \times M$ reduced operator $\mathbf{S}$ over Capturing States $X$.
* **Schur Complement Pivot:** Block elimination step ($\mathbf{S} = \mathbf{A} - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$, or shifted into Fundamental Form for Markov/DAGs) isolating internal submatrix $\mathbf{D}$.
* **Fundamental Form ($\mathbf{I} - \mathbf{M}$):** The shifted representation of a Markov transition or DAG weight matrix $\mathbf{M}$ whose internal block inverse $(\mathbf{I} - \mathbf{D})^{-1}$ is the Markov fundamental matrix; shifting $\mathbf{M} \to \mathbf{I} - \mathbf{M}$ before elimination and recovering $\mathbf{I} - \mathbf{S}$ afterward unifies Family B reduction with Family A linear Schur elimination.
* **Frobenius Condition Number ($\kappa_F$):** Scale-invariant $O(1)$ conditioning metric for $2 \times 2$ pivot blocks, $\kappa_F(\mathbf{D}) = \|\mathbf{D}\|_F^2 / |\det(\mathbf{D})| \in [2, \infty)$, replacing scale-dependent $|\det(\mathbf{D})| > \epsilon$.
* **Stochastic Complement:** Meyer's censored Markov chain $\mathbf{P}_X = \mathbf{A} + \mathbf{B}(\mathbf{I}-\mathbf{D})^{-1}\mathbf{C}$ preserving exact hitting/routing probabilities on $X$.
* **Boundary Drift Audit:** Pre-flight SQL query verifying zero backdoor edges exist between parallel subdomains $Y_i$ and $Y_j$ outside Capturing States $X$.
* **Measurement Constructor:** Transformation turning raw `telemetry_stream` (scalars → Ridge precision $\Theta$) or `transition_stream` (directed spans → stochastic $\mathbf{P}$) into a well-posed `system_matrix`.
* **Detector:** Dynamic decoder (Viterbi, HMM Forward-Backward, RLS, GP-MPC) operating on the reduced $M \times M$ boundary operator to emit **Suggested Optimizations**.
* **Rig (Star-Semiring):** A **ri**ng without **n**egation (additive inverses) — an exact synonym for a semiring `(T, Plus, Times, Zero, One)` extended with a Kleene closure `Star` for cycles; used as the generic parameter name `rig` across `Semiring[T]` solvers.

---

## 9. Empirical Verification & Benchmark Matrix

All results below were measured on Apple M2 (`darwin/arm64`, `openblas64` pinned to 1 thread, file-backed SQLite WAL, `repeats=30` + `warmup=3` with `48/48` series median batch duration `>= 200 ms`, `go1.26.5` `-count=10`, `gomaxprocs=default (-8)`, deterministic seed `42`, full I/O, table cleanup, and WAL commit included; `Py Pure SciPy` uses dense Cholesky `assume_a="pos"` on dense SPD and pre-built CSC SuperLU `spsolve` on sparse/Markov; raw archive in `benchmarks/results/m2-7119e2a/`):

| Dataset | $N$ | $M$ | Non-Zeros | SQLite Med ± IQR (p95) ms | Py DB+LAP Med ± IQR ms | Py Pure LAP ms | Py Pure SciPy ms | Go DB+Red Med ± IQR ms | Go Pure ms | SQL / PyDB | SQL / GoDB | Max Abs Error |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `sparse_spd_n10_m2` | 10 | 2 | 40 | 0.90 ± 0.02 (0.92) | 0.044 ± 0.001 | 0.003 | 0.019 | 0.057 ± 0.000 | 0.0016 | 20.4× | 15.7× | `0.00e+00` |
| `sparse_spd_n20_m4` | 20 | 4 | 102 | 1.87 ± 0.07 (1.99) | 0.084 ± 0.002 | 0.005 | 0.022 | 0.085 ± 0.002 | 0.0048 | 22.2× | 21.9× | `4.44e-16` |
| `sparse_spd_n40_m8` | 40 | 8 | 200 | 6.72 ± 0.22 (7.22) | 0.155 ± 0.004 | 0.010 | 0.038 | 0.127 ± 0.000 | 0.0120 | 43.3× | 52.9× | `8.88e-16` |
| `sparse_spd_n60_m12` | 60 | 12 | 348 | 17.84 ± 0.40 (18.33) | 0.262 ± 0.005 | 0.018 | 0.061 | 0.190 ± 0.002 | 0.0267 | 68.0× | 93.8× | `4.44e-16` |
| `sparse_spd_n100_m12` | 100 | 12 | 558 | 87.17 ± 1.98 (96.60) | 0.453 ± 0.008 | 0.048 | 0.139 | 0.303 ± 0.001 | 0.0749 | 192.4× | 287.5× | `8.88e-16` |
| `dense_spd_n10_m2` | 10 | 2 | 100 | 1.07 ± 0.04 (1.15) | 0.079 ± 0.002 | 0.003 | 0.009 | 0.081 ± 0.000 | 0.0030 | 13.6× | 13.3× | `4.44e-15` |
| `dense_spd_n20_m4` | 20 | 4 | 400 | 4.11 ± 0.10 (4.39) | 0.265 ± 0.005 | 0.005 | 0.011 | 0.183 ± 0.000 | 0.0125 | 15.5× | 22.5× | `1.78e-14` |
| `dense_spd_n40_m8` | 40 | 8 | 1600 | 24.60 ± 0.50 (26.77) | 1.000 ± 0.009 | 0.010 | 0.018 | 0.567 ± 0.002 | 0.0505 | 24.6× | 43.3× | `3.20e-14` |
| `dense_spd_n60_m12` | 60 | 12 | 3600 | 82.35 ± 2.12 (84.84) | 2.317 ± 0.042 | 0.018 | 0.028 | 1.214 ± 0.006 | 0.1299 | 35.5× | 67.8× | `4.97e-14` |
| `dense_spd_n100_m12` | 100 | 12 | 10000 | 372.75 ± 12.16 (398.32) | 6.731 ± 0.128 | 0.049 | 0.064 | 3.334 ± 0.028 | 0.4107 | 55.4× | 111.8× | `1.49e-13` |
| `markov_n20_m4` | 20 | 4 | 136 | 2.86 ± 0.06 (3.16) | 0.108 ± 0.001 | 0.005 | 0.022 | 0.098 ± 0.000 | 0.0059 | 26.6× | 29.1× | `3.33e-16` |
| `markov_n60_m12` | 60 | 12 | 974 | 62.45 ± 1.30 (65.30) | 0.654 ± 0.013 | 0.018 | 0.067 | 0.400 ± 0.003 | 0.0549 | 95.5× | 156.0× | `6.73e-16` |

**End-to-End Measurement Verification:**
* **Gaussian Marginalization (`RidgePrecisionBuilder`):** 40 correlated samples × 8 nodes → SQLite Schur reduction matched $(\Sigma_{\text{ridge}}[X, X])^{-1}$ within `1e-10`.
* **Markov Stochastic Complementation (`MarkovTransitionBuilder`):** Directed microservice span counts → SQLite Schur reduction (`MARKOV_ABSORBING`) matched Meyer's exact $\mathbf{P}_X$ within `1e-11`, preserving row sums $= 1$ and directed asymmetry.

---

## Appendix A: Architectural Design Guideline — The $\le 12$ Capturing State Guideline (`SHOULD`)

> **The $\le 12$ Capturing State Guideline:** A well-bounded subsystem **SHOULD** expose no more than roughly a dozen ($\le 12$) Capturing States to parent tiers in the elimination tree.

This is a **domain-modeling smell, not a hard mathematical limit**:
1. **Domain Encapsulation Signal:** If a subsystem requires 50+ Capturing States to interact with the rest of the network, it usually signals *"you probably don't understand your domain boundary well enough yet"*—an unfactored distributed monolith leaking internal implementation states rather than a clean bounded context.
2. **Root Gather Cost:** Keeping boundary size $M \le 12$ bounds the final root boundary operator at $\le 144$ entries, ensuring fast gather aggregation and lightweight downstream Detector inference.
3. **Hierarchical Decomposition:** For genuinely large topologies, decompose hierarchically so each nested tier exposes a clean, minimal boundary to its parent rather than flattening all variables into one global separator.

---

## Appendix B: Empirical Verification Addendum (Phases 1–8)

Subsequent ground-up implementation across Go (`go/`), relational SQLite (`migrations/`, `src/dgs/solvers/sql_semiring.py`), and Python (`src/dgs/solvers/semirings.py`) empirically verified the core thesis:

1. **Unified 2×2 Star-Semiring Engine (`go/semiring/`, `go/reducer/`):** A single generic `Star2x2[T]` + in-place `workingMatrix[T]` engine with IEEE-754 pivot hazard guards eliminates interior states across 12 semirings (`TropicalMinPlus`, `TropicalMaxPlus`, `Bottleneck`, `LinearField`, `MaxProduct`, `SumProduct`, `Log`, `Boolean`, `Regexp`, `Provenance`, `Product`, `Lexicographic`) and 5 thin domain frontends (`routing`, `kron`, `netkat`, `factor`, `viterbi`) with zero duplicated elimination loops.
2. **Hierarchical 2-Level Subsystem Breakout (`go/reducer/compose.go`, `hierarchical_test.go`):** On a 1,000-node 4-region shared-bus topology (Apple M2, single-session `-count=10`, split `-cpu=1`/`-cpu=4`/`-cpu=8`, raw archive in `benchmarks/results/m2-7119e2a/`), 2-level hierarchical reduction matched monolithic reduction within `1e-9` while achieving **`6.87×` (`-cpu=1`) / `7.44×` (`-cpu=8`)** speedup and **−88.9% cumulative `B/op`** (`17.3×` as many `allocs/op`: `39 → 673`) on `TropicalMinPlus`, **`5.26×` / `5.32×`** on `SumProduct`, and **`4.72×` / `4.58×`** (`-72.0%` cumulative `B/op`) on `Boolean`. On static single-machine `TropicalMinPlus` alone, $M$-source absorbing-boundary Dijkstra (`0.302 ms` at `-cpu=8`, `0.330 ms` at `-cpu=1`) remains `2.9×–3.1×` faster than 2-level hierarchical (`0.885 ms` / `1.013 ms`), underscoring that hierarchical semiring reduction's advantage is unified multi-semiring support and decoupled boundary summarization (`docs/experiment-log.md`).
3. **End-to-End Telemetry-to-Detector Loop (`go/adapter/otel/`, `go/measurement/`, `go/detector/`):** OpenTelemetry OTLP JSON spans (covering both microservices and LangChain/LangGraph agents) normalize deterministically into typed `TransitionEvent`s and non-negative interval-union `sojourn_ms` `NodeMetricEvent`s, feeding hygiene-gated `PathShiftDetector` and `RegimeShiftDetector` proposals directly into SQLite `suggested_optimizations`.
4. **SQLite & Python Semiring Parity (`C-12`, `C-13`):** Relational SQLite `JOIN` ($\otimes$) + `GROUP BY` ($\oplus$) executes 2×2 Kleene-star elimination across all 6 scalar semirings (`migrations/0004_expand_semiring_operator_kinds.sql`) and matches Python and Go reference reductions within `1e-11`.

---

## References

1. **Abo Khamis, M., Ngo, H. Q., & Rudra, A.** (2016). *FAQ: Questions Asked Frequently*. ACM PODS / arXiv. [https://arxiv.org/abs/1504.04044](https://arxiv.org/abs/1504.04044)
2. **Ariyur, K. B., & Krstic, M.** (2003). *Real-Time Optimization by Extremum-Seeking Control*. Wiley-Interscience. [https://doi.org/10.1002/0471669784](https://doi.org/10.1002/0471669784)
3. **Bunch, J. R., & Kaufman, L.** (1977). *Some stable methods for calculating inertia and solving symmetric linear systems*. Mathematics of Computation, 31(137), 163–179. [https://doi.org/10.1090/S0025-5718-1977-0428694-0](https://doi.org/10.1090/S0025-5718-1977-0428694-0)
4. **Dörfler, F., & Bullo, F.** (2013). *Kron Reduction of Graphs with Applications to Electrical Networks*. IEEE Trans. Circuits and Systems I / arXiv. [https://arxiv.org/abs/1102.2950](https://arxiv.org/abs/1102.2950)
5. **George, A.** (1973). *Nested Dissection of a Regular Finite Element Mesh*. SIAM Journal on Numerical Analysis, 10(2), 345–363. [https://doi.org/10.1137/0710032](https://doi.org/10.1137/0710032)
6. **Goodman, J.** (1999). *Semiring Parsing*. Computational Linguistics, ACL Anthology. [https://aclanthology.org/J99-4004/](https://aclanthology.org/J99-4004/)
7. **Grassmann, W. K., Taksar, M. I., & Heyman, D. P.** (1985). *Regenerative Analysis and Steady State Distributions for Markov Chains*. Operations Research, 33(5), 1107–1116. [https://doi.org/10.1287/opre.33.5.1107](https://doi.org/10.1287/opre.33.5.1107)
8. **Green, T. J., Karvounarakis, G., & Tannen, V.** (2007). *Provenance Semirings*. ACM PODS. [https://doi.org/10.1145/1265530.1265535](https://doi.org/10.1145/1265530.1265535)
9. **Higham, N. J.** (2020). *What Is a Condition Number?* [https://nhigham.com/2020/03/19/what-is-a-condition-number/](https://nhigham.com/2020/03/19/what-is-a-condition-number/)
10. **Higham, N. J.** (2021). *What Is the Determinant of a Matrix?* [https://nhigham.com/2021/06/22/what-is-the-determinant-of-a-matrix/](https://nhigham.com/2021/06/22/what-is-the-determinant-of-a-matrix/)
11. **Ledoit, O., & Wolf, M.** (2004). *A well-conditioned estimator for large-dimensional covariance matrices*. Journal of Multivariate Analysis, 88(2), 365–411. [https://doi.org/10.1016/S0047-259X(03)00096-4](https://doi.org/10.1016/S0047-259X(03)00096-4)
12. **Lehmann, D. J.** (1977). *Algebraic structures for transitive closure*. Theoretical Computer Science, 4(1), 59–76. [https://doi.org/10.1016/0304-3975(77)90056-1](https://doi.org/10.1016/0304-3975(77)90056-1)
13. **Levitt, A.** (2021). *The Many Disguises of the Schur Complement*. Université Paris-Saclay. [https://www.imo.universite-paris-saclay.fr/~antoine.levitt/blog/schur/article.pdf](https://www.imo.universite-paris-saclay.fr/~antoine.levitt/blog/schur/article.pdf)
14. **Meyer, C. D.** (1989). *Stochastic Complementation, Uncoupling Markov Chains, and the Theory of Nearly Reducible Systems*. SIAM Review, 31(2), 240–272. [https://doi.org/10.1137/1031050](https://doi.org/10.1137/1031050)
15. **O'Cinneide, C. A.** (1993). *Entrywise perturbation theory and error analysis for Markov chains*. Numerische Mathematik, 65(1), 109–120. [https://doi.org/10.1007/BF01385743](https://doi.org/10.1007/BF01385743)
16. **scikit-learn Documentation.** *Covariance estimation — Shrunk Covariance*. [https://scikit-learn.org/stable/modules/covariance.html#shrunk-covariance](https://scikit-learn.org/stable/modules/covariance.html#shrunk-covariance)
17. **Tarjan, R. E.** (1981). *A Unified Approach to Path Problems*. Journal of the ACM, 28(3), 577–593. [https://doi.org/10.1145/322261.322272](https://doi.org/10.1145/322261.322272)
18. **Wikipedia.** *Schur complement* (Gaussian marginalization identity). [https://en.wikipedia.org/wiki/Schur_complement](https://en.wikipedia.org/wiki/Schur_complement)
