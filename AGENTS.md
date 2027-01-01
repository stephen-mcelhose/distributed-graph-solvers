# Repository Process & Agent Guide

## Core Goal
Unify discrete algebraic graph elimination and continuous telemetry optimization via localized **2×2 Schur-complement / Kleene-star block eliminations** ($\mathbf{S} = \mathbf{A} \oplus (\mathbf{B} \otimes \mathbf{D}^* \otimes \mathbf{C})$) over generic star-semirings (`Semiring[T]`).

- **Reference & empirical baseline:** Validate claims from the ground up—Python (`src/dgs/`, SQLite `JOIN` ⊗ / `GROUP BY` ⊕) and Go (`go/semiring/`, `go/reducer/`)—using **Hybrid Ground-Up TDD + Falsifiable Claims** (`docs/falsifiable-claims.md`).
- **Architectural pillars:**
  1. **Generic elimination engine (`Star2x2` + `workingMatrix[T]`):** One in-place solver engine across domain semirings (`TropicalMinPlus`, `TropicalMaxPlus`, `Bottleneck`, `LinearField`, `SumProduct`, `MaxProduct`, `Expectation`, `Log`, `Boolean`, `Divisibility`, `DualDivisibility`, `Regexp`, `Provenance`, `Product`, `Lexicographic`, `Dual`, `VectorDual4`, `SecondOrderExpectation`).
  2. **Capturing States ($X$):** Pre-designated boundary nodes (target $\le 12$) that separate subdomains, contain fill-in, and define the shared boundary-reduction interface. Solvers that do not naturally fit boundary elimination may define their own interfaces.
  3. **Parallel scatter-gather:** Eliminate disjoint internal subdomains ($Y_1, \dots, Y_K$) with zero inter-worker communication during scatter, then gather boundary updates onto $X$.
  4. **Telemetry-to-detector loops:** Dynamic decoders (e.g., Viterbi/HMM, RLS) operate over streaming telemetry to drive calibration updates.

## Repo Layout & Frozen Baselines
- `docs/paper.md` — research baseline; update only when empirical results justify revising claims.
- `docs/adversarial-review.md` — initial adversarial review of the paper and v5 sketches.
- `docs/falsifiable-claims.md` — executable claims (`C-01`–`C-20`); update `Status` only after running tests.
- `sketches/` — **frozen v5 prototypes** (do not modify). Keep untouched as reproducible baselines.
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`, `0002_...`). Never mutate applied migrations in place; add a new numbered file.
- `src/dgs/` — clean-room Python implementation built layer by layer.
- `tests/unit/` — unit tests for each layer; `tests/claims/` — Python claim-falsification tests (`C-01`–`C-13`; Go claims `C-14`–`C-20` live under `go/`).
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
4. **Build Order (Layers):**
   - **Layer 1:** `db/loader.py` + `fixtures/generators.py` (deterministic seeded data, sparse/dense persistence, node-order alignment)
   - **Layer 2:** `solvers/operators.py` (reference linear Schur, absorbing/DAG `(I - D)^-1`, post-processing division, scale-invariant conditioning)
   - **Layer 3:** `solvers/sql_schur.py` (sparse-safe 2×2 + 1×1 SQLite reducer with intermediate table cleanup)
   - **Layer 4:** `benchmarks/` (file-backed migrated DB via `make seed`, honest SQL vs. LAPACK comparison)
   - **Layer 5:** `measurements/builder.py` (telemetry stream → measurement matrix constructors)
   - **Layer 6:** Port verified design and tests to `go/`
5. **No Trust Without Evidence:** Neither paper claims nor review critiques are accepted by assertion—verify or falsify via `tests/claims/` and update `docs/falsifiable-claims.md`.

## Repeatable Data & Migrations
- All tests use the `migrated_db` fixture (`tests/conftest.py`) backed by `:memory:` SQLite.
- Local benchmark databases live under `data/` (gitignored) and are built via `make db-reset` / `make seed`.
- All random generators must take an explicit `seed` and use isolated `np.random.default_rng(seed)` (never global `np.random.seed`).

## Math-Looks-Like-Math Principle (Boundary Discipline)
- **Validate inputs once at the public boundary** (`NewStateReducer`, `ReduceToCapturingStates`, `ReduceAcrossSubdomains`, `DiagnoseMetricWindow`, `RecordReductionRun`): reject invalid enums, empty slices, nil handles, and non-finite (`NaN`/`Inf`) inputs on entry — never repeat defensive input guards inside inner math loops.
- **Express numerical invariants as mathematical inequalities, not defensive boilerplate:** use IEEE-754 comparison rules (`https://go.dev/ref/spec#Comparison_operators`, where ordering comparisons with `NaN` always return `false`) so single inequalities like `!(kappaF <= max)` and `!(relativePivot >= ratio)` replace `math.IsNaN`/`math.IsInf` ladders.
- **Keep inner math leaves pure algebra:** zero SQL, zero I/O, and zero enum/nil/formatting clutter inside elimination and transform kernels (`shiftToFundamentalForm`, `eliminatePivotPairInPlace`, `eliminateScalarPivotInPlace`, `recoverFromFundamentalForm`).

