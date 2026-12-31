---
name: doc-review
description: Reusable three-persona documentation audit rubrics (Go Documentation Reviewer, Research & Citation Link Reviewer, and Operations Documentation Reviewer) for deep repo-wide documentation reviews and triage.
---

# Documentation Review Rubrics (`doc-review`)

Use this skill when auditing repository documentation before a release, milestone, or triage session. Launch **all three** reviewers in parallel as independent read-only subagents reporting strictly back to the orchestrator (no file edits during the audit), then compile and triage findings with the user.

---

## Severity Definitions (Shared Across All 3 Rubrics)
- **P0 (Broken / Misleading):** Dead/404 link, broken `make` target or CLI command in a quickstart/runbook, wrong DOI/paper citation, or missing/contradictory precondition/panic warning on a public API.
- **P1 (Missing Coverage / Standards Gap):** Undocumented Go package or exported identifier, non-standard Go doc comment (`// Foo ...` rule violated), broken internal `#L` anchor or `[Symbol]` doc link, uncited mathematical/empirical claim, or undocumented `Makefile` target / operational workflow.
- **P2 (Clarity / Ergonomics / Polish):** Missing `Example*` for a key public type, overly terse or math-jargon-heavy operational lead, minor formatting or cross-link improvements.

---

## Rubric 1: Go Documentation Reviewer (`go/**`)

**Reference Standard:** [Go Doc Comments](https://go.dev/doc/comment) + `AGENTS.md` audience calibration & naming rules.

### Audit Checklist
1. **Package Documentation (100% coverage):**
   - Every Go package under `go/` (including `go/semiring`, `go/reducer`, `go/graph`, `go/measurement`, `go/detector`, `go/streaming`, `go/adapter/...`, `go/domain/...`, `go/internal/...`) **MUST** have a package doc comment (`doc.go` or top of primary file) starting with `// Package <name> ...`.
   - Package comment explains *what the package does operationally*, key entry points, and any global preconditions.
2. **Exported Identifier Documentation (100% coverage):**
   - Every exported type, struct, interface, function, method, constant, and sentinel/typed error **MUST** have a doc comment.
   - Every doc comment **MUST** begin with the exact identifier name (`// TypeName ...`, `// FuncName ...`) per Go Doc Comments standard.
   - Exported struct fields that carry non-obvious invariants or units (e.g., `Probability`, `Weight`, `Base`, `CapturingStates`) should be documented.
   - Preconditions, zero-value behavior (especially nil-field panics like `Dual[T]{}`), mutation-in-place behavior, and error conditions must be stated clearly.
3. **Followable Links & Cross-References:**
   - Every markdown link in `go/**/README.md` (relative paths, `#L` line anchors, section anchors) **MUST** resolve to an existing file/line/heading.
   - Go doc links (`[Symbol]`, `[pkg.Symbol]`) inside Go comments **MUST** reference real, in-scope identifiers (no typos or dead references).
4. **Runnable Examples & `go doc` Ergonomics:**
   - Core public APIs should have runnable `Example*` tests (`ExampleType`, `ExampleFunc`, `Example_scenario`) that compile, pass, and check errors cleanly.
   - No leaked single-letter math variable names (`s` for semiring) or single-letter struct fields in public docs/examples.

### Required Output Format
- **Score (`/10`) & Package Coverage Summary** (packages audited, packages missing `doc.go`/comment, count of undocumented exported identifiers)
- **Prioritized Findings (P0 / P1 / P2)** with exact `file:line` citations and concrete fix suggestions.

---

## Rubric 2: Research & Citation Link Reviewer (External Web Links & Papers)

**Goal:** Every external web link to research papers, DOIs, Wikipedia articles, technical specs, or upstream repos across the repository (`README.md`, `docs/`, `go/`, `formal/`, `AGENTS.md`) must be **followable** and **actually about the exact topic/claim cited**.

### Audit Checklist
1. **Complete URL & DOI Inventory:**
   - Extract all `http://` and `https://` links (and bare DOIs) across `README.md`, `docs/**/*.md`, `go/**/*.md`, `go/**/*.go`, `formal/**/*.md`, `formal/**/*.lean`, and `AGENTS.md`.
2. **Reachability & Resolution Verification:**
   - Verify via web search / authoritative lookup that each URL/DOI resolves to a real, live resource (not 404, hallucinated arXiv/DOI ID, truncated path, or broken anchor).
3. **Topical & Attribution Fidelity:**
   - Verify that each cited paper/article matches the claimed **author(s), year, title, and mathematical/engineering claim** in the surrounding text (e.g., does the linked DOI actually prove/define the formula or concept cited?).
   - Flag any link that points to an unrelated page, wrong paper edition/section, or generic landing page when a direct primary source exists.
4. **Uncited Claims Check:**
   - Flag any formal mathematical technique in `docs/math-toolbox.md` or major research claim in `docs/paper.md` / `go/semiring/README.md` that lacks a verifiable primary web link.

### Required Output Format
- **Score (`/10`) & Link Inventory Summary** (total unique URLs checked, verified OK, broken/suspect, topical mismatches)
- **Prioritized Findings (P0 / P1 / P2)** with exact `file:line`, offending URL, what was claimed vs. what was found, and recommended replacement URL (verified only—never guess).

---

## Rubric 3: Operations Documentation Reviewer (`README.md`, Runbooks, `Makefile`, `scripts/`, `migrations/`)

**Goal:** A software, platform, or DevOps engineer cloning the repo for the first time must be able to set up, build, seed, test, benchmark, and formally verify the project using only the documented commands—with zero dead commands, missing prerequisites, or broken internal links.

### Audit Checklist
1. **Command & `Makefile` Accuracy:**
   - Every `make <target>`, `go test ...`, `uv ...`, `pytest ...`, `python3 scripts/...`, and `lake ...` command documented in `README.md`, `docs/`, `formal/README.md`, or `AGENTS.md` **MUST** exist in `Makefile` / `scripts/` and match current flags, paths, and behavior.
   - Every user-facing `Makefile` target should be documented (e.g., via `make help` or in `README.md`), and stale/unreferenced targets or scripts should be flagged.
2. **Onboarding, Prerequisites & Environment Setup:**
   - Required toolchains (Go version, Python/`uv`, SQLite, Lean 4/`elan`, `gh` / `gh stack` if applicable) and exact install/setup steps are clearly stated.
   - Database lifecycle (`migrations/`, `make db-reset`, `make seed`, `data/` gitignore behavior) and benchmark execution steps are accurate and repeatable.
3. **Internal Links & Anchor Integrity:**
   - Every internal markdown link in `README.md`, `docs/*.md`, `formal/README.md`, and `Makefile`/script comments resolves to an existing file, heading, or `#L` line.
4. **Runbooks, Troubleshooting & Audience Calibration:**
   - Plain operational language leads (formal math in parentheses/glossary); no internal meta-jargon (e.g., Dreyfus model or skill-level labels) leaked into user-facing docs.
   - Common operational workflows (running tests, running benchmarks, adding a semiring, running Lean formal verification, resetting local DB) are easy to find and free of contradictions across docs.

### Required Output Format
- **Score (`/10`) & Operational Readiness Summary**
- **Prioritized Findings (P0 / P1 / P2)** with exact `file:line` citations and concrete fix suggestions.
