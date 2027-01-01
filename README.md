# Distributed Graph Solvers

Algebraic **state reduction** over operational graphs (microservice meshes, agentic workflows, electrical microgrids, Gaussian graphical models & Markov networks, and telemetry-monitored control front ends) using **block Schur complements**, relational SQL, and empirically validated telemetry-to-measurement pipelines.

## Core Modeling Decision: Draw a Box Around It and Measure at the Edges

Dense $2 \times 2$ block Schur elimination has $O(|V_{\text{int}}|^3)$ cost per box. Rather than treating that as a scalability defect, this library turns it into its **foundational modeling rule**:

1. **The Rule:** Do not run monolithic dense elimination over a 50,000-state global graph. Draw a clean boundary box around a small, self-contained subsystem (a microservice cluster, an LLM tool-calling loop, an isolated electrical bus, or a CI/CD stage group) with declared boundary doors (`CapturingStates`) and no hidden bypasses (`AuditSubdomainBoundaries`).
2. **The Scale Invariant (`≤ 12` direct children):** Keep each box to **≤ 12 direct child states** (nested sub-boxes are already folded into their own boundary operators). At that size, dense $2 \times 2$ Schur elimination runs in **microseconds**; in `go/reducer` benchmarks (`go test -bench=BenchmarkHierarchical1000Node ./reducer`), folding a 1,000-node graph hierarchically drops latency from **7.55 ms → 1.07 ms** and memory from **8.1 MB → 0.9 MB**.
3. **The Boundary Abstraction ($M \times M$):** Once reduced, internal nodes disappear completely, leaving only an exact $M \times M$ boundary operator over the capturing states ($M$). Publish that small matrix to downstream callers, hierarchical composition (`ReduceSemiringAcrossSubdomains`), or streaming coordinators (`go/streaming`). When one team changes a retry policy or swaps a link, re-fold only the box that changed.
4. **The Split-Box Signal:** Whenever a subdomain grows too large for local dense elimination, **the box was drawn too big** — introduce intermediate capturing states (checkpoint boundaries) to split the graph into smaller subdomains.
5. **Dense Local Boxes vs. Sparse Solvers:** Modeling in small local boxes is an intentional choice for composability, fault isolation, and streaming updates. It **does not** rule out sparse graph/matrix elimination — sparse solvers are simply deferred until a concrete workload genuinely needs them.

