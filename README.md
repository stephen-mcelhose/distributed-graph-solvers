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
```

## Domain Prose Read-Alouds (`go/`)

Every public entry point in `go/` is maintained as clickable, readable domain prose (kept in sync per [`AGENTS.md`](AGENTS.md)):

- **Sequential State Reduction ([`StateReducer.ReduceToCapturingStates`](go/internal/reducer/reducer.go#L52)):**
  Partition the [`SystemGraph`](go/internal/graph/types.go#L54) into retained [`CapturingStates`](go/internal/graph/types.go#L51) and eliminable [`InternalNodes`](go/internal/graph/types.go#L82) ([`partitionIntoCapturingAndInternalNodes`](go/internal/reducer/leaves.go#L76)), index all [`Edge`](go/internal/graph/types.go#L43) weights by domain [`NodeID`](go/internal/graph/types.go#L7) into a [`nodeKeyedWorkingMatrix`](go/internal/reducer/leaves.go#L17) so identities never shift ([`indexSystemGraphByNodeID`](go/internal/reducer/leaves.go#L115)), and if the [`OperatorFamily`](go/internal/graph/types.go#L15) is a Markov chain or DAG ([`isMarkovOrDirectedAcyclicGraph`](go/internal/reducer/leaves.go#L136)), shift $\mathbf{M} \to \mathbf{I} - \mathbf{M}$ into [**Fundamental Form**](docs/paper.md#8-architectural-glossary) ([`shiftToFundamentalForm`](go/internal/reducer/leaves.go#L143)). Iteratively eliminate all internal nodes ([`eliminateInternalNodes`](go/internal/reducer/leaves.go#L177)) in well-conditioned `2×2` pairs ([`eliminatePivotPair`](go/internal/reducer/leaves.go#L218), [`evaluatePivotPairConditioning`](go/internal/reducer/leaves.go#L376) under [`ConditioningPolicy`](go/internal/reducer/reducer.go#L15)) plus any odd `1×1` tail ([`eliminateScalarPivot`](go/internal/reducer/leaves.go#L321)), project surviving couplings onto the exact caller-specified [`CapturingStates`](go/internal/graph/types.go#L51) order ([`projectOntoCapturingStates`](go/internal/reducer/leaves.go#L413)), and recover from Fundamental Form via $\mathbf{I} - \mathbf{S}$ ([`recoverFromFundamentalForm`](go/internal/reducer/leaves.go#L161)) to emit a [`BoundaryOperator`](go/internal/graph/types.go#L64).
- **Parallel Subdomain Scatter-Gather ([`StateReducer.ReduceAcrossSubdomains`](go/internal/reducer/reducer.go#L94)):**
  First audit [`SubdomainID`](go/internal/graph/types.go#L11) boundaries for any [`BackdoorEdge`](go/internal/graph/types.go#L74) bypassing [`CapturingStates`](go/internal/graph/types.go#L51) ([`auditSubdomainBoundaries`](go/internal/reducer/leaves.go#L428)) and abort on any leak. Split the [`SystemGraph`](go/internal/graph/types.go#L54) into isolated [`subdomainJob`](go/internal/reducer/leaves.go#L29)s ([`splitIntoIndependentSubdomains`](go/internal/reducer/leaves.go#L468), shifting into Fundamental Form for Markov/DAG families), run all subdomain eliminations concurrently ([`scatterSubdomainEliminations`](go/internal/reducer/leaves.go#L581)) to produce [`subdomainUpdate`](go/internal/reducer/leaves.go#L37)s, gather local Schur updates onto the shared [`CapturingStates`](go/internal/graph/types.go#L51) block ([`gatherSubdomainUpdates`](go/internal/reducer/leaves.go#L626)), and recover from Fundamental Form when applicable ([`recoverFromFundamentalForm`](go/internal/reducer/leaves.go#L161)).
- **Survival Conditioning ([`ConditionOnBoundarySurvival`](go/internal/reducer/reducer.go#L130)):**
  Verify the [`BoundaryOperator`](go/internal/graph/types.go#L64) belongs to [`OperatorFamilyMarkovTransition`](go/internal/graph/types.go#L24), then divide each non-zero boundary row by its row sum ([`normalizeNonZeroBoundaryRows`](go/internal/reducer/leaves.go#L678)) to condition on survival to [`CapturingStates`](go/internal/graph/types.go#L51).
- **Telemetry Measurement & Hygiene ([`BuildMarkovTransitionGraph`](go/internal/measurement/builder.go#L52), [`DiagnoseMetricWindow`](go/internal/measurement/builder.go#L77)):**
  Validate [`WindowSpec`](go/internal/measurement/builder.go#L30) ([`validateWindowSpec`](go/internal/measurement/leaves.go#L23)), tally directed [`TransitionEvent`](go/internal/measurement/builder.go#L12) weights into a [`transitionTally`](go/internal/measurement/leaves.go#L18) ([`accumulateDirectedTransitionCounts`](go/internal/measurement/leaves.go#L33)), and normalize counts into row-stochastic [`Edge`](go/internal/graph/types.go#L43) probabilities ([`normalizeCountsIntoProbabilities`](go/internal/measurement/leaves.go#L59)). Separately, inspect [`NodeMetricEvent`](go/internal/measurement/builder.go#L21) windows under [`StorageMode`](go/internal/graph/types.go#L33) ([`inspectMetricWindowHygiene`](go/internal/measurement/leaves.go#L82)) to emit a [`HygieneReport`](go/internal/measurement/builder.go#L39) checking timestamp completeness, Ridge shrinkage needs, and `sqlite_in_db` vs. `hybrid_local_lapack` engine selection ([`recommendSolverEngine`](go/internal/measurement/leaves.go#L132)).

## Repository Layout
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`)
- `src/dgs/` — clean-room Python implementation (`db/`, `fixtures/`, `solvers/`, `measurements/`)
- `tests/unit/` & `tests/claims/` — TDD unit suite and falsifiable claim tests (`C-01`–`C-11`)
- `benchmarks/` — repeatable benchmark seeder & runner
- `sketches/` — frozen `v5` Python and Go prototype baselines
- `go/` — reserved for Go port (`C-04`)
