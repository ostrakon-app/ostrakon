.PHONY: help dev dev-logs dev-down dev-clean \
        prod prod-build prod-down prod-logs prod-restart \
        api-build api-test api-swagger web-build web-lint \
        docker-build-api docker-build-web docker-build-all \
        push-api push-web push pull-api pull-web pull release \
        ai-up ai-down ai-logs \
        submodule-init submodule-update submodule-pull submodule-push submodule-status \
        clean status shell-api shell-web shell-db

# ==============================================================================
# Variables
# ==============================================================================
COMPOSE_DEV  := docker compose -f docker-compose.yml -f docker-compose.dev.yml
COMPOSE_PROD := docker compose -f docker-compose.yml -f docker-compose.prod.yml
COMPOSE_AI   := docker compose -f docker-compose.ai.yml

# Registry configuration
REGISTRY     ?= 192.0.2.10:5000
API_IMAGE    := $(REGISTRY)/becounted-api
WEB_IMAGE    := $(REGISTRY)/becounted-web
TAG          ?= latest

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
	@echo "  $(GREEN)prod-build$(RESET)       Build all production images"
	@echo "  $(GREEN)prod-down$(RESET)        Stop production environment"
	@echo "  $(GREEN)prod-logs$(RESET)        Follow production logs"
	@echo ""
	@echo "$(YELLOW)Submodule Builds:$(RESET)"
	@echo "  $(GREEN)api-build$(RESET)        Build API binary and Docker image"
	@echo "  $(GREEN)api-test$(RESET)         Run API tests"
	@echo "  $(GREEN)web-build$(RESET)        Build web assets"
	@echo ""
	@echo "$(YELLOW)Registry ($(REGISTRY)):$(RESET)"
	@echo "  $(GREEN)docker-build-all$(RESET) Build all Docker images"
	@echo "  $(GREEN)push$(RESET)             Push all images to registry"
	@echo "  $(GREEN)pull$(RESET)             Pull all images from registry"
	@echo "  $(GREEN)release$(RESET)          Build and push all images"
	@echo ""
	@echo "$(YELLOW)Git Submodules:$(RESET)"
	@echo "  $(GREEN)submodule-init$(RESET)   Initialize and clone submodules"
	@echo "  $(GREEN)submodule-update$(RESET) Update submodules to latest"
	@echo "  $(GREEN)submodule-status$(RESET) Show submodule status"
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

prod-build: ## Build all production images
	@$(MAKE) -C api docker-build
	@$(MAKE) -C web build
	@echo "$(GREEN)All images built$(RESET)"

prod-down: ## Stop production environment
	$(COMPOSE_PROD) down

prod-logs: ## Follow production logs
	$(COMPOSE_PROD) logs -f

prod-restart: ## Restart production services
	$(COMPOSE_PROD) restart

# ==============================================================================
# Build Commands (delegate to submodules)
# ==============================================================================

api-build: ## Build API binary and Docker image
	@$(MAKE) -C api build docker-build

api-test: ## Run API tests
	@$(MAKE) -C api test

api-swagger: ## Generate API swagger docs
	@$(MAKE) -C api swagger

web-build: ## Build web assets
	@$(MAKE) -C web build

web-lint: ## Lint web code
	@$(MAKE) -C web lint

# ==============================================================================
# Docker Image Management
# ==============================================================================

docker-build-api: ## Build API Docker image
	@echo "$(CYAN)Building API image...$(RESET)"
	docker build -t $(API_IMAGE):$(TAG) ./api
	@echo "$(GREEN)API image built: $(API_IMAGE):$(TAG)$(RESET)"

docker-build-web: web-build ## Build Web Docker image (builds assets first)
	@echo "$(CYAN)Building Web image...$(RESET)"
	docker build -t $(WEB_IMAGE):$(TAG) ./web
	@echo "$(GREEN)Web image built: $(WEB_IMAGE):$(TAG)$(RESET)"

docker-build-all: docker-build-api docker-build-web ## Build all Docker images
	@echo "$(GREEN)All images built$(RESET)"

push-api: ## Push API image to registry
	@echo "$(CYAN)Pushing API image to $(REGISTRY)...$(RESET)"
	docker push $(API_IMAGE):$(TAG)
	@echo "$(GREEN)API image pushed$(RESET)"

push-web: ## Push Web image to registry
	@echo "$(CYAN)Pushing Web image to $(REGISTRY)...$(RESET)"
	docker push $(WEB_IMAGE):$(TAG)
	@echo "$(GREEN)Web image pushed$(RESET)"

push: push-api push-web ## Push all images to registry
	@echo "$(GREEN)All images pushed to $(REGISTRY)$(RESET)"

pull-api: ## Pull API image from registry
	docker pull $(API_IMAGE):$(TAG)

pull-web: ## Pull Web image from registry
	docker pull $(WEB_IMAGE):$(TAG)

pull: pull-api pull-web ## Pull all images from registry
	@echo "$(GREEN)All images pulled from $(REGISTRY)$(RESET)"

release: docker-build-all push ## Build and push all images (release)
	@echo "$(GREEN)Release complete: $(TAG)$(RESET)"

# ==============================================================================
# AI Services
# ==============================================================================

ai-build: ## Build AI service images
	@echo "$(CYAN)Building AI service images...$(RESET)"
	$(COMPOSE_AI) build
	@echo "$(GREEN)AI service images built$(RESET)"

ai-up: ## Start AI services (Serena)
	@docker network inspect ai-network >/dev/null 2>&1 || docker network create ai-network
	$(COMPOSE_AI) up -d --build

ai-down: ## Stop AI services
	$(COMPOSE_AI) down

ai-logs: ## Follow AI service logs
	$(COMPOSE_AI) logs -f

# ==============================================================================
# Git Submodule Management
# ==============================================================================

submodule-init: ## Initialize and clone submodules
	git submodule init
	git submodule update --init --recursive

submodule-update: ## Update submodules to latest remote
	git submodule update --remote --merge

submodule-pull: ## Pull in each submodule
	git submodule foreach 'git pull origin $$(git rev-parse --abbrev-ref HEAD)'

submodule-push: ## Push changes in all submodules
	git submodule foreach 'git push origin $$(git rev-parse --abbrev-ref HEAD)'

submodule-status: ## Show submodule status
	@echo "$(CYAN)=== Submodule Status ===$(RESET)"
	@git submodule status
	@echo ""
	@git submodule foreach 'echo "$(YELLOW)$$name$(RESET)" && git status -s'

submodule-checkout-main: ## Checkout main in all submodules
	git submodule foreach 'git checkout main 2>/dev/null || git checkout master'

commit-submodules: ## Commit submodule reference updates
	git add api web
	git commit -m "chore: update submodules"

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
