# `learn/` — Standalone Interactive Learning Companion Guide

## Project Independence
`learn/` is intentionally structured as an **independent companion project** (`learn/go.mod`, `learn/Makefile`, `learn/README.md`, `learn/dist/`) designed for eventual extraction into its own repository.
- Never add runtime dependencies on SQLite, Python, or a backend server — `learn/dist/` must remain a **pure static WebAssembly bundle** deployable to GitHub Pages / Cloudflare Pages.
- Keep `learn/go.mod` coupled to the main repository solely via its single `replace` directive.

## Pedagogical & Audience Standards
1. **Core Metaphor:** *"Draw a box around a subsystem boundary. Clip a meter to the doors on the edge. Fold the internals onto the boundary — the meter reading at the edge stays exact."* (In Level 0, plain phrases like *"simplify a messy tangle"* are fine to build initial intuition before settling into *subsystem boundary*.)
2. **Real-World Problems First → Algebraic Mapping as the "Aha!" Moment:** Never present persona lessons as math exercises. Lead 100% with the engineer's real operational problem and edge metrics (latency, throughput, firewall leaks, retry-loop tail risk, line sensitivity), then reveal the semiring mapping as the explicit **Aha!** insight.
3. **Audience Calibration (Hard Copy Rule):** Target the [Dreyfus model of skill acquisition](https://en.wikipedia.org/wiki/Dreyfus_model_of_skill_acquisition) Advanced Beginner stage (concrete operational rules, explicit preconditions, plain cause-and-effect). **MUST NEVER** refer to users as "beginners" (advanced or otherwise) or mention the Dreyfus model anywhere in user-facing UI, copy, or READMEs.
   - **Prefer audience over math pedantry when in conflict:** Never state anything mathematically false, but always phrase tooltips, labels, and breakdowns in plain operational language rather than formal notation (`sub-stochastic`, `Schur complement`, `E[K | Resolved]`, etc.). Keep formal math names strictly in the **Aha!** callout or parenthetical glossary links.
4. **Real Engine Only:** Every reduction, step trace, guard error, and streaming update in the UI **MUST** be computed by the real Go library compiled to WebAssembly — never fake or re-implement solver math in JavaScript.

## Source Links
Every "View source" link in `web/index.html` MUST use the `@REPO@/` placeholder (resolved once by `REPO_BLOB` at the top of the script) and MUST point at a file that exists on `main`. Never hardcode a feature-branch URL.

## Mandatory Verification Gate (Definition of Done for Every `learn/` Change)
Every feature or UI change in `learn/` **MUST** pass all three checks before committing:
1. **Clean Idempotent Build:** Run `make -C learn build` twice in a row (verifies `dgs.wasm`, `wasm_exec.js`, and static assets build cleanly with no permission errors).
2. **Live Browser UI Verification:** Start the local server (`make learn` or `make -C learn start`) and verify in a real browser:
   - Page loads with **`Go WASM Engine Ready`** and **zero browser console errors**.
   - Every new interactive lesson, step scrubber, meter swap, slider, and guard-trip state updates the visual SVG and edge reading table accurately.
   - Visual layout is clean and legible (verified via screenshot).
3. **Zero Core Regressions:** If `learn/` changes accompany a core `go/` change, also pass `cd go && go test -race ./...` and `python3 scripts/check_read_alouds.py`.
