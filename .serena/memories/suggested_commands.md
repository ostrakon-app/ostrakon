# Becounted Suggested Commands

## Development Commands

### Build & Run
```bash
# Build the application
make build

# Run the API server (development mode)
make run

# Run tests
make test

# Clean build artifacts
make clean
```

### Database Migrations
```bash
# Apply all pending migrations
make migrate-up

# Rollback the last migration
make migrate-down

# Show current migration status
make migrate-status

# Force set migration version
make migrate-force VERSION=<n>

# Create a new migration file
make migrate-create
```

### Swagger Documentation
```bash
# Generate Swagger documentation
make swagger

# Install swag CLI globally
make swagger-install

# Format Swagger annotations
make swagger-fmt
```

## Docker Commands

### Development (PostgreSQL + Redis)
```bash
# Start development services
make docker-up

# Stop development services
make docker-down

# View logs
make docker-logs
```

### Production (All services including API)
```bash
# Start production stack
make docker-prod-up

# Stop production stack
make docker-prod-down

# View production logs
make docker-prod-logs
```

### Utilities
```bash
# Reset database (removes volumes)
make docker-clean

# Rebuild API Docker image
make docker-build
```

## Go Commands (Direct)
```bash
# Run API server directly
go run ./cmd/api serve

# Run migrations directly
go run ./cmd/api migrate up
go run ./cmd/api migrate down
go run ./cmd/api migrate status

# Download dependencies
go mod download

# Tidy dependencies
go mod tidy

# Format code
go fmt ./...

# Vet code
go vet ./...
```

## Linux Utilities
```bash
# Git operations
git status
git diff
git add .
git commit -m "message"

# File operations
ls -la
find . -name "*.go"
grep -r "pattern" .

# Process management
docker ps
docker logs <container>
```
