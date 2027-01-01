# Math Toolbox & Problem-Space Reduction Notes

> **Discipline:** None of the tricks below are applied speculatively. We implement the **naive paper baseline first**, prove empirically where it fails via `tests/claims/` and `go/` (`C-01`–`C-20`), and only activate a trick from this toolbox once a failing claim justifies it. Every trick lists its current `Status`, Lean 4 certification (or explicit exemption in `scripts/check_formal_sync.py`), and verifiable primary references.

---

## 1. Problem-Space Reduction Framing

The paper's core bet is **problem-space reduction before inference**:

1. **Expert-defined Observable / Capturing States ($X$, $|X| \le 12$):** Rather than letting an automated partitioner discover separators on arbitrary graphs, a domain expert defines the observable boundary states and re-models the system if $|X|$ grows too large.
2. **Eliminate Internal States ($Y$) Algebraically:** Marginalize $Y$ once per window into an $M \times M$ reduced operator $\mathbf{S}$ over $X$.
3. **Run Detectors Only on $X$:** Downstream decoders (Viterbi, HMM, RLS, GP-MPC) operate on the tiny $M \times M$ reduced space instead of $N \times N$.

**Explicit Domain Preconditions (identified in Layer 2 before entering Layer 3):**
1. **Declared Operator Family (`C-07`):** The modeler must declare whether `system_matrix` is an **Equilibrium / Precision / Laplacian** operator (`A - B D^-1 C`) or a **Transition / Path** operator (Markov chain or DAG, `A + B (I - D)^-1 C` / `I - M` shift). Internal Markov states $Y$ must have no closed trap ($\rho(\mathbf{D}) < 1$); DAGs satisfy $\rho(\mathbf{D}) = 0$ unconditionally.
2. **Verified Vertex Separator (`C-08`):** Independent parallel scatter-gather requires Capturing States $X$ to separate subdomains $Y_1, \dots, Y_K$ (zero direct cross-edges between $Y_i$ and $Y_j$). This must be checked via a pre-flight separator audit rather than assumed silently.
3. **Scale-Invariant Pivot Conditioning (`C-06`):** Pivot safety must not rely on raw $|\det(\mathbf{D})| > \epsilon$ (`T-01` or GTH `T-08` is required when scaling varies or near-singular pivots occur).

> **Note on `log-sum-exp` vs. conditioning:** `log-sum-exp` and `slogdet` prevent **exponent underflow/overflow** (extreme scale in positive probabilities/products), not **subtractive catastrophic cancellation** ($ad - bc$ when $ad \approx bc$). Use `log-sum-exp` in downstream HMM/Viterbi Detectors; use `T-01` ($\kappa_F$) or `T-08` (GTH) for elimination stability.

---

## 2. Math Tricks Catalog (Implemented & Reserve)

### Trick T-01 — Scale-Invariant $O(1)$ Frobenius Condition Number (`C-06`)
- **Status:** Implemented in `go/reducer/leaves.go` (`evaluatePivotPairConditioning`) and `src/dgs/solvers/operators.py`; algebraic scale-invariance certified in `formal/DGS/FundamentalForm.lean` (`frobenius_condition_number_is_scale_invariant`).
- **Naive baseline:** $|\det(\mathbf{D})| > \epsilon$ (`docs/paper.md` §6.1).
- **Why it may fail:** Determinant scales as $\alpha^2$ under uniform rescaling $\alpha \mathbf{D}$, rejecting well-conditioned tiny blocks ($\alpha = 10^{-6}$) and accepting catastrophic-cancellation large blocks ($\kappa_2 \approx 10^{15}$).
- **Reserve formula:** For any $2 \times 2$ pivot block $\mathbf{D}$,
  $$\kappa_F(\mathbf{D}) = \|\mathbf{D}\|_F \|\mathbf{D}^{-1}\|_F = \frac{p_{00}^2 + p_{01}^2 + p_{10}^2 + p_{11}^2}{|\det(\mathbf{D})|}$$
  Note $\kappa_F(\mathbf{D}) \in [2, \infty)$ is exact, scale-invariant ($\kappa_F(\alpha \mathbf{D}) = \kappa_F(\mathbf{D})$), and requires only one extra sum-of-squares in SQL or Go/Python (zero SVD).
