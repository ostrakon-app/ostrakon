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

# Docs markdown is bundled at build time from the repo docs/ folder. web/ is
# copied to /app, so point the @docs alias at /app/docs. Feature specs
# (docs/features/*) are internal and deliberately not bundled.
ENV BECOUNTED_DOCS_DIR=/app/docs
COPY docs/guides ./docs/guides
COPY docs/api.md ./docs/api.md

# public/docs/openapi.json is a git symlink to ../docs (outside the web dir),
# dangling in the image: replace it with a real copy. The API reference keeps
# fetching it at runtime.
RUN rm -rf public/docs/openapi.json
COPY docs/openapi.json ./public/docs/openapi.json

# Build argument for API URL (defaults to relative path for Caddy proxy)
ARG VITE_API_BASE_URL=/api/v1
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL

# Build identity shown in Settings > About (docs/features/build-info.md)
ARG APP_VERSION=dev
ARG APP_COMMIT=unknown
ARG APP_BUILD_DATE=unknown
ENV VITE_APP_VERSION=$APP_VERSION \
    VITE_APP_COMMIT=$APP_COMMIT \
    VITE_APP_BUILD_DATE=$APP_BUILD_DATE

# Build the application
RUN pnpm build

# ==============================================================================
# bctl downloads served under /bctl/ (docs/features/bctl-release.md)
# ==============================================================================
# Without archives by default (ci.yml, local and dev builds): the stage holds one
# small text file so the COPY below never reads an empty stage. The release build
# overrides this stage with a named context holding the staged archives:
#   --build-context bctl=./dist-site   (scripts/stage-bctl-site.sh)
FROM scratch AS bctl
COPY web/bctl-default.txt /README.txt

# ==============================================================================
# Stage 2: Production
# ==============================================================================
FROM caddy:2.11.2-alpine@sha256:834468128c7696cec0ceea6172f7d692daf645ae51983ca76e39da54a97c570d AS production

# The image's Caddyfile is the source of truth (docker/Caddyfile)
COPY docker/Caddyfile /etc/caddy/Caddyfile

# Copy built static files
COPY --from=builder /app/dist /srv

# bctl archives (empty unless the bctl named context is given). The `latest`
# symlink inside is kept by COPY.
COPY --from=bctl / /srv/bctl/

# Runtime analytics injection
COPY web/docker-entrypoint.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/docker-entrypoint.sh

# Expose ports
EXPOSE 80 443

ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["caddy", "run", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"]
