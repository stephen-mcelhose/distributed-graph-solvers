---
name: Math / Solver Feature
about: Propose a new semiring, combinator, guard, solver, or domain frontend with full algebraic and testing rigor
title: "feat(<pkg>): "
labels: ["enhancement", "math-core"]
---

<!-- Assign Milestone to one of the 5 Epics: Formal Verification & Core Algebra | New Semirings & Domain Frontends | Knowledge Graphs & Agent Evolvers | Distributed Scale, Streaming & Telemetry | Developer Experience, Docs & learn/ (and add `quick-win` label if small/bounded). -->

## Plain-English Operational Goal & Use Cases
<!-- Lead with concrete engineering value (DevOps, distributed systems, agentic workflows, etc.) before formal math. Assume the reader has zero prior chat context. -->
- **What problem does this solve?**
- **Concrete use cases:**
  1. ...
  2. ...

## Verified Primary References
<!-- Never guess or invent URLs. Every link must be verified (DOI, arXiv, ACL Anthology, primary spec, or verified Wikipedia reference). -->
- **Paper / Spec 1:** Author (Year), *Title* — `<verified DOI or URL>`
- **Background:** `<verified URL>`

## Algebraic Contract & Preconditions
| Property | Specification |
| :--- | :--- |
| **Carrier type (`T`)** | e.g., `float64`, `DualValue[T]` (`comparable`? yes/no) |
| **`Plus` ($\oplus$) / `Zero` ($\bar{0}$)** | |
| **`Times` ($\otimes$) / `One` ($\bar{1}$)** | |
| **`Star` ($a^*$)** | |
| **Commutative / Idempotent?** | e.g., commutative, non-idempotent |
| **Lean 4 Class** | `StarSemiring` (base star-unfolding) or `ConwayStarSemiring` (elimination-order invariance via sum-star / product-star) |
| **Convergence / Guard Precondition** | e.g., $0 \le p < 1$, $\rho(\mathbf{D}_P) < 1$, SPD, or DAG-only |

## Known Hazards & Numerical Traps
<!-- Explicitly flag edge cases up front so reviewers and implementers don't rediscover them the hard way. -->
- **IEEE-754 (`NaN` / `±Inf` / `0 * Inf`):**
- **Divergent / negative cycles & pivot guards:**
- **Conditioning, cancellation, or underflow:**
- **Semantic traps (e.g., cyclic visit counts vs. binary indicators, $Z < 1$ normalization, `comparable` vs. slice types):**

## Starting Sketch & Open Design Space
<!-- Document what is already settled (existing types, guards, files to reuse) and leave clear room for the implementing agent to explore and add value. -->

### What Already Exists (Reuse, Do Not Duplicate)
- `go/semiring/...`
- `go/reducer/...`

### Prototype Sketch
```go
// Minimal boundary types & Semiring[T] / guard sketch
```

### Open Design Space
- [ ] ...

---

## Acceptance Criteria & Standard Definition of Done (`AGENTS.md`)

### Issue-Specific Acceptance Criteria
- [ ] <!-- Concrete deliverables, edge cases, or worked examples specific to this issue -->
- [ ] ...

### Standard Repo Gates (see `AGENTS.md` § Standard Definition of Done)
- [ ] **Red → Green TDD & Boundary Discipline:** RFC 2119 contract tests + `rapid` invariant tests (inner `rt`), negated IEEE-754 boundary guards (`!(...)`), pure-algebra inner kernels.
- [ ] **Formal, Prose & Claims Sync:** `make verify-formal` (Lean 4 proof or explicit exemption + `docs/semiring-catalog/<rig>.md` RFD card), `python3 scripts/check_read_alouds.py`, `docs/falsifiable-claims.md` / `docs/math-toolbox.md` updated with verified primary links.
- [ ] **Full Verification & Dual-Persona Review:** `make check` (`go test -race ./...`) passing + independent Applied Mathematician & Go Developer review (`.agents/skills/pr-review/SKILL.md`) with all P0/P1 findings resolved.

## Related Issues
- Relates to #
