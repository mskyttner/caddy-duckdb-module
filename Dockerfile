# Dockerfile for Caddy DuckDB Extension
#
# Multi-stage build:
# - Stage 1: Build the Go binary with CGO
# - Stage 2: Create minimal runtime image
#
# The /data volume stores both main.db and auth.db databases.
# Mount this volume for data persistence.
#
# Usage:
#   docker build -t caddy-duckdb .
#   docker run -p 8080:8080 -v $(pwd)/data:/data caddy-duckdb
#
# Generate API key (run locally, not in container):
#   go build -o tools/create-api-key ./tools/create-api-key.go
#   ./tools/create-api-key -db ./data/auth.db

# =============================================================================
# Stage 1: Builder
# =============================================================================
FROM docker.io/golang:1.27-bookworm AS builder

# Install build dependencies for CGO and DuckDB
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc \
    g++ \
    libc6-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build

# Copy go.mod and go.sum first for better layer caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the main binary with optimizations
# -ldflags="-s -w" strips debug info and symbol table (~20% smaller)
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o caddy ./cmd/caddy

# auth-db: used by the entrypoint script below to seed a fresh auth
# database on first start (see docker-entrypoint.sh).
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o auth-db ./tools/auth-db-src

# =============================================================================
# Stage 2: Hardcharger ADBC driver
#
# Optional pass-through to a remote Hardcharger/DuckDB server via
# `ATTACH 'hardcharger://...' AS hc (TYPE adbc)` + `adbc_scan('hc', '...')`
# in a deployment's init.sql -- see examples/compose.hardcharger.yaml.
# The driver is published as the Python wheel `adbc-driver-hardcharger`
# (a native .so plus a manifest generator); only the .so and a manifest
# pointing at it are needed at runtime, so this stage never ships Python
# into the final image. The manifest is written to the ADBC driver
# manager's default per-user search path, $XDG_CONFIG_HOME/adbc/drivers
# (no ADBC_DRIVER_PATH env var needed), so it is placed there directly
# under the caddy user's home in the runtime stage below.
# =============================================================================
FROM docker.io/python:3.13-slim-bookworm AS adbc-hardcharger

RUN pip install --no-cache-dir --target /tmp/pkg adbc-driver-hardcharger && \
    mkdir -p /opt/adbc/lib /opt/adbc/manifest && \
    cp /tmp/pkg/adbc_driver_hardcharger/libadbc_driver_hardcharger.so /opt/adbc/lib/ && \
    PYTHONPATH=/tmp/pkg python3 -c "from adbc_driver_hardcharger import manifest as m; open('/opt/adbc/manifest/hardcharger.toml', 'w').write(m.render(library='/opt/adbc/lib/libadbc_driver_hardcharger.so'))"

# =============================================================================
# Stage 3: Runtime
# =============================================================================
FROM docker.io/debian:bookworm-slim

# Swagger UI version to download (can be overridden at build time)
ARG SWAGGER_UI_VERSION=5.34.1