> **Math Engine (`star-schur`):** The standalone Go math engine (`graph/`, `semiring/`, `reducer/`, `streaming/`, and Lean 4 algebraic proofs) lives in **[`github.com/stephen-mcelhose/star-schur`](https://github.com/stephen-mcelhose/star-schur)** (`v0.2.0`). This repository imports `star-schur` for its domain wrappers (`go/domain/*`), OTLP telemetry adapters (`go/adapter*`), measurement builders (`go/measurement`), shift detectors (`go/detector`), interactive WASM playground (`learn/`), and Python/SQLite reference & 3-way parity suite (`src/dgs/`).

## Start Here: Pick a Domain Wrapper — and Help Fix the Domain Language

1. **Pick a ready-made domain wrapper ([`go/domain/README.md`](go/domain/README.md)):** Start with `routing`, `pipeline`, `agent`, `viterbi`, `factor`, `netkat`, or `kron` — or generate a new thin wrapper for your own graph with [`docs/bring-your-own-graph.md`](docs/bring-your-own-graph.md). **Help fix the domain language:** if a solver name, metric, or type doesn't match how practitioners in your field actually talk, open an issue or PR — keeping algebra jargon out of domain code is the whole point of `go/domain/*`.
2. **Try the telemetry → shift-detection pipeline *(Experimental / Prototype)*:** Feed OTLP JSON spans through [`go/adapter/otel`](go/adapter/README.md) → [`go/measurement`](go/measurement/builder.go#L67) → [`go/detector`](go/detector/README.md) (`PathShiftDetector`, `RegimeShiftDetector`, `SQLiteCalibrationStore`). This pipeline is an **early prototype** — try it on real traces and open an issue or PR to help fix its naming, hygiene defaults, and workflow ergonomics.

## Key Documents
- **[Standalone Go Math Engine (`star-schur`)](https://github.com/stephen-mcelhose/star-schur)** — Core `graph/`, `semiring/` (13 base rigs + 4 composable combinators), `reducer/`, `streaming/`, and Lean 4 algebraic proofs + differential oracle.
- **[Domain Solvers & Practitioner Guide (`go/domain/`)](go/domain/README.md)** — All 7 domain packages (`routing`, `pipeline`, `agent`, `viterbi`, `factor`, `netkat`, `kron`) mapped to their `star-schur` semiring RFD cards, plus Measure & Evolve user stories.
- **[Bring Your Own Graph: Thin Wrapper Generator](docs/bring-your-own-graph.md)** — Copy-paste AI prompt (4 questions + real Go engine contract) to generate a runnable domain wrapper and `rapid` law check for your own system.
- **[Core Paper](docs/paper.md)** — Mathematical foundation (Equilibrium/Precision vs. Markov/DAG operator families), sparse-safe SQL solver, modeling constraints, real benchmarks, and risks.
- **[Adversarial Review](docs/adversarial-review.md)** — Initial adversarial critique of the paper and frozen `v5` prototype sketches.
- **[Falsifiable Claims Matrix](docs/falsifiable-claims.md)** — Executable claim tests (`C-01`–`C-20`) verifying/falsifying every critique and capability claim.
- **[Math Toolbox](docs/math-toolbox.md)** — Implemented and reserve numerical & algebraic techniques (`T-01`–`T-13`) with primary literature links.
- **[Experiment Log](docs/experiment-log.md)** — Persistent record of Layers 1–5 empirical findings and measured benchmarks.

## Quickstart

Requires Python 3.12+, [`uv`](https://docs.astral.sh/uv/), and Go 1.27+.

```bash
make sync          # install Python dependencies via uv
make check         # ruff, prose-check, pytest, go-check (-race), & 3-way Go(star-schur)<->Python<->SQLite parity
make db-reset      # create fresh migrated SQLite DB at data/dgs.db
make seed          # populate deterministic dense, sparse, and Markov benchmark datasets
make bench         # run SQLite (WAL) vs. LAPACK benchmarks with full I/O
make go-bench      # run Go StateReducer benchmarks against data/dgs.db
make learn         # start the interactive WASM playground at http://localhost:8080
make help          # list all Makefile targets
```

## Domain Prose Read-Alouds (`go/`)

Core math Read-Alouds (`StateReducer`, `ReduceSemiringAcrossSubdomains`, `BoundaryCoordinator`) live in [`star-schur/README.md`](https://github.com/stephen-mcelhose/star-schur). Domain frontends and telemetry pipelines in this repo:

### Domain Frontends (`go/domain/`)
Each domain adapter has its own Domain Prose Read-Aloud and source-backed `example_test.go` (full matrix in [`go/domain/README.md`](go/domain/README.md)):
- **[`go/domain/routing`](go/domain/routing/README.md)** — Shortest-path (`TropicalMinPlus`), widest-path (`Bottleneck`), and cost/hop (`Lexicographic`) routing (Kurose & Ross Ch. 5).
- **[`go/domain/pipeline`](go/domain/pipeline/solvers.go)** — CI/CD & microservice SLA dwell, variance, critical path, blast radius, throughput, and lineage solvers.
- **[`go/domain/agent`](go/domain/agent/README.md)** — Agentic retry-loop mean/variance, multi-metric burn, goal fitness, and token-trajectory solvers.
- **[`go/domain/kron`](go/domain/kron/README.md)** — Electrical network Laplacian Kron reduction & line sensitivity (Dörfler & Bullo 2013).
- **[`go/domain/netkat`](go/domain/netkat/README.md)** — Packet-forwarding reachability (`Boolean`) and path-expression synthesis (`Regexp`) (Anderson et al. POPL 2014).
- **[`go/domain/factor`](go/domain/factor/README.md)** — Graphical-model interior variable marginalization (`SumProduct`) (Koller & Friedman Ch. 9).
- **[`go/domain/viterbi`](go/domain/viterbi/README.md)** — HMM trellis MAP reduction (`MaxProduct`), log-space marginals (`Log`), and boundary stepping (Rabiner 1989 / Jurafsky & Martin).

### Telemetry Builders & Shift Detectors *(Experimental / Prototype)* & SQLite/Python Parity
> **Status:** The OTLP adapter (`go/adapter/otel`), telemetry window builders (`go/measurement`), and shift detectors (`go/detector`) are **experimental prototypes** — APIs and domain terminology are actively evolving based on practitioner feedback.
- **Telemetry Measurement & Hygiene ([`BuildMarkovTransitionGraph`](go/measurement/builder.go#L67), [`DiagnoseMetricWindow`](go/measurement/builder.go#L92), [`BuildSemiringTransitionGraph`](go/measurement/semiring_builder.go#L49), [`ExpectedInteriorDwellTime`](go/measurement/semiring_builder.go#L163)):** Validate [`WindowSpec`](go/measurement/builder.go#L30) ([`validateWindowSpec`](go/measurement/leaves.go#L24)), tally finite non-negative [`TransitionEvent`](go/measurement/builder.go#L12) weights into a [`transitionTally`](go/measurement/leaves.go#L19) ([`accumulateDirectedTransitionCounts`](go/measurement/leaves.go#L41)), and normalize counts into probabilities ([`normalizeCountsIntoProbabilities`](go/measurement/leaves.go#L78)). Separately, inspect [`NodeMetricEvent`](go/measurement/builder.go#L21) windows ([`inspectMetricWindowHygiene`](go/measurement/leaves.go#L106)) to emit a [`HygieneReport`](go/measurement/builder.go#L54) and typed [`SolverEngine`](go/measurement/builder.go#L39) recommendation ([`recommendSolverEngine`](go/measurement/leaves.go#L202)), or project transition + dwell windows into semiring graphs ([`FoldTargetDwellTime`](go/measurement/semiring_builder.go#L117)).
- **OTLP/LangGraph Ingestion & Detectors ([`OTelSpanAdapter.Normalize`](go/adapter/otel/adapter.go#L74), [`PathShiftDetector.Evaluate`](go/detector/path_shift.go#L70), [`RegimeShiftDetector.Evaluate`](go/detector/regime_shift.go#L54), [`SQLiteCalibrationStore`](go/detector/sqlite_store.go#L22)):** Resolve string trace/agent nodes deterministically via [`NodeRegistry`](go/adapter/types.go#L68), compute clamped interval-union `self_time_ms`, gate windows on [`HygienePolicy`](go/detector/types.go#L75), and record [`CalibrationProposal`](go/detector/types.go#L53) rows into SQLite `suggested_optimizations`.
- **Relational SQLite & Python Semiring Parity ([`SqliteSemiringReducer`](src/dgs/solvers/sql_semiring.py#L84), [`reduce_semiring_matrix`](src/dgs/solvers/semirings.py#L385), [`star_2x2`](src/dgs/solvers/semirings.py#L366)):** Execute localized `2×2` + `1×1` Kleene-star eliminations directly inside SQLite (`JOIN` $\otimes$ / `GROUP BY` $\oplus$) across all 6 scalar star-semirings over connection-isolated `TEMP` tables, sharing [`StarSemiring`](src/dgs/solvers/semirings.py#L39) guards and exact non-idempotent `star_2x2` with Python reference reductions and verified 9/9 against Go `star-schur` (`make integration-check`, `make sql-doc`, `make py-doc`).

## Repository Layout
- `migrations/` — numbered, idempotent SQLite migrations (`0001_...`–`0004_...`)
- `src/dgs/` — clean-room Python implementation (`db/`, `fixtures/`, `solvers/`, `measurements/`)
- `tests/unit/` & `tests/claims/` — TDD unit suite and Python falsifiable claim tests (`C-01`–`C-13`)
- `benchmarks/` — repeatable benchmark seeder & runner
- `sketches/` — frozen `v5` Python and Go prototype baselines
- `go/` — Go 1.27 domain wrappers (`go/domain/*`), OTLP adapters (`go/adapter*`), measurement builders (`go/measurement`), shift detectors (`go/detector`), and SQLite cross-language parity (`go/internal/sqliteadapter`), importing `github.com/stephen-mcelhose/star-schur`
- `learn/` — standalone interactive WASM playground (`http://localhost:8080`)
