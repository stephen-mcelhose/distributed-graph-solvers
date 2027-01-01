# Contributing to `distributed-graph-solvers`

Thanks for helping improve domain language, telemetry adapters, detectors, and benchmarks.

## Scope Split
- **This repository (`distributed-graph-solvers`):** Domain-native Go wrappers (`go/domain/*`), OTLP ingestion (`go/adapter*`), telemetry measurement (`go/measurement`), shift detectors (`go/detector`), interactive WASM playground (`learn/`), and Python/SQLite 3-way parity (`src/dgs/`).
- **Upstream math core ([`star-schur`](https://github.com/stephen-mcelhose/star-schur)):** Pure-algebra semirings, combinators, core Schur/Kleene-star reducers, streaming coordinator, and Lean 4 formal proofs. File core-math issues and PRs there.

## Quick Local Setup
- **Go-only work (domains, adapters, detectors, `learn/`):** Go 1.27+
  ```bash
  cd go && go test -race ./...
  ```
- **Full verification (including Python/SQLite 3-way parity):** Python 3.12+ and [`uv`](https://docs.astral.sh/uv/)
  ```bash
  make sync
  make check
  make go-lint
  ```

## Workflow
1. Create an isolated branch or worktree off `main` (never commit directly to `main`).
2. Follow the domain naming and testing standards in [`AGENTS.md`](AGENTS.md) (plain domain language, validate inputs once at public boundaries, RFC 2119 `MUST`/`MUST NOT` strictly in `t.Run(...)` subtest names and `rapid` invariant tests, `t.Context()` in tests).
3. Open a pull request using `.github/pull_request_template.md` and ensure CI (`make check` and `make go-lint`) is green.
