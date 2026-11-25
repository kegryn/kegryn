.DEFAULT_GOAL := help
SHELL := /bin/sh

.PHONY: help setup check test lint format-check compose-config runtime-setup client-setup

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

setup: runtime-setup client-setup ## Install runtime and client dependencies
	@cd server && go mod download

runtime-setup: ## Install Python runtime dependencies and dev tools
	@uv sync --project runtime --group dev --locked

client-setup: ## Install client workspace dependencies
	@cd clients && bun install --frozen-lockfile

check: lint test ## Run all available static checks and tests

lint: ## Run Python, client, and Go formatting/static checks
	@uv run --project runtime ruff check runtime
	@cd clients && bun run lint
	@test -z "$$(gofmt -l server)"

test: ## Run Python, client typechecks, and Go tests
	@uv run --project runtime pytest runtime/tests
	@cd clients && bun run typecheck
	@cd server && go test ./...

format-check: ## Verify Python and Go formatting (client formatting is checked by Biome lint)
	@uv run --project runtime ruff format --check runtime
	@test -z "$$(gofmt -l server)"

compose-config: ## Validate the compose configuration using the local .env
	@docker compose config -q
