---
name: formal-verification
description: Maintain and extend the Lean 4 formal algebraic proofs (`formal/DGS/`), exact differential oracle (`dgs-oracle`), and math-toolbox governance whenever adding or modifying semirings, elimination kernels, or algebraic identities.
---

# Formal Verification Governance Skill (`formal/`)

Use this skill whenever you add or modify:
- a `Semiring[T]` in `go/semiring/` or `src/dgs/solvers/semirings.py`,
- an elimination, scatter-gather, or hierarchical lifting kernel in `go/reducer/`,
- a graph Laplacian / Markov / sojourn transform in `go/graph/` or `go/measurement/`, or
- a new math trick `T-XX` in `docs/math-toolbox.md`.

## Mandatory Procedure

1. **Decide Proof vs. Exemption:**
   - **Algebraic law / identity / invariance** (e.g., new semiring laws, new elimination rewrite, new composition property): **MUST** add a named theorem in `formal/DGS/*.lean` with **zero `sorry`s**.
   - **Purely IEEE-754 numeric / SQL / I/O technique** (e.g., `log1p`/`expm1`, SQL `COALESCE`, OTLP clock clamping): document an explicit `numeric-only` / `sql-only` / `io-only` exemption in `scripts/check_formal_sync.py`.
2. **Programmer-Friendly Naming Standard:**
   - Functions mirror Go/Python verbs (`reduceToCapturingStates`, `eliminateTwoNodes`, `shiftToFundamentalForm`).
   - Theorems state the behavioral contract in plain English `snake_case` (`scatter_gather_equals_monolithic_when_separated`, `kron_reduction_preserves_zero_row_sums`).
   - Every module header cites the exact Go/Python/SQL files and `docs/math-toolbox.md` tricks it certifies.
3. **Update the Sync Registry & Oracle:**
   - Register every new `T-XX` in `TRICK_TO_THEOREMS` inside `scripts/check_formal_sync.py`.
   - If you added a new scalar semiring supported by exact rationals/booleans, add a case to `formal/DGS/Oracle.lean` and a differential `rapid` subtest in `go/reducer/lean_oracle_test.go`.
4. **Verify End-to-End:**
   - Run `make verify-formal` (executes `lake -d formal build`, `scripts/check_formal_sync.py`, and `go test -v -run TestLeanOracle ./reducer`).
   - Confirm **0 `sorry`s** and **0 differential parity mismatches**.
