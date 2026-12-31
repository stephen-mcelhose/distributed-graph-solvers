---
name: bring-your-own-graph
description: Generate a runnable, idiomatic Go thin domain wrapper and rapid law/invariant test over go/semiring and go/reducer tailored to a user's own system (CI/CD, service mesh, data pipeline, agent workflow) using their team's vocabulary.
---

# Bring Your Own Graph (`bring-your-own-graph`)

Use this skill whenever a user asks to wrap `distributed-graph-solvers` for their own system/domain (e.g., *"wrap this reducer for my CI/CD pipeline"*, *"build a thin wrapper for my service mesh"*, or *"show how this works on my graph"*).

## Procedure

1. **Gather the 4 required answers (plus optional Q5):**
   If the user has not already supplied them, ask concisely in plain systems/engineering language (no math jargon):
   - **Q1 (Boundary Gates / `CapturingStates`):** Which 2–3 start/end gates do you care about reporting on?
   - **Q2 (Messy Middle):** Which internal hops, retries, or services do you want to collapse?
   - **Q3 (`Times` vs. `Plus`):** How do two back-to-back steps combine vs. how do parallel paths merge?
   - **Q4 (`Star`):** What happens when an internal step retries or loops?
   - **Q5 (Optional — `Subdomains`):** Can the messy middle be split into isolated regions that never talk except through the boundary gates?

2. **Follow [`docs/bring-your-own-graph.md`](../../../docs/bring-your-own-graph.md) strictly:**
   - **Pre-flight Q3/Q4 axiom check first:** Before writing code, verify that Q3/Q4 actually form a valid semiring (associative, distributive, valid `Zero`/`One`, convergent `Star`). Flag invalid rules (e.g., `"average"`, `"median"`, or unbounded positive retry loops in `TropicalMaxPlus`) in plain English with a concrete counterexample and suggest the closest valid built-in rig.
   - **Reuse a built-in rig first:** Check [`go/semiring/README.md`](../../../go/semiring/README.md) (15 built-in rigs) and [`go/reducer/guards.go`](../../../go/reducer/guards.go) before writing a custom `Semiring[T]`.
   - **Target the real Go API:** `semiring.Semiring[T]` (`Plus`, `Times`, `Zero`, `One`, `Star`), `reducer.ReduceSemiringToCapturingStates` (or `ReduceSemiringAcrossSubdomains` when Q5 applies), `CapturingStates`, and matching `SemiringGuard[T]`.
   - **Boundary discipline & naming:** Validate inputs once at the wrapper boundary with negated IEEE-754 inequalities (`!(a >= 0)`), use objective-based names (`shortestPath`, `criticalPath`, `expectedLatency`) or `rig` (never `s`), avoid single-letter math struct fields, and hide matrix indices behind domain methods.
   - **Runnable example + `rapid` check:** Emit a 3–4 node runnable example with a plain-English walkthrough of what got collapsed, plus a compact `rapid` test covering wrapper invariants (and full semiring laws if a custom rig was needed).
