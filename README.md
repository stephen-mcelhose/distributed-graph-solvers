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

Every public entry point in `go/` is maintained as readable domain prose (kept in sync per `AGENTS.md`):

- **Sequential State Reduction (`StateReducer.ReduceToCapturingStates` — `go/internal/reducer/reducer.go`):**
  Partition the `SystemGraph` into retained `CapturingStates` and eliminable `InternalNodes` (`partitionIntoCapturingAndInternalNodes`), index all edges by domain `NodeID` so identities never shift (`indexSystemGraphByNodeID`), and if the graph is a Markov chain or DAG (`isMarkovOrDirectedAcyclicGraph`), shift $\mathbf{M} \to \mathbf{I} - \mathbf{M}$ into **Fundamental Form** (`shiftToFundamentalForm`). Iteratively eliminate all internal nodes in well-conditioned `2×2` pairs (`eliminatePivotPair`, `evaluatePivotPairConditioning`) plus any odd `1×1` tail (`eliminateScalarPivot`), project surviving couplings onto the exact caller-specified `CapturingStates` order (`projectOntoCapturingStates`), and recover from Fundamental Form via $\mathbf{I} - \mathbf{S}$ (`recoverFromFundamentalForm`).
- **Parallel Subdomain Scatter-Gather (`StateReducer.ReduceAcrossSubdomains` — `go/internal/reducer/reducer.go`):**
  First audit subdomain boundaries for any `BackdoorEdge` bypassing `CapturingStates` (`auditSubdomainBoundaries`) and abort on any leak. Split the graph into isolated subdomain jobs (`splitIntoIndependentSubdomains`, shifting into Fundamental Form for Markov/DAG families), run all subdomain eliminations concurrently (`scatterSubdomainEliminations`), gather local Schur updates onto the shared `CapturingStates` block (`gatherSubdomainUpdates`), and recover from Fundamental Form when applicable (`recoverFromFundamentalForm`).
- **Survival Conditioning (`ConditionOnBoundarySurvival` — `go/internal/reducer/reducer.go`):**
  Verify the `BoundaryOperator` belongs to `OperatorFamilyMarkovTransition`, then divide each non-zero boundary row by its row sum (`normalizeNonZeroBoundaryRows`) to condition on survival to `CapturingStates`.
- **Telemetry Measurement & Hygiene (`BuildMarkovTransitionGraph`, `DiagnoseMetricWindow` — `go/internal/measurement/builder.go`):**
  Validate `WindowSpec` (`validateWindowSpec`), tally directed `TransitionEvent` weights per edge and source node (`accumulateDirectedTransitionCounts`), and normalize counts into row-stochastic probabilities (`normalizeCountsIntoProbabilities`). Separately, inspect `NodeMetricEvent` windows (`inspectMetricWindowHygiene`) for timestamp completeness, Ridge shrinkage needs, and `sqlite_in_db` vs. `hybrid_local_lapack` engine selection.

## Repository Layout
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`)
- `src/dgs/` — clean-room Python implementation (`db/`, `fixtures/`, `solvers/`, `measurements/`)
- `tests/unit/` & `tests/claims/` — TDD unit suite and falsifiable claim tests (`C-01`–`C-11`)
- `benchmarks/` — repeatable benchmark seeder & runner
- `sketches/` — frozen `v5` Python and Go prototype baselines
- `go/` — reserved for Go port (`C-04`)
