.DEFAULT_GOAL := help
SHELL := /bin/bash

UV ?= uv
DB_PATH ?= data/dgs.db
SPEC_DIR ?= docs/specs
BLAS_ENV := OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1 VECLIB_MAXIMUM_THREADS=1 MKL_NUM_THREADS=1 BLIS_NUM_THREADS=1 NUMEXPR_NUM_THREADS=1

.PHONY: help sync test test-unit test-claims lint fmt fmt-check prose-check formal-sync integration-check check \
	specs specs-graph specs-semiring specs-reducer specs-measurement specs-streaming sql-doc py-doc \
	lean-install verify-formal \
	go-fmt go-fmt-check go-fix go-vet go-lint go-test go-doc go-check go-bench go-bench-reducer \
	migrate db-reset seed bench bench-paper benchstat learn clean

help: ## Show available targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

sync: ## Install/sync Python dependencies via uv
	$(UV) sync

test: ## Run full pytest suite
	$(UV) run pytest

test-unit: ## Run unit tests only
	$(UV) run pytest tests/unit

test-claims: ## Run falsifiable claim tests (C-01 .. C-13)
	$(UV) run pytest tests/claims

lint: ## Run ruff linter
	$(UV) run ruff check src tests benchmarks scripts

fmt: ## Format Python files with ruff
	$(UV) run ruff format src tests benchmarks scripts

fmt-check: ## Check Python formatting without modifying files
	$(UV) run ruff format --check src tests benchmarks scripts

prose-check: ## Verify clickable Domain Prose Read-Aloud file#L<line> anchors
	$(UV) run python scripts/check_read_alouds.py

formal-sync: ## Verify Lean 4 soundness escapes, DGS.lean imports, and math-toolbox coverage
	@if command -v $(UV) >/dev/null 2>&1; then \
	  $(UV) run python scripts/check_formal_sync.py; \
	else \
	  python3 scripts/check_formal_sync.py; \
	fi

catalog-check: ## Verify 1:1 semiring catalog cards, paths, domain solvers, and guards
	@if command -v $(UV) >/dev/null 2>&1; then \
	  $(UV) run python scripts/check_semiring_catalog.py; \
	else \
	  python3 scripts/check_semiring_catalog.py; \
	fi

catalog-links: ## Verify all external DOIs and reference URLs in docs/semiring-catalog/ (live network)
	$(UV) run python scripts/check_semiring_catalog.py --check-links

specs: ## Generate all RFC 2119 runnable specs into SPEC_DIR (default: docs/specs)
	$(UV) run python scripts/generate_specs.py --all --out-dir $(SPEC_DIR)

specs-graph: ## Generate RFC 2119 runnable specs for go/graph
	$(UV) run python scripts/generate_specs.py --pkg ./graph --out-dir $(SPEC_DIR)

specs-semiring: ## Generate RFC 2119 runnable specs for go/semiring
	$(UV) run python scripts/generate_specs.py --pkg ./semiring --out-dir $(SPEC_DIR)

specs-reducer: ## Generate RFC 2119 runnable specs for go/reducer
	$(UV) run python scripts/generate_specs.py --pkg ./reducer --out-dir $(SPEC_DIR)

specs-measurement: ## Generate RFC 2119 runnable specs for go/measurement
	$(UV) run python scripts/generate_specs.py --pkg ./measurement --out-dir $(SPEC_DIR)

specs-streaming: ## Generate RFC 2119 runnable specs for go/streaming
	$(UV) run python scripts/generate_specs.py --pkg ./streaming --out-dir $(SPEC_DIR)

sql-doc: ## Render SQLite semiring reducer specifications and verified primary web links
	PYTHONPATH=src python3 -m pydoc dgs.solvers.sql_semiring

py-doc: ## Render Python generic star-semiring specifications and verified primary web links
	PYTHONPATH=src python3 -m pydoc dgs.solvers.semirings

