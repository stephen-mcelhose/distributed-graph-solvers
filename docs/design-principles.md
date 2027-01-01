# Modeling & Design Principles (How to Use This Library)

These are **modeling principles for structuring your own system** when using `distributed-graph-solvers` — tools to measure and evolve any system, including agentic ones, by summarizing internal complexity onto clean subsystem boundaries.

## 1. Measure and Evolve in Closed Loops
Operational systems (microservice meshes, CI/CD pipelines, LLM tool-calling agents, routing networks) drift over time. The goal is a repeatable outer loop:
- **Measure:** Fold internal hops, retries, and branches onto the boundary checkpoints you actually care about (e.g., `START` → `PASS` / `ESCALATE` / `ABORT`).
- **Detect:** Compare boundary summaries across time windows after filtering out noisy or incomplete telemetry windows.
- **Evolve:** Emit reviewable calibration proposals (`PENDING_APPROVAL`) to tune routing, retry limits, timeouts, or prompts — never blindly mutating live systems without a gate.

## 2. Draw a Box Around It and Measure at the Edges
Do not try to model a 50,000-node global system in one flat graph. Draw a clean boundary box around each self-contained subsystem with explicit boundary doors (`CapturingStates`) and no hidden bypasses across sibling boxes.

- **Keep each box small:** Aim for roughly **≤ 12 direct children** per box (nested sub-boxes are already folded into their own boundary summaries).
- **The split-box check:** If a box grows past ~12 direct children, pause and ask two questions:
  1. *Are some of these actually subsystems I could measure in aggregate?*
  2. *Do I really understand my domain well enough to draw the boundary?*
- **Why this makes systems distributable:** Once a box is folded into a small boundary summary over its doors, internal nodes disappear. Teams can publish compact boundary summaries, compose boxes hierarchically, and re-fold only the box that changed when a retry policy or link is updated.
- **Dense local boxes vs. sparse solvers:** Keeping boxes small is an intentional modeling choice for composability, fault isolation, and fast incremental updates. It does not rule out sparse solvers — sparse elimination is simply deferred until a concrete workload genuinely needs it.

## 3. Hide the Algebra Behind Domain Language
All pure algebraic reduction lives in the standalone Go engine **[`star-schur`](https://github.com/stephen-mcelhose/star-schur)**. Code inside `go/domain/*` exists to speak the practitioner's vocabulary (`RouteTrace`, `StageTrace`, `TrajectoryTrace`, `SLADwellSolver`, `RetryLoopSolver`), not semiring terminology.

If a solver name, metric, or type does not match how practitioners in your field actually talk, that is a bug in the domain wrapper — open an issue or PR to fix the language.

## 4. State Maturity Honestly
Never blur battle-tested components with early prototypes:
- **Stable:** Core domain wrappers (`go/domain/*`) backed by `star-schur` (`v0.3.1`), property-tested with `pgregory.net/rapid` and cross-validated against Python & SQLite.
- **Experimental / Prototype:** Live OTLP span ingestion (`go/adapter/otel`), telemetry window builders (`go/measurement`), and shift detectors (`go/detector`). Use them, test them on real traces, and expect APIs and names to evolve from practitioner feedback.

## 5. Evidence Over Assertion
Every numerical or algebraic claim is backed by executable tests (`tests/claims/`, `pgregory.net/rapid` property tests, 3-way Go/Python/SQLite parity in `make integration-check`) and verified primary-source citations — never hand-waved benchmarks or copied claims.