# Install minimal runtime dependencies
# - ca-certificates: Required for HTTPS/TLS connections
# - curl: Required for health checks and downloading Swagger UI
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    && rm -rf /var/lib/apt/lists/*

# Create non-root user for security (with home directory for DuckDB/Caddy config)
RUN groupadd -r caddy && useradd -r -g caddy -m -d /home/caddy caddy

# Create directories with correct ownership upfront
RUN mkdir -p /data /app /etc/caddy /app/swagger-ui-dist /app/query-ui \
        /home/caddy/.config/caddy /home/caddy/.local/share/caddy && \
    chown -R caddy:caddy /data /app /etc/caddy /home/caddy

WORKDIR /app

# Download Swagger UI dist files from unpkg (npm CDN)
RUN cd /app/swagger-ui-dist && \
    for file in swagger-ui-bundle.js swagger-ui-standalone-preset.js swagger-ui.css \
                index.html swagger-initializer.js oauth2-redirect.html \
                favicon-16x16.png favicon-32x32.png; do \
        curl -fsSL "https://cdn.jsdelivr.net/npm/swagger-ui-dist@${SWAGGER_UI_VERSION}/${file}" -o "${file}"; \
    done && \
    # Configure Swagger UI to use relative path (works with any route prefix)
    # From /duckdb/docs/, ../openapi.json resolves to /duckdb/openapi.json
    sed -i 's|https://petstore.swagger.io/v2/swagger.json|../openapi.json|g' swagger-initializer.js && \
    chown -R caddy:caddy /app/swagger-ui-dist

# Copy binary from builder with correct ownership (avoids layer duplication)
COPY --from=builder --chown=caddy:caddy /build/caddy .
COPY --from=builder --chown=caddy:caddy /build/auth-db /usr/local/bin/auth-db

# Entrypoint: seeds a fresh auth database on first start (see the script
# itself for the exact guard -- never touches an existing auth.db).
COPY --chown=caddy:caddy docker-entrypoint.sh /app/docker-entrypoint.sh
RUN chmod +x /app/docker-entrypoint.sh

# Copy Query UI
COPY --chown=caddy:caddy assets/index.html /app/query-ui/index.html

# Copy Docker-specific configuration (uses /data volume paths)
COPY --chown=caddy:caddy examples/Caddyfile.docker /etc/caddy/Caddyfile

# Labels
LABEL org.opencontainers.image.title="Caddy DuckDB Module" \
      org.opencontainers.image.description="Caddy server with DuckDB REST API" \
      org.opencontainers.image.source="https://github.com/tobilg/caddy-duckdb-module" \
      org.opencontainers.image.licenses="MIT"

# Install DuckDB CLI and pre-download community extensions (Lance for FTS)
# The DuckDB version must match the version bundled in duckdb-go-bindings.
# Release asset naming changed as of v2.0.0: duckdb_cli-linux-amd64.zip (old)
# -> duckdb-cli-linux-amd64.tar.gz (new, hyphenated, gzipped tarball, binary
# at the archive root) -- confirmed against the real v2.0.0 GitHub release.
ARG DUCKDB_VERSION=2.0.0
RUN curl -fsSL "https://github.com/duckdb/duckdb/releases/download/v${DUCKDB_VERSION}/duckdb-cli-linux-amd64.tar.gz" \
      -o /tmp/duckdb.tar.gz && \
    tar -xzf /tmp/duckdb.tar.gz -C /usr/local/bin/ && \
    rm /tmp/duckdb.tar.gz && \
    chmod +x /usr/local/bin/duckdb
# Pre-install extensions into caddy user's home so they're found at runtime.
# - lance:       vector/FTS index support (core extension as of DuckDB 1.5.2)
# - fts:         BM25 full-text search over VARCHAR columns (core extension) —
#                for keyword-search/autocomplete tools ahead of a Lance rebuild
# - http_client: HTTP GET/POST functions; successor to http_request. As of
#                DuckDB 2.0 this (and textplot, below) moved from the official
#                community repo to Query.Farm -- a separate, trusted third-party
#                extension repository, not DuckDB-maintained. See
#                plans/upgrade-duckdb-v2.md for why that trust decision was made.
# - textplot:    ASCII chart functions (tp_bar, tp_sparkline, textplot_histogram)
# - markdown:    read_markdown() for parsing Markdown files into tables
# - ggsql (Grammar-of-Graphics SQL, used by the export tool's format=html) is
#   NOT installed here: it 404s against the DuckDB 2.0 community repo as of
#   this writing (not yet rebuilt upstream). /export?format=html is unavailable
#   until it's republished -- everything else, including the ggvisual-sidecar-
#   backed /duckdb/ggsql endpoint and the ggsql_chart MCP tool, is unaffected,
#   since those never load this extension. Re-add
#   `INSTALL ggsql FROM community; LOAD ggsql;` below once it's available.
RUN HOME=/home/caddy duckdb -c " \
    SET allow_extension_repositories = 'allowed'; \
    CREATE EXTENSION REPOSITORY IF NOT EXISTS query_farm WITH PREFIX 'https://duckdb-extensions.query.farm'; \
    INSTALL lance; LOAD lance; \
    INSTALL fts; LOAD fts; \
    INSTALL http_client FROM query_farm; LOAD http_client FROM query_farm; \
    INSTALL textplot FROM query_farm; LOAD textplot FROM query_farm; \
    INSTALL markdown FROM community; LOAD markdown; \
    INSTALL adbc_scanner FROM query_farm; LOAD adbc_scanner FROM query_farm; \
    " && \
    chown -R caddy:caddy /home/caddy/.duckdb

# Hardcharger ADBC driver manifest + library, from the adbc-hardcharger stage
# above. Lets a deployment's init.sql do
# `ATTACH 'hardcharger://host:443' AS hc (TYPE adbc)` to pass through to a
# remote Hardcharger server -- see examples/compose.hardcharger.yaml.
COPY --from=adbc-hardcharger --chown=caddy:caddy /opt/adbc/lib /opt/adbc/lib
COPY --from=adbc-hardcharger --chown=caddy:caddy /opt/adbc/manifest/hardcharger.toml /home/caddy/.config/adbc/drivers/hardcharger.toml

# Copy embedded docs to /app/docs so they are accessible to DuckDB at runtime.
# User init.sql files can use: read_markdown('/app/docs/duckdb-sql.md') etc.
COPY --chown=caddy:caddy handlers/docs/ /app/docs/

# Expose default port
EXPOSE 8080

# Volume for persistent data
VOLUME ["/data"]

# Health check using the dedicated health endpoint
# Note: Uses default values; docker-compose.yml overrides this with env var support
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD curl -fsS http://localhost:${DUCKDB_PORT:-8080}${DUCKDB_ROUTE_PREFIX:-/duckdb}/health || exit 1

# Run as non-root user
USER caddy

# Default command
ENTRYPOINT ["/app/docker-entrypoint.sh", "/app/caddy"]
CMD ["run", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"]
