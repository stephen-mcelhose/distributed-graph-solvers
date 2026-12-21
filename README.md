# Distributed Graph Solvers

Algebraic **state reduction** over operational graphs (microservice meshes, agentic workflows, electrical microgrids, Gaussian graphical models & Markov networks, and telemetry-monitored control front ends) using **block Schur complements**, relational SQL, and empirically validated telemetry-to-measurement pipelines.

## Key Documents
- **[Core Paper](docs/paper.md)** — Mathematical foundation (Equilibrium/Precision vs. Markov/DAG operator families), sparse-safe SQL solver, modeling constraints, real benchmarks, and risks.
- **[Adversarial Review](docs/adversarial-review.md)** — Initial adversarial critique of the paper and frozen `v5` prototype sketches.
- **[Falsifiable Claims Matrix](docs/falsifiable-claims.md)** — Executable claim tests (`C-01`–`C-11`) verifying/falsifying every critique.
- **[Math Toolbox](docs/math-toolbox.md)** — Reserve numerical & algebraic techniques (`T-01`–`T-08`) with primary literature links.
- **[Experiment Log](docs/experiment-log.md)** — Persistent record of Layers 1–5 empirical findings and measured benchmarks.

## Quickstart

Requires Python 3.12+ and [`uv`](https://docs.astral.sh/uv/).

```bash
make sync      # install dependencies via uv
make check     # ruff lint + format check + pytest (unit & falsifiable claim suites)
make db-reset  # create fresh migrated SQLite DB at data/dgs.db
make seed      # populate deterministic dense, sparse, and Markov benchmark datasets
make bench     # run SQLite (WAL) vs. LAPACK benchmarks with full I/O
make go-bench  # run pure-Go StateReducer benchmarks against data/dgs.db
```

## Domain Prose Read-Alouds (`go/`)

Every public entry point in `go/` is maintained as clickable, readable domain prose (kept in sync per [`AGENTS.md`](AGENTS.md)):

### Sequential State Reduction ([`StateReducer.ReduceToCapturingStates`](go/reducer/reducer.go#L69))
1. Validate that [`OperatorFamily`](go/graph/types.go#L13) is declared ([`validateOperatorFamily`](go/reducer/leaves.go#L135)) and every [`Edge`](go/graph/types.go#L58) weight is finite ([`validateFiniteEdges`](go/reducer/leaves.go#L142)).
2. Partition the [`SystemGraph`](go/graph/types.go#L69) into retained [`CapturingStates`](go/graph/types.go#L66) and eliminable internal nodes ([`partitionIntoCapturingAndInternalNodes`](go/reducer/leaves.go#L65)), then lay out edges into a contiguous [`flatWorkingMatrix`](go/reducer/leaves.go#L21) with `CapturingStates` pinned at `0..M-1` so identities never shift ([`indexSystemGraphByNodeID`](go/reducer/leaves.go#L104)).
3. For Markov chains and DAGs ([`isMarkovOrDirectedAcyclicGraph`](go/reducer/leaves.go#L154)), shift in-place into [**Fundamental Form**](docs/paper.md#8-architectural-glossary) ($\mathbf{I} - \mathbf{M}$, turning transition probabilities into an invertible system; [`shiftToFundamentalForm`](go/reducer/leaves.go#L161)).
4. Iteratively eliminate internal nodes in-place from the tail ([`eliminateInternalNodes`](go/reducer/leaves.go#L189)) in `2×2` pairs ([`eliminatePivotPairInPlace`](go/reducer/leaves.go#L221), guarded against near-singular division by [`evaluatePivotPairConditioning`](go/reducer/leaves.go#L302) under [`ConditioningPolicy`](go/reducer/reducer.go#L13)) plus any odd `1×1` tail ([`eliminateScalarPivotInPlace`](go/reducer/leaves.go#L263)).
5. Project surviving couplings onto the exact caller-specified [`CapturingStates`](go/graph/types.go#L66) order ([`projectOntoCapturingStates`](go/reducer/leaves.go#L341)), recover from Fundamental Form when shifted ([`recoverFromFundamentalForm`](go/reducer/leaves.go#L173)), and return a [`BoundaryOperator`](go/graph/types.go#L79) with [`NodeID`](go/graph/types.go#L5) lookup via [`BoundaryOperator.At`](go/graph/types.go#L89).

### Parallel Subdomain Scatter-Gather ([`StateReducer.ReduceAcrossSubdomains`](go/reducer/reducer.go#L118))
1. Validate [`OperatorFamily`](go/graph/types.go#L13) and finite [`Edge`](go/graph/types.go#L58) weights, then audit [`SubdomainID`](go/graph/types.go#L9) boundaries ([`AuditSubdomainBoundaries`](go/reducer/reducer.go#L63) → [`auditSubdomainBoundaries`](go/reducer/leaves.go#L354)) and fail fast with [`BackdoorEdgesError`](go/reducer/reducer.go#L50) containing every leaking [`BackdoorEdge`](go/graph/types.go#L107).
2. Split into isolated [`subdomainJob`](go/reducer/leaves.go#L35)s ([`splitIntoIndependentSubdomains`](go/reducer/leaves.go#L394)), run bounded concurrent eliminations with fail-fast cancellation ([`scatterSubdomainEliminations`](go/reducer/leaves.go#L518)) producing [`subdomainUpdate`](go/reducer/leaves.go#L43)s, gather updates onto [`CapturingStates`](go/graph/types.go#L66) ([`gatherSubdomainUpdates`](go/reducer/leaves.go#L559)), and recover from Fundamental Form when shifted ([`recoverFromFundamentalForm`](go/reducer/leaves.go#L173)).

### Survival Conditioning & Telemetry Builders
- **Survival Conditioning ([`ConditionOnBoundarySurvival`](go/reducer/reducer.go#L158)):** Verify [`OperatorFamilyMarkovTransition`](go/graph/types.go#L22), then normalize non-zero boundary rows to sum to `1.0` ([`normalizeNonZeroBoundaryRows`](go/reducer/leaves.go#L611)).
- **Telemetry Measurement & Hygiene ([`BuildMarkovTransitionGraph`](go/measurement/builder.go#L67), [`DiagnoseMetricWindow`](go/measurement/builder.go#L92)):** Validate [`WindowSpec`](go/measurement/builder.go#L30) ([`validateWindowSpec`](go/measurement/leaves.go#L24)), tally finite non-negative [`TransitionEvent`](go/measurement/builder.go#L12) weights into a [`transitionTally`](go/measurement/leaves.go#L19) ([`accumulateDirectedTransitionCounts`](go/measurement/leaves.go#L34)), and normalize counts into probabilities ([`normalizeCountsIntoProbabilities`](go/measurement/leaves.go#L63)). Separately, inspect [`NodeMetricEvent`](go/measurement/builder.go#L21) windows under [`StorageMode`](go/graph/types.go#L43) ([`inspectMetricWindowHygiene`](go/measurement/leaves.go#L91)) to emit a [`HygieneReport`](go/measurement/builder.go#L54) and typed [`SolverEngine`](go/measurement/builder.go#L39) recommendation ([`recommendSolverEngine`](go/measurement/leaves.go#L163)).

## Repository Layout
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`)
- `src/dgs/` — clean-room Python implementation (`db/`, `fixtures/`, `solvers/`, `measurements/`)
- `tests/unit/` & `tests/claims/` — TDD unit suite and falsifiable claim tests (`C-01`–`C-11`)
- `benchmarks/` — repeatable benchmark seeder & runner
- `sketches/` — frozen `v5` Python and Go prototype baselines
- `go/` — Go 1.27 in-memory state reducer, concurrent scatter-gather, and telemetry builders (`C-04`)
