.PHONY: build build-cli run test test-integration test-coverage clean \
        migrate-up migrate-down migrate-status migrate-force migrate-create \
        migrate-up-dev migrate-down-dev migrate-status-dev seed-geo \
        swagger openapi help

BINARY_NAME := becounted
BINDIR      := ./bin
COMPOSE_DEV := docker compose -f ../docker/docker-compose.yml -f ../docker/docker-compose.dev.yml

.DEFAULT_GOAL := help

help: ## Show this help
	@echo "API"
	@echo ""
	@echo "  build            Build binary"
	@echo "  build-cli        Build bctl CLI"
	@echo "  run              Run server locally"
	@echo "  test             Run all tests"
	@echo "  test-integration Run integration tests (requires Docker)"
	@echo "  test-coverage    Tests + coverage HTML"
	@echo "  clean            Remove build artifacts"
	@echo ""
	@echo "  migrate-up       Apply pending migrations"
	@echo "  migrate-down     Rollback last migration"
	@echo "  migrate-status   Show migration state"
	@echo "  migrate-create   Create new migration"
	@echo "  migrate-up-dev   Apply pending migrations on the dev DB (requires make dev)"
	@echo "  migrate-down-dev Rollback last migration on the dev DB"
	@echo "  migrate-status-dev Show migration state of the dev DB"
	@echo ""
	@echo "  swagger          Generate Swagger docs"
	@echo "  openapi          Generate Swagger docs + sync docs/openapi.json (web API reference)"

build: swagger ## Build the application binary
	@go build -o $(BINDIR)/$(BINARY_NAME) ./cmd/api

build-cli: ## Build the bctl CLI binary
	@go build -o $(BINDIR)/bctl -ldflags "\
		-X main.Version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev) \
		-X main.Commit=$$(git rev-parse HEAD 2>/dev/null || echo unknown) \
		-X main.BuildDate=$$(date -u +%Y-%m-%dT%H:%M:%SZ)" ./cmd/bctl

run: swagger ## Run the API server locally
	@go run ./cmd/api serve

test: ## Run all tests
	@go test -v ./...

test-integration: ## Run integration tests (requires Docker)
	@go test -tags integration ./...

test-coverage: ## Run tests with coverage
	@go test -v -coverprofile=coverage.out ./...
	@go tool cover -html=coverage.out -o coverage.html

clean: ## Remove build artifacts
	@rm -rf $(BINDIR)/ docs/docs.go docs/swagger.json docs/swagger.yaml tmp/

# ==============================================================================
# Database Migrations
# ==============================================================================

migrate-up: ## Apply all pending migrations
	@go run ./cmd/api migrate up

migrate-down: ## Rollback the last migration
	@go run ./cmd/api migrate down

migrate-status: ## Show current migration status
	@go run ./cmd/api migrate status

migrate-force: ## Force set migration version (usage: make migrate-force VERSION=<n>)
	@test -n "$(VERSION)" || (echo "Usage: make migrate-force VERSION=<number>" && exit 1)
	@go run ./cmd/api migrate force $(VERSION)

migrate-create: ## Create a new migration file
	@read -p "Migration name: " name; \
	go run github.com/golang-migrate/migrate/v4/cmd/migrate@latest create -ext sql -dir migrations -seq $$name

migrate-up-dev: ## Apply pending migrations on the dev database (requires `make dev`)
	@$(COMPOSE_DEV) exec -T api go run ./cmd/api migrate up

migrate-down-dev: ## Rollback the last migration on the dev database (requires `make dev`)
	@$(COMPOSE_DEV) exec -T api go run ./cmd/api migrate down

migrate-status-dev: ## Show migration state of the dev database (requires `make dev`)
	@$(COMPOSE_DEV) exec -T api go run ./cmd/api migrate status

seed-geo: ## Seed geolocated dev events (requires `make dev`; ARGS="--account <uuid> --count 500")
	@$(COMPOSE_DEV) exec -T api go run ./cmd/api seed geo $(ARGS)

# ==============================================================================
# Swagger Documentation
# ==============================================================================

swagger: ## Generate Swagger documentation
	@go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/api/main.go -o docs --parseInternal

# docs/openapi.json is the web API reference input (web/Dockerfile): a plain copy of the
# swag output, never edited by hand. CI (openapi-check.yml) fails when it drifts.
openapi: swagger ## Generate Swagger docs and sync docs/openapi.json
	@cp docs/swagger.json ../docs/openapi.json
