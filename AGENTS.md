# Repository Process & Agent Guide

## Core Goal
Unify discrete algebraic graph elimination and continuous telemetry optimization via localized **2×2 Schur-complement / Kleene-star block eliminations** ($\mathbf{S} = \mathbf{A} \oplus (\mathbf{B} \otimes \mathbf{D}^* \otimes \mathbf{C})$) over generic star-semirings (`Semiring[T]`).

- **Reference & empirical baseline:** Validate claims from the ground up—Python (`src/dgs/`, SQLite `JOIN` ⊗ / `GROUP BY` ⊕) and Go (`go/semiring/`, `go/reducer/`)—using **Hybrid Ground-Up TDD + Falsifiable Claims** (`docs/falsifiable-claims.md`).
- **Architectural pillars:**
  1. **Generic elimination engine (`Star2x2` + `workingMatrix[T]`):** One in-place solver engine across domain semirings (`TropicalMinPlus`, `TropicalMaxPlus`, `Bottleneck`, `LinearField`, `SumProduct`, `MaxProduct`, `Log`, `Boolean`, `Regexp`, `Provenance`, `Product`, `Lexicographic`).
  2. **Capturing States ($X$):** Pre-designated boundary nodes (target $\le 12$) that separate subdomains, contain fill-in, and define the shared boundary-reduction interface. Solvers that do not naturally fit boundary elimination may define their own interfaces.
  3. **Parallel scatter-gather:** Eliminate disjoint internal subdomains ($Y_1, \dots, Y_K$) with zero inter-worker communication during scatter, then gather boundary updates onto $X$.
  4. **Telemetry-to-detector loops:** Dynamic decoders (e.g., Viterbi/HMM, RLS) operate over streaming telemetry to drive calibration updates.

## Repo Layout & Frozen Baselines
- `docs/paper.md` — research baseline; update only when empirical results justify revising claims.
- `docs/adversarial-review.md` — initial adversarial review of the paper and v5 sketches.
- `docs/falsifiable-claims.md` — executable claims (`C-01`–`C-11`); update `Status` only after running tests.
- `sketches/` — **frozen v5 prototypes** (do not modify). Keep untouched as reproducible baselines.
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`). Never mutate applied migrations in place; add a new numbered file.
- `src/dgs/` — clean-room Python implementation built layer by layer.
- `tests/unit/` — unit tests for each layer; `tests/claims/` — claim-falsification tests mapped 1:1 to `C-01`–`C-11`.
- `benchmarks/` — repeatable, seeded benchmarks (must include full I/O and LAPACK baselines; no synthetic timing formulas).

## Audience Calibration (Documentation & Prose)
- **Primary audience:** Software, platform, and DevOps engineers new to algebraic graph state reduction (Dreyfus advanced-beginner calibration — **do not** assume staff/senior pattern recognition or PhD numerical linear algebra, and **never** name the skill level or Dreyfus model inside user-facing docs). Lead with concrete operational rules, explicit preconditions, and plain cause-and-effect; place formal math terms in parentheses/glossary.
- **Secondary audience:** Applied mathematicians / researchers auditing rigor — served by exact identities, primary DOIs, `docs/math-toolbox.md`, and `tests/claims/`.

## Development Protocol (Type-First + Bottom-Up TDD)
1. **Type-First & Stub-First:** Define domain types (`src/dgs/types.py`, `go/graph/types.go`) and `Protocol`/stub interfaces (`NotImplementedError` / `errUnimplemented`) before implementing logic.
2. **Domain Prose Read-Aloud Gate (Mandatory):**
   - Before writing any leaf implementation or unit tests for a new package/layer, read every public orchestrator aloud top-to-bottom down to its leaf calls as connected domain prose.
   - Whenever a step does not read naturally as domain prose, explicitly decide: **(1) rename/change the code**, or **(2) document the term in `docs/paper.md` §8 Glossary**.
   - **MUST** keep the **Domain Prose Read-Alouds** section in `README.md` up to date whenever public APIs, orchestrator steps, or domain terms change — linking **every** referenced type, function, and glossary concept directly to its file/line or glossary anchor.
3. **Red → Green → Refactor:** Write failing unit and claim tests first (`make test` / `go test ./...`), implement the minimal clean code to pass, then run `make check`.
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

## Math-Looks-Like-Math Principle (Boundary Discipline)
- **Validate inputs once at the public boundary** (`NewStateReducer`, `ReduceToCapturingStates`, `ReduceAcrossSubdomains`, `DiagnoseMetricWindow`, `RecordReductionRun`): reject invalid enums, empty slices, nil handles, and non-finite (`NaN`/`Inf`) inputs on entry — never repeat defensive input guards inside inner math loops.
- **Express numerical invariants as mathematical inequalities, not defensive boilerplate:** use IEEE-754 comparison rules (`https://go.dev/ref/spec#Comparison_operators`, where ordering comparisons with `NaN` always return `false`) so single inequalities like `!(kappaF <= max)` and `!(relativePivot >= ratio)` replace `math.IsNaN`/`math.IsInf` ladders.
- **Keep inner math leaves pure algebra:** zero SQL, zero I/O, and zero enum/nil/formatting clutter inside elimination and transform kernels (`shiftToFundamentalForm`, `eliminatePivotPairInPlace`, `eliminateScalarPivotInPlace`, `recoverFromFundamentalForm`).

## Quality Gates & Git Hygiene
- **Test naming & coverage:** Reserve RFC 2119 keywords (`MUST`, `MUST NOT`, `SHOULD`) strictly for specable contract behaviors and general invariants (e.g., algebraic laws in property tests). Test cases should be exhaustive over specable behaviors; `rapid` property tests should be exhaustive over invariants. Use plain descriptive names with no RFC 2119 keyword for concrete examples, regression checks, and internal helper cross-checks.
- Run `make check` (`ruff check`, `ruff format --check`, `pytest`) before every commit.
- Never commit directly on `main` for new feature/layer work — create an isolated branch/worktree (`feat/<layer>` or `exp/<slug>` for unproven hypotheses) and merge via PR/review.
