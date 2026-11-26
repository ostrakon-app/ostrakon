.PHONY: help dev dev-env dev-logs dev-down dev-clean seed-geo \
        build build-api build-web test test-api test-web test-scripts openapi clean

.DEFAULT_GOAL := help

COMPOSE_DEV := docker compose -f docker/docker-compose.yml -f docker/docker-compose.dev.yml

# Host ports published by docker/docker-compose.dev.yml (web, api); keep in sync with it.
DEV_WEB_PORT := 5173
DEV_API_PORT := 3001

help: ## Show this help
	@echo "Ostrakon"
	@echo ""
	@echo "  dev            Start dev environment (hot reload)"
	@echo "  dev-logs       Follow dev logs"
	@echo "  dev-down       Stop dev environment"
	@echo "  dev-clean      Stop + remove volumes"
	@echo "  seed-geo       Seed geolocated dev events (ARGS=...)"
	@echo ""
	@echo "  build          Build API + web"
	@echo "  build-api      Build API binary"
	@echo "  build-web      Build web assets"
	@echo "  test           Run all tests"
	@echo "  test-api       Run API tests"
	@echo "  test-web       Run web tests"
	@echo "  test-scripts   Test the API image entrypoint, check Caddy redaction sync"
	@echo "  openapi        Regenerate api/docs + docs/openapi.json"
	@echo ""
	@echo "  clean          Clean everything"

dev-env: ## Create docker/.env with a random dev JWT secret if missing (git-ignored)
	@grep -qs "^OSTRAKON_DEV_JWT_SECRET=." docker/.env || { \
		echo "OSTRAKON_DEV_JWT_SECRET=$$(openssl rand -hex 32)" >> docker/.env; \
		echo "Generated OSTRAKON_DEV_JWT_SECRET in docker/.env"; }

dev: dev-env ## Start development environment with hot reload
	$(COMPOSE_DEV) up -d --build
	@echo "Dev: http://localhost:$(DEV_WEB_PORT) | API: http://localhost:$(DEV_API_PORT)"

dev-logs: dev-env ## Follow development logs
	$(COMPOSE_DEV) logs -f

dev-down: dev-env ## Stop development environment
	$(COMPOSE_DEV) down

dev-clean: dev-env ## Stop and remove development volumes
	$(COMPOSE_DEV) down -v

seed-geo: ## Seed geolocated dev events (ARGS="--account <uuid>|--trigger <id|slug> --count 500")
	@$(MAKE) -C api seed-geo ARGS="$(ARGS)"

build: build-api build-web ## Build API + web

build-api: ## Build API binary
	@$(MAKE) -C api build

build-web: ## Build web assets
	@$(MAKE) -C web build

test: test-api test-web test-scripts ## Run all tests

test-api: ## Run API tests
	@$(MAKE) -C api test

test-web: ## Run web tests
	@$(MAKE) -C web test

test-scripts: ## Test the API image entrypoint, check the Caddy redaction snippets match
	@scripts/test-entrypoint.sh
	@scripts/check-caddy-redaction.sh

openapi: ## Regenerate Swagger docs and docs/openapi.json (web API reference)
	@$(MAKE) -C api openapi

clean: ## Clean everything
	$(COMPOSE_DEV) down -v 2>/dev/null || true
	@$(MAKE) -C api clean 2>/dev/null || true
	@$(MAKE) -C web clean 2>/dev/null || true
