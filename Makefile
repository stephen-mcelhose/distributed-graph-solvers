.DEFAULT_GOAL := help

UV ?= uv
DB_PATH ?= data/dgs.db

.PHONY: help sync test test-unit test-claims lint fmt fmt-check check go-test go-check go-bench migrate db-reset seed bench clean

help: ## Show available targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

sync: ## Install/sync Python dependencies via uv
	$(UV) sync

test: ## Run full pytest suite
	$(UV) run pytest

test-unit: ## Run unit tests only
	$(UV) run pytest tests/unit

test-claims: ## Run falsifiable claim tests (C-01 .. C-11)
	$(UV) run pytest tests/claims

lint: ## Run ruff linter
	$(UV) run ruff check src tests benchmarks

fmt: ## Format Python files with ruff
	$(UV) run ruff format src tests benchmarks

fmt-check: ## Check Python formatting without modifying files
	$(UV) run ruff format --check src tests benchmarks

check: lint fmt-check test go-check ## Run Python + Go lint, format check, and tests

go-test: ## Run Go unit tests with race detector
	cd go && go test -race ./...

go-check: ## Run Go vet and race-checked tests
	cd go && go vet ./... && go test -race ./...

go-bench: ## Run Go StateReducer benchmarks against seeded DB_PATH
	cd go && DGS_DB_PATH="$(abspath $(DB_PATH))" go test -run='^$$' -bench=BenchmarkReduce -benchmem ./internal/sqliteadapter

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
