# Makefile — realtime-order-cdc
#
# NOTE: Claude Code never runs these targets. They exist for the developer
# (you) to run inside WSL. Targets not yet implemented print a reminder of
# which phase/step will add them, so `make` always stays usable.

SHELL := /bin/bash

# Load .env (if present) so DATABASE_URL etc. are available to targets.
# This MUST come before any variable that references these values (e.g. GOOSE),
# because `:=` expands immediately at the line where it is defined.
ifneq (,$(wildcard .env))
include .env
export
endif

COMPOSE := docker compose --env-file .env -f infra/docker-compose.yml
ORDER_API := ./services/order-api
MIGRATIONS_DIR := services/order-api/migrations
GOOSE := goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)"

.PHONY: help up down reset logs migrate migrate-down migrate-status migrate-create \
        seed generate tidy run test test-integration lint connector dbt load demo

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

## ---- local stack (Phase 1: Postgres + Redis) ----
up: ## Start the local stack in the background
	$(COMPOSE) up -d

down: ## Stop the stack (keeps data volumes)
	$(COMPOSE) down

reset: ## Stop the stack AND delete data volumes (DESTRUCTIVE)
	$(COMPOSE) down -v

logs: ## Tail stack logs
	$(COMPOSE) logs -f

## ---- database ----
migrate: ## Apply all pending migrations
	$(GOOSE) up

migrate-down: ## Roll back the most recent migration
	$(GOOSE) down

migrate-status: ## Show which migrations have been applied
	$(GOOSE) status

migrate-create: ## Create a new SQL migration: make migrate-create name=add_foo
	goose -dir $(MIGRATIONS_DIR) create $(name) sql

seed: ## Load seed data (~50 products, ~200 users)
	@echo "seed: not implemented yet (Phase 1, step 5)"

## ---- Go ----
generate: ## Generate type-safe Go code from SQL (sqlc)
	cd $(ORDER_API) && sqlc generate

run: ## Run the API locally (loads .env via the Makefile)
	cd $(ORDER_API) && go run ./cmd/order-api

tidy: ## Tidy module dependencies
	cd $(ORDER_API) && go mod tidy

test: ## Run unit tests
	cd $(ORDER_API) && go test ./...

test-integration: ## Run integration tests (testcontainers-go)
	cd $(ORDER_API) && go test -tags=integration ./...

lint: ## Run golangci-lint
	cd $(ORDER_API) && golangci-lint run ./...

## ---- later phases ----
connector: ## Register the Debezium connector
	@echo "connector: not implemented yet (Phase 2)"

dbt: ## Run dbt build
	@echo "dbt: not implemented yet (Phase 4)"

load: ## Run the k6 load test
	@echo "load: not implemented yet (Phase 6)"

demo: ## Run the scripted walkthrough
	@echo "demo: not implemented yet (Phase 7)"
