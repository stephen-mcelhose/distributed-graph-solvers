# Distributed Graph Solvers

Algebraic **state reduction** over operational graphs (microservice meshes, agentic workflows, electrical microgrids, Gaussian graphical models & Markov networks, and telemetry-monitored control front ends) using **block Schur complements**, relational SQL, and empirically validated telemetry-to-measurement pipelines.

## Core Modeling Decision: Draw a Box Around It and Measure at the Edges

Dense $2 \times 2$ block Schur elimination has $O(|V_{\text{int}}|^3)$ cost per box. Rather than treating that as a scalability defect, this library turns it into its **foundational modeling rule**:

1. **The Rule:** Do not run monolithic dense elimination over a 50,000-state global graph. Draw a clean boundary box around a small, self-contained subsystem (a microservice cluster, an LLM tool-calling loop, an isolated electrical bus, or a CI/CD stage group) with declared boundary doors (`CapturingStates`) and no hidden bypasses (`AuditSubdomainBoundaries`).
2. **The Scale Invariant (`≤ 12` direct children):** Keep each box to **≤ 12 direct child states** (nested sub-boxes are already folded into their own boundary operators). At that size, dense $2 \times 2$ Schur elimination runs in **microseconds**; in `go/reducer` benchmarks (`go test -bench=BenchmarkHierarchical1000Node ./reducer`), folding a 1,000-node graph hierarchically drops latency from **7.55 ms → 1.07 ms** and memory from **8.1 MB → 0.9 MB**.
3. **The Boundary Abstraction ($M \times M$):** Once reduced, internal nodes disappear completely, leaving only an exact $M \times M$ boundary operator over the capturing states ($M$). Publish that small matrix to downstream callers, hierarchical composition (`ReduceSemiringAcrossSubdomains`), or streaming coordinators (`go/streaming`). When one team changes a retry policy or swaps a link, re-fold only the box that changed.
4. **The Split-Box Signal:** Whenever a subdomain grows too large for local dense elimination, **the box was drawn too big** — introduce intermediate capturing states (checkpoint boundaries) to split the graph into smaller subdomains.
5. **Dense Local Boxes vs. Sparse Solvers:** Modeling in small local boxes is an intentional choice for composability, fault isolation, and streaming updates. It **does not** rule out sparse graph/matrix elimination — sparse solvers are simply deferred until a concrete workload genuinely needs them.

> **When edge metrics fold in one pass:** Any domain whose aggregated edge metrics satisfy four operational rules — **associativity** (grouping sequential hops doesn't change the reading), **commutativity** (branch merge order doesn't matter), **distributivity** (shared upstream/downstream hops factor cleanly, meaning no hidden stateful contention like saturated connection pools or raw p95/p99 histograms), and **loop closure** (internal retries settle to a finite summary or fail fast) — maps directly onto the same `M × M` boundary meter (see [`go/semiring/README.md`](go/semiring/README.md)).

