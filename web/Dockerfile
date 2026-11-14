# Build context: repo root.  docker build -f web/Dockerfile .
# ==============================================================================
# Stage 1: Build
# ==============================================================================
FROM node:22-alpine AS builder

WORKDIR /app

# Enable pnpm — pin the version (lockfile is v9.0); pnpm@latest (v10) drifts and
# fails frozen installs on un-approved dependency build scripts.
RUN corepack enable && corepack prepare pnpm@9.15.4 --activate

# Copy package files for dependency installation
COPY web/package.json web/pnpm-lock.yaml ./

# Install dependencies
RUN pnpm install --frozen-lockfile

# Copy source code (build context is the repo root)
COPY web/ ./

# public/docs/{guides,openapi.json} are git symlinks to ../docs (outside the
# web dir), dangling in the image: replace them with real copies.
RUN rm -rf public/docs/guides public/docs/openapi.json
COPY docs/guides ./public/docs/guides
COPY docs/openapi.json ./public/docs/openapi.json

# Build argument for API URL (defaults to relative path for Caddy proxy)
ARG VITE_API_BASE_URL=/api/v1
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL

# Build the application
RUN pnpm build

# ==============================================================================
# Stage 2: Production
# ==============================================================================
FROM caddy:2-alpine AS production

# Copy built static files
COPY --from=builder /app/dist /srv

# Runtime analytics injection
COPY web/docker-entrypoint.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/docker-entrypoint.sh

# Expose ports
EXPOSE 80 443

ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["caddy", "run", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"]
