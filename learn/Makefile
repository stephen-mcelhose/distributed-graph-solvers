.DEFAULT_GOAL := help
SHELL := /bin/bash

PORT ?= 8080
DIST_DIR := dist

.PHONY: help build start clean

help: ## Show available targets for the standalone learn/ app
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

build: ## Compile Go solver to WebAssembly and assemble static bundle in learn/dist/
	@mkdir -p $(DIST_DIR)
	GOOS=js GOARCH=wasm go build -o $(DIST_DIR)/dgs.wasm ./cmd/wasm
	@GOROOT_DIR="$$(go env GOROOT)"; \
	if [ -f "$$GOROOT_DIR/lib/wasm/wasm_exec.js" ]; then \
		install -m 644 "$$GOROOT_DIR/lib/wasm/wasm_exec.js" $(DIST_DIR)/wasm_exec.js; \
	elif [ -f "$$GOROOT_DIR/misc/wasm/wasm_exec.js" ]; then \
		install -m 644 "$$GOROOT_DIR/misc/wasm/wasm_exec.js" $(DIST_DIR)/wasm_exec.js; \
	else \
		echo "Error: could not locate Go wasm_exec.js under $$GOROOT_DIR"; exit 1; \
	fi
	cp -R web/. $(DIST_DIR)/
	@echo "Built static interactive bundle in learn/$(DIST_DIR)/"

start: build ## Build WASM bundle and start local server at http://localhost:$(PORT)
	go run ./cmd/serve -dir $(DIST_DIR) -port $(PORT)

clean: ## Remove generated static bundle (learn/dist/)
	rm -rf $(DIST_DIR)