- **Companion fallback:** **1×1 / 2×2 [Bunch–Kaufman (1977)](https://doi.org/10.1090/S0025-5718-1977-0428694-0)-style pivoting** — if a $2 \times 2$ pair violates $\kappa_F > \kappa_{\max}$, swap the pivot pairing or fall back to a $1 \times 1$ pivot before failing.
- **Activation trigger:** `C-06` confirms false rejection and/or catastrophic cancellation under $|\det| > \epsilon$.
- **Verifiable References:**
  - Higham, N. J. (2020). *What Is a Condition Number?* — [https://nhigham.com/2020/03/19/what-is-a-condition-number/](https://nhigham.com/2020/03/19/what-is-a-condition-number/)
  - Higham, N. J. (2021). *What Is the Determinant of a Matrix?* (explains why $|\det(A)|$ does not measure closeness to singularity) — [https://nhigham.com/2021/06/22/what-is-the-determinant-of-a-matrix/](https://nhigham.com/2021/06/22/what-is-the-determinant-of-a-matrix/)

---

### Trick T-02 — The $(\mathbf{I} - \mathbf{M})$ Shift Unification (`C-07`)
- **Status:** Implemented in `go/reducer/leaves.go` (`shiftToFundamentalForm`, `recoverFromFundamentalForm`) and `src/dgs/solvers/sql_schur.py`; certified in `formal/DGS/FundamentalForm.lean` (`fundamental_shift_recovers_stochastic_complement`, `dag_nilpotent_fundamental_inverse`, `stochastic_complement_is_stochastic`).
- **Naive baseline:** $\mathbf{S} = \mathbf{A} - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$ applied directly to any `system_matrix`.
- **Why it may fail:** Acyclic DAG adjacency matrices are nilpotent ($\det(\mathbf{D}) = 0$); Markov transition matrices $\mathbf{P}$ require $\mathbf{P}_X = \mathbf{A} + \mathbf{B}(\mathbf{I} - \mathbf{D})^{-1}\mathbf{C}$, not $\mathbf{A} - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$.
- **Reserve formula:** Form $\mathbf{L} = \mathbf{I} - \mathbf{M} = \begin{pmatrix} \mathbf{I} - \mathbf{A} & -\mathbf{B} \\ -\mathbf{C} & \mathbf{I} - \mathbf{D} \end{pmatrix}$ and run the **exact same linear Schur complement** on $\mathbf{L}$:
  $$\mathbf{S}_{\mathbf{L}} = (\mathbf{I} - \mathbf{A}) - (-\mathbf{B})(\mathbf{I} - \mathbf{D})^{-1}(-\mathbf{C}) = \mathbf{I} - \bigl(\mathbf{A} + \mathbf{B}(\mathbf{I} - \mathbf{D})^{-1}\mathbf{C}\bigr)$$
  Recover $\mathbf{P}_X = \mathbf{I} - \mathbf{S}_{\mathbf{L}}$.
- **Why it's attractive:** Zero changes to the inner relational SQL elimination engine — one pre-shift and one post-shift unify Kron/precision reduction, DAG path closure, and censored Markov chains.
- **Activation trigger:** `C-07` confirms naive $\mathbf{A} - \mathbf{B}\mathbf{D}^{-1}\mathbf{C}$ fails on DAG and Markov fixtures.
- **Verifiable References:**
  - Meyer, C. D. (1989). *Stochastic Complementation, Uncoupling Markov Chains, and the Theory of Nearly Reducible Systems*. SIAM Review 31(2):240–272 (defines $\mathbf{P}_X = \mathbf{P}_{11} + \mathbf{P}_{12}(\mathbf{I} - \mathbf{P}_{22})^{-1}\mathbf{P}_{21}$ as the censored Markov chain on $X$) — [https://doi.org/10.1137/1031050](https://doi.org/10.1137/1031050)

---

### Trick T-03 — Post-Processing Row Division / Survival Conditioning (`C-07`)
- **Status:** Implemented in `go/reducer/reducer.go` (`ConditionOnBoundarySurvival`) and `src/dgs/solvers/operators.py`; certified in `formal/DGS/FundamentalForm.lean` (`survival_conditioning_is_stochastic`).
- **Naive baseline:** Emit raw reduced matrix $\mathbf{S}$ without post-normalization.
- **Implemented formula:** $\tilde{S}_{ij} = S_{ij} / \sum_{k \in X} S_{ik}$ (for rows with non-zero sum).
- **Exactness boundary to watch:**
  - **Exact** for conditioning a leaky/substochastic chain on eventual return to $X$ (survival probability renormalization) and for eliminating $10^{-15}$ floating-point drift on stochastic $\mathbf{P}_X$.
  - **Not exact** if used to avoid dividing by internal node out-degrees *before* eliminating $\mathbf{D}$ on raw edge-count graphs (unless internal out-degrees are uniform).
- **Verifiable References:**
  - Meyer, C. D. (1989). *Stochastic Complementation, Uncoupling Markov Chains, and the Theory of Nearly Reducible Systems*. SIAM Review 31(2):240–272 — [https://doi.org/10.1137/1031050](https://doi.org/10.1137/1031050)
  - Wikipedia: *Conditional probability* — [https://en.wikipedia.org/wiki/Conditional_probability](https://en.wikipedia.org/wiki/Conditional_probability)

---

### Trick T-04 — Semiring $2 \times 2$ Kleene-Star Closure (`C-07`, `C-12`)
- **Status:** Implemented in Go (`go/semiring/schur.go`, `go/reducer/working_matrix.go`, `go/reducer/semiring_scatter.go`, `go/reducer/tropical.go`), Python (`src/dgs/solvers/semirings.py:star_2x2`, `src/dgs/solvers/operators.py`), and SQLite (`src/dgs/solvers/sql_semiring.py`); certified in `formal/DGS/BlockStar2x2.lean` (`star2x2_satisfies_left_unfolding`, `star2x2_satisfies_right_unfolding`, `star2x2_naive_formula_double_counts_counterexample`) and `formal/DGS/BlockElimination.lean` (`eliminate_two_nodes_equals_two_single_steps`, `eliminate_one_node_is_order_invariant`).
- **Naive baseline:** Real-field subtraction `-` and division `/`.
- **Why it may fail:** Tropical min-plus ($\oplus = \min, \otimes = +$), Boolean, Regexp, Bottleneck, and Max-Product semirings have no additive or multiplicative inverses.
- **General formula (`Star2x2[T]`):** For any closed star-semiring (without assuming commutativity of $\otimes$ or idempotency of $\oplus$), compute $\mathbf{D}^* = \begin{pmatrix} s_{00} & s_{01} \\ s_{10} & s_{11} \end{pmatrix}$ from $\mathbf{D} = \begin{pmatrix} d_{00} & d_{01} \\ d_{10} & d_{11} \end{pmatrix}$ by eliminating $d_{11}$ first:
  $$s_{11}^{(0)} = d_{11}^*, \quad s_{00} = (d_{00} \oplus d_{01} s_{11}^{(0)} d_{10})^*, \quad s_{01} = s_{00} d_{01} s_{11}^{(0)}, \quad s_{10} = s_{11}^{(0)} d_{10} s_{00}, \quad s_{11} = s_{11}^{(0)} \oplus s_{10} d_{01} s_{11}^{(0)}$$
  Using $s_{11} = s_{11}^{(0)} \oplus s_{10} d_{01} s_{11}^{(0)}$ rather than $(d_{11} \oplus d_{10} s_{00} d_{01})^*$ prevents cycle double-counting in non-idempotent semirings (`LinearField`, `SumProduct`, `Log`). In `TropicalMinPlus` with $p_{00} \ge 0$, $p_{11} \ge 0$, and $p_{01} + p_{10} \ge 0$, this collapses to $\mathbf{D}^* = \begin{pmatrix} 0 & p_{01} \\ p_{10} & 0 \end{pmatrix}$. Subdomains gather via $\mathbf{S} = \mathbf{A} \oplus \mathbf{V}_1 \oplus \dots \oplus \mathbf{V}_K$.
- **Losslessness boundary:** Exact (lossless) for the reduced boundary operator on $X \times X$ over all $Y$-internal paths; lossy on internal argmax path reconstruction (requires backpointers or a `Product` / `Lexicographic` witness semiring).
- **Primary references:**
  - Lehmann, D. J. (1977). *Algebraic structures for transitive closure*. Theoretical Computer Science, 4(1), 59–76 — [https://doi.org/10.1016/0304-3975(77)90056-1](https://doi.org/10.1016/0304-3975(77)90056-1)
  - Tarjan, R. E. (1981). *A unified approach to path problems*. Journal of the ACM, 28(3), 577–593 — [https://doi.org/10.1145/322261.322272](https://doi.org/10.1145/322261.322272)
  - Mohri, M. (2002). *Semiring frameworks and algorithms for shortest-distance problems*. Journal of Automata, Languages and Combinatorics, 7(3), 321–350 — [https://doi.org/10.25596/jalc-2002-321](https://doi.org/10.25596/jalc-2002-321)

---

### Trick T-05 — Pre-Flight Separator Audit + Low-Rank Woodbury Correction (`C-08`)
- **Status:** Separator audit implemented in `go/reducer/reducer.go` (`AuditSubdomainBoundaries`) and `go/reducer/semiring_scatter.go`; block-diagonal scatter-gather decoupling certified in `formal/DGS/ScatterGather.lean` (`block_diagonal_star_unfolds`, `block_diagonal_inv`, `scatter_gather_equals_monolithic_when_separated`, `scatter_gather_over_star_semiring`, `backdoor_edge_breaks_scatter_gather_counterexample`). Low-rank Woodbury correction and Neumann error bound remain **reserve** (not yet implemented or Lean-formalized).
- **Naive baseline:** Assume expert-defined `capturing_states` $X$ makes $\mathbf{D}$ block-diagonal ($\mathbf{D}_{ij} = 0$ for $i \neq j$).
- **Why it may fail:** Even a single cross-subdomain edge $D_{uv} \neq 0$ ($u \in Y_1, v \in Y_2$) breaks independent scatter-gather exactness.
- **Tools (active + reserve):**
  1. **Pre-flight separator audit (implemented):** Lists edges `(u, v)` with `subdomain(u) != subdomain(v)` and `u, v NOT IN capturing_states`. Zero rows certifies exactness; non-zero rows tell the domain expert which boundary leaked so they can promote a state or re-model.
  2. **Low-rank Woodbury correction (reserve):** If $r$ cross-edges exist ($\mathbf{D} = \mathbf{D}_{\text{block}} + \mathbf{U}\mathbf{V}^T$), keep parallel local $\mathbf{D}_i^{-1}$ solves and apply an $r \times r$ Woodbury update at gather without expanding $|X|$ past 12.
  3. **Neumann error bound (reserve):** If $\|\mathbf{D}_{\text{block}}^{-1}\mathbf{E}\| < 1$, bound $\|\mathbf{S}_{\text{local}} - \mathbf{S}_{\text{global}}\|$ explicitly rather than accepting silent drift.
- **Verifiable References:**
  - Hager, W. W. (1989). *Updating the Inverse of a Matrix*. SIAM Review 31(2):221–239 (Woodbury matrix identity) — [https://doi.org/10.1137/1031049](https://doi.org/10.1137/1031049)

---

### Trick T-06 — Sparse-Safe SQL Projection & Minimum-Degree Ordering (`C-01`, `C-02`)
- **Status:** Implemented in `src/dgs/solvers/sql_schur.py` and `src/dgs/solvers/sql_semiring.py` (`sql-only` exemption in `scripts/check_formal_sync.py`; verified via `C-01`/`C-02` and `make integration-check`).
- **Naive baseline:** Section 3 `LEFT JOIN` and un-coalesced `MAX(CASE ...)`.
- **Implemented tools:**
  - `COALESCE(MAX(CASE ...), 0.0)` in `pivot_block_elements` so absent sparse zeros never poison `det` with `NULL`.
  - `UNION ALL` + `GROUP BY row_idx, col_idx` (or `FULL OUTER JOIN`) so newly induced fill-in entries are emitted even when $A_{ij} = 0$.
  - Minimum-degree pivot ordering inside $Y$ (reserve for large sparse graphs, Issue #19/#26) to minimize intermediate fill-in growth.
- **Verifiable References:**
  - SQLite Core Functions: `coalesce(X, Y, ...)` — [https://www.sqlite.org/lang_corefunc.html#coalesce](https://www.sqlite.org/lang_corefunc.html#coalesce)
  - George, A., & Liu, J. W. H. (1989). *The Evolution of the Minimum Degree Ordering Algorithm*. SIAM Review 31(1):1–19 — [https://doi.org/10.1137/1031001](https://doi.org/10.1137/1031001)

---

### Trick T-07 — Telemetry-to-Measurement Constructors (`C-11`)
- **Status:** Implemented in `src/dgs/measurements/builder.py`, `go/measurement/`, and `go/graph/laplacian.go`; algebraic Kron & Gaussian precision-block Schur identities certified in `formal/DGS/FundamentalForm.lean` (`kron_reduction_preserves_zero_row_sums`, `gaussian_block_inverse_matches_schur_complement`).
- **Naive baseline:** Unspecified mapping from `telemetry_stream(node_id, metric_val)` to `system_matrix(row_idx, col_idx, cell_value)`.
- **Reserve constructors (domain-dependent):**
  - **Gaussian graphical model (continuous node metrics):** Windowed sample covariance $\hat{\Sigma}$ with Ridge/Ledoit–Wolf shrinkage → precision matrix $\Theta = (\hat{\Sigma} + \lambda \mathbf{I})^{-1}$ (naturally SPD; linear Schur $\Theta_{XX} - \Theta_{XY}\Theta_{YY}^{-1}\Theta_{YX}$ equals exact marginal precision $\Sigma_{XX}^{-1}$).
    - Ledoit, O., & Wolf, M. (2004). *A well-conditioned estimator for large-dimensional covariance matrices*. J. Multivariate Analysis 88(2):365–411 — [https://doi.org/10.1016/S0047-259X(03)00096-4](https://doi.org/10.1016/S0047-259X(03)00096-4)
    - scikit-learn User Guide: *Shrunk Covariance* — [https://scikit-learn.org/stable/modules/covariance.html#shrunk-covariance](https://scikit-learn.org/stable/modules/covariance.html#shrunk-covariance)
    - Wikipedia: *Schur complement* (Gaussian marginalization identity $\Sigma_{11}^{-1} = \Lambda_{11} - \Lambda_{12}\Lambda_{22}^{-1}\Lambda_{21}$) — [https://en.wikipedia.org/wiki/Schur_complement](https://en.wikipedia.org/wiki/Schur_complement)
  - **Trace / span transition graph (directed flows):** Service-to-service call counts over $T_{\text{window}}$ → row-normalized stochastic matrix $\mathbf{P}$ (naturally Markov; $(\mathbf{I} - \mathbf{M})$ Schur yields Meyer's stochastic complement on $X$ — [https://doi.org/10.1137/1031050](https://doi.org/10.1137/1031050)).
  - **Network / microgrid admittance:** Edge telemetry weights → weighted graph Laplacian $\mathbf{L}$ (Kron reduction via linear Schur preserves effective resistance on $X$).
    - Dörfler, F., & Bullo, F. (2013). *Kron Reduction of Graphs with Applications to Electrical Networks*. arXiv preprint — [https://arxiv.org/abs/1102.2950](https://arxiv.org/abs/1102.2950)
- **Activation trigger:** Layer 5 (`src/dgs/measurements/builder.py`).

---

### Trick T-08 — Grassmann–Taksar–Heyman (GTH) Subtraction-Free Markov Elimination (`C-06`, `C-07`)
- **Status:** **Reserve** (`numeric-only` exemption in `scripts/check_formal_sync.py`; not yet activated).
- **Naive baseline:** Form $(\mathbf{I} - \mathbf{D})$ via floating-point subtraction $1 - d_{kk}$ and invert via standard Schur elimination.
- **Why it may fail:** When an internal Markov state has a high self-loop probability ($d_{kk} \approx 1 - 10^{-12}$, e.g. slow-changing telemetry state), computing $1 - d_{kk}$ suffers catastrophic cancellation and wipes out rare-state transition probabilities.
- **Reserve formula (Grassmann, Taksar, & Heyman 1985):** Exploit row-stochasticity ($\sum_j p_{kj} = 1$) to replace the diagonal subtraction $1 - p_{kk}$ with the pure non-negative off-diagonal sum:
  $$1 - p_{kk} = \sum_{j \neq k} p_{kj}$$
  Every elimination update uses **only additions, multiplications, and divisions of non-negative numbers** — completely subtraction-free.
- **Theoretical guarantee (O'Cinneide 1993):** Achieves **entrywise relative accuracy** independent of the matrix condition number, preserving rare-state probabilities spanning many orders of magnitude.
- **References:**
  - Grassmann, W. K., Taksar, M. I., & Heyman, D. P. (1985). *Regenerative Analysis and Steady State Distributions for Markov Chains*. Operations Research, 33(5), 1107–1116 — [https://doi.org/10.1287/opre.33.5.1107](https://doi.org/10.1287/opre.33.5.1107)
  - O'Cinneide, C. A. (1993). *Entrywise perturbation theory and error analysis for Markov chains*. Numerische Mathematik, 65(1), 109–120 — [https://doi.org/10.1007/BF01385743](https://doi.org/10.1007/BF01385743)
- **Activation trigger:** Markov state reduction tests with sticky/rare states ($d_{kk} > 0.9999$) where `I - D` loses relative accuracy.

---

### Trick T-09 — Shifted `log1p` & `expm1` Log-Semiring Primitives (`go/semiring/log.go`)
- **Status:** Implemented in `go/semiring/log.go` (`Log.Plus`, `Log.Star`).
- **Naive baseline:** $\ln(e^a + e^b)$ for addition and $-\ln(1 - e^a)$ for geometric closure $a^* = \ln\bigl(\frac{1}{1 - e^a}\bigr)$.
- **Why it fails:** Direct $e^a$ underflows to $0.0$ for long log-probability paths ($a < -745$), and $1 - e^a$ suffers catastrophic cancellation as $a \to 0^-$ (high self-loop probability near $1.0$).
- **Implemented formulas:**
  - **Shifted `log-sum-exp` (`Log.Plus`):** $a \oplus b = m + \operatorname{log1p}\bigl(\exp(-|a - b|)\bigr)$ where $m = \max(a, b)$, with explicit $\pm\infty$ guards so $(+\infty) \oplus (+\infty) = +\infty$ and $(-\infty) \oplus b = b$.
  - **Cancellation-free closure (`Log.Star`):** $a^* = -\ln\bigl(-\operatorname{expm1}(a)\bigr)$ for $a < 0$, $0.0$ for $a = -\infty$, and $+\infty$ for $a \ge 0$.
- **Verifiable References:**
  - Blanchard, P., Higham, D. J., & Higham, N. J. (2021). *Accurately computing the log-sum-exp and softmax functions*. IMA Journal of Numerical Analysis, 41(4), 2311–2330 — [https://doi.org/10.1093/imanum/draa038](https://doi.org/10.1093/imanum/draa038)
  - Mächler, M. (2012). *Accurately Computing $\log(1 - \exp(-|a|))$* (CRAN Rmpfr vignette) — [https://cran.r-project.org/web/packages/Rmpfr/vignettes/log1mexp-note.pdf](https://cran.r-project.org/web/packages/Rmpfr/vignettes/log1mexp-note.pdf)

---

### Trick T-10 — Fundamental-Matrix Expected Interior Sojourn (`go/measurement/semiring_builder.go`)
- **Status:** Implemented in `go/measurement/semiring_builder.go` (`ExpectedInteriorDwellTime`); uniqueness and non-negativity certified in `formal/DGS/FundamentalForm.lean` (`expected_sojourn_is_unique_and_nonnegative`).
- **Naive baseline:** Eliminating interior states $Y$ via discrete-time Markov complementation $\mathbf{P}_X = \mathbf{A} + \mathbf{B}(\mathbf{I} - \mathbf{D})^{-1}\mathbf{C}$ preserves transition probabilities between Capturing States $X$, but collapses how much wall-clock time was spent dwelling inside $Y$.
- **Implemented formula:** For a sub-stochastic interior transition block $\mathbf{P}_{YY}$ (with every interior outgoing row sum $\le 1$) and per-node mean holding-time vector $\mathbf{s}_Y$ (e.g., `"self_time_ms"`), the expected total time spent in $Y$ before hitting $X$ satisfies the fundamental-matrix linear system:
  $$(\mathbf{I} - \mathbf{P}_{YY})\,\mathbf{t}_Y = \mathbf{s}_Y \iff \mathbf{t}_Y = \mathbf{N}\,\mathbf{s}_Y, \quad \mathbf{N} = (\mathbf{I} - \mathbf{P}_{YY})^{-1}$$
  Enforcing outgoing row sums $\sum_j P_{ij} \le 1$ guarantees $\mathbf{N} \ge 0$ (non-negative expected hitting times) and rejects non-sub-stochastic graphs before solving.
- **Verifiable References:**
  - Wikipedia: *Absorbing Markov chain — Expected number of steps* ($\mathbf{t} = (\mathbf{I} - \mathbf{Q})^{-1}\mathbf{1}$, generalized to weighted holding times $\mathbf{s}_Y$) — [https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps](https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps)
  - Kemeny, J. G., & Snell, J. L. (1976). *Finite Markov Chains*. Springer-Verlag (Ch. 3, Fundamental Matrix $\mathbf{N} = (\mathbf{I} - \mathbf{Q})^{-1}$).

---

### Trick T-11 — Clamped Child Interval-Union Self-Time (`go/adapter/otel/leaves.go`)
- **Status:** Implemented in `go/adapter/otel/leaves.go` (`computeClampedSelfTimeMS`).
- **Naive baseline:** $\text{self\_time}(p) = \text{duration}(p) - \sum_{c \in \text{children}(p)} \text{duration}(c)$.
- **Why it fails:** In microservices (fan-out RPCs) and LangGraph agents (parallel tool calls), child spans overlap in wall-clock time (and clock skew can extend a child slightly outside its parent), causing naive subtraction to produce **negative** sojourn times.
- **Implemented formula:** Clamp every direct child interval $[s_c, e_c]$ to $[s_p, e_p]$, sort and merge overlapping intervals into disjoint intervals $\bigcup_k [a_k, b_k]$, and subtract only the merged union measure:
  $$\text{sojourn\_ms}(p) = \max\!\left((e_p - s_p) - \sum_k (b_k - a_k),\; 0\right) / 10^6$$
  Guarantees $0 \le \text{sojourn\_ms}(p) \le \text{duration\_ms}(p)$ unconditionally.
- **Verifiable References:**
  - OpenTelemetry Collector Contrib — `spanmetricsconnector` (`histogram.self_time` / `duration_self_time`, total span duration minus merged child span durations) — [https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/connector/spanmetricsconnector/README.md](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/connector/spanmetricsconnector/README.md)

---

### Trick T-12 — Periodic Exact Re-Sum (Anti-Drift Re-Anchoring for Streaming Delta-Gather, Reserve — Issue #56)
- **Status:** **Reserve** (tracked in Issue #56 for $K \gg 100$ subdomains; algebraically certified in `formal/DGS/ScatterGather.lean` via `streaming_delta_update_equals_full_resum`). At $K = 8$, exact $O(K \cdot M^2)$ gather from cached `BoundaryContribution`s in `go/streaming/coordinator.go` is already `33.2 µs/op` (`11.0×` faster than batch, `77 allocs/op`) with **zero** floating-point cancellation drift (`C-18`).
- **Naive baseline:** Applying incremental subtractive updates $\mathbf{S} \leftarrow \mathbf{S} + (\mathbf{V}_k^{\text{new}} - \mathbf{V}_k^{\text{old}})$ indefinitely in IEEE-754 `float64`.
- **Why it fails:** Over thousands of streaming updates — especially after a large transient weight spike (e.g., `+1e6` followed by `-1e6`) — IEEE-754 catastrophic cancellation destroys low-order mantissa bits and leaves permanent rounding drift in $\mathbf{S}$.
- **Reserve formula:** Cache each subdomain's latest `BoundaryContribution` ($\mathbf{V}_k$) alongside `baseBoundary` ($\mathbf{A}$). Use the $O(M^2)$ incremental delta fast path for consecutive updates over any `SubtractiveSemiring[T]`, and trigger an exact full re-sum $\mathbf{S} = \mathbf{A} \oplus \bigoplus_{k=1}^K \mathbf{V}_k$ every `ResumInterval` updates (and whenever a sequence number is skipped/reordered), resetting accumulated floating-point drift back to machine epsilon.
- **Verifiable References:**
  - Higham, N. J. (2002). *Accuracy and Stability of Numerical Algorithms* (2nd ed., Ch. 4: Summation). SIAM — [https://doi.org/10.1137/1.9780898718027](https://doi.org/10.1137/1.9780898718027)
  - Wikipedia: *Catastrophic cancellation* — [https://en.wikipedia.org/wiki/Catastrophic_cancellation](https://en.wikipedia.org/wiki/Catastrophic_cancellation)

---

### Trick T-13 — Generic Dual-Number (Split-Extension) Star-Semiring & Forward-Mode Autodiff (`C-20`)
- **Status:** Implemented in `go/semiring/dual.go` (`Dual[T]`, `VectorDual4[T]`), `go/semiring/second_order_expectation.go` (`SecondOrderExpectation`), and `go/reducer/guards.go` (`LinearFieldGuard`, `DualGuard`, `VectorDual4Guard`, `Dual*Guard`, `SecondOrderExpectationGuard`); algebraically certified in `formal/DGS/SemiringCatalog.lean` (`dualStarSemiring`, `dualConway`, `dual_star_unfolds_left`, `dual_star_sum`, `dual_star_product`).
- **Naive baseline:** Running $K$ separate graph reductions for $K$ simultaneous expectations, computing finite-difference sensitivities $\frac{S(g + h) - S(g)}{h}$ over `LinearField`, or hand-rolling bespoke 4-tuple second-order `Star` algebra.
- **Why it works:** For **any** (even non-commutative) star-semiring $(K, \oplus, \otimes, \bar{0}, \bar{1}, *)$, the split extension $K[\varepsilon]/(\varepsilon^2)$ with $(k_1, d_1) \otimes (k_2, d_2) = (k_1 \otimes k_2,\; (k_1 \otimes d_2) \oplus (d_1 \otimes k_2))$ and exact cyclic closure
  $$(k, d)^* = \bigl(k^*,\; k^* \otimes d \otimes k^*\bigr)$$
  preserves both `StarSemiring` and `ConwayStarSemiring` axioms unconditionally whenever $k$ is convergent. Passing `Dual[T]` through our untouched `Star2x2` / `ReduceSemiringAcrossSubdomains` engine performs exact **forward-mode automatic differentiation** of the entire elimination pass:
  - `Dual(SumProduct)` recovers first-order `Expectation`; `VectorDual4(SumProduct)` shares one `k*` across 4 channels.
  - Nesting `Dual(Dual(SumProduct))` yields exact second-order moments $(p, r, s, t)$ (variance, covariance, varentropy) with zero bespoke 4-tuple algebra.
  - `Dual(LinearField)` over Fundamental Form $M(\varepsilon) = (I - L) + \varepsilon(-\dot{L})$ computes $\mathbf{L}_{\text{red}} = I - S.\text{Primary}$ and exact $\partial \mathbf{L}_{\text{red}} / \partial g_e = -S.\text{Derivative}$ in one pass.
  - Short-circuiting `kStar == kStar && a.Derivative == zero` in `Star` prevents `0 * +Inf = NaN` overflow poisoning while still propagating genuine `NaN` divergence.
- **Verifiable References:**
  - Li, Z., & Eisner, J. (2009). *First- and Second-Order Expectation Semirings with Applications to Minimum-Risk Training on Translation Forests*. EMNLP 2009 — [https://aclanthology.org/D09-1005/](https://aclanthology.org/D09-1005/)
  - Eisner, J. (2002). *Parameter Estimation for Probabilistic Finite-State Transducers*. ACL 2002 — [https://doi.org/10.3115/1073083.1073085](https://doi.org/10.3115/1073083.1073085)
  - Cortes, C., Mohri, M., Rastogi, A., & Riley, M. (2008). *On the Computation of the Relative Entropy of Probabilistic Automata*. IJFCS 19(1):219–242 — [https://doi.org/10.1142/S0129054108005644](https://doi.org/10.1142/S0129054108005644)
  - Baydin, A. G., Pearlmutter, B. A., Radul, A. A., & Siskind, J. M. (2018). *Automatic Differentiation in Machine Learning: a Survey*. JMLR 18(153):1–43 — [https://arxiv.org/abs/1502.05767](https://arxiv.org/abs/1502.05767)