lean-install: ## Install elan (Lean 4), pinned formal/lean-toolchain, and prebuilt Mathlib cache
	@if ! command -v elan >/dev/null 2>&1 && [ ! -x "$$HOME/.elan/bin/elan" ]; then \
	  echo "Installing elan (Lean 4 version manager)..."; \
	  curl -sSf https://raw.githubusercontent.com/leanprover/elan/master/elan-init.sh | sh -s -- -y --default-toolchain none; \
	fi
	@ELAN_BIN="$$(command -v elan 2>/dev/null || echo "$$HOME/.elan/bin/elan")"; \
	LAKE_BIN="$$(command -v lake 2>/dev/null || echo "$$HOME/.elan/bin/lake")"; \
	TOOLCHAIN="$$(cat formal/lean-toolchain | tr -d '[:space:]')"; \
	"$$ELAN_BIN" toolchain install "$$TOOLCHAIN"; \
	"$$LAKE_BIN" -d formal update; \
	"$$LAKE_BIN" -d formal exe cache get

verify-formal: formal-sync ## Build Lean 4 proofs & dgs-oracle, check toolbox sync, and run Go rapid differential tests
	@LAKE_BIN="$$(command -v lake 2>/dev/null || ([ -x "$$HOME/.elan/bin/lake" ] && echo "$$HOME/.elan/bin/lake"))"; \
	test -n "$$LAKE_BIN" || { echo "Missing 'lake' (Lean 4); run 'make lean-install' first."; exit 1; }; \
	"$$LAKE_BIN" -d formal build
	cd go && DGS_REQUIRE_LEAN_ORACLE=1 go test -v -race -run TestLeanOracle ./reducer

integration-check: ## Run Python -> SQLite -> Go cross-language parity test across all 9 OperatorFamilies
	@tmpdir=$$(mktemp -d); \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	$(UV) run python scripts/seed_parity_fixture.py "$$tmpdir/parity.db" "$$tmpdir/parity.ref.json" && \
	cd go && DGS_PARITY_DB="$$tmpdir/parity.db" DGS_PARITY_REF="$$tmpdir/parity.ref.json" \
		go test -v -race -run TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer ./internal/sqliteadapter

check: lint fmt-check prose-check formal-sync catalog-check test go-check integration-check ## Run Python + prose + formal-sync + catalog-check + Go + cross-language parity checks

go-fmt: ## Format Go files with gofmt -s
	cd go && gofmt -w -s .

