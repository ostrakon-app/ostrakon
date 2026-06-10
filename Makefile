.PHONY: help dev dev-logs dev-down dev-clean \
        prod prod-build prod-down prod-logs prod-restart \
        api-build api-test api-swagger web-build web-lint \
        clean status shell-api shell-web shell-db

# ==============================================================================
# Variables
# ==============================================================================
COMPOSE_DEV  := docker compose -f docker/docker-compose.yml -f docker/docker-compose.dev.yml
COMPOSE_PROD := docker compose -f docker/docker-compose.yml -f docker/docker-compose.prod.yml

# Colors
CYAN   := \033[36m
GREEN  := \033[32m
YELLOW := \033[33m
RESET  := \033[0m

# ==============================================================================
# Development Commands
# ==============================================================================

.DEFAULT_GOAL := help

help: ## Show this help
	@echo "$(CYAN)BeCounted - Monorepo Management$(RESET)"
	@echo ""
	@echo "$(YELLOW)Development:$(RESET)"
	@echo "  $(GREEN)dev$(RESET)              Start development environment with hot reload"
	@echo "  $(GREEN)dev-logs$(RESET)         Follow development logs"
	@echo "  $(GREEN)dev-down$(RESET)         Stop development environment"
	@echo "  $(GREEN)dev-clean$(RESET)        Stop and remove development volumes"
	@echo ""
	@echo "$(YELLOW)Production:$(RESET)"
	@echo "  $(GREEN)prod$(RESET)             Start production environment"
	@echo "  $(GREEN)prod-build$(RESET)       Build production images locally"
	@echo "  $(GREEN)prod-down$(RESET)        Stop production environment"
	@echo "  $(GREEN)prod-logs$(RESET)        Follow production logs"
	@echo ""
	@echo "$(YELLOW)Builds:$(RESET)"
	@echo "  $(GREEN)api-build$(RESET)        Build API binary"
	@echo "  $(GREEN)api-test$(RESET)         Run API tests"
	@echo "  $(GREEN)web-build$(RESET)        Build web assets"
	@echo ""
	@echo "$(YELLOW)Utilities:$(RESET)"
	@echo "  $(GREEN)shell-api$(RESET)        Open shell in API container"
	@echo "  $(GREEN)shell-web$(RESET)        Open shell in Web container"
	@echo "  $(GREEN)shell-db$(RESET)         Open psql in database container"
	@echo "  $(GREEN)status$(RESET)           Show status of all services"
	@echo "  $(GREEN)clean$(RESET)            Clean all build artifacts and volumes"

dev: ## Start development environment with hot reload
	$(COMPOSE_DEV) up -d --build
	@echo ""
	@echo "$(GREEN)Development environment started$(RESET)"
	@echo "  Web: http://localhost:5173"
	@echo "  API: http://localhost:3000"
	@echo "  DB:  localhost:5432"
	@echo "  Redis: localhost:6379"

dev-logs: ## Follow development logs
	$(COMPOSE_DEV) logs -f

dev-down: ## Stop development environment
	$(COMPOSE_DEV) down

dev-clean: ## Stop and remove development volumes
	$(COMPOSE_DEV) down -v

# ==============================================================================
# Production Commands
# ==============================================================================

prod: ## Start production environment
	$(COMPOSE_PROD) up -d
	@echo ""
	@echo "$(GREEN)Production environment started$(RESET)"
	@echo "  Access: https://$${DOMAIN:-localhost}"

prod-build: ## Build production images locally
	docker build -t registry.example.com/becounted-api:latest ./api
	docker build -t registry.example.com/becounted-web:latest ./web
	@echo "$(GREEN)All images built$(RESET)"

prod-down: ## Stop production environment
	$(COMPOSE_PROD) down

prod-logs: ## Follow production logs
	$(COMPOSE_PROD) logs -f

prod-restart: ## Restart production services
	$(COMPOSE_PROD) restart

# ==============================================================================
# Build Commands
# ==============================================================================

api-build: ## Build API binary
	@$(MAKE) -C api build

api-test: ## Run API tests
	@$(MAKE) -C api test

api-swagger: ## Generate API swagger docs
	@$(MAKE) -C api swagger

web-build: ## Build web assets
	@$(MAKE) -C web build

web-lint: ## Lint web code
	@$(MAKE) -C web lint

# ==============================================================================
# Utilities
# ==============================================================================

clean: ## Clean all build artifacts and volumes
	$(COMPOSE_DEV) down -v 2>/dev/null || true
	$(COMPOSE_PROD) down -v 2>/dev/null || true
	@$(MAKE) -C api clean 2>/dev/null || true
	@$(MAKE) -C web clean 2>/dev/null || true
	@echo "$(GREEN)Cleaned$(RESET)"

status: ## Show status of all services
	@echo "$(CYAN)=== Docker Compose Status ===$(RESET)"
	@docker compose ls 2>/dev/null || true
	@echo ""
	@echo "$(CYAN)=== Running Containers ===$(RESET)"
	@docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}" 2>/dev/null || true

shell-api: ## Open shell in API container
	docker exec -it becounted-api-dev /bin/sh

shell-web: ## Open shell in Web container
	docker exec -it becounted-web-dev /bin/sh

shell-db: ## Open psql in database container
	docker exec -it becounted-db psql -U becounted -d becounted
