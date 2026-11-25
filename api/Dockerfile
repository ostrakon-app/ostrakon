# Build stage
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Install git for go mod download, make for the swagger target
RUN apk add --no-cache git make

# Download dependencies first (better caching)
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Generate swagger documentation: same target as `make openapi`, so the image and
# api/docs cannot drift (swag version and flags live in the Makefile only)
RUN make swagger

# Build the binary (compile entire package, not just main.go)
ARG TARGETARCH=amd64
# Build identity (see docs/features/build-info.md); defaults match a plain go build
ARG APP_VERSION=dev
ARG APP_COMMIT=unknown
ARG APP_BUILD_DATE=unknown
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build \
    -ldflags="-w -s \
    -X github.com/ostrakon-app/ostrakon/api/internal/buildinfo.Version=${APP_VERSION} \
    -X github.com/ostrakon-app/ostrakon/api/internal/buildinfo.Commit=${APP_COMMIT} \
    -X github.com/ostrakon-app/ostrakon/api/internal/buildinfo.BuildDate=${APP_BUILD_DATE}" \
    -o /app/bin/ostrakon-api ./cmd/api

# Runtime stage
FROM alpine:3.19

# Install ca-certificates for HTTPS and tzdata for timezones
RUN apk --no-cache add ca-certificates tzdata

# Create non-root user
RUN addgroup -g 1000 app && adduser -u 1000 -G app -s /bin/sh -D app

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/bin/ostrakon-api .

# Copy entrypoint script
COPY entrypoint.sh ./entrypoint.sh
RUN chmod +x entrypoint.sh

# Create data directory for GeoIP
RUN mkdir -p /data

# Change ownership
RUN chown -R app:app /app /data

# Switch to non-root user
USER app

# Expose API port
EXPOSE 3000

# Health check (127.0.0.1, not localhost: busybox wget tries ::1 first and the API listens on IPv4 only)
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -q --spider http://127.0.0.1:3000/health || exit 1

# Run entrypoint (migrations + app)
ENTRYPOINT ["./entrypoint.sh"]
