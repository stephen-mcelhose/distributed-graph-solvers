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

### Sequential State Reduction ([`StateReducer.ReduceToCapturingStates`](go/internal/reducer/reducer.go#L71))
1. Validate that [`OperatorFamily`](go/internal/graph/types.go#L15) is declared ([`validateOperatorFamily`](go/internal/reducer/leaves.go#L130)) and every [`Edge`](go/internal/graph/types.go#L43) weight is finite ([`validateFiniteEdges`](go/internal/reducer/leaves.go#L141)).
2. Partition the [`SystemGraph`](go/internal/graph/types.go#L54) into retained [`CapturingStates`](go/internal/graph/types.go#L51) and eliminable [`InternalNodes`](go/internal/graph/types.go#L102) ([`partitionIntoCapturingAndInternalNodes`](go/internal/reducer/leaves.go#L60)), then lay out edges into a contiguous [`flatWorkingMatrix`](go/internal/reducer/leaves.go#L21) with `CapturingStates` pinned at `0..M-1` so identities never shift ([`indexSystemGraphByNodeID`](go/internal/reducer/leaves.go#L99)).
3. For Markov chains and DAGs ([`isMarkovOrDirectedAcyclicGraph`](go/internal/reducer/leaves.go#L153)), shift in-place into [**Fundamental Form**](docs/paper.md#8-architectural-glossary) ($\mathbf{I} - \mathbf{M}$, turning transition probabilities into an invertible system; [`shiftToFundamentalForm`](go/internal/reducer/leaves.go#L160)).
4. Iteratively eliminate internal nodes in-place from the tail ([`eliminateInternalNodes`](go/internal/reducer/leaves.go#L188)) in `2×2` pairs ([`eliminatePivotPairInPlace`](go/internal/reducer/leaves.go#L220), guarded against near-singular division by [`evaluatePivotPairConditioning`](go/internal/reducer/leaves.go#L298) under [`ConditioningPolicy`](go/internal/reducer/reducer.go#L15)) plus any odd `1×1` tail ([`eliminateScalarPivotInPlace`](go/internal/reducer/leaves.go#L262)).
5. Project surviving couplings onto the exact caller-specified [`CapturingStates`](go/internal/graph/types.go#L51) order ([`projectOntoCapturingStates`](go/internal/reducer/leaves.go#L337)), recover from Fundamental Form when shifted ([`recoverFromFundamentalForm`](go/internal/reducer/leaves.go#L172)), and return a [`BoundaryOperator`](go/internal/graph/types.go#L64) with [`NodeID`](go/internal/graph/types.go#L7) lookup via [`BoundaryOperator.At`](go/internal/graph/types.go#L74).

### Parallel Subdomain Scatter-Gather ([`StateReducer.ReduceAcrossSubdomains`](go/internal/reducer/reducer.go#L120))
1. Validate [`OperatorFamily`](go/internal/graph/types.go#L15) and finite [`Edge`](go/internal/graph/types.go#L43) weights, then audit [`SubdomainID`](go/internal/graph/types.go#L11) boundaries ([`AuditSubdomainBoundaries`](go/internal/reducer/reducer.go#L65) → [`auditSubdomainBoundaries`](go/internal/reducer/leaves.go#L350)) and fail fast with [`BackdoorEdgesError`](go/internal/reducer/reducer.go#L52) containing every leaking [`BackdoorEdge`](go/internal/graph/types.go#L92).
2. Split into isolated [`subdomainJob`](go/internal/reducer/leaves.go#L35)s ([`splitIntoIndependentSubdomains`](go/internal/reducer/leaves.go#L390)), run bounded concurrent eliminations with fail-fast cancellation ([`scatterSubdomainEliminations`](go/internal/reducer/leaves.go#L514)) producing [`subdomainUpdate`](go/internal/reducer/leaves.go#L43)s, gather updates onto [`CapturingStates`](go/internal/graph/types.go#L51) ([`gatherSubdomainUpdates`](go/internal/reducer/leaves.go#L555)), and recover from Fundamental Form when shifted ([`recoverFromFundamentalForm`](go/internal/reducer/leaves.go#L172)).

### Survival Conditioning & Telemetry Builders
- **Survival Conditioning ([`ConditionOnBoundarySurvival`](go/internal/reducer/reducer.go#L160)):** Verify [`OperatorFamilyMarkovTransition`](go/internal/graph/types.go#L24), then normalize non-zero boundary rows to sum to `1.0` ([`normalizeNonZeroBoundaryRows`](go/internal/reducer/leaves.go#L607)).
- **Telemetry Measurement & Hygiene ([`BuildMarkovTransitionGraph`](go/internal/measurement/builder.go#L55), [`DiagnoseMetricWindow`](go/internal/measurement/builder.go#L80)):** Validate [`WindowSpec`](go/internal/measurement/builder.go#L32) ([`validateWindowSpec`](go/internal/measurement/leaves.go#L24)), tally finite non-negative [`TransitionEvent`](go/internal/measurement/builder.go#L14) weights into a [`transitionTally`](go/internal/measurement/leaves.go#L19) ([`accumulateDirectedTransitionCounts`](go/internal/measurement/leaves.go#L34)), and normalize counts into probabilities ([`normalizeCountsIntoProbabilities`](go/internal/measurement/leaves.go#L63)). Separately, inspect [`NodeMetricEvent`](go/internal/measurement/builder.go#L23) windows under [`StorageMode`](go/internal/graph/types.go#L33) ([`inspectMetricWindowHygiene`](go/internal/measurement/leaves.go#L91)) to emit a [`HygieneReport`](go/internal/measurement/builder.go#L42) and solver engine recommendation ([`recommendSolverEngine`](go/internal/measurement/leaves.go#L163)).

## Repository Layout
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`)
- `src/dgs/` — clean-room Python implementation (`db/`, `fixtures/`, `solvers/`, `measurements/`)
- `tests/unit/` & `tests/claims/` — TDD unit suite and falsifiable claim tests (`C-01`–`C-11`)
- `benchmarks/` — repeatable benchmark seeder & runner
- `sketches/` — frozen `v5` Python and Go prototype baselines
- `go/` — Go 1.27 in-memory state reducer, concurrent scatter-gather, and telemetry builders (`C-04`)
