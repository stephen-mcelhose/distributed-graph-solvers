.DEFAULT_GOAL := help

UV ?= uv
DB_PATH ?= data/dgs.db
SPEC_DIR ?= docs/specs

.PHONY: help sync test test-unit test-claims lint fmt fmt-check prose-check integration-check check \
	specs specs-graph specs-semiring specs-reducer specs-measurement sql-doc py-doc \
	go-fmt go-fmt-check go-fix go-vet go-lint go-test go-doc go-check go-bench go-bench-reducer \
	migrate db-reset seed bench bench-paper clean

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

sql-doc: ## Render SQLite semiring reducer specifications and verified primary web links
	PYTHONPATH=src python3 -m pydoc dgs.solvers.sql_semiring

py-doc: ## Render Python generic star-semiring specifications and verified primary web links
	PYTHONPATH=src python3 -m pydoc dgs.solvers.semirings

integration-check: ## Run Python -> SQLite -> Go cross-language parity test across all 9 OperatorFamilies
	@tmpdir=$$(mktemp -d); \
	trap 'rm -rf "$$tmpdir"' EXIT; \
	$(UV) run python scripts/seed_parity_fixture.py "$$tmpdir/parity.db" "$$tmpdir/parity.ref.json" && \
	cd go && DGS_PARITY_DB="$$tmpdir/parity.db" DGS_PARITY_REF="$$tmpdir/parity.ref.json" \
		go test -v -race -run TestCrossLanguageParity_PythonSeededSQLiteMatchesGoReducer ./internal/sqliteadapter

check: lint fmt-check prose-check test go-check integration-check ## Run Python + prose + Go + cross-language parity checks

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

go-doc: ## Render Go package documentation for public packages
	cd go && go doc ./graph && go doc ./reducer && go doc ./measurement

go-check: go-fmt-check go-vet go-test ## Run Go format check, vet, and race-checked tests

go-bench: ## Run fast daily Go StateReducer benchmarks against seeded DB_PATH
	@test -f "$(DB_PATH)" || { echo "Missing $(DB_PATH); run 'make seed' first."; exit 1; }
	cd go && DGS_DB_PATH="$(abspath $(DB_PATH))" go test -run='^$$' -bench=BenchmarkReduce -benchmem ./internal/sqliteadapter

go-bench-reducer: ## Run fast daily Go semiring scatter-gather and hierarchical benchmarks
	cd go && go test -run='^$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -cpu=1,4 ./reducer

bench-paper: seed ## Run full publication-grade benchmark sweep (30 Py samples + Go -count=10, split -cpu=1/4/8)
	@mkdir -p data/bench
	OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1 VECLIB_MAXIMUM_THREADS=1 $(UV) run python benchmarks/run_bench.py $(DB_PATH) --repeats 30 --warmup 3 --output data/bench/python_sqlite.json
	cd go && DGS_DB_PATH="$(abspath $(DB_PATH))" go test -run='^$$' -bench=BenchmarkReduce -benchmem -count=10 ./internal/sqliteadapter | tee ../data/bench/go_sqlite.txt
	cd go && go test -run='^$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -count=10 -cpu=1 ./reducer | tee ../data/bench/go_reducer_cpu1.txt
	cd go && go test -run='^$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -count=10 -cpu=4 ./reducer | tee ../data/bench/go_reducer_cpu4.txt
	cd go && go test -run='^$$' -bench='Benchmark(ReduceSemiring|Hierarchical1000Node)' -benchmem -count=10 -cpu=8 ./reducer | tee ../data/bench/go_reducer_cpu8.txt

migrate: ## Apply SQL migrations to DB_PATH (default: data/dgs.db)
	@mkdir -p $(dir $(DB_PATH))
	$(UV) run python -c "import sqlite3; from pathlib import Path; from dgs.db.migrator import apply_migrations; conn = sqlite3.connect('$(DB_PATH)'); applied = apply_migrations(conn); conn.close(); print('applied:', applied)"

db-reset: ## Delete DB_PATH and re-apply all migrations
	rm -f $(DB_PATH)
	$(MAKE) migrate DB_PATH=$(DB_PATH)

seed: migrate ## Seed repeatable benchmark datasets into DB_PATH
	$(UV) run python benchmarks/seed_db.py $(DB_PATH)

bench: ## Run benchmarks against DB_PATH
	$(UV) run python benchmarks/run_bench.py $(DB_PATH)

clean: ## Remove caches and local SQLite databases
	rm -rf .pytest_cache .ruff_cache data
	find . -type d -name "__pycache__" -prune -exec rm -rf {} +
