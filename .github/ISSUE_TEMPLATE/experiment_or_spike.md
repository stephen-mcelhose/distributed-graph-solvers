---
name: Experiment or Spike
about: Propose a falsifiable experiment or architecture spike (never assume unproven claims at face value)
title: "SPIKE: "
labels: ["spike"]
---

<!-- Assign Milestone to one of the 5 Epics: Formal Verification & Core Algebra | New Semirings & Domain Frontends | Knowledge Graphs & Agent Evolvers | Distributed Scale, Streaming & Telemetry | Developer Experience, Docs & learn/ (and add `quick-win` label if small/bounded). -->

## Operational Question & Motivation
<!-- What hypothesis or architectural trade-off are we testing? Lead with plain operational language and assume zero prior chat context. -->

## Plain-English Glossary (Quick Reference)
<!-- Define any unfamiliar algebraic or domain terms in plain operational language so future readers don't need prior context. -->
- **Term 1:** ...

## Verified Primary References
<!-- Never guess or invent URLs. Include verified DOIs, arXiv links, or primary specs. -->
- Author (Year), *Title* — `<verified DOI or URL>`

## Falsifiable Hypotheses & Criteria
<!-- Every claim must be falsifiable, not accepted by assertion. -->
- **H1 (`<short name>`):** `<statement of hypothesis>`
  - **Falsified if:** `<concrete measurable threshold or counterexample>`
- **H2 (`<short name>`):** `<statement of hypothesis>`
  - **Falsified if:** `<concrete measurable threshold or counterexample>`

## Known Traps & Caveats
<!-- Call out known algebraic invalidities, scaling pitfalls, or measurement confounds so the spike doesn't waste time on dead ends. -->
- ...

## Experiment / Spike Deliverables & Process (`AGENTS.md`)
- Work on an isolated `exp/<slug>` branch (never `main`).
- Use deterministic explicit seeds (`np.random.default_rng(seed)` / seeded Go RNG) and honest baselines (full I/O, no synthetic timing formulas).
- Update `docs/falsifiable-claims.md` `Status` **only after running tests**.

### Issue-Specific Deliverables & Go/No-Go Criteria
- [ ] <!-- Concrete prototype, benchmark, or RFC deliverable -->
- [ ] Explicit **GO / NO-GO** decision and follow-up `feat(...)` issue(s) if promoted to core.
- [ ] **Dual-Persona Review:** Independent Applied Mathematician & Go Developer audit (`.agents/skills/pr-review/SKILL.md`) before closing or promoting to core.

## Related Issues
- Relates to #
