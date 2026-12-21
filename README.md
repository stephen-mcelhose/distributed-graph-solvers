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

## Repository Layout
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`)
- `src/dgs/` — clean-room Python implementation (`db/`, `fixtures/`, `solvers/`, `measurements/`)
- `tests/unit/` & `tests/claims/` — TDD unit suite and falsifiable claim tests (`C-01`–`C-11`)
- `benchmarks/` — repeatable benchmark seeder & runner
- `sketches/` — frozen `v5` Python and Go prototype baselines
- `go/` — reserved for Go port (`C-04`)
