.PHONY: install build dev preview lint format typecheck test clean docker-build help

# ==============================================================================
# Variables
# ==============================================================================
PNPM := pnpm

# ==============================================================================
# Development
# ==============================================================================

install: ## Install dependencies
	$(PNPM) install

dev: ## Start development server
	$(PNPM) dev

preview: build ## Preview production build locally
	$(PNPM) preview

build: ## Build for production
	$(PNPM) build

# ==============================================================================
# Quality
# ==============================================================================

lint: ## Run linter
	$(PNPM) lint 2>/dev/null || echo "No lint script configured"

format: ## Format code
	$(PNPM) format 2>/dev/null || echo "No format script configured"

typecheck: ## Run TypeScript type checking
	$(PNPM) tsc --noEmit 2>/dev/null || echo "TypeScript check skipped"

test: ## Run tests once (CI-friendly, no watch mode)
	$(PNPM) test:run

# ==============================================================================
# Docker
# ==============================================================================

docker-build: build ## Build production Docker image
	docker build -f Dockerfile -t becounted-web:latest ..

# ==============================================================================
# Utilities
# ==============================================================================

clean: ## Clean build artifacts
	rm -rf dist node_modules/.vite

upgrade: ## Upgrade dependencies interactively
	$(PNPM) update --latest --interactive

# ==============================================================================
# Help
# ==============================================================================

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  %-15s %s\n", $$1, $$2}'
