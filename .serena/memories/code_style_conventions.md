# Becounted Code Style and Conventions

## Go Conventions

### Naming
- **Packages**: lowercase, single word (e.g., `domain`, `handler`, `middleware`)
- **Files**: lowercase with underscores (e.g., `trigger_access.go`, `refresh_token.go`)
- **Structs**: PascalCase (e.g., `TriggerAccess`, `APIKey`)
- **Interfaces**: PascalCase, often ending in -er or -Repository (e.g., `EventRepository`, `APIKeyCache`)
- **Functions/Methods**: PascalCase for exported, camelCase for unexported

### Code Organization
- One domain entity per file in `domain/`
- One repository implementation per file in `storage/postgres/`
- Handlers grouped by resource type in `handler/`

### Struct Tags
- JSON: `json:"field_name"` (snake_case)
- Database: Uses pgx query tags

### Error Handling
- Return errors from functions
- Use `fiber.Error` for HTTP errors
- Custom error handler in router

### Context
- All repository methods accept `context.Context` as first parameter
- Use context for request cancellation and timeouts

## API Conventions

### HTTP Routes
- RESTful naming: `/api/v1/[resource]`
- Use path parameters for IDs: `/:id`
- Nested resources: `/triggers/:id/events`

### Authentication
- JWT tokens via `Authorization: Bearer {token}` header
- API keys via `X-API-Key: sk_...` header

### Swagger Annotations
- Document all handlers with Swagger comments
- Tags: `@tag.name` groups
- Security definitions: `@securityDefinitions.apikey`

## Domain Conventions
- UUIDs for all IDs (`github.com/google/uuid`)
- Time fields use `time.Time`
- JSON metadata uses `json.RawMessage`
- Nullable fields use pointers

## Configuration
- YAML config file + environment variable overrides
- koanf library for configuration management
