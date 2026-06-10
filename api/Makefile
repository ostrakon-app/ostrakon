.PHONY: build run test test-coverage clean \
        migrate-up migrate-down migrate-status migrate-force migrate-create \
        swagger swagger-fmt docker-build docker-push lint fmt help

# ==============================================================================
# Variables
# ==============================================================================
BINARY_NAME := becounted
BINDIR      := ./bin
REGISTRY    := 192.0.2.10:5000
IMAGE_NAME  := $(REGISTRY)/becounted-api

# ==============================================================================
# Development
# ==============================================================================

build: swagger ## Build the application binary
	@echo "Building $(BINARY_NAME)..."
	@go build -o $(BINDIR)/$(BINARY_NAME) ./cmd/api

build-cli: ## Build the bctl CLI binary
	@echo "Building bctl..."
	@go build -o $(BINDIR)/bctl -ldflags "-X main.Version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" ./cmd/cli

run: swagger ## Run the API server locally
	@go run ./cmd/api serve

test: ## Run all tests
	@go test -v ./...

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

# ==============================================================================
# Swagger Documentation
# ==============================================================================

swagger: ## Generate Swagger documentation
	@go run github.com/swaggo/swag/cmd/swag@latest init -g cmd/api/main.go -o docs --parseInternal

swagger-fmt: ## Format Swagger annotations
	@go run github.com/swaggo/swag/cmd/swag@latest fmt -g cmd/api/main.go

# ==============================================================================
# Docker (Image Build Only - Orchestration at Root)
# ==============================================================================

docker-build: ## Build Docker image
	@echo "Building Docker image..."
	docker build -t $(IMAGE_NAME):latest .

docker-push: docker-build ## Build and push Docker image to registry
	@echo "Pushing to registry..."
	docker push $(IMAGE_NAME):latest

# ==============================================================================
# Lint & Format
# ==============================================================================

lint: ## Run linter
	@golangci-lint run ./... 2>/dev/null || echo "golangci-lint not installed"

fmt: ## Format code
	@go fmt ./...

# ==============================================================================
# Help
# ==============================================================================

help: ## Show this help
	@echo "API Makefile - Build and development commands"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  %-20s %s\n", $$1, $$2}'
