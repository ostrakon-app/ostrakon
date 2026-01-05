# Becounted Task Completion Checklist

When completing a coding task in becounted, verify the following:

## Before Committing

### 1. Code Quality
- [ ] Code follows the project conventions (see `code_style_conventions.md`)
- [ ] No unused imports or variables
- [ ] Proper error handling

### 2. Build Verification
```bash
# Must pass without errors
go build ./...
go vet ./...
```

### 3. Tests (when applicable)
```bash
# Run all tests
make test
# or
go test -v ./...
```

### 4. API Changes
If modifying API endpoints:
- [ ] Update Swagger annotations in handler functions
- [ ] Regenerate Swagger docs: `make swagger`
- [ ] Verify documentation at `/swagger/`

### 5. Database Changes
If modifying database schema:
- [ ] Create new migration files: `make migrate-create`
- [ ] Write both `.up.sql` and `.down.sql` files
- [ ] Test migration: `make migrate-up` then `make migrate-down`
- [ ] Update repository interfaces in `internal/core/port/`

### 6. Configuration Changes
If adding new config options:
- [ ] Update `internal/config/config.go`
- [ ] Update `config.yaml.example` with new options

## After Committing

### Verify Local Stack
```bash
# Restart services if needed
make docker-down
make docker-up

# Run the server
make run

# Test health endpoint
curl http://localhost:3000/health
```

## Notes
- No linter configuration found (consider adding golangci-lint)
- No tests found in the codebase yet (consider adding tests)
- Production deployments should use `make docker-prod-up`