go-fmt-check: ## Check Go formatting without modifying files
	@unformatted=$$(cd go && gofmt -l -s .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files:"; echo "$$unformatted"; exit 1; \
	fi

go-fix: ## Apply Go language/stdlib modernizations via go fix
	cd go && go fix ./...

go-vet: ## Run go vet across all Go packages
	cd go && go vet ./...

go-lint: ## Run golangci-lint (SonarQube complexity + gosec/revive/unparam/misspell)
	cd go && golangci-lint run ./...

go-test: ## Run Go unit, property, and Example tests with race detector
	cd go && go test -race ./...

go-doc: ## Render Go package documentation for all public packages
	cd go && go doc ./graph && go doc ./semiring && go doc ./reducer && go doc ./measurement && go doc ./streaming && go doc ./adapter && go doc ./adapter/otel && go doc ./detector && go doc ./domain/routing && go doc ./domain/kron && go doc ./domain/netkat && go doc ./domain/factor && go doc ./domain/viterbi

go-check: go-fmt-check go-vet go-test ## Run Go format check, vet, and race-checked tests

go-bench: ## Run fast daily Go StateReducer benchmarks against seeded DB_PATH
	@test -f "$(DB_PATH)" || { echo "Missing $(DB_PATH); run 'make seed' first."; exit 1; }
	cd go && DGS_DB_PATH="$(abspath $(DB_PATH))" go test -run='^$$' -bench=BenchmarkReduce -benchmem ./internal/sqliteadapter

go-bench-reducer: ## Run fast daily Go semiring scatter-gather and hierarchical benchmarks (split -cpu)
	cd go && go test -run='^$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -cpu=1 ./reducer
	cd go && go test -run='^$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -cpu=4 ./reducer

bench-paper: db-reset seed ## Run full publication-grade sweep (~25-30 min on Apple M2: ~6m Py + ~7m Go SQLite + ~13m Go reducer)
	@set -o pipefail; \
	mkdir -p data/bench; \
	sha=$$(git rev-parse --short HEAD 2>/dev/null || echo unknown); \
	dirty=$$(test -n "$$(git status --porcelain 2>/dev/null)" && echo true || echo false); \
	$(BLAS_ENV) $(UV) run python benchmarks/run_bench.py $(DB_PATH) --no-record --repeats 30 --warmup 3 --min-sample-ms 200 --output data/bench/python_sqlite.json; \
	{ echo "# sha=$$sha dirty=$$dirty gomaxprocs=default cmd=go test -run='^\$$' -bench=BenchmarkReduce -benchmem -count=10 ./internal/sqliteadapter"; \
	  (cd go && DGS_DB_PATH="$(abspath $(DB_PATH))" go test -run='^$$' -bench=BenchmarkReduce -benchmem -count=10 ./internal/sqliteadapter); \
	} | tee data/bench/go_sqlite.txt; \
	for cpu in 1 4 8; do \
	  { echo "# sha=$$sha dirty=$$dirty gomaxprocs=$$cpu cmd=go test -run='^\$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -count=10 -cpu=$$cpu ./reducer"; \
	    (cd go && go test -run='^$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -count=10 -cpu=$$cpu ./reducer); \
	  } | tee "data/bench/go_reducer_cpu$$cpu.txt"; \
	done

benchstat: ## Summarize Go benchmark files with benchstat (or offline exact Mann-Whitney U fallback)
	@if command -v benchstat >/dev/null 2>&1; then \
	  benchstat data/bench/go_sqlite.txt; \
	  benchstat data/bench/go_reducer_cpu1.txt data/bench/go_reducer_cpu4.txt; \
	  benchstat data/bench/go_reducer_cpu1.txt data/bench/go_reducer_cpu8.txt; \
	else \
	  $(UV) run python scripts/benchstat_summary.py data/bench/go_sqlite.txt data/bench/go_reducer_cpu1.txt data/bench/go_reducer_cpu4.txt data/bench/go_reducer_cpu8.txt; \
	  echo ""; \
	  $(UV) run python scripts/benchstat_summary.py --compare data/bench/go_reducer_cpu1.txt data/bench/go_reducer_cpu4.txt; \
	  echo ""; \
	  $(UV) run python scripts/benchstat_summary.py --compare data/bench/go_reducer_cpu1.txt data/bench/go_reducer_cpu8.txt; \
	fi

migrate: ## Apply SQL migrations to DB_PATH (default: data/dgs.db)
	@mkdir -p $(dir $(DB_PATH))
	$(UV) run python -c "import sqlite3; from pathlib import Path; from dgs.db.migrator import apply_migrations; conn = sqlite3.connect('$(DB_PATH)'); applied = apply_migrations(conn); conn.close(); print('applied:', applied)"

db-reset: ## Delete DB_PATH and re-apply all migrations
	rm -f $(DB_PATH)
	$(MAKE) migrate DB_PATH=$(DB_PATH)

seed: migrate ## Seed repeatable benchmark datasets into DB_PATH
	$(UV) run python benchmarks/seed_db.py $(DB_PATH)

bench: ## Run fast daily Python/SQLite benchmarks against DB_PATH
	$(BLAS_ENV) $(UV) run python benchmarks/run_bench.py $(DB_PATH) --repeats 5 --warmup 2 --min-sample-ms 20

learn: ## Build and start the standalone interactive learning app (learn/) at http://localhost:8080
	$(MAKE) -C learn start

clean: ## Remove caches and local SQLite databases
	rm -rf .pytest_cache .ruff_cache data
	find . -type d -name "__pycache__" -prune -exec rm -rf {} +
