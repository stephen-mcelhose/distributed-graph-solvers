# Repository Process & Agent Guide

## Core Goal
Implement and empirically validate **Schur-complement state reduction** (`docs/paper.md`) from the ground up—first in Python (`src/dgs/`), then in Go (`go/`)—using **Hybrid Ground-Up TDD + Falsifiable Claims** (`docs/falsifiable-claims.md`).

## Repo Layout & Frozen Baselines
- `docs/paper.md` — research baseline; update only when empirical results justify revising claims.
- `docs/adversarial-review.md` — initial adversarial review of the paper and v5 sketches.
- `docs/falsifiable-claims.md` — executable claims (`C-01`–`C-11`); update `Status` only after running tests.
- `sketches/` — **frozen v5 prototypes** (do not modify). Keep untouched as reproducible baselines.
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`). Never mutate applied migrations in place; add a new numbered file.
- `src/dgs/` — clean-room Python implementation built layer by layer.
- `tests/unit/` — unit tests for each layer; `tests/claims/` — claim-falsification tests mapped 1:1 to `C-01`–`C-11`.
- `benchmarks/` — repeatable, seeded benchmarks (must include full I/O and LAPACK baselines; no synthetic timing formulas).

## Development Protocol (Type-First + Bottom-Up TDD)
1. **Type-First & Stub-First:** Define domain types (`src/dgs/types.py`) and `Protocol`/stub interfaces (`NotImplementedError`) before implementing logic.
2. **Red → Green → Refactor:** Write failing unit and claim tests first (`make test`), implement the minimal clean code to pass, then run `make check`.
3. **Build Order (Layers):**
   - **Layer 1:** `db/loader.py` + `fixtures/generators.py` (deterministic seeded data, sparse/dense persistence, node-order alignment)
   - **Layer 2:** `solvers/operators.py` (reference linear Schur, absorbing/DAG `(I - D)^-1`, post-processing division, scale-invariant conditioning)
   - **Layer 3:** `solvers/sql_schur.py` (sparse-safe 2×2 + 1×1 SQLite reducer with intermediate table cleanup)
   - **Layer 4:** `benchmarks/` (file-backed migrated DB via `make seed`, honest SQL vs. LAPACK comparison)
   - **Layer 5:** `measurements/builder.py` (telemetry stream → measurement matrix constructors)
   - **Layer 6:** Port verified design and tests to `go/`
4. **No Trust Without Evidence:** Neither paper claims nor review critiques are accepted by assertion—verify or falsify via `tests/claims/` and update `docs/falsifiable-claims.md`.

## Repeatable Data & Migrations
- All tests use the `migrated_db` fixture (`tests/conftest.py`) backed by `:memory:` SQLite.
- Local benchmark databases live under `data/` (gitignored) and are built via `make db-reset` / `make seed`.
- All random generators must take an explicit `seed` and use isolated `np.random.default_rng(seed)` (never global `np.random.seed`).

## Quality Gates & Git Hygiene
- Run `make check` (`ruff check`, `ruff format --check`, `pytest`) before every commit.
- Never commit directly on `main` for new feature/layer work — create an isolated branch/worktree (`feat/<layer>` or `exp/<slug>` for unproven hypotheses) and merge via PR/review.
