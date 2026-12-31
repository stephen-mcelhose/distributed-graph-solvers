---
name: Engineering / Docs / Learn Feature
about: Propose a feature, refactor, interactive learn/ demo, adapter, or documentation improvement (no new semiring math)
title: "feat(<pkg>): "
labels: ["enhancement"]
---

<!-- Assign Milestone to one of the 5 Epics: Formal Verification & Core Algebra | New Semirings & Domain Frontends | Knowledge Graphs & Agent Evolvers | Distributed Scale, Streaming & Telemetry | Developer Experience, Docs & learn/ (and add `quick-win` label if small/bounded). -->

## Plain-English Operational Goal & Use Cases
<!-- Lead with concrete engineering value and assume zero prior chat context. -->
- **What problem does this solve?**
- **Concrete use cases:**
  1. ...

## Known Hazards & Traps
<!-- Concurrency/WASM limits, boundary preconditions, codegen/anchor drift, or compatibility traps. -->
- ...

## What Already Exists (Reuse, Do Not Duplicate)
- `path/to/existing/package`

## Acceptance Criteria & Standard Definition of Done (`AGENTS.md`)

### Issue-Specific Acceptance Criteria
- [ ] <!-- Concrete deliverables, tests, or worked examples specific to this issue -->
- [ ] ...

### Standard Repo Gates (see `AGENTS.md` § Standard Definition of Done)
- [ ] **Red → Green TDD:** Unit/integration tests covering contract behaviors and edge cases (`go test -race ./...` / `pytest`).
- [ ] **Audience-Calibrated Docs & Anchors:** Plain operational language first (no skill-level labels); `python3 scripts/check_read_alouds.py` passing if public APIs changed.
- [ ] **Full Verification & Dual-Persona Review:** `make check` (and `make -C learn build` if `learn/` changed) passing + independent review (`.agents/skills/pr-review/SKILL.md`) with all P0/P1 findings resolved.

## Related Issues
- Relates to #
