# Distributed Graph Solvers

[![CI](https://github.com/stephen-mcelhose/distributed-graph-solvers/actions/workflows/ci.yml/badge.svg)](https://github.com/stephen-mcelhose/distributed-graph-solvers/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/stephen-mcelhose/distributed-graph-solvers/go.svg)](https://pkg.go.dev/github.com/stephen-mcelhose/distributed-graph-solvers/go)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

> [!NOTE]
> **Looking for the original `distributed-graph-solvers` pure-math engine?**
> The standalone Go star-semiring & Schur-complement solver core (`graph/`, `semiring/`, `reducer/`, `streaming/`, and Lean 4 formal proofs) now lives at **[`github.com/stephen-mcelhose/star-schur`](https://github.com/stephen-mcelhose/star-schur)** (`v0.2.0`).
> This repository builds on `star-schur` with domain-native Go wrappers, the interactive WASM playground, experimental OTLP telemetry/shift detectors, and Python/SQLite 3-way parity.

**Tools to measure and evolve any system — even agentic ones.**

Model a microservice mesh, CI/CD pipeline, LLM tool-calling loop, network policy, or physical grid as a small box with declared boundary doors, fold away internal hops and retries into an exact boundary summary, and detect when live behavior regresses.

- **Draw a box and measure at the edges:** Keep each box small. If a box grows past ~12 direct children, ask yourself: *"Are some of these subsystems I could measure in aggregate? Do I really understand my domain?"* Once folded, internal complexity disappears and you only re-fold the box that changed (see **[Design Principles](docs/design-principles.md)**).
- **Powered by [`star-schur`](https://github.com/stephen-mcelhose/star-schur) (`v0.2.0`):** All pure-math graph reduction lives in the standalone Go engine `star-schur` (13 base rigs + 4 composable combinators). This repository owns the domain-native Go wrappers, interactive playground, experimental telemetry-to-detector pipeline, and research/SQLite parity suite.

## Start Here

1. **Pick a ready-made domain wrapper ([`go/domain/README.md`](go/domain/README.md)) — *Stable*:**
   Start with [`agent`](go/domain/agent/README.md), [`pipeline`](go/domain/pipeline/README.md), [`routing`](go/domain/routing/README.md), [`netkat`](go/domain/netkat/README.md), [`viterbi`](go/domain/viterbi/README.md), [`factor`](go/domain/factor/README.md), or [`kron`](go/domain/kron/README.md) — or generate a thin wrapper for your own graph with [`docs/bring-your-own-graph.md`](docs/bring-your-own-graph.md).
   **Help fix the domain language:** if a solver name, metric, or type doesn't match how practitioners in your field actually talk, open an issue or PR.
2. **Try the telemetry → shift-detection pipeline — *Experimental / Prototype*:**
   Feed OpenTelemetry OTLP JSON spans through [`go/adapter/otel`](go/adapter/README.md) → [`go/measurement`](go/measurement/README.md) → [`go/detector`](go/detector/README.md) (`PathShiftDetector`, `RegimeShiftDetector`, `SQLiteCalibrationStore`) to emit reviewable `CalibrationProposal`s. Try it on real traces (`go test -v -run Example_otlpLangGraphPathShift ./detector`) and help refine its naming, hygiene defaults, and ergonomics.
3. **See it fold in your browser (`make learn`):**
   Compiles the Go domain wrappers to WebAssembly and serves the interactive playground at `http://localhost:8080`.

## 60-Second Go Quickstart (No Python or SQLite Required)

Requires Go 1.27+.

```bash
# Use from an external Go project (note the /go module path):
go get github.com/stephen-mcelhose/distributed-graph-solvers/go

# Or run directly inside a clone:
cd go && go test -v ./domain/agent ./domain/pipeline          # run agentic & pipeline domain solvers
cd go && go test -v -run Example_otlpLangGraphPathShift ./detector  # run end-to-end OTLP -> PathShiftDetector demo
make learn                                                    # launch the browser WASM playground at http://localhost:8080
```

## Key Documents
- **[Modeling & Design Principles](docs/design-principles.md)** — Plain-English modeling principles for using this library (measure/evolve loops, small boxes, domain language, honest maturity).
- **[Domain Solvers & Practitioner Guide (`go/domain/`)](go/domain/README.md)** — Measure & Evolve walkthroughs and full 7-package solver matrix mapped to `star-schur` RFD cards.
- **[Bring Your Own Graph: Thin Wrapper Generator](docs/bring-your-own-graph.md)** — Copy-paste AI prompt (4 questions + `star-schur` engine contract) to generate a runnable Go wrapper and `rapid` law test for your own system.
- **[OTLP Adapter (`go/adapter/`)](go/adapter/README.md)** & **[Shift Detectors (`go/detector/`)](go/detector/README.md)** — *Experimental / Prototype* trace-to-proposal pipeline with runnable OTLP JSON walkthrough.
- **[Standalone Go Math Engine (`star-schur`)](https://github.com/stephen-mcelhose/star-schur)** — Core `graph/`, `semiring/`, `reducer/`, `streaming/`, and Lean 4 algebraic proofs + differential oracle.

---

## Research, 3-Way Parity & Contributor Reference

Everything below supports empirical validation, SQLite/Python cross-language parity, and contributor code-review governance (requires Python 3.12+ and [`uv`](https://docs.astral.sh/uv/) in addition to Go 1.27+).

### Research & Benchmark Docs
- **[Core Paper](docs/paper.md)** — Mathematical foundation (Equilibrium/Precision vs. Markov/DAG operator families), sparse-safe SQL solver, modeling constraints, real benchmarks, and risks.
- **[Adversarial Review](docs/adversarial-review.md)** — Initial adversarial critique of the paper and frozen `v5` prototype sketches.
- **[Falsifiable Claims Matrix](docs/falsifiable-claims.md)** — Executable claim tests (`C-01`–`C-20`) verifying/falsifying every critique and capability claim.
- **[Math Toolbox](docs/math-toolbox.md)** — Implemented and reserve numerical & algebraic techniques (`T-01`–`T-13`) with primary literature links.
- **[Experiment Log](docs/experiment-log.md)** — Persistent record of Layers 1–5 empirical findings and measured benchmarks.

### Full Verification & SQLite Benchmark Commands
```bash
make sync          # install Python dependencies via uv
make check         # ruff, prose-check, domain-check, pytest, go-check (-race), learn-test, & 3-way Go(star-schur)<->Python<->SQLite parity
make go-lint       # run golangci-lint (gocognit, gocyclo, gosec, revive, unparam, misspell)
make db-reset      # create fresh migrated SQLite DB at data/dgs.db
make seed          # populate deterministic dense, sparse, and Markov benchmark datasets
make bench         # run SQLite (WAL) vs. LAPACK benchmarks with full I/O
make go-bench      # run Go StateReducer benchmarks against data/dgs.db
make help          # list all Makefile targets
```

### Domain Prose Read-Alouds (Contributor Audit Anchors)
Core math Read-Alouds (`StateReducer`, `ReduceSemiringAcrossSubdomains`, `BoundaryCoordinator`) live in [`star-schur/README.md`](https://github.com/stephen-mcelhose/star-schur).

- **Domain Frontends (`go/domain/`):** [`routing`](go/domain/routing/README.md), [`pipeline`](go/domain/pipeline/README.md), [`agent`](go/domain/agent/README.md), [`kron`](go/domain/kron/README.md), [`netkat`](go/domain/netkat/README.md), [`factor`](go/domain/factor/README.md), [`viterbi`](go/domain/viterbi/README.md).
- **Telemetry Measurement & Hygiene *(Experimental / Prototype)* ([`BuildMarkovTransitionGraph`](go/measurement/builder.go#L67), [`DiagnoseMetricWindow`](go/measurement/builder.go#L92), [`BuildSemiringTransitionGraph`](go/measurement/semiring_builder.go#L49), [`ExpectedInteriorDwellTime`](go/measurement/semiring_builder.go#L163)):** Validate [`WindowSpec`](go/measurement/builder.go#L30) ([`validateWindowSpec`](go/measurement/leaves.go#L24)), tally finite non-negative [`TransitionEvent`](go/measurement/builder.go#L12) weights into a [`transitionTally`](go/measurement/leaves.go#L19) ([`accumulateDirectedTransitionCounts`](go/measurement/leaves.go#L41)), and normalize counts into probabilities ([`normalizeCountsIntoProbabilities`](go/measurement/leaves.go#L78)). Separately, inspect [`NodeMetricEvent`](go/measurement/builder.go#L21) windows ([`inspectMetricWindowHygiene`](go/measurement/leaves.go#L106)) to emit a [`HygieneReport`](go/measurement/builder.go#L54) and typed [`SolverEngine`](go/measurement/builder.go#L39) recommendation ([`recommendSolverEngine`](go/measurement/leaves.go#L202)), or project transition + dwell windows into semiring graphs ([`FoldTargetDwellTime`](go/measurement/semiring_builder.go#L117)).
- **OTLP/LangGraph Ingestion & Detectors *(Experimental / Prototype)* ([`OTelSpanAdapter.Normalize`](go/adapter/otel/adapter.go#L74), [`PathShiftDetector.Evaluate`](go/detector/path_shift.go#L70), [`RegimeShiftDetector.Evaluate`](go/detector/regime_shift.go#L54), [`SQLiteCalibrationStore`](go/detector/sqlite_store.go#L22)):** Resolve string trace/agent nodes deterministically via [`NodeRegistry`](go/adapter/types.go#L68), compute clamped interval-union `self_time_ms`, gate windows on [`HygienePolicy`](go/detector/types.go#L75), and record [`CalibrationProposal`](go/detector/types.go#L53) rows into SQLite `suggested_optimizations`.
- **Relational SQLite & Python Semiring Parity ([`SqliteSemiringReducer`](src/dgs/solvers/sql_semiring.py#L84), [`reduce_semiring_matrix`](src/dgs/solvers/semirings.py#L385), [`star_2x2`](src/dgs/solvers/semirings.py#L366)):** Execute localized `2×2` + `1×1` Kleene-star eliminations directly inside SQLite (`JOIN` $\otimes$ / `GROUP BY` $\oplus$) across all 6 scalar star-semirings over connection-isolated `TEMP` tables, sharing [`StarSemiring`](src/dgs/solvers/semirings.py#L39) guards and exact non-idempotent `star_2x2` with Python reference reductions and verified 9/9 against Go `star-schur` (`make integration-check`, `make sql-doc`, `make py-doc`).

### Repository Layout
- `go/` — Go 1.27 domain wrappers (`go/domain/*`), *experimental* OTLP adapters (`go/adapter*`), measurement builders (`go/measurement`), shift detectors (`go/detector`), and SQLite cross-language parity (`go/internal/sqliteadapter`), importing `github.com/stephen-mcelhose/star-schur`
- `learn/` — standalone interactive WASM playground (`http://localhost:8080`)
- `src/dgs/`, `migrations/`, `tests/`, `benchmarks/` — Python/SQLite reference solvers, migrations (`0001_...`–`0004_...`), falsifiable claim tests (`C-01`–`C-13`), and repeatable benchmarks
- `sketches/` — frozen `v5` Python and Go prototype baselines