## Key Documents
- **[Practitioner Use-Case Guide & Semiring Catalog](go/semiring/README.md#2-practitioner-use-case-guide)** — Plain-English User Stories (*Measure* and *Evolve/Chain `Y | Z`*) with theory-bridge callouts mapping real operational goals to semirings, guards, frontends, and pipelines.
- **[Bring Your Own Graph: Thin Wrapper Generator](docs/bring-your-own-graph.md)** — Copy-paste AI prompt (4 questions + real Go engine contract) to generate a runnable domain wrapper and `rapid` law check for your own system.
- **[Core Paper](docs/paper.md)** — Mathematical foundation (Equilibrium/Precision vs. Markov/DAG operator families), sparse-safe SQL solver, modeling constraints, real benchmarks, and risks.
- **[Adversarial Review](docs/adversarial-review.md)** — Initial adversarial critique of the paper and frozen `v5` prototype sketches.
- **[Falsifiable Claims Matrix](docs/falsifiable-claims.md)** — Executable claim tests (`C-01`–`C-20`) verifying/falsifying every critique and capability claim.
- **[Math Toolbox](docs/math-toolbox.md)** — Implemented and reserve numerical & algebraic techniques (`T-01`–`T-13`) with primary literature links.
- **[Formal Verification Companion (`formal/`)](formal/README.md)** — Lean 4 + Mathlib algebraic proofs (`StarSemiring`, `ConwayStarSemiring`, `Star2x2`, scatter-gather, hierarchical composition, Fundamental Form) and exact differential oracle (`dgs-oracle`).
- **[Experiment Log](docs/experiment-log.md)** — Persistent record of Layers 1–5 empirical findings and measured benchmarks.

## Quickstart

Requires Python 3.12+, [`uv`](https://docs.astral.sh/uv/), Go 1.27+, and (optional, for formal proofs) Lean 4 via `make lean-install`.

```bash
make sync          # install Python dependencies via uv
make check         # ruff, prose-check, formal-sync, pytest, go-check (-race), & cross-language parity
make db-reset      # create fresh migrated SQLite DB at data/dgs.db
make seed          # populate deterministic dense, sparse, and Markov benchmark datasets
make bench         # run SQLite (WAL) vs. LAPACK benchmarks with full I/O
make go-bench      # run pure-Go StateReducer benchmarks against data/dgs.db
make lean-install  # (once) install elan / Lean 4 toolchain & Mathlib cache
make verify-formal # build Lean 4 proofs & dgs-oracle, check math-toolbox sync, run Go differential tests
make help          # list all Makefile targets (specs, linting, docs, benchmarks, formal verification)
```

## Domain Prose Read-Alouds (`go/`)

Every public entry point in `go/` is maintained as clickable, readable domain prose (kept in sync per [`AGENTS.md`](AGENTS.md)):

### Sequential State Reduction ([`StateReducer.ReduceToCapturingStates`](go/reducer/reducer.go#L72))
1. Validate every [`Edge`](go/graph/types.go#L90) weight for its operator family ([`validateEdgesForFamily`](go/reducer/leaves.go#L146)), then dispatch exhaustively on [`OperatorFamily`](go/graph/types.go#L13): field operators (`equilibrium_linear_schur`, `markov_absorbing`, `dag_path`) run [`reduceFieldToCapturingStates`](go/reducer/reducer.go#L98); experimental `tropical_min_plus` runs [`reduceTropicalToCapturingStates`](go/reducer/tropical.go#L27) (`(min, +)` Kleene-star closure).
2. Partition the [`SystemGraph`](go/graph/types.go#L101) into retained [`CapturingStates`](go/graph/types.go#L98) and eliminable internal nodes ([`partitionIntoCapturingAndInternalNodes`](go/reducer/leaves.go#L73)), then lay out edges into a contiguous [`workingMatrix`](go/reducer/working_matrix.go#L12) with `CapturingStates` pinned at `0..M-1` so identities never shift ([`indexSystemGraphByNodeID`](go/reducer/leaves.go#L115)).
3. For Markov chains and DAGs, shift in-place into [**Fundamental Form**](docs/paper.md#8-architectural-glossary) ($\mathbf{I} - \mathbf{M}$, turning transition probabilities into an invertible system; [`shiftToFundamentalForm`](go/reducer/leaves.go#L170)).
4. Iteratively eliminate internal nodes in-place from the tail ([`eliminateInternalNodes`](go/reducer/leaves.go#L198)) in `2×2` pairs ([`eliminatePivotPairInPlace`](go/reducer/leaves.go#L230), guarded against near-singular division by [`evaluatePivotPairConditioning`](go/reducer/leaves.go#L317) under [`ConditioningPolicy`](go/reducer/reducer.go#L15)) plus any odd `1×1` tail ([`eliminateScalarPivotInPlace`](go/reducer/leaves.go#L272)).
5. Project surviving couplings onto the exact caller-specified [`CapturingStates`](go/graph/types.go#L98) order ([`projectOntoCapturingStates`](go/reducer/working_matrix.go#L59)), recover from Fundamental Form when shifted ([`recoverFromFundamentalForm`](go/reducer/leaves.go#L182)), and return a [`BoundaryOperator`](go/graph/types.go#L111) with [`NodeID`](go/graph/types.go#L5) lookup via [`BoundaryOperator.At`](go/graph/types.go#L121).

### Parallel Subdomain Scatter-Gather ([`StateReducer.ReduceAcrossSubdomains`](go/reducer/reducer.go#L140))
1. Validate finite [`Edge`](go/graph/types.go#L90) weights and dispatch exhaustively on [`OperatorFamily`](go/graph/types.go#L13), auditing [`SubdomainID`](go/graph/types.go#L9) boundaries ([`AuditSubdomainBoundaries`](go/reducer/reducer.go#L64) → [`auditSubdomainBoundaries`](go/reducer/leaves.go#L378)) and failing fast with [`BackdoorEdgesError`](go/reducer/reducer.go#L50) containing every leaking [`BackdoorEdge`](go/graph/types.go#L139).
2. Split into isolated [`subdomainJob`](go/reducer/leaves.go#L24)s ([`splitIntoIndependentSubdomains`](go/reducer/leaves.go#L418)), run bounded concurrent eliminations with fail-fast cancellation ([`scatterSubdomainEliminations`](go/reducer/leaves.go#L542)) producing [`subdomainUpdate`](go/reducer/leaves.go#L32)s, gather updates onto [`CapturingStates`](go/graph/types.go#L98) ([`gatherSubdomainUpdates`](go/reducer/leaves.go#L583)), and recover from Fundamental Form when shifted ([`recoverFromFundamentalForm`](go/reducer/leaves.go#L182)).

### Semiring-Generic Parallel Scatter-Gather ([`ReduceSemiringAcrossSubdomains`](go/reducer/semiring_scatter.go#L168))
1. Validate `ctx` and [`Semiring`](go/semiring/semiring.go#L32) once at entry, normalize any nil [`SemiringGuard`](go/reducer/semiring_scatter.go#L57) hooks, and partition the [`SemiringGraph`](go/reducer/semiring_scatter.go#L26) into [`CapturingStates`](go/graph/types.go#L98) and non-zero internal nodes ([`partitionSemiringGraph`](go/reducer/semiring_scatter.go#L235)).
2. Audit [`SubdomainID`](go/graph/types.go#L9) boundaries ([`auditSemiringSubdomainBoundaries`](go/reducer/semiring_scatter.go#L275)), failing fast with [`SemiringBackdoorEdgesError`](go/reducer/semiring_scatter.go#L42) if any non-zero [`SemiringEdge`](go/reducer/semiring_scatter.go#L18) crosses distinct subdomains.
3. Split into isolated per-subdomain [`workingMatrix`](go/reducer/working_matrix.go#L12) buffers ([`splitSemiringSubdomains`](go/reducer/semiring_scatter.go#L313)), scatter bounded concurrent eliminations ([`scatterSemiringEliminations`](go/reducer/semiring_scatter.go#L392) → [`eliminateSemiringInternalNodes`](go/reducer/semiring_scatter.go#L430)) using `2×2` [`eliminateSemiringPivotPairInPlace`](go/reducer/working_matrix.go#L78) (via [`Star2x2`](go/semiring/schur.go#L23)) plus odd `1×1` [`eliminateSemiringScalarPivotInPlace`](go/reducer/working_matrix.go#L122), and gather updates onto [`CapturingStates`](go/graph/types.go#L98) ([`gatherSemiringUpdates`](go/reducer/semiring_scatter.go#L470)) into a [`SemiringReductionResult`](go/reducer/semiring_scatter.go#L63).
4. For multi-level hierarchical decomposition, lift reduced subsystem operators back into sparse edges ([`SemiringReductionResultToEdges`](go/reducer/compose.go#L19), preserving non-zero diagonals and skipping `rig.Zero()`) or merge multiple subsystem reductions with direct bus edges into a higher-order [`SemiringGraph`](go/reducer/semiring_scatter.go#L26) ([`MergeSemiringReductions`](go/reducer/compose.go#L88)).

### Domain Frontends (`go/domain/`)
Each domain adapter has its own Domain Prose Read-Aloud and source-backed `example_test.go`:
- **[`go/domain/routing`](go/domain/routing/README.md)** — Shortest-path (`TropicalMinPlus`), widest-path (`Bottleneck`), and cost/hop (`Lexicographic`) routing (Kurose & Ross Ch. 5).
- **[`go/domain/kron`](go/domain/kron/README.md)** — Electrical network Laplacian Kron reduction via `StateReducer` (Dörfler & Bullo 2013).
- **[`go/domain/netkat`](go/domain/netkat/README.md)** — Packet-forwarding reachability (`Boolean`) and path-expression synthesis (`Regexp`) (Anderson et al. POPL 2014).
- **[`go/domain/factor`](go/domain/factor/README.md)** — Graphical-model interior variable marginalization (`SumProduct`) (Koller & Friedman Ch. 9).
- **[`go/domain/viterbi`](go/domain/viterbi/README.md)** — HMM trellis MAP reduction (`MaxProduct`), log-space marginals (`Log`), and boundary stepping (Rabiner 1989 / Jurafsky & Martin).

### Survival Conditioning & Telemetry Builders
- **Survival Conditioning ([`ConditionOnBoundarySurvival`](go/reducer/reducer.go#L198)):** Verify [`OperatorFamilyMarkovTransition`](go/graph/types.go#L22), then normalize non-zero boundary rows to sum to `1.0` ([`normalizeNonZeroBoundaryRows`](go/reducer/leaves.go#L648)).
- **Telemetry Measurement & Hygiene ([`BuildMarkovTransitionGraph`](go/measurement/builder.go#L67), [`DiagnoseMetricWindow`](go/measurement/builder.go#L92), [`BuildSemiringTransitionGraph`](go/measurement/semiring_builder.go#L49), [`ExpectedInteriorDwellTime`](go/measurement/semiring_builder.go#L163)):** Validate [`WindowSpec`](go/measurement/builder.go#L30) ([`validateWindowSpec`](go/measurement/leaves.go#L24)), tally finite non-negative [`TransitionEvent`](go/measurement/builder.go#L12) weights into a [`transitionTally`](go/measurement/leaves.go#L19) ([`accumulateDirectedTransitionCounts`](go/measurement/leaves.go#L41)), and normalize counts into probabilities ([`normalizeCountsIntoProbabilities`](go/measurement/leaves.go#L78)). Separately, inspect [`NodeMetricEvent`](go/measurement/builder.go#L21) windows under [`StorageMode`](go/graph/types.go#L75) ([`inspectMetricWindowHygiene`](go/measurement/leaves.go#L106)) to emit a [`HygieneReport`](go/measurement/builder.go#L54) and typed [`SolverEngine`](go/measurement/builder.go#L39) recommendation ([`recommendSolverEngine`](go/measurement/leaves.go#L202)), or project transition + sojourn windows into semiring graphs ([`FoldTargetDwellTime`](go/measurement/semiring_builder.go#L117)).
- **OTLP/LangGraph Ingestion & Detectors ([`OTelSpanAdapter.Normalize`](go/adapter/otel/adapter.go#L74), [`PathShiftDetector.Evaluate`](go/detector/path_shift.go#L70), [`RegimeShiftDetector.Evaluate`](go/detector/regime_shift.go#L54), [`SQLiteCalibrationStore`](go/detector/sqlite_store.go#L22)):** Resolve string trace/agent nodes deterministically via [`NodeRegistry`](go/adapter/types.go#L68), compute clamped interval-union `self_time_ms`, gate windows on [`HygienePolicy`](go/detector/types.go#L75), and record [`CalibrationProposal`](go/detector/types.go#L53) rows into SQLite `suggested_optimizations`.
- **Online Streaming Subdomain Workers & Coordinator ([`SubdomainWorker.Ingest`](go/streaming/worker.go#L109), [`BoundaryCoordinator.ApplyDelta`](go/streaming/coordinator.go#L81), [`BoundaryCoordinator.Snapshot`](go/streaming/coordinator.go#L103)):** Two pure, transport-agnostic state machines for any local or network driver (see `Example_concurrentDriver` in `go/streaming/example_test.go`). [`NewSubdomainWorker`](go/streaming/worker.go#L32) owns one subdomain's edges, re-eliminates only that subdomain on variadic [`EdgeUpdate`](go/streaming/types.go#L36)s, and returns a compact [`SubdomainDelta`](go/streaming/types.go#L43) (`BoundaryContribution`). [`NewBoundaryCoordinator`](go/streaming/coordinator.go#L30) drops stale/duplicate sequence numbers (`C-19`), caches each subdomain's latest contribution, and recomputes exact $\mathbf{S} = \mathbf{A} \oplus \bigoplus_k \mathbf{V}_k$ ([`recomputeLiveBoundaryLocked`](go/streaming/coordinator.go#L112)) with zero cancellation drift (`C-16`–`C-19`).
- **Relational SQLite & Python Semiring Parity ([`SqliteSemiringReducer`](src/dgs/solvers/sql_semiring.py#L84), [`reduce_semiring_matrix`](src/dgs/solvers/semirings.py#L385), [`star_2x2`](src/dgs/solvers/semirings.py#L366)):** Execute localized `2×2` + `1×1` Kleene-star eliminations directly inside SQLite (`JOIN` $\otimes$ / `GROUP BY` $\oplus$) across all 6 scalar star-semirings over connection-isolated `TEMP` tables, sharing [`StarSemiring`](src/dgs/solvers/semirings.py#L39) guards and exact non-idempotent `star_2x2` with Python reference reductions and verified 9/9 against Go (`make integration-check`, `make sql-doc`, `make py-doc`).

## Repository Layout
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`–`0004_...`)
- `src/dgs/` — clean-room Python implementation (`db/`, `fixtures/`, `solvers/`, `measurements/`)
- `tests/unit/` & `tests/claims/` — TDD unit suite and Python falsifiable claim tests (`C-01`–`C-13`; Go claims `C-14`–`C-20` live under `go/`)
- `benchmarks/` — repeatable benchmark seeder & runner
- `sketches/` — frozen `v5` Python and Go prototype baselines
- `go/` — Go 1.27 in-memory state reducer, concurrent scatter-gather, and telemetry builders (`C-04`)
- `formal/` — Lean 4 + Mathlib compile-time formal algebraic proofs and exact `dgs-oracle` differential-test binary (Issue #35)
