# `go/semiring` — Star-Semiring Catalog & Algebraic Metadata

Single source of truth for the algebraic properties, value domains, convergence hazards, and operational routing of all 19 star-semirings implementing [`Semiring[T]`](semiring.go). For per-rig RFD cards (contract tables, numerical hazards, verified DOIs, and Lean 4 proofs), see **[`docs/semiring-catalog/`](../../docs/semiring-catalog/README.md)**. Building a custom domain wrapper? Start with **[Bring Your Own Graph: Thin Wrapper Generator](../../docs/bring-your-own-graph.md)**.

---

## 1. Semiring Catalog & Algebraic Metadata

| Semiring | Go Type `T` | Math Domain | `Plus (⊕)` | `Times (⊗)` | `Zero` | `One` | `Star (a*)` | Idempotent `⊕` | Commutative `⊗` | Additive Inverses | Divergence / Cycle Hazard & Guard | Primary Domain / Frontend |
| --- | --- | --- | --- | --- | --- | --- | --- | :---: | :---: | :---: | --- | --- |
| [`TropicalMinPlus`](tropical.go) | `float64` | $\mathbb{R} \cup \{+\infty\}$ | $\min(a,b)$ | $a + b$ | $+\infty$ | `0.0` | `0.0` if $a \ge 0$, else $-\infty$ | Yes | Yes | No | Negative cycles ($a < 0$) → `reducer.TropicalMinPlusGuard()` | Shortest path ([`routing`](../domain/routing)) |
| [`TropicalMaxPlus`](tropical.go) | `float64` | $\mathbb{R} \cup \{-\infty\}$ | $\max(a,b)$ | $a + b$ | $-\infty$ | `0.0` | `0.0` if $a \le 0$, else $+\infty$ | Yes | Yes | No | Positive cycles ($a > 0$) → `reducer.TropicalMaxPlusGuard()` | Critical path / scheduling |
| [`Bottleneck`](bottleneck.go) | `float64` | $\mathbb{R}^+ \cup \{+\infty\}$ | $\max(a,b)$ | $\min(a,b)$ | `0.0` | $+\infty$ | $+\infty$ | Yes | Yes | No | None (weights must be $\ge 0$) | Widest-path capacity ([`routing`](../domain/routing)) |
| [`LinearField`](field.go) | `float64` | $\mathbb{R}$ | $a + b$ | $a \times b$ | `0.0` | `1.0` | $\frac{1}{1-a}$ ($+\infty$ near $1$) | No | Yes | Yes | Singularity / ill-conditioning → `reducer.LinearFieldGuard()` or `StateReducer` ($\kappa_F$) | Electrical Kron / Laplacian ([`kron`](../domain/kron)) |
| [`MaxProduct`](maxproduct.go) | `float64` | $[0, 1]$ | $\max(a,b)$ | $a \times b$ | `0.0` | `1.0` | `1.0` if $a \le 1$, else $+\infty$ | Yes | Yes | No | Weights $\notin [0,1]$ or 2-cycle $> 1$ → `reducer.MaxProductGuard()` | Viterbi MAP decoding ([`viterbi`](../domain/viterbi)) |
| [`SumProduct`](sumproduct.go) | `float64` | $\mathbb{R}_{\ge 0}$ ($\rho(D) < 1$) | $a + b$ | $a \times b$ | `0.0` | `1.0` | $\frac{1}{1-a}$ ($+\infty$ if $a \ge 1$) | No | Yes | No | Spectral radius $\rho(D) \ge 1$ → `reducer.SumProductGuard()` | Graphical-model marginals ([`factor`](../domain/factor)) |
| [`Expectation`](expectation.go) | `ExpectationValue` (`Probability`, `WeightedValue`) | $\mathbb{R}_{\ge 0} \times \mathbb{R}$ ($\rho(D_P) < 1$) | $(p_1+p_2, v_1+v_2)$ | $(p_1p_2, p_1v_2+p_2v_1)$ | `(0, 0)` | `(1, 0)` | $(\frac{1}{1-p}, \frac{v}{(1-p)^2})$ | No | Yes | No *(on `Probability`)*; Yes *(on `WeightedValue`)* | Spectral radius $\rho(D_P) \ge 1$ or non-finite `WeightedValue` → `reducer.ExpectationGuard()` | Single-pass probability + expected latency/cost/dwell time |
| [`Log`](log.go) | `float64` | $\mathbb{R}_{\le 0} \cup \{-\infty\}$ | $\operatorname{logaddexp}(a,b)$ | $a + b$ | $-\infty$ | `0.0` | $-\ln(-\operatorname{expm1}(a))$ ($+\infty$ if $a \ge 0$) | No | Yes | No | Non-negative log-loop ($a \ge 0$) → `reducer.LogGuard()` | Log-space forward marginals ([`viterbi`](../domain/viterbi)) |
| [`Boolean`](boolean.go) | `bool` | $\{\text{false}, \text{true}\}$ | $a \lor b$ | $a \land b$ | `false` | `true` | `true` | Yes | Yes | No | None (always convergent) | Reachability / isolation ([`netkat`](../domain/netkat)) |
| [`Divisibility`](divisibility.go) | `uint64` | $\mathbb{N}_0 = \{0, 1, 2, \dots\}$ | $\gcd(a, b)$ | $\operatorname{lcm}(a, b)$ | `0` | `1` | `1` | Yes | Yes | No | `uint64` `lcm` overflow → `WillLCMOverflow` / `reducer.DivisibilityGuard()` | Multi-rate SDF clock sync & divisibility bounds |
| [`DualDivisibility`](divisibility.go) | `uint64` | $\mathbb{N}_0$ (`0` is top $\infty$) | $\operatorname{lcm}(a, b)$ | $\gcd(a, b)$ | `1` | `0` | `0` | Yes | Yes | No | `uint64` `lcm` overflow → `WillLCMOverflow` / `reducer.DualDivisibilityGuard()` | Simultaneous barrier-join hyperperiods & dual bounds |
| [`Regexp`](regexp.go) | `string` | Formal languages over $\Sigma^*$ *(semiring modulo language equivalence, `C-15`)* | `(a\|b)` | `ab` | `"∅"` | `""` ($\varepsilon$) | `(a)*` (`""` for `"∅"` / `""`) | Yes | **No** | No | None (do not use `"∅"` as a literal label) | Path regex synthesis ([`netkat`](../domain/netkat)) |
| [`Provenance`](provenance.go) | `string` | Symbolic polynomials *(acyclic $\mathbb{N}[X]$ semiring; `Star("1")="1"` is `StarSemiring`-sound only under idempotent/absorptive provenance, `C-15`)* | `(a + b)` | `(a · b)` | `"0"` | `"1"` | `(a)*` (`"1"` for `"0"` / `"1"`) | No *(syntactic)*; Yes required for `Star("1")="1"` | No *(syntactic)*; Yes modulo $\mathbb{N}[X]$ | No | Cyclic non-idempotent $\mathbb{N}[X]$ breaks $1^* = 1 \oplus 1 \otimes 1^*$ (use DAGs or idempotent `PosBool[X]`, `C-15`) | Relational query lineage |
| [`ShortLex`](shortlex.go) | `string` | Free monoid $\Sigma^*$ under [shortlex order](https://en.wikipedia.org/wiki/Shortlex_order) *(length first, then lex)* | $\min_{\text{sl}}(a,b)$ | `a + b` | `"∅"` | `""` ($\varepsilon$) | `""` *(always)* | Yes | **No** | No | None (unconditionally convergent; use fixed-width `EncodeShortLexToken` for node IDs) | Single-witness path extraction (unweighted or `Lexicographic[A, ShortLex]`) |
| [`Product[A, B]`](product.go) | `Tuple[A, B]` | $A \times B$ | Component-wise | Component-wise | `(0_A, 0_B)` | `(1_A, 1_B)` | `(a^*, b^*)` | Inherits | Inherits | Inherits | Inherits component hazards | Independent multi-attribute tracing |
| [`Lexicographic[A, B]`](lexicographic.go) | `Tuple[A, B]` | $A \times B$ (`A comparable`) | Atomic winner on `A`, tie-break via `B` | Component-wise (`Zero_A` annihilates) | `(0_A, 0_B)` | `(1_A, 1_B)` | Tie-breaks `A.One()` loops via `B.Star` | Inherits | Inherits | No | `A` **must** be selective & cancellative (`TropicalMinPlus` / `TropicalMaxPlus`, **not** `Bottleneck`) | Coupled cost + hop tie-breaking ([`routing`](../domain/routing)) |
| [`Dual[T]`](dual.go) | `DualValue[T]` (`Primary`, `Derivative`) | $K[\varepsilon]/(\varepsilon^2)$ (`T comparable`) | $(k_1 \oplus k_2, d_1 \oplus d_2)$ | $(k_1 \otimes k_2, k_1 d_2 \oplus d_1 k_2)$ | `(0_K, 0_K)` | `(1_K, 0_K)` | $(k^*, k^* d k^*)$ | Inherits | Inherits | Inherits | Inherits primary guard + base-specific derivative domain (`DualSumProductGuard`, `DualLinearFieldGuard`, `DualLogGuard`, `DualTropicalMinPlusGuard`) | Forward-mode autodiff, exact Kron $\partial L_{\text{red}}/\partial g_e$, waypoint/1-upgrade paths |
| [`VectorDual4[T]`](dual.go) | `VectorDual4Value[T]` (`Primary`, `Derivatives [4]T`) | $K[\varepsilon_0..\varepsilon_3]/(\varepsilon_i\varepsilon_j=0)$ | Component-wise | Leibniz per channel | `(0_K, [0_K..])` | `(1_K, [0_K..])` | Shared `k*`, $k^* d_i k^*$ per channel | Inherits | Inherits | Inherits | `reducer.VectorDual4SumProductGuard()` / `VectorDual4Guard(...)` | 4 simultaneous coupled measurements sharing 1 `Star` pass |
| [`SecondOrderExpectation`](second_order_expectation.go) | `SecondOrderExpectationValue` | $\mathbb{R}_{\ge 0} \times \mathbb{R}^3$ (`Dual(Dual(SumProduct))`) | Component-wise | Nested Leibniz (`Dual(Dual(SumProduct))`) | `(0, 0, 0, 0)` | `(1, 0, 0, 0)` | Nested `Dual.Star` | No | Yes | No *(on `Probability`)*; Yes *(on moments)* | $\rho(D_P) \ge 1$ or non-finite moments → `reducer.SecondOrderExpectationGuard()`; cubic $u^3$ conditioning near $\rho \to 1$ | Single-pass mean, variance, covariance, and varentropy across cyclic retry loops |

---

## 1.1 Choosing a Multi-Measurement Combinator (`Product` vs. `Lexicographic` vs. `Dual`)

| What you want on one graph in 1 pass | Combinator / Rig |
| :--- | :--- |
| **2+ independent objectives** (e.g., shortest latency + reachability + bottleneck) | [`Product[A, B]`](product.go) |
| **Winning-path carry-along / tie-breaking** (min latency + hops *on that winning path*) | [`Lexicographic[A, B]`](lexicographic.go) |
| **Base rig + 1 coupled derivative, expectation, or waypoint** (any `Semiring[T]`) | [`Dual[T]`](dual.go) |
| **Base rig + 4 coupled measurements sharing 1 `Star`** (e.g., prob + latency + hops + cost + surprisal) | [`VectorDual4[T]`](dual.go) |
| **Exact variance, covariance, or varentropy** across cyclic graphs | [`SecondOrderExpectation`](second_order_expectation.go) |

> **Constructor safety:** Construct combinator rigs with `NewProduct` / `MustNewProduct`, `NewLexicographic` / `MustNewLexicographic`, `NewDual` / `MustNewDual`, or `NewVectorDual4` / `MustNewVectorDual4` (all `New*` constructors validate non-nil base rigs — including nested combinators — and return `ErrNilBaseSemiring` on nil; e.g., `semiring.NewLexicographic(semiring.TropicalMinPlus{}, semiring.ShortLex{})` or `semiring.MustNewDual(semiring.SumProduct{})`) instead of raw struct literals.

---

## 1.2 Named Domain Solver Aliases (`reducer.Solver[T, R]`)

Core state elimination is exposed as [`reducer.Solver[T, R]`](../reducer/solver.go) (`Reduce`, `ToEdges`, `AsGraph`, `Merge`, `Compose`) over [`reducer.Graph[T]`](../reducer/solver.go) and [`reducer.Result[T]`](../reducer/solver.go) (with `.At(src, dst)` lookup). Each domain package exports ready-to-use `type <Domain>Solver = reducer.Solver[...]` aliases and `New<Domain>Solver()` constructors that bind the rig and its convergence guard:

| Domain Package | Named Solver Aliases (use `New*Solver()` unless marked zero-value safe) |
| :--- | :--- |
| [`go/domain/routing`](../domain/routing/solvers.go) | `ShortestPathSolver`, `ShortestRouteTraceSolver`, `LowestCostSolver`, `MinHopSolver`, `WorstCaseDelaySolver`, `WidestPathSolver` *(zero-value safe)*, `MaxLinkSLASolver` *(zero-value safe)*, `CostHopSolver`, `LatencyCostSolver`, `RouteReachabilitySolver` *(zero-value safe)*, `MostReliableRouteSolver`, `ExpectedRouteLatencySolver` |
| [`go/domain/pipeline`](../domain/pipeline/solvers.go) | `SLADwellSolver`, `PipelineCostSolver`, `RetryAmplificationSolver`, `SLAVarianceSolver`, `MultiMetricPipelineSolver`, `LineageSolver` *(zero-value safe)*, `PipelineThroughputSolver` *(zero-value safe)*, `BlastRadiusSolver` *(zero-value safe)*, `BestCaseLatencySolver`, `BestCaseTraceSolver`, `CriticalPathSolver`, `CriticalPathTraceSolver`, `CompletionProbabilitySolver` |
| [`go/domain/agent`](../domain/agent/solvers.go) | `RetryLoopSolver`, `MultiMetricSolver`, `GoalFitnessSolver`, `ExpectedTokenBurnSolver`, `ExpectedToolCallsSolver`, `MostLikelyTrajectorySolver`, `ResolutionProbabilitySolver`, `MinTokenPathSolver`, `MinTokenTrajectorySolver` |
| [`go/domain/viterbi`](../domain/viterbi/solvers.go) | `MAPTrellisSolver`, `LogMAPTrellisSolver`, `NegLogMAPTrellisSolver`, `NegLogMAPPathSolver`, `LogForwardMarginalSolver`, `ExpectedStateDwellTrellisSolver` |
| [`go/domain/factor`](../domain/factor/solvers.go) | `MarginalizeSolver`, `LogPartitionSolver`, `MaxMarginalsSolver`, `FactorEntropySolver`, `MomentMatchingSolver` |
| [`go/domain/netkat`](../domain/netkat/solvers.go) | `ReachabilitySolver` *(zero-value safe)*, `PathRegexSolver` *(zero-value safe)*, `ACLRuleLineageSolver` *(zero-value safe)*, `PolicyBandwidthSolver` *(zero-value safe)*, `MinHopPolicySolver` |
| [`go/domain/kron`](../domain/kron/solvers.go) | `KronCircuitSolver`, `SpringStiffnessSolver`, `DiffusionConductanceSolver`, `LineSensitivitySolver`, `MultiLineSensitivitySolver` *(all expect Fundamental Form $M = I - Y$)* |

---

## 2. Practitioner Use-Case Guide

Pick the story below that matches what you are trying to **measure** or **evolve/optimize**. Every story names the concrete Go types or composable pipeline (`Y | Z`), the preconditions you must enforce up front, and a short theory bridge linking the unfamiliar algebraic name to a familiar engineering concept.

### Track A — Measure & Summarize

1. **As an AI Agent Platform Engineer**, in order to measure **end-to-end latency across an agent workflow with retries and parallel tool calls**, consider [`TropicalMinPlus`](tropical.go) + [`TropicalMinPlusGuard`](../reducer/guards.go) (via [`go/domain/routing`](../domain/routing/README.md)) — it collapses internal tool hops into the fastest path between your checkpoint states and fails fast if a misconfigured weight creates a negative cycle.

   > [!NOTE]
   > **Theory bridge:** *Tropical Min-Plus* is just **shortest-path arithmetic** — swapping ordinary `+` for `min` and `×` for `+`, so matrix elimination automatically computes minimum-cost paths ([Wikipedia: Tropical semiring](https://en.wikipedia.org/wiki/Tropical_semiring)).

2. **As an AI Agent Platform Engineer**, in order to measure **how long an agent actually spends dwelling inside an internal retry loop before hitting a checkpoint**, consider [`ExpectedInteriorDwellTime`](../measurement/semiring_builder.go) (paired with [`OTelSpanAdapter`](../adapter/otel/adapter.go) `self_time_ms`) — transition probabilities alone tell you *where* the agent goes next, whereas the sojourn projection computes the expected wall-clock time spent inside the eliminated loop. Precondition: every internal node's outgoing probabilities must sum to $\le 1$ (no closed infinite trap).

   > [!NOTE]
   > **Theory bridge:** *Expected interior sojourn* via the *fundamental matrix* $(\mathbf{I} - \mathbf{P}_{YY})^{-1}\mathbf{s}_Y$ is like **summing expected loop iterations weighted by each step's own execution time** before exiting to a boundary state ([Wikipedia: Absorbing Markov chain — Expected number of steps](https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps)).

3. **As an AI Agent Platform Engineer**, in order to measure **an inner verification loop (the generate → test/verify → fix gate) — specifically whether it converges to `PASS` vs. `ESCALATE` and how much retry time it burns**, consider [`StateReducer`](../reducer/reducer.go) (`OperatorFamilyMarkovTransition`) or [`SumProduct`](sumproduct.go) + [`SumProductGuard`](../reducer/guards.go), paired with [`ExpectedInteriorDwellTime`](../measurement/semiring_builder.go) — pin your gate outcomes (`PASS`, `ESCALATE`, `ABORT`) as `CapturingStates` so the reducer absorbs the entire retry cycle into exact exit probabilities, `SumProductGuard` catches non-convergent infinite loops ($\rho(D) \ge 1$), and `ExpectedInteriorDwellTime` reports expected wall-clock time spent inside the verification loop.

   > [!NOTE]
   > **Theory bridge:** *Absorbing Markov reduction* is like **collapsing a retry-until-green verification loop into two numbers** — the exact probability of passing vs. escalating, and the expected time spent retrying ([Meyer 1989](https://doi.org/10.1137/1031050); [Wikipedia: Absorbing Markov chain — Expected number of steps](https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps)).

4. **As an SRE / Platform Engineer**, in order to measure **the tightest throughput choke point between ingress and egress gateways**, consider [`Bottleneck`](bottleneck.go) (via [`go/domain/routing`](../domain/routing/README.md)) — instead of adding link latencies, it tracks the narrowest link along each route and picks the widest path. Precondition: edge capacities must be non-negative (no cycle hazard).

   > [!NOTE]
   > **Theory bridge:** The *Bottleneck semiring* $(\max, \min)$ is just the **widest-path (maximum-capacity) problem** — a chain is only as strong as its weakest link (`min`), and between parallel routes you pick the widest one (`max`) ([Wikipedia: Widest path problem](https://en.wikipedia.org/wiki/Widest_path_problem)).

5. **As an SRE / Backend Engineer**, in order to measure **exact end-to-end routing or completion probabilities across a service mesh with internal retries**, consider [`StateReducer`](../reducer/reducer.go) (`OperatorFamilyMarkovTransition` / `OperatorFamilyAcyclicPath`) or [`SumProduct`](sumproduct.go) + [`SumProductGuard`](../reducer/guards.go) (via [`go/domain/factor`](../domain/factor/README.md)) — it sums probabilities across all internal paths and absorbs internal retries cleanly onto your boundary checkpoints. Precondition: internal loops must be strictly convergent (no closed trapping cycle with weight $\ge 1$).

   > [!NOTE]
   > **Theory bridge:** *Stochastic complementation* and *Sum-Product closure* ($\frac{1}{1 - a}$) are like **summing a geometric series of retries** ($1 + a + a^2 + \dots$) so every possible number of internal loop iterations is accounted for exactly ([Meyer 1989](https://doi.org/10.1137/1031050); [Wikipedia: Neumann series](https://en.wikipedia.org/wiki/Neumann_series)).

6. **As a Network / Security Engineer**, in order to measure **whether an untrusted ingress port can reach a sensitive egress port through a stack of switch rules**, consider [`Boolean`](boolean.go) (via [`go/domain/netkat`](../domain/netkat/README.md)) — it collapses all intermediate forwarding hops into a single yes/no reachability matrix that always converges, even when forwarding tables contain routing loops.

   > [!NOTE]
   > **Theory bridge:** The *Boolean semiring* $(\lor, \land)$ is just **graph reachability (transitive closure)** — a path exists if any sequence of edges connects start to end, and repeating a loop never changes `true` ([Wikipedia: Kleene algebra](https://en.wikipedia.org/wiki/Kleene_algebra)).

7. **As a Power / Infrastructure Engineer**, in order to measure **the physically equivalent admittance or resistance between terminal buses after hiding passive interior buses**, consider [`LinearField`](field.go) via [`go/domain/kron`](../domain/kron/README.md) (backed by [`BuildWeightedLaplacian`](../graph/laplacian.go) + [`StateReducer`](../reducer/reducer.go)) — it preserves exact boundary currents and voltages while checking scale-invariant pivot conditioning ($\kappa_F$) before every elimination step. Precondition: every passive interior island must stay connected to at least one terminal bus (no floating islands).

   > [!NOTE]
   > **Theory bridge:** *Kron reduction* of a *graph Laplacian* is just **generalized Y-$\Delta$ (star-mesh) circuit simplification** — replacing hidden interior resistors with equivalent direct wires between your external terminals ([Dörfler & Bullo 2013](https://arxiv.org/abs/1102.2950); [Wikipedia: Laplacian matrix](https://en.wikipedia.org/wiki/Laplacian_matrix)).

8. **As an AI Agent / Platform Engineer**, in order to measure **both end-to-end completion probability and conditional expected latency, cost, or dwell time across a cyclic retry loop in a single pass**, consider [`Expectation`](expectation.go) + [`ExpectationGuard`](../reducer/guards.go) — initialize each edge with `NewExpectationEdge(probability, stepValue)` so one scatter-gather pass returns both exact absorbing `Probability` and `ConditionalMean() = WeightedValue / Probability` across all infinite retry counts (collapsing two-pass `SumProduct` + `ExpectedInteriorDwellTime` into one reduction). Precondition: internal retry loops must eventually exit — cycle probabilities strictly $< 1$ (spectral radius $\rho(D_P) < 1$) and finite step values.

   > [!NOTE]
   > **Theory bridge:** The *Expectation semiring* (first-order dual numbers) is like **carrying a probability and a running expected-cost/dwell-time ledger (sojourn time) side by side using the product rule** $(p_1 p_2,\; p_1 v_2 + p_2 v_1)$, so matrix elimination simultaneously computes total probability and expected path value ([Li & Eisner, EMNLP 2009](https://aclanthology.org/D09-1005/)).

9. **As a Data / Platform Engineer**, in order to measure **which exact upstream records or rules contributed to a boundary outcome**, consider [`Provenance`](provenance.go) — instead of collapsing weights to a single number, it carries a symbolic derivation expression showing every parallel alternative (`+`) and sequential dependency (`·`). Precondition: do not use the literal strings `"0"` or `"1"` as user labels.

   > [!NOTE]
   > **Theory bridge:** *Provenance semirings* are like **algebraic data lineage** — treating query joins as multiplication (`·`) and unions as addition (`+`) so the final cell records *how* an answer was derived, not just its numeric value ([Green et al., PODS 2007](https://doi.org/10.1145/1265530.1265535)).

10. **As a Distributed Systems / Embedded DSP Engineer**, in order to measure **exact integer base polling clocks and simultaneous barrier hyperperiods across multi-rate pipelines with feedback loops (zero floating-point drift)**, consider [`Divisibility`](divisibility.go) + [`DivisibilityGuard`](../reducer/guards.go) (and [`DualDivisibility`](divisibility.go) + [`DualDivisibilityGuard`](../reducer/guards.go), or paired via `Product[uint64, uint64]`) — serial stages combine via `lcm` (`Divisibility.Times`) to find each branch's hyperperiod, parallel branches combine via `gcd` (`Divisibility.Plus`) for the coarsest zero-jitter base tick or `lcm` (`DualDivisibility.Plus`) for the full-sync barrier join, and feedback loops collapse unconditionally without diverging. Preconditions: pre-check all input periods with `MacroHyperperiodOverflows(periods...)` to guarantee global `uint64` overflow immunity (divisors of any hyperperiod $\le 2^{64}-1$ are closed under both `gcd` and `lcm`); and in `DualDivisibility`, always use `dual.One()` (`0`, absorbing top) / `dual.Zero()` (`1`, absent edge) explicitly because Go's zero value `0` silently absorbs `lcm` instead of acting as an absent edge.

    > [!NOTE]
    > **Theory bridge:** The *Divisibility* $(\gcd, \operatorname{lcm})$ and *DualDivisibility* $(\operatorname{lcm}, \gcd)$ Conway star-semirings are **exact integer distributive lattices** — prime factorization turns every integer into a vector of prime exponents where $\gcd$ is $\min$ and $\operatorname{lcm}$ is $\max$, making them a multi-prime generalization of the Bottleneck semiring ([Wikipedia: Distributive lattice](https://en.wikipedia.org/wiki/Distributive_lattice); [Wikipedia: Synchronous dataflow](https://en.wikipedia.org/wiki/Synchronous_dataflow)).

---

### Track B — Evolve, Optimize & Chain (`Y | Z`, `Z | Y | Z`)

1. **As an AI Agent Platform Engineer**, in order to **optimize an agentic workflow toward an end-to-end "goal" (filling in the evolver outer loop that adapts prompts, routing, or tool weights across runs)**, consider **`OTelSpanAdapter` | `BuildSemiringTransitionGraph` (pick [`TropicalMinPlus`](tropical.go) to minimize a cost/latency goal, [`TropicalMaxPlus`](tropical.go) or [`MaxProduct`](maxproduct.go)/[`Log`](log.go) to maximize a reward/success-likelihood goal, or [`Lexicographic`](lexicographic.go) for a primary goal with a tie-breaker) | [`PathShiftDetector`](../detector/path_shift.go) or [`RegimeShiftDetector`](../detector/regime_shift.go) | [`SQLiteCalibrationStore`](../detector/sqlite_store.go)** — pin your goal milestones (`START`, checkpoints, `GOAL_MET`, `ABORT`) as `CapturingStates` ($\le 12$), collapse each run window onto that small goal boundary, gate out noisy windows with `HygienePolicy`, and queue reviewable `CalibrationProposal`s (`PENDING_APPROVAL`) to steer the next outer-loop iteration. Precondition: declare one concrete objective (or lexicographic pair) per pass, and validate closed-loop stability separately before auto-applying proposals.

   > [!NOTE]
   > **Theory bridge:** *Outer-loop goal optimization over reduced boundary operators* is like **hill-climbing (extremum-seeking control) on a compact summary of the workflow** — instead of tuning every internal step directly, you summarize the whole graph down to its milestone-to-goal transfer matrix and evolve knobs from that clean signal ([Ariyur & Krstic 2003](https://doi.org/10.1002/0471669784); [Wikipedia: Tropical semiring](https://en.wikipedia.org/wiki/Tropical_semiring)).

2. **As an AI Agent Platform Engineer**, in order to **evolve an inner verification loop gate (tune retry limits, tighten checks, or isolate flaky verifiers) when the loop begins stalling or churning**, consider **`OTelSpanAdapter` | [`BuildMarkovTransitionGraph`](../measurement/builder.go) + [`ExpectedInteriorDwellTime`](../measurement/semiring_builder.go) | [`RegimeShiftDetector`](../detector/regime_shift.go)** — the adapter turns raw verification/retry spans into transition counts and non-negative `self_time_ms`, the Markov + sojourn projections track live pass probability and loop dwell time across windows, and the detector emits a hygiene-gated `CalibrationProposal` when the inner gate shifts into a degraded retry regime.

   > [!NOTE]
   > **Theory bridge:** *Windowed Markov reduction + regime shift detection* is like **watching whether your test-and-fix inner loop quietly changed its steady-state behavior** from "passes in 1–2 tries" to "churns before timing out" ([Wikipedia: Absorbing Markov chain — Expected number of steps](https://en.wikipedia.org/wiki/Absorbing_Markov_chain#Expected_number_of_steps); [OpenTelemetry `spanmetricsconnector` `self_time`](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/connector/spanmetricsconnector/README.md)).

3. **As an AI Agent Platform Engineer**, in order to **evolve routing or timeout knobs when a live agent workflow quietly regresses onto a slower or broken path**, consider **`OTelSpanAdapter` | `BuildSemiringTransitionGraph` | `PathShiftDetector`** ([`go/adapter/otel`](../adapter/otel/adapter.go) → [`go/measurement`](../measurement/semiring_builder.go) → [`go/detector`](../detector/path_shift.go)) — the adapter turns raw OTLP/LangGraph spans into typed transitions and non-negative `self_time_ms`, the builder folds dwell time onto edges for each window, and the detector emits a `CalibrationProposal` only after passing `HygienePolicy` checks (preventing noisy windows from firing false alarms).

   > [!NOTE]
   > **Theory bridge:** *Clamped interval-union self-time* subtracts the merged time intervals of parallel child spans from the parent span so overlapping fan-out calls never produce negative durations ([OpenTelemetry `spanmetricsconnector` `self_time`](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/main/connector/spanmetricsconnector/README.md)).

4. **As a Distributed Systems Engineer**, in order to **scale boundary optimization across independent networks communicating over a shared bus without exposing internal topologies**, consider **`ReduceSemiringAcrossSubdomains` | `MergeSemiringReductions` | `ReduceSemiringAcrossSubdomains`** ([`go/reducer/semiring_scatter.go`](../reducer/semiring_scatter.go) → [`go/reducer/compose.go`](../reducer/compose.go)) — each regional network eliminates its own internal nodes and publishes only its compact $M \times M$ boundary summary (preserving non-zero self-loops), which lifts directly into a higher-order solve over the shared bus. Precondition: subdomains must not have direct backdoor edges bypassing the declared `CapturingStates`.

   > [!NOTE]
   > **Theory bridge:** *Hierarchical 2-level Schur/Kleene composition* is like **divide-and-conquer nested dissection** — solving each self-contained subsystem once, replacing it with its compact interface table, and solving the much smaller top-level network over those interfaces ([Wikipedia: Schur complement](https://en.wikipedia.org/wiki/Schur_complement); [George 1973](https://doi.org/10.1137/0710032)).

5. **As a Network / Security Engineer**, in order to **evolve and tighten packet-forwarding policies when an isolation check fails**, consider **`Boolean` | `Regexp`** (via [`go/domain/netkat`](../domain/netkat/README.md)) — run `Boolean` first as a fast pass/fail isolation gate across all port pairs, then run `Regexp` on any failing pair to synthesize the exact symbolic sequence of switch hops (including loops `(h)*`) that caused the leak. Precondition: do not use `"∅"` as a literal edge label.

   > [!NOTE]
   > **Theory bridge:** *Kleene's theorem* (`Regexp` semiring) is just **turning a state machine (graph) into a regular expression** — the exact same 2×2 elimination loop that finds shortest paths also outputs the regex of every valid route ([Wikipedia: Kleene algebra](https://en.wikipedia.org/wiki/Kleene_algebra)).

6. **As an SRE / ML Engineer**, in order to **evolve control or fallback policies as hidden system regimes drift across streaming observations**, consider **`viterbi.ReduceMAPLikelihoods` (or `ReduceLogMarginals`) | `LikelihoodTable.StepMAP` | `RegimeShiftDetector`** ([`go/domain/viterbi`](../domain/viterbi/README.md) → [`go/detector`](../detector/regime_shift.go)) — pre-collapse silent internal states once per topology window (using `MaxProduct` + `MaxProductGuard`, or `Log` + `LogGuard` on long sequences to prevent floating-point underflow), step online observations across the small boundary trellis, and emit a proposal when the dominant state regime shifts.

   > [!NOTE]
   > **Theory bridge:** *Max-Product* and *Log semiring* elimination are just **Viterbi decoding and log-space forward inference** — multiplying probabilities along a path becomes adding log-probabilities, avoiding tiny-number underflow on long runs ([Wikipedia: Viterbi algorithm](https://en.wikipedia.org/wiki/Viterbi_algorithm); [Wikipedia: Log semiring](https://en.wikipedia.org/wiki/Log_semiring)).

7. **As a Routing / Platform Engineer**, in order to **optimize for lowest latency while breaking ties by fewest hops**, consider **`Lexicographic[TropicalMinPlus, TropicalMinPlus]`** (via [`go/domain/routing`](../domain/routing/README.md)) — it carries `(latency, hops)` atomically so the hop count always belongs to the actual winning latency path. **Anti-pattern:** never use [`Product`](product.go) for coupled tie-breaking, because `Product` minimizes latency and hop count *independently* and can mix the latency of Path A with the hop count of Path B. Precondition: the primary component `A` must be selective and cancellative (`TropicalMinPlus` / `TropicalMaxPlus`, **not** `Bottleneck`).

   > [!NOTE]
   > **Theory bridge:** A *Lexicographic semiring* is like **sorting a table by `(primary_key, tie_breaker)`** — two routes are compared on cost first, and only when costs tie does the secondary metric decide the winner ([Wikipedia: Semiring](https://en.wikipedia.org/wiki/Semiring)).

---

## 3. Generic $2 \times 2$ Block Closure (`Star2x2`)

[`Star2x2[T]`](schur.go) computes the exact $2 \times 2$ Kleene star closure $\mathbf{D}^*$ over any closed `Semiring[T]` without assuming commutativity of $\otimes$ or idempotency of $\oplus$:

$$s_{11}^{(0)} = d_{11}^*, \quad s_{00} = (d_{00} \oplus d_{01} s_{11}^{(0)} d_{10})^*, \quad s_{01} = s_{00} d_{01} s_{11}^{(0)}, \quad s_{10} = s_{11}^{(0)} d_{10} s_{00}, \quad s_{11} = s_{11}^{(0)} \oplus s_{10} d_{01} s_{11}^{(0)}$$

See [`docs/math-toolbox.md`](../../docs/math-toolbox.md) (`T-04`, `T-09`) for numerical stability notes and primary references.
