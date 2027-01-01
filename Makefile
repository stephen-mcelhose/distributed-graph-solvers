.DEFAULT_GOAL := help
SHELL := /bin/bash

UV ?= uv
DB_PATH ?= data/dgs.db
SPEC_DIR ?=
SPEC_OUT_FLAG := $(if $(SPEC_DIR),--out-dir $(SPEC_DIR),)
BLAS_ENV := OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1 VECLIB_MAXIMUM_THREADS=1 MKL_NUM_THREADS=1 BLIS_NUM_THREADS=1 NUMEXPR_NUM_THREADS=1

.PHONY: help sync test test-unit test-claims lint fmt fmt-check prose-check domain-check integration-check check \
	specs specs-measurement sql-doc py-doc \
	go-fmt go-fmt-check go-fix go-vet go-lint go-test go-doc go-check go-bench learn-test \
	migrate db-reset seed bench bench-paper benchstat learn clean

help: ## Show available targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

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

domain-check: ## Verify every <domain>.<Symbol> in go/domain/README.md exists in go/domain/<domain>/
	$(UV) run python scripts/check_domain_solvers.py

specs: ## Print all RFC 2119 runnable specs to stdout (pass SPEC_DIR=dir to write files)
	$(UV) run python scripts/generate_specs.py --all $(SPEC_OUT_FLAG)

specs-measurement: ## Print RFC 2119 runnable specs for go/measurement to stdout
	$(UV) run python scripts/generate_specs.py --pkg ./measurement $(SPEC_OUT_FLAG)

sql-doc: ## Render SQLite semiring reducer specifications and verified primary web links
	PYTHONPATH=src python3 -m pydoc dgs.solvers.sql_semiring

py-doc: ## Render Python generic star-semiring specifications and verified primary web links
	PYTHONPATH=src python3 -m pydoc dgs.solvers.semirings

integration-check: ## Run Python -> SQLite -> Go (star-schur) 3-way parity test across all 9 operator kinds
	@tmpdir=$$(mktemp -d); \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	$(UV) run python scripts/seed_parity_fixture.py "$$tmpdir/parity.db" "$$tmpdir/parity.ref.json" && \
	cd go && DGS_PARITY_DB="$$tmpdir/parity.db" DGS_PARITY_REF="$$tmpdir/parity.ref.json" \
		go test -v -race -run TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer ./internal/sqliteadapter

check: lint fmt-check prose-check domain-check test go-check learn-test integration-check ## Run Python + prose + domain-check + Go + learn + 3-way parity checks

go-fmt: ## Format Go files with gofmt -s
	cd go && gofmt -w -s .
	cd learn && gofmt -w -s .

go-fmt-check: ## Check Go formatting without modifying files
	@unformatted=$$(cd go && gofmt -l -s .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files in go/:"; echo "$$unformatted"; exit 1; \
	fi
	@unformatted_learn=$$(cd learn && gofmt -l -s .); \
	if [ -n "$$unformatted_learn" ]; then \
		echo "Unformatted Go files in learn/:"; echo "$$unformatted_learn"; exit 1; \
	fi

go-fix: ## Apply Go language/stdlib modernizations via go fix
	cd go && go fix ./...

go-vet: ## Run go vet across all Go packages
	cd go && go vet ./...

go-lint: ## Run golangci-lint (complexity + gosec/revive/unparam/misspell)
	cd go && golangci-lint run ./...

go-test: ## Run Go unit, property, and Example tests with race detector
	cd go && go test -race ./...

learn-test: ## Run Go vet and tests for the interactive playground (learn/)
	cd learn && go vet ./... && go test ./...

go-doc: ## Render Go package documentation for all public packages in go/
	cd go && go doc ./measurement && go doc ./adapter && go doc ./adapter/otel && go doc ./detector && go doc ./domain/routing && go doc ./domain/pipeline && go doc ./domain/agent && go doc ./domain/kron && go doc ./domain/netkat && go doc ./domain/factor && go doc ./domain/viterbi

go-check: go-fmt-check go-vet go-test ## Run Go format check, vet, and race-checked tests

go-bench: ## Run fast daily Go StateReducer benchmarks against seeded DB_PATH
	@test -f "$(DB_PATH)" || { echo "Missing $(DB_PATH); run 'make seed' first."; exit 1; }
	cd go && DGS_DB_PATH="$(abspath $(DB_PATH))" go test -run='^$$' -bench=BenchmarkReduce -benchmem ./internal/sqliteadapter

bench-paper: db-reset seed ## Run Python/SQLite and Go/SQLite publication benchmarks (core reducer benchmarks live in star-schur)
	@set -o pipefail; \
	mkdir -p data/bench; \
	sha=$$(git rev-parse --short HEAD 2>/dev/null || echo unknown); \
	dirty=$$(test -n "$$(git status --porcelain 2>/dev/null)" && echo true || echo false); \
	$(BLAS_ENV) $(UV) run python benchmarks/run_bench.py $(DB_PATH) --no-record --repeats 30 --warmup 3 --min-sample-ms 200 --output data/bench/python_sqlite.json; \
	{ echo "# sha=$$sha dirty=$$dirty gomaxprocs=default cmd=go test -run='^\$$' -bench=BenchmarkReduce -benchmem -count=10 ./internal/sqliteadapter"; \
	  (cd go && DGS_DB_PATH="$(abspath $(DB_PATH))" go test -run='^$$' -bench=BenchmarkReduce -benchmem -count=10 ./internal/sqliteadapter); \
	} | tee data/bench/go_sqlite.txt

benchstat: ## Summarize Go benchmark files with benchstat (or offline exact Mann-Whitney U fallback)
	@if command -v benchstat >/dev/null 2>&1; then \
	  benchstat data/bench/go_sqlite.txt; \
	else \
	  $(UV) run python scripts/benchstat_summary.py data/bench/go_sqlite.txt; \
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
