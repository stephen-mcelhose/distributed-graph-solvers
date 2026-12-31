---
name: runnable-spec
description: >-
  Generate and validate RFC 2119 runnable specifications at each specable
  boundary. Enforces spec standards, compares the full spec against the
  implementation and web-verified mathematical definitions, and tracks
  verification freshness using annotated git SHAs.
---

# Runnable Spec Validator

Use this skill when generating, reviewing, or validating specifications derived
from executable tests at any specable boundary (e.g., `go/semiring`, `go/reducer`,
`go/graph`, `go/measurement`).

## Standards Rule Set

1. **One spec per specable surface:** Emit a dedicated spec file per surface
   (e.g., `Semiring`, `Star2x2`, `MatrixElimination`, `WorkingMatrix`,
   `ReduceSemiringAcrossSubdomains`).
2. **Surface documentation header:** Each **exported** specable symbol MUST have
   a concise Go doc comment (embedded directly under `# Specification: <name>`
   via `go doc`) stating its signature, purpose, governing mathematical identity
   (formula + algebraic/convergence preconditions only—keep full derivations in
   `docs/paper.md` and `verified-math-links.md`), and failure behavior. For
   unexported or cross-cutting surfaces (e.g., `MatrixElimination`), the doc
   header is OPTIONAL. When present, the doc comment MUST stay consistent with
   both the implementation and the RFC 2119 requirements below it.
3. **Natural ordering:** Order requirements in natural specification order
   (identities → core operations → composition/closure → edge/hazard contracts).
   Default to code-flow order when no natural specification ordering is obvious.
4. **RFC 2119 language only for specables:** Every bullet in a generated spec
   MUST contain an RFC 2119 keyword (`MUST`, `MUST NOT`, `SHOULD`, `SHOULD NOT`,
   `MAY`, `REQUIRED`, `SHALL`, `OPTIONAL`, `RECOMMENDED`). Concrete examples,
   regression fixtures, and internal helper cross-checks MUST NOT appear in the
   generated spec.
5. **Exhaustive coverage split:**
   - Unit/contract tests (`Test<Surface>_Properties`) MUST be exhaustive over
     specable behaviors (preconditions, error paths, boundary contracts).
   - Property tests (`rapid`) MUST be exhaustive over general invariants
     (algebraic laws, fixed-point identities, order-invariance, parallel vs.
     sequential equivalence).
6. **Implementation & math fidelity:** Every spec requirement MUST match both
   the actual implementation code and its web-verified mathematical definition.

## Validation Workflow

When validating a specable surface `<surface>` in package `<pkg>`:

1. **Generate the spec** from live tests:
   ```bash
   python3 scripts/generate_specs.py --pkg <pkg>
   ```
   Confirm every emitted item is a passing (`[PASS]`) RFC 2119 specable and no
   non-specable examples leaked in.

2. **Check SHA freshness** in
   [`references/verified-math-links.md`](references/verified-math-links.md):
   - Look up the surface's implementation file(s), verified web math link, and
     recorded `git` SHA.
   - Run `git diff --name-only <recorded-sha>..HEAD -- <impl-files>`.
   - **If unchanged** since the recorded SHA and a verified link exists: you MAY
     skip re-fetching the web definition and confirm the spec matches the
     recorded baseline.
   - **If changed** (or no SHA / link is recorded): perform a **full comparison**
     in steps 3–4.

3. **Read the whole spec against the implementation:**
   - Read every line of the generated spec and the corresponding implementation
     file(s).
   - Flag any contract mismatch, missing precondition/hazard check, or untested
     behavior/invariant.

4. **Verify against web math definitions:**
   - Check the mathematical definition using the recorded link (or search for a
     primary authoritative reference if none is recorded yet).
   - Verify operator identities, closure/star formulas, convergence preconditions,
     and boundary/divergence behavior match the code and spec.

5. **Update the reference ledger:**
   - Record or update the authoritative URL, summary of what was verified, and
     the current `git rev-parse --short HEAD` SHA in
     [`references/verified-math-links.md`](references/verified-math-links.md).

6. **Report findings concisely:**
   - List PASS/FAIL per rule (specables-only filter, ordering, coverage gaps,
     implementation match, math definition match, SHA freshness).
