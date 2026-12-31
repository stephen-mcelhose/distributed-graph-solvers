# Graph Fold — Interactive Learning Companion (`learn/`)

> **Standalone Project Notice:** Although `learn/` currently lives inside the `distributed-graph-solvers` repository for convenient co-development, it is intentionally structured as an **independent project** (its own `go.mod`, its own `Makefile`, and its own `dist/` static build) designed to be extracted into a separate repository with zero code changes beyond removing the single local `replace` directive in `learn/go.mod`.

## Concept: Draw a Box, Measure at the Edge

Every interactive lesson runs the **actual Go solver engine compiled to WebAssembly (`GOOS=js GOARCH=wasm`)** right in your browser — zero JavaScript re-implementation of the math, and zero backend server required.

## Quickstart

From the **repository root**:

```bash
make learn
```

Or directly inside **`learn/`** (completely independent):

```bash
cd learn
make start          # builds dist/dgs.wasm and serves http://localhost:8080
make start PORT=9090
make build          # builds static shareable bundle in learn/dist/
make clean          # removes learn/dist/
```

## Static Deployment (Shareable URL)

Running `make -C learn build` produces a self-contained static directory at `learn/dist/` (`index.html`, `wasm_exec.js`, `dgs.wasm`) that can be deployed directly to GitHub Pages, Cloudflare Pages, Netlify, or any static file host.