## Quality Gates & Git Hygiene
- **Issue filing & templates (`.github/ISSUE_TEMPLATE/`):** Whenever filing a GitHub issue, follow the matching template (`feature_math_or_solver.md`, `feature_engineering_or_docs.md`, `experiment_or_spike.md`, or `bug_numerical_or_algebraic.md`). Always include verified primary web links (never guess URLs), known hazards/traps, and issue-specific acceptance criteria, and pass issue/comment bodies via `--body-file` so shell expansion never mangles LaTeX or backticks.
- **Test naming & coverage:** Reserve RFC 2119 keywords (`MUST`, `MUST NOT`, `SHOULD`) strictly for specable contract behaviors and general invariants (e.g., algebraic laws in property tests). Test cases should be exhaustive over specable behaviors; `rapid` property tests should be exhaustive over invariants. Use plain descriptive names with no RFC 2119 keyword for concrete examples, regression checks, and internal helper cross-checks.
- **Programmer-friendly domain naming & optional capability interfaces:** Never leak single-letter math-paper struct fields (`P`, `V`, `FullV`, `DeltaV`) or single-letter `s` semiring variables into public Go/Python APIs or examples — use self-documenting domain names (`Probability`, `WeightedValue`, `BoundaryContribution`, `ContributionDelta`), objective-based names in callers/examples (`shortestPath`, `minLatency`), and `rig` (defined in `docs/paper.md` §8 Glossary) for generic `Semiring[T]` parameters/fields. Keep `Semiring[T]` minimal (5 methods) and detect optional algebraic capabilities (`SubtractiveSemiring[T]`, `Dioid[T]`, `ConwaySemiring[T]`) once at the public boundary via type assertion rather than creating combinatorial `*WithSubtractiveSemiring` entry points (see `.agents/planning/semiring-taxonomy.md`).
- **Minimal, pure boundaries (no pre-emptive bloat):** Keep core solver and streaming packages as minimal, pure, transport-agnostic state machines driven by callers (avoid pre-emptive config structs, embedded transport layers, or speculative optimizations until empirically justified; file dedicated issues for deferred optimizations).
- Run `make check` (`ruff check`, `ruff format --check`, `prose-check`, `formal-sync`, `pytest`, `go-check`, `integration-check`) before every commit.
- Never commit directly on `main` for new feature/layer work — create an isolated branch/worktree (`feat/<layer>` or `exp/<slug>` for unproven hypotheses) and merge via PR/review. Prefer `gh stack` commands (`gh stack link`, `gh stack rebase`, `gh stack push`) over manual `git rebase` and `git push --force-with-lease` when maintaining stacked PRs.

