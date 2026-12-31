---
name: Numerical / Algebraic Bug Fix
about: Report an IEEE-754 edge case, guard hole, semiring axiom violation, or test/audit defect with a concrete counterexample
title: "fix(<pkg>): "
labels: ["bug"]
---

<!-- Assign Milestone to one of the 5 Epics: Formal Verification & Core Algebra | New Semirings & Domain Frontends | Knowledge Graphs & Agent Evolvers | Distributed Scale, Streaming & Telemetry | Developer Experience, Docs & learn/ (and add `quick-win` label if small/bounded). -->

## Severity & Scope
- **Severity:** `P0 (blocking math/correctness bug)` | `P1 (guard/precondition/concurrency gap)` | `P2 (polish)`
- **Affected files:** `path/to/file.go:L10-L25`

## Minimal Failing Counterexample
<!-- Exact input that triggers the bug, expected mathematical/contract result, and actual result. -->
- **Input:** `...`
- **Expected:** `...`
- **Actual:** `...`

## Root Cause
<!-- Explain why the current code fails (e.g., `a >= 0` missing `NaN` vs. `!(a >= 0)`, `0 * +Inf = NaN`, missing spectral-radius check, non-deterministic map iteration, outer `t` in `rapid.Check`). -->

## Fix Plan & Standard Definition of Done (`AGENTS.md`)

### Issue-Specific Acceptance Criteria
- [ ] <!-- Specific fix details and boundary/guard changes -->
- [ ] ...

### Standard Repo Gates (see `AGENTS.md` § Standard Definition of Done)
- [ ] **Red → Green TDD:** Add a failing unit or `rapid` test (inner `rt`) reproducing the exact counterexample before implementing the fix; validate at the public boundary using negated IEEE-754 inequalities (`!(...)`).
- [ ] **Full Verification & Dual-Persona Review:** `make check` (and `make verify-formal` if algebraic/public API changed) passing + independent Applied Mathematician & Go Developer review (`.agents/skills/pr-review/SKILL.md`) with all P0/P1 findings resolved.

## Related Issues
- Relates to #