## Standard Definition of Done (Mandatory for Every Feature / Layer PR)
Every feature, semiring, solver, or layer PR **MUST** satisfy all applicable items before it is considered complete:
1. **Top-Down Domain Prose Read-Aloud:** Read every new/changed public orchestrator aloud top-to-bottom and sync clickable `#L` anchors in `README.md` (`python3 scripts/check_read_alouds.py` passing).
2. **RFC 2119 Behavior & `rapid` Invariant Tests:** Exhaustive RFC 2119 (`MUST`/`MUST NOT`/`SHOULD`) tests for specable contract behaviors and `rapid` property tests for algebraic/system invariants (`make go-check` passing under `-race`).
3. **Falsifiable Claims (`docs/falsifiable-claims.md`) & Math Tricks (`docs/math-toolbox.md`):** Whenever introducing a new empirical/performance claim or numerical/algebraic technique, record it with a concrete falsification criterion and a **verifiable primary web link**, and update `Status` only after running tests.
4. **Lean 4 Formal Verification (`formal/DGS/` & `scripts/check_formal_sync.py`):** Whenever adding or modifying a semiring, elimination/composition identity, or math trick `T-XX`, add the corresponding Lean 4 theorem (0 `sorry`s, 0 soundness escapes) or explicit `numeric-only`/`sql-only`/`io-only` exemption in `scripts/check_formal_sync.py`, and pass `make verify-formal` (see `.agents/skills/formal-verification/SKILL.md`).
5. **Audience-Calibrated Docs & Runnable Specs:** Lead with plain operational language (formal math in parentheses/glossary/theory bridges); update `go/semiring/README.md` or domain READMEs when adding user-facing capabilities.
6. **Independent Dual-Persona Review (Exit Criterion):** After implementation and automated gates (`make check`, `make verify-formal`) pass, run independent **Applied Mathematician Reviewer** (math, invariants, Lean proofs, numerical hazards) and **Go Developer Reviewer** (Go standards, boundary discipline, RFC 2119/`rapid` test quality) subagents with clean context (`.agents/skills/pr-review/SKILL.md`), and resolve all P0/P1 findings before considering the issue complete.

## Citation, License & IP Hygiene
This repository is licensed under **MIT** (`LICENSE`). Every citation, example, and dependency added to this repository **MUST** obey these rules:
1. **Clean-room math & algorithms only ([17 U.S.C. § 102(b)](https://www.law.cornell.edu/uscode/text/17/102), [Copyright Office Circular 33](https://www.copyright.gov/circs/circ33.pdf)):** Mathematical identities, algorithms, and ideas from research papers are not copyrightable — implement them clean-room in original code and original prose, and cite the primary work.
2. **Never copy copyrighted prose, figures, or reference code:** Do not paste verbatim text, tables, figures, or source code from papers, books, or CC-BY-SA sites (e.g., Wikipedia) without an explicit MIT-compatible license.
3. **Prefer canonical DOIs & official OA venues:** Always link canonical `https://doi.org/...` handles or official open-access venues (`arxiv.org`, `aclanthology.org`, `cran.r-project.org`). Never link unofficial personal/author-hosted PDF mirrors of publisher-copyrighted papers when a canonical DOI exists. Hyperlinking to Wikipedia does not trigger CC-BY-SA ShareAlike, provided surrounding prose is original.
4. **No academic-only / non-commercial datasets bundled in-repo:** Do not copy or redistribute dataset files whose terms restrict commercial use (e.g., SNDlib data files). Prefer public historical facts (uncopyrightable under [*Feist v. Rural*](https://supreme.justia.com/cases/federal/us/499/340/)), primary-literature mathematical toy models (e.g., Durbin et al. 1998), or original synthetic fixtures.
5. **Check dependency licenses before adding modules:** Runtime dependencies must be MIT-compatible permissive licenses (MIT, BSD, Apache-2.0, ISC, Public Domain); flag any copyleft (`GPL`/`LGPL`/`MPL`) dependency explicitly (e.g., `pgregory.net/rapid` MPL-2.0 is strictly test-only).

## GitHub Repository & Community Health Standards
All public repository hygiene rules defer to official primary documentation (never invent ad-hoc standards):
1. **README Storefront & Badges:** Lead `README.md` with a concise operational pitch, quickstart, and live status badges (GitHub Actions workflow badge + `pkg.go.dev` Go Reference badge + License badge) per [GitHub Docs: About READMEs](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes), [GitHub Docs: Adding a workflow status badge](https://docs.github.com/en/actions/monitoring-and-troubleshooting-workflows/monitoring-workflows/adding-a-workflow-status-badge), and [Go Reference Badge (`pkg.go.dev`)](https://pkg.go.dev/badge/).
2. **Community Health Files:** Maintain `README.md`, `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `.github/ISSUE_TEMPLATE/`, and `.github/pull_request_template.md` per [GitHub Docs: About community profiles for public repositories](https://docs.github.com/en/communities/setting-up-your-project-for-healthy-contributions/about-community-profiles-for-public-repositories) and [GitHub Docs: Adding a security policy to your repository](https://docs.github.com/en/code-security/getting-started/adding-a-security-policy-to-your-repository).
3. **Repository Metadata:** Keep the GitHub "About" description and repository topics aligned with the current scope of the repo.
