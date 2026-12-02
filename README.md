# Caddy DuckDB Module

A Caddy server module that provides a REST API for DuckDB database operations with built-in authentication and authorization.

## Features

- **Dual Database Architecture**: Separate main database (file or in-memory) and internal auth database
- **CRUD Operations**: RESTful API for Create, Read, Update, Delete operations on tables
- **Raw SQL Queries**: Execute custom SQL queries with proper authorization
- **Write SQL (Execute)**: INSERT/UPDATE/DELETE/DDL via dedicated endpoint with `can_execute` permission
- **Bulk Export**: Run any SQL and get a server-side file URL — token-efficient for LLM clients
- **Public (Auth-Free) Exports**: Export to a public URL using a UUID capability token, safe to share across domains or pass to other DuckDB instances via `read_parquet(url)`
- **Remote Import**: Download a parquet/csv/json file from an HTTPS URL into a named table macro, queryable as `FROM alias()` across all connections
- **MCP Endpoint**: Model Context Protocol streamable-HTTP endpoint for LLM tool use
- **Multi-Format Responses**: JSON, CSV, Parquet, Apache Arrow IPC
- **Advanced Querying**: Pagination, sorting, filtering, sparse fieldsets, group-by aggregation, keyset cursor pagination
- **Column Schema**: Endpoint for column types and optional statistics
- **httpserver Compatibility**: POST raw SQL in body — compatible with duck-ui
- **Authentication**: API key (header, query param, Basic auth) + trusted-user-header (SSO/vouch-proxy)
- **Authorization**: Role-based permissions at table level, with separate `can_execute` permission for write SQL
- **CORS Support**: Configurable allowed origins
- **Transactional Writes**: All write operations are atomic
- **SQL Injection Protection**: Query parameters and input validation
- **Configurable Timeouts**: Query timeout protection
- **Swagger UI + OpenAPI spec**: Built-in interactive docs at `/duckdb/docs`

## Quick Start

Get up and running in under 2 minutes:

```bash
# Clone the repository
git clone https://github.com/mskyttner/caddy-duckdb-module.git
cd caddy-duckdb-module

# Build the server and tools
make build build-tools

# Initialize auth database and create an admin API key
./tools/auth-db init -d data/auth.db
./tools/auth-db key add -d data/auth.db -r admin
# Save the displayed API key!

# Start the server
make run
```

Test the API:

```bash
# Replace YOUR_API_KEY with the key from setup output
curl -H "X-API-Key: YOUR_API_KEY" \
     -H "Content-Type: application/json" \
     -d '{"sql": "SELECT 1 AS test"}' \
     http://localhost:8080/duckdb/query
```

For more end-to-end examples including filtering, pagination, updates, and deletes, see [EXAMPLE_QUERIES.md](EXAMPLE_QUERIES.md).

For Docker deployment, see [Docker](#docker) section below.

For LLM integration (MCP and token-saving strategies), see [docs/llms.txt](docs/llms.txt).

## Building

### Prerequisites

- Go 1.27 or later
- CGO enabled (required for DuckDB bindings)
- C compiler (gcc, clang, or MSVC depending on platform)
- xcaddy (for building Caddy with custom modules)

### Important Notes

This module uses the official DuckDB Go driver (`github.com/duckdb/duckdb-go/v2`) which:
- Requires CGO to be enabled
- Downloads platform-specific binaries automatically during build
- Supports Linux (amd64, arm64), macOS (amd64, arm64), and Windows (amd64)

### Build with Go

The recommended way to build Caddy with the DuckDB module is using the provided build configuration:

```bash
# Clone the repository
git clone https://github.com/mskyttner/caddy-duckdb-module.git
cd caddy-duckdb-module

# Download dependencies
go mod download

# Build Caddy with DuckDB module and tools
make build build-tools
```

This will produce a `caddy` binary (~107MB) and `tools/auth-db` in the current directory.

### Alternative: Build with xcaddy

You can also use xcaddy for published versions:

```bash
# Install xcaddy
go install github.com/caddyserver/xcaddy/cmd/xcaddy@latest

# Build from GitHub (CGO_ENABLED=1 is required!)
CGO_ENABLED=1 xcaddy build --with github.com/mskyttner/caddy-duckdb-module

# Build from local source
CGO_ENABLED=1 xcaddy build --with github.com/mskyttner/caddy-duckdb-module=.
```

**Important:** You must set `CGO_ENABLED=1` when using xcaddy. Without it, the DuckDB C bindings won't compile and the build will fail with "undefined: bindings.Type" errors.

### Module-Only Build (For Testing)

To verify the module compiles correctly without building the full Caddy binary:

```bash
CGO_ENABLED=1 go build
```

This creates a package archive (not an executable) for testing purposes only.

### Build Troubleshooting

**Network Issues:**
If you encounter network errors downloading dependencies, ensure you have internet access. The DuckDB bindings will be downloaded automatically from GitHub on first build.

**CGO Errors:**
If you get CGO-related errors, ensure:
- CGO is enabled: `export CGO_ENABLED=1`
- A C compiler is installed (gcc on Linux, clang on macOS, MSVC on Windows)

**Platform-Specific Issues:**
- **Linux**: Install build-essential: `apt-get install build-essential` (Debian/Ubuntu)
- **macOS**: Install Xcode Command Line Tools: `xcode-select --install`
- **Windows**: Install MinGW-w64 or use Visual Studio Build Tools

## Configuration

### Caddyfile

```caddyfile
:8080 {
    route /duckdb/* {
        duckdb {
            # Main database path (optional, defaults to in-memory)
            database_path /data/main.db

            # Auth database path (required)
            auth_database_path /data/auth.db

            # Query timeout (default: 10s)
            query_timeout 10s

            # Max rows per page (default: 100)
            max_rows_per_page 100

            # Safety limit - max rows without pagination (default: 10000, 0 to disable)
            absolute_max_rows 10000

            # Number of threads (default: 4)
            threads 4

            # Access mode: read_only or read_write (default: read_write)
            access_mode read_write

            # Memory limit (optional, e.g., "4GB", "512MB". Default: 80% of RAM)
            # memory_limit 4GB

            # Enable object cache for faster repeated queries (optional, default: false)
            # enable_object_cache true

            # Temporary directory for spilling to disk (optional)
            # temp_directory /tmp/duckdb-temp

            # SQL file to run at startup (optional)
            # init_file /data/init.sql

            # Full-text search sidecar URL (optional)
            # fts_service_url http://fts-sidecar:8701

            # ggvisual sidecar URL for ggsql chart rendering (optional; enables /ggsql)
            # ggvisual_service_url http://ggvisual:8080

            # Allowed CORS origins — space-separated, or "*" for all (optional)
            # cors_origins http://localhost:5522 https://myapp.example.com

            # Trusted user header for SSO/vouch-proxy auth (optional)
            # trusted_user_header X-Vouch-User

            # Export endpoint settings (optional; exports_dir required to enable)
            # exports_dir        /data/exports
            # exports_url        /duckdb/exports
            # export_ttl_minutes 60

            # Public (auth-free) export directory (optional; enables export public=true)
            # public_exports_dir /data/public-exports
            # public_exports_url /duckdb/public-exports

            # Remote import staging directory (optional; enables import_remote MCP tool)
            # imports_dir        /data/imports

            # MCP row limit (default: 500)
            # max_mcp_rows 500
        }
    }
}
```

### Configuration Parameters

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `database_path` | string | `:memory:` | Path to main database file. Omit for in-memory database. |
| `auth_database_path` | string | *required* | Path to authentication database (must be file-based). |
| `query_timeout` | duration | `10s` | Maximum query execution time. |
| `max_rows_per_page` | int | `100` | Default page size when pagination is used. |
| `absolute_max_rows` | int | `10000` | Safety limit - max rows without pagination. Set to `0` to disable. |
| `threads` | int | `4` | Number of threads for DuckDB query execution. |
| `access_mode` | string | `read_write` | Database access mode: `read_only` or `read_write`. |
| `memory_limit` | string | *80% of RAM* | Max memory DuckDB can use (e.g., `"4GB"`, `"512MB"`). Optional. |
| `enable_object_cache` | bool | `false` | Enable DuckDB's object cache for faster repeated queries. Optional. |
| `temp_directory` | string | *system default* | Directory for temporary files when spilling to disk. Optional. |
| `init_file` | string | *unset* | SQL file to execute on startup, and reloadable later without a restart — see [Reloading init_file](#reloading-init_file-without-a-restart). Optional. |
| `fts_service_url` | string | *unset* | Full-text search sidecar URL (e.g. `http://fts:8701`). Optional. |
| `ggvisual_service_url` | string | *unset* | ggvisual sidecar URL for ggsql chart rendering (e.g. `http://ggvisual:8080`). Required to enable `/ggsql`. Optional. |
| `cors_origins` | string | *unset* | Space-separated allowed CORS origins, or `*`. Optional. |
| `trusted_user_header` | string | *unset* | HTTP header carrying a pre-authenticated username (e.g. `X-Vouch-User`). Optional. |
| `exports_dir` | string | *unset* | Filesystem directory for export files. Required to enable `/export`. |
| `exports_url` | string | `<prefix>/exports` | URL prefix for serving exported files. |
| `export_ttl_minutes` | int | `60` | How long exported files are kept before cleanup. |
| `public_exports_dir` | string | *unset* | Filesystem directory for public (auth-free) export files. Required to enable `export(public=true)`. |
| `public_exports_url` | string | `<prefix>/public-exports` | URL prefix for public-export file downloads. |
| `imports_dir` | string | *unset* | Staging directory for remote imports. Required to enable the `import_remote` MCP tool. |
| `max_mcp_rows` | int | `500` | Maximum rows returned by the MCP query tool. |

**Performance Tuning:**
- **`threads`**: Set to number of CPU cores for best performance
- **`memory_limit`**: Prevent DuckDB from consuming too much memory
- **`enable_object_cache`**: Useful for analytical workloads with repeated queries on parquet/S3
- **`temp_directory`**: Important for queries that exceed memory limits

**Safety Features:**
- **`absolute_max_rows`**: Prevents accidentally large responses when pagination is not specified
- **`query_timeout`**: Protects against long-running queries

## Docker

### Pre-built Images

Docker images are available from GitHub Container Registry:

```bash
docker pull ghcr.io/mskyttner/caddy-duckdb-module:latest
```

Available tags:
- `latest` - Latest stable release from main branch
- `x.y.z` - Specific version (e.g., `1.0.0`)
- `sha-<commit>` - Specific commit

Supported platforms: `linux/amd64`, `linux/arm64`, `darwin/arm64`, `windows/amd64`

### Quick Start with Docker

```bash
# Set image name
export IMAGE=ghcr.io/mskyttner/caddy-duckdb-module:latest

# Create data directory and initialize auth database
mkdir -p data
./tools/auth-db init -d data/auth.db
./tools/auth-db key add -d data/auth.db -r admin
# Save the displayed API key!

# Start the container
docker run -d \
  --name caddy-duckdb \
  -p 8080:8080 \
  -v $(pwd)/data:/data \
  $IMAGE

# Verify it's running
curl http://localhost:8080/duckdb/health
# {"status":"ok"}
```

### Using Docker Compose

```bash
# Prefer podman-compose if available
podman-compose up -d

# Or docker-compose
docker-compose up -d
```

### Health Check

The container includes a health check endpoint at `/{DUCKDB_ROUTE_PREFIX}/health` (default: `/duckdb/health`):

```bash
curl http://localhost:8080/duckdb/health
# {"status":"ok"}
```

This endpoint requires no authentication.

### Environment Variables

All settings can be configured via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `DUCKDB_PORT` | `8080` | Server port |
| `DUCKDB_ROUTE_PREFIX` | `/duckdb` | API route prefix |
| `DUCKDB_DATABASE_PATH` | `/data/main.db` | Main database path |
| `DUCKDB_AUTH_DATABASE_PATH` | `/data/auth.db` | Auth database path |
| `DUCKDB_THREADS` | `4` | Number of query threads |
| `DUCKDB_MEMORY_LIMIT` | *(80% RAM)* | Memory limit (e.g., `4GB`) |
| `DUCKDB_QUERY_TIMEOUT` | `10s` | Query timeout |
| `DUCKDB_ACCESS_MODE` | `read_write` | `read_only` or `read_write` |
| `DUCKDB_MAX_ROWS_PER_PAGE` | `100` | Default pagination size |
| `DUCKDB_ABSOLUTE_MAX_ROWS` | `10000` | Max rows without pagination |
| `DUCKDB_ENABLE_OBJECT_CACHE` | `false` | Object cache for parquet/S3 |
| `DUCKDB_TEMP_DIRECTORY` | *(unset)* | Spill directory |
| `DUCKDB_INIT_FILE` | *(unset)* | SQL file run on startup |
| `DUCKDB_FTS_SERVICE_URL` | *(unset)* | FTS sidecar URL |
| `DUCKDB_GGVISUAL_SERVICE_URL` | *(unset)* | ggvisual sidecar URL (required to enable `/ggsql`) |
| `DUCKDB_CORS_ORIGINS` | *(unset)* | Space-separated allowed origins, or `*` |
| `DUCKDB_EXPORTS_DIR` | *(unset)* | Directory for export files (required to enable `/export`) |
| `DUCKDB_EXPORTS_URL` | `<prefix>/exports` | URL prefix for exported files |
| `DUCKDB_EXPORT_TTL_MINUTES` | `60` | Export file lifetime in minutes |
| `DUCKDB_PUBLIC_EXPORTS_DIR` | *(unset)* | Directory for public export files (required to enable `export(public=true)`) |
| `DUCKDB_PUBLIC_EXPORTS_URL` | `<prefix>/public-exports` | URL prefix for public-export file downloads |
| `DUCKDB_IMPORTS_DIR` | *(unset)* | Staging directory for downloaded remote imports (required to enable `import_remote`) |
| `DUCKDB_MAX_MCP_ROWS` | `500` | Max rows returned by MCP query tool |

Example with custom settings:

```bash
docker run -d \
  --name caddy-duckdb \
  -p 8080:8080 \
  -e DUCKDB_THREADS=8 \
  -e DUCKDB_MEMORY_LIMIT=4GB \
  -e DUCKDB_QUERY_TIMEOUT=30s \
  -e DUCKDB_EXPORTS_DIR=/data/exports \
  -v $(pwd)/data:/data \
  caddy-duckdb
```

### Custom Caddyfile

Mount your own Caddyfile for advanced configuration:

```bash
docker run -d \
  --name caddy-duckdb \
  -p 8080:8080 \
  -v $(pwd)/data:/data \
  -v $(pwd)/my-caddyfile:/etc/caddy/Caddyfile:ro \
  caddy-duckdb
```

See `examples/Caddyfile.docker` for a full reference Caddyfile with all options documented.

## Authentication & Authorization

### Authentication Methods

Three equivalent methods are supported:

```bash
# 1. X-API-Key header (preferred)
curl -H "X-API-Key: your-key" http://localhost:8080/duckdb/api/users

# 2. Query parameter
curl "http://localhost:8080/duckdb/api/users?api_key=your-key"

# 3. HTTP Basic auth (username = "apikey", password = key)
curl -u "apikey:your-key" http://localhost:8080/duckdb/api/users
```

### Trusted-User-Header Auth (SSO / vouch-proxy)

When running behind vouch-proxy or another forward-auth proxy, you can configure the module to trust a header containing the pre-authenticated username:

```caddyfile
duckdb {
    trusted_user_header X-Vouch-User
    # ...
}
```

Users are stored in the `trusted_users` table of the auth database and are managed via `auth-db user`:

```bash
./tools/auth-db user add -d data/auth.db -u alice@example.com -r admin
./tools/auth-db user list -d data/auth.db
./tools/auth-db user remove -d data/auth.db -u alice@example.com
```

The trusted header is checked before the API key. If the header is present and the user is known, no API key is required. OPTIONS preflight requests bypass auth entirely (required for CORS).

### Auth Database Setup

The auth database must be initialized **before** starting the server:

```bash
# Build the CLI tool
make build-tools

# Initialize auth database with default roles (admin, editor, reader)
./tools/auth-db init -d data/auth.db

# Create an admin API key
./tools/auth-db key add -d data/auth.db -r admin
```

### Built-in Roles

- **admin**: Full CRUD + raw SQL queries + write SQL (execute) on all tables
- **editor**: CRUD on all tables, no raw SQL or execute
- **reader**: Read-only on all tables

### Creating and Managing API Keys

```bash
# Add a key for a role
./tools/auth-db key add -d data/auth.db -r admin

# List all keys (truncated)
./tools/auth-db key list -d data/auth.db

# List all keys with full key values
./tools/auth-db key list -d data/auth.db --show-keys

# Remove a key
./tools/auth-db key remove -d data/auth.db -k <key>

# With expiration
./tools/auth-db key add -d data/auth.db -r reader -e 2025-12-31T23:59:59Z
```

### Custom Roles and Permissions

```bash
# Create a custom role
./tools/auth-db role add -d data/auth.db -n analyst --desc "Data analyst"

# Grant permissions (operations: c=create, r=read, u=update, d=delete, q=query, e=execute)
./tools/auth-db permission add -d data/auth.db -r analyst -t reports -o r,q

# Grant all CRUD operations on all tables
./tools/auth-db permission add -d data/auth.db -r analyst -t "*" -o crud

# List all roles and permissions
./tools/auth-db role list -d data/auth.db
./tools/auth-db permission list -d data/auth.db
```

### Migrating Existing Auth Databases

If you have an auth database from before the `execute` permission was added, run:

```bash
./tools/auth-db migrate -d data/auth.db
```

This adds the `can_execute` column to the permissions table (idempotent — safe to run multiple times).

### Auth Database Info

```bash
./tools/auth-db info -d data/auth.db
```

## API Endpoints

All endpoints are under the configured route prefix (default: `/duckdb`). All requests require authentication unless noted.

### Summary

| Endpoint | Method | Auth | Description |
|----------|--------|------|-------------|
| `/api/{table}` | GET | key | List rows with filtering/pagination |
| `/api/{table}` | POST | key | Insert a row |
| `/api/{table}` | PUT | key | Update rows |
| `/api/{table}` | DELETE | key | Delete rows |
| `/api/{table}/columns` | GET | key | Column schema + optional statistics |
| `/view/{name}/columns` | GET | key | Same for views |
| `/query` | POST | key | Run read-only SQL (parameterized) |
| `/query/{sql}/result.{fmt}` | GET | key | Read-only SQL via URL |
| `/execute` | POST | key + `can_execute` | Run write SQL (INSERT/UPDATE/DELETE/DDL) |
| `/admin/reload-init` | POST | key + `can_execute` | Reload `init_file` without restarting (also triggerable via `SIGHUP`) |
| `/admin/keys` | POST, GET | key + `can_execute` | Create or list API keys, live, no restart — see [below](#live-rbac-administration) |
| `/admin/keys/revoke` | POST | key + `can_execute` | Revoke an API key, live, no restart |
| `/admin/roles` | POST, GET | key + `can_execute` | Create or list roles, live, no restart |
| `/admin/roles/delete` | POST | key + `can_execute` | Delete a role (and its keys/permissions), live, no restart |
| `/admin/permissions` | POST, GET | key + `can_execute` | Grant or list permissions, live, no restart |
| `/admin/permissions/update` | POST | key + `can_execute` | Update a permission, live, no restart |
| `/admin/permissions/delete` | POST | key + `can_execute` | Revoke a permission, live, no restart |
| `/export` | POST | key | Run SQL → server file → return URL |
| `/exports/{filename}` | GET | none (UUID token) | Download an exported file |
| `/public-exports/{filename}` | GET | none (UUID token) | Download a public exported file (no auth needed) |
| `/html/{table}/{id}` | GET, HEAD | key, or none if `public` role granted `can_read` | Serve a row's rendered HTML column — see [below](#html-record-endpoint) |
| `/mcp` | POST | key | MCP streamable-HTTP endpoint |
| `/` | POST | key | httpserver-compatible: raw SQL body |
| `/` | HEAD | key | Endpoint probe (duck-ui) |
| `/openapi.json` | GET | none | OpenAPI 3.0 spec |
| `/docs/` | GET | none | Swagger UI |
| `/health` | GET | none | Health check — see [below](#health-check) |
| `/find` | GET | key | Full-text search (requires FTS sidecar) |
| `/ggsql` | POST | key | Render a ggsql chart (requires ggvisual sidecar) |

### CRUD Operations

Base path: `/duckdb/api/{table}`

#### Create (POST)

```bash
curl -X POST http://localhost:8080/duckdb/api/users \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"name": "John Doe", "email": "john@example.com", "age": 30}'
# {"success":true,"rows_affected":1}
```

#### Read (GET)

```bash
# Basic query
curl "http://localhost:8080/duckdb/api/users" -H "X-API-Key: your-api-key"

# Pagination
curl "http://localhost:8080/duckdb/api/users?page=1&limit=50" -H "X-API-Key: your-api-key"

# Filter
curl "http://localhost:8080/duckdb/api/users?filter=age:gt:18,status:eq:active" -H "X-API-Key: your-api-key"

# Sort
curl "http://localhost:8080/duckdb/api/users?sort=created_at:desc,name:asc" -H "X-API-Key: your-api-key"

# Sparse fieldsets — return only specified columns
curl "http://localhost:8080/duckdb/api/users?select=id,name,email" -H "X-API-Key: your-api-key"

# Group-by aggregation
curl "http://localhost:8080/duckdb/api/users?group_by=status" -H "X-API-Key: your-api-key"
# {"group_by":[{"key":"active","count":42},{"key":"inactive","count":8}]}

# Show the equivalent SQL for a filter/sort/group_by request — adds meta.sql to the response
curl "http://localhost:8080/duckdb/api/users?filter=status:eq:active&show_sql=true" -H "X-API-Key: your-api-key"
# {"data":[...],"meta":{"sql":"SELECT * FROM users WHERE status = 'active'"}}

# Keyset (cursor) pagination — use cursor=* for first page
curl "http://localhost:8080/duckdb/api/users?cursor=*&limit=20" -H "X-API-Key: your-api-key"
# Response includes "next_cursor" in meta when more pages exist

# With HATEOAS links
curl "http://localhost:8080/duckdb/api/users?page=2&limit=10&links=true" -H "X-API-Key: your-api-key"
```

##### Filter Operators

- `eq`: Equal
- `ne`: Not equal
- `gt`: Greater than
- `gte`: Greater than or equal
- `lt`: Less than
- `lte`: Less than or equal
- `like`: SQL LIKE pattern
- `in`: IN clause (use pipe `|` to separate values)

#### Update (PUT)

```bash
curl -X PUT http://localhost:8080/duckdb/api/users \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"where": {"id": 1}, "set": {"age": 31}}'
# {"success":true,"rows_affected":1}
```

#### Delete (DELETE)

```bash
curl -X DELETE "http://localhost:8080/duckdb/api/users?where=id:eq:1" \
  -H "X-API-Key: your-api-key"
# {"success":true,"rows_affected":1}
```

### Column Schema Endpoint

```bash
# Standard format — column names and types
curl "http://localhost:8080/duckdb/api/users/columns" -H "X-API-Key: your-api-key"

# Transform format — {name: type} map for DuckDB json_transform()
curl "http://localhost:8080/duckdb/api/users/columns?format=transform" -H "X-API-Key: your-api-key"

# Summarize format — adds min/max/approx_unique/null_percentage stats
curl "http://localhost:8080/duckdb/api/users/columns?format=summarize" -H "X-API-Key: your-api-key"

# Add statistics to standard format
curl "http://localhost:8080/duckdb/api/users/columns?stats=true&sample=5000" -H "X-API-Key: your-api-key"

# Same for views
curl "http://localhost:8080/duckdb/view/active_users/columns" -H "X-API-Key: your-api-key"
```

### Raw SQL Queries

Endpoint: `POST /duckdb/query` — Requires `can_query` permission (admin role by default).

**POST Method** (supports parameterized queries):

```bash
curl -X POST http://localhost:8080/duckdb/query \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"sql": "SELECT * FROM users WHERE age > ?", "params": [18]}'
```

**GET Method** (read-only, bookmarkable):

```bash
# Pattern: /duckdb/query/{urlEncodedSQL}/result.{format}
curl "http://localhost:8080/duckdb/query/SELECT%20*%20FROM%20users/result.json" \
  -H "X-API-Key: your-api-key"
```

GET is limited to SELECT, SHOW, DESCRIBE, EXPLAIN queries.

### Execute Endpoint (Write SQL)

`POST /duckdb/execute` — Requires the `can_execute` permission (separate from `can_query`). Admin role has this by default; other roles must be explicitly granted.

```bash
# INSERT
curl -X POST http://localhost:8080/duckdb/execute \
  -H "X-API-Key: your-admin-key" \
  -H "Content-Type: application/json" \
  -d '{"sql": "INSERT INTO users (name, email) VALUES (?, ?)", "params": ["Alice", "alice@example.com"]}'
# {"success":true,"rows_affected":1}

# DDL
curl -X POST http://localhost:8080/duckdb/execute \
  -H "X-API-Key: your-admin-key" \
  -H "Content-Type: application/json" \
  -d '{"sql": "CREATE TABLE products (id INTEGER PRIMARY KEY, name VARCHAR, price DOUBLE)"}'
# {"success":true,"rows_affected":0}
```

If the database was created before this feature, run `./tools/auth-db migrate -d data/auth.db` to add the `can_execute` column.

### Reloading init_file Without a Restart

`POST /duckdb/admin/reload-init` — re-runs the configured `init_file` against the live
connection pool, without restarting the server. Requires `can_execute` permission (same
permission as `/duckdb/execute` — reusing it avoids a dedicated permission column for a single
operational action).

```bash
curl -X POST http://localhost:8080/duckdb/admin/reload-init \
  -H "X-API-Key: your-admin-key"
# {"statements_executed": 47}
```

Also triggerable via `SIGHUP` (the ops-idiomatic reload signal), for automation that sends
signals rather than HTTP requests:

```bash
kill -HUP <caddy-pid>
# or, in a container:
docker kill --signal=HUP <container>
```

**Your `init_file` must be idempotent to reload cleanly** — every statement needs to be safe to
run a second (or third, or Nth) time:

- Use `CREATE OR REPLACE MACRO`/`TABLE`, not a bare `CREATE MACRO`/`TABLE`.
- Use `ATTACH IF NOT EXISTS`, not a bare `ATTACH`.
- `SET`, `INSTALL`, and `LOAD` are already safe to re-run as-is.
- **Watch out for `SET search_path`**: it's database-level, not session-scoped, so a trailing
  `SET search_path = '...'` from one run is still in effect when the file runs again. If a later
  statement creates an object unqualified, it resolves against whatever `search_path` is at that
  moment — which, after one reload, may no longer be the default catalog. Reset `search_path` to
  a known-safe value as the *first* statement in the file if it sets one elsewhere, or qualify
  object creation explicitly (`CREATE OR REPLACE MACRO memory.foo(...)`). See
  `examples/init.sql` for a worked example of both the `ATTACH IF NOT EXISTS` and the
  `search_path` reset.

**Secrets via environment variables:** `${NAME}` in an init statement is replaced with the value of the
environment variable `NAME` before the statement runs, so credentials can stay out of the file (and out of git):

```sql
CREATE OR REPLACE SECRET s3_data (TYPE S3, KEY_ID '${S3_KEY_ID}', SECRET '${S3_SECRET}');
```

An unset or empty variable fails the statement with an error naming the variable (never its value), and a failed
statement is logged and reported with its unexpanded text. Values are inserted as-is except that single quotes are
doubled, so use `${NAME}` inside a `'...'` literal. Comments are not expanded. DuckDB's `getenv()` is not available in
the embedded engine, which is why this is done by the module.

### Live RBAC Administration

API keys, roles, and permissions can be managed over HTTP, live, through the running server's own
connection to `auth.db` — no restart, and no editing the database file externally. Each write
immediately invalidates the authorizer's in-memory cache, so the change is visible on the very
next request. All ten endpoints require `can_execute` permission on the reserved `__rbac_admin__`
table name — a separate permission from `can_execute` on `*` (raw SQL, also used by
`/duckdb/admin/reload-init`), so a role with full query/execute rights on data does not
automatically gain the ability to manage keys, roles, or permissions. Grant it with:
`auth-db permission add -r <role> -t '__rbac_admin__' -o e`. The `admin` role gets it by default
from `auth-db init`/`migrate`.

```bash
# Create a role
curl -X POST http://localhost:8080/duckdb/admin/roles \
  -H "X-API-Key: your-admin-key" -H "Content-Type: application/json" \
  -d '{"role_name": "analyst", "description": "Read-only analytics access"}'

# Grant it a permission
curl -X POST http://localhost:8080/duckdb/admin/permissions \
  -H "X-API-Key: your-admin-key" -H "Content-Type: application/json" \
  -d '{"role_name": "analyst", "table_name": "sales", "can_query": true}'

# Create a key for that role -- the raw value is returned once, here, and never logged
curl -X POST http://localhost:8080/duckdb/admin/keys \
  -H "X-API-Key: your-admin-key" -H "Content-Type: application/json" \
  -d '{"role_name": "analyst", "note": "dashboard service"}'
# {"key":"...","role_name":"analyst","note":"dashboard service","expires_at":null}

# List keys (always masked to the first 8 characters) and revoke one
curl http://localhost:8080/duckdb/admin/keys -H "X-API-Key: your-admin-key"
curl -X POST http://localhost:8080/duckdb/admin/keys/revoke \
  -H "X-API-Key: your-admin-key" -H "Content-Type: application/json" \
  -d '{"key": "the-full-key-value"}'
```

The `auth-db` CLI remains for offline/bootstrap use (first-start seeding, disaster recovery when
the server itself can't start) — these HTTP endpoints are the live management interface for
everything else.

Reload is **not transactional** across statements — if one statement fails partway through, the
already-applied statements from that run stay in effect. This is a cheaper failure at startup
(the server just doesn't start) than at runtime (the server keeps serving, partially updated), so
test a reload against a non-production instance before relying on it in an incident.

### Health Check

`GET /duckdb/health` — no authentication required. Checks main database connectivity, auth
database connectivity, and (when configured) the FTS and `ggvisual` sidecars — not just a static
`{"status":"ok"}`. Returns HTTP 200 when every check passes, 503 otherwise, so container
orchestrators and load balancers get a real signal.

```json
{
  "status": "healthy",
  "checks": {
    "main_database": {"status": "ok", "latency_ms": 1},
    "auth_database": {"status": "ok", "latency_ms": 1},
    "fts_sidecar": {"status": "ok", "latency_ms": 4},
    "ggvisual_sidecar": {"status": "error", "latency_ms": 5002, "error": "context deadline exceeded"}
  },
  "pool": {"open_connections": 8, "in_use": 1, "idle": 7}
}
```

`fts_sidecar`/`ggvisual_sidecar` only appear when `fts_service_url`/`ggvisual_service_url` is
configured. Existing `curl -fsS .../health || exit 1`-style Docker/Compose healthchecks (this
project's own included) only check for HTTP success, so this is backward compatible with every
example in this repo — and now correctly reports unhealthy if the database is actually
unreachable, which the previous static response could never detect.

### Export Endpoint (Token-Efficient Bulk Access)

`POST /duckdb/export` — Runs SQL, writes the result to a server-side file, and returns a download URL plus metadata. Ideal for LLM clients that need large datasets without consuming context tokens.

Requires `exports_dir` to be configured. Supports parquet (default), csv, json, and html.

```bash
curl -X POST http://localhost:8080/duckdb/export \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"sql": "SELECT * FROM users WHERE age > 18", "format": "parquet"}'
```

Response (~15 tokens regardless of result size):
```json
{
  "url": "/duckdb/exports/abc123.parquet",
  "filename": "abc123.parquet",
  "format": "parquet",
  "rows": 42,
  "size_bytes": 1234,
  "expires_at": "2025-01-01T01:00:00Z"
}
```

Exported files are served as static files from the configured `exports_dir` and are cleaned up after `export_ttl_minutes` (default: 60). Downloads support conditional GET (`ETag`/`If-None-Match`, `Last-Modified`/`If-Modified-Since`) and `Range` requests, so a client re-requesting the same URL gets a `304 Not Modified` instead of re-downloading — each file's name is already a UUID unique to that export, so the ETag is just the filename, and `Last-Modified` is the file's own write time. The same applies to `ggsql_chart`'s materialized output, which is served through these same download endpoints.

#### Public (Auth-Free) Exports

Set `"public": true` to write to the `public_exports_dir` instead and receive an auth-free URL (UUID capability token). The URL is safe to share cross-domain — no API key is needed to download it:

```bash
curl -X POST http://localhost:8080/duckdb/export \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"sql": "SELECT * FROM users", "format": "parquet", "public": true}'
# {"url":"/duckdb/public-exports/550e8400-e29b-41d4-a716-446655440000.parquet", ...}

# Consume directly from another DuckDB instance — no auth required:
# SELECT * FROM read_parquet('http://host/duckdb/public-exports/550e8400....parquet')
```

Requires `DUCKDB_PUBLIC_EXPORTS_DIR` to be configured. Files expire on the same TTL as regular exports.

#### Chart Export (format=html)

For `format=html`, `sql` must be a [ggsql](https://github.com/posit-dev/ggsql) query — a
Grammar-of-Graphics extension to SQL — instead of a plain `SELECT`. It renders a standalone,
self-contained interactive chart (Vega-Lite embedded, no CDN or network access needed to view
it) rather than exporting rows:

```bash
curl -X POST http://localhost:8080/duckdb/export \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"sql": "FROM users VISUALIZE age AS x, id AS y DRAW bar", "format": "html"}'
```

Requires the `ggsql` DuckDB extension (pre-installed in the Docker image). See `ggsql docs` or
`ggsql skill` for the full `VISUALIZE`/`DRAW`/`SCALE`/`FACET`/`LABEL` grammar, or the
`ggsql-syntax` MCP doc resource / `duckdb://docs/ggsql-syntax` for the same reference served by
this module.

### HTML Record Endpoint

`GET`/`HEAD /duckdb/html/{table}/{id}` — Serves a single row's rendered HTML column as a browser-facing document, with ETag-based conditional GET support (`If-None-Match` → `304`). `HEAD` returns the same `Content-Type`/`ETag` headers with no body — note that, unlike the cheap query-free `HEAD` on `/api/{table}`, this still renders the row to compute its ETag.

```bash
curl http://localhost:8080/duckdb/html/publications/42 \
  -H "X-API-Key: your-api-key"
```

By default it reads the `html` column, matched against the `id` column, via `?html_column=`/`?id_column=` if your table uses different names:

```bash
curl "http://localhost:8080/duckdb/html/docs/42?html_column=rendered&id_column=doc_id" \
  -H "X-API-Key: your-api-key"
```

Access is gated by the same `can_read` permission `GET /api/{table}` already checks — no separate permission bit.

#### Dynamic Rendering via a Table Macro

If a table macro named `{table}_html` exists, it's called instead of reading the column directly — `SELECT html FROM {table}_html($1)` with `id` bound. This lets a row be rendered on the fly, e.g. with the DuckDB [`tera`](https://community-extensions.duckdb.org/extensions/tera.html) community extension:

```sql
install tera from community;
load tera;

CREATE OR REPLACE MACRO publications_html(req_id) AS TABLE (
    SELECT tera_render(
        'record.html',
        json_object('id', id, 'title', title, 'abstract', abstract),
        template_path := 'templates/*.html'
    ) AS html
    FROM publications
    WHERE id = req_id::BIGINT
);
```

The Tera extension, templates, and field mapping are entirely deployment-owned init SQL — the module only needs the macro name convention and a column holding the rendered HTML.

#### Public (Auth-Free) Access

Unauthenticated requests to this endpoint (no API key, no trusted-user header) are checked against a reserved `public` role instead of being rejected with `401` outright. Grant it read access to specific tables the same way you'd grant any other role:

```bash
./tools/auth-db role add -d data/auth.db -n public --desc "unauthenticated read-only access"
./tools/auth-db permission add -d data/auth.db -r public -t publications -o r
```

A table with no `public` permission row behaves exactly as before (`401` without an API key). This only ever grants read access to the rendered HTML column — every other operation (`can_create`/`can_update`/`can_delete`/`can_query`/`can_execute`) is unaffected, since `public` is just an ordinary role name to the permission checker.

#### Index and Search Pages

`GET`/`HEAD /duckdb/html/{table}` (no `id`) serves an index or search-results page instead of a single record, with the same ETag/`public`-role/permission behavior as the record endpoint:

```bash
curl "http://localhost:8080/duckdb/html/publications?q=duckdb" \
  -H "X-API-Key: your-api-key"

curl "http://localhost:8080/duckdb/html/publications?page=2" \
  -H "X-API-Key: your-api-key"
```

- If `?q=` is present and a table macro named `{table}_html_search` exists, it's called with `q` bound as the sole parameter.
- Otherwise, if a table macro named `{table}_html_index` exists, it's called with `page` (query param, default `1`) bound as the sole parameter.
- If neither macro exists, this returns `404` — there's no static-column fallback for a listing, since there's no single row to read a column from.

Both macros follow the same single-output-column convention as `{table}_html`:

```sql
CREATE OR REPLACE MACRO publications_html_search(q) AS TABLE (
    WITH results AS (
        SELECT id, title FROM publications
        WHERE title ILIKE '%' || q || '%'
        ORDER BY year DESC LIMIT 20
    )
    SELECT tera_render(
        'search.html',
        json_object(
            'query', q,
            'base_path', 'works',  -- see "Relative links" below
            'items', (SELECT json_group_array(json_object('id', id, 'title', title)) FROM results)
        ),
        template_path := 'templates/*.html'
    ) AS html
);

CREATE OR REPLACE MACRO publications_html_index(page) AS TABLE (
    SELECT tera_render(
        'index.html',
        json_object(
            'page', page::INTEGER,
            'base_path', 'works',
            'items', (SELECT json_group_array(json_object('id', id, 'title', title)) FROM publications LIMIT 20 OFFSET (page::INTEGER - 1) * 20)
        ),
        template_path := 'templates/*.html'
    ) AS html
);
```

##### Relative Links When Served Behind a Different External Path

A record/index/search page is often reverse-proxied under a path that doesn't match this
module's own `/duckdb/html/{table}` route — e.g. an external router maps `https://host/works/*`
to this module's `/duckdb/html/publications/*` internally, so a search result needs to link to
`/works/89`, not `/duckdb/html/publications/89`. This module never inspects or rewrites the
HTML it serves — it returns the macro's `html` column byte-for-byte — so the macro itself must
bake in whatever external path its links should use, exactly like `base_path` above (the same
approach `render_search`/`render_index` already use in a `caddy-html-duckdb`-style deployment).
There's nothing to configure on the module side: `base_path` is just an ordinary value the
macro's own SQL passes into the template, independent of how the module is actually routed to.

### Chart Rendering Endpoint (`/ggsql`)

`POST /duckdb/ggsql` — like `/export?format=html` above, but for many more output formats
(Vega-Lite spec, PNG, SVG, ANSI terminal art, and more) via a separate `ggvisual` sidecar
service, instead of the single `html` writer built into the DuckDB extension. `sql` (a plain
`SELECT`) and `visualise` (the ggsql `VISUALISE ... DRAW ...` clause, no `FROM`) are separate
fields — `visualise` describes the chart for whatever `sql` returns:

```bash
curl -X POST http://localhost:8080/duckdb/ggsql \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{
    "sql": "SELECT year, revenue FROM sales ORDER BY year",
    "visualise": "VISUALISE year AS x, revenue AS y DRAW bar",
    "format": "vegalite"
  }'
```

The response's `Content-Type` matches the requested `format` (e.g. `application/json` for
`vegalite`, `image/png`, `image/svg+xml`, or `text/plain` for `ansi`/`braille` — never
JSON-wrapped, since JSON string escaping would corrupt raw terminal escape codes). Requires
`query` permission and the `ggvisual` sidecar to be reachable — set `ggvisual_service_url` in the
Caddyfile or `DUCKDB_GGVISUAL_SERVICE_URL`, and see `docker-compose.yml`'s commented `ggvisual`
service block for how to run it. Returns 503 if the sidecar isn't configured or is unreachable
(safe to retry), or the sidecar's own error category translated to the matching HTTP status
(400/504/500) if it rejects the query. See `ggsql-syntax` (above) for the shared grammar
reference.

Optional `width`/`height` (characters, max 500) and `png_width`/`png_height` (pixels, max 4000)
fields control output size for `ansi`/`braille`/`svg`/`text`-family formats and `format=png`
respectively; omit them to use the sidecar's own per-format defaults. See the `ggsql-syntax`
doc resource's "Sizing" section for the full table.

### httpserver-Compatible Endpoint

`POST /duckdb/` — Accepts raw SQL in the request body; compatible with [duck-ui](https://github.com/caioricciuti/duck-ui) and other ClickHouse-compatible clients.

```bash
# Raw SQL body
curl -X POST http://localhost:8080/duckdb/ \
  -H "X-API-Key: your-api-key" \
  -d "SELECT * FROM users LIMIT 5"

# HEAD probe (used by duck-ui on startup)
curl -I -X HEAD http://localhost:8080/duckdb/ -H "X-API-Key: your-api-key"
```

Format negotiation order: `?default_format=` → `X-ClickHouse-Format:` header → `format:` header → `Accept:` header → default (JSONCompact).

Only read-only SQL is accepted (SELECT, SHOW, DESCRIBE, EXPLAIN). Write queries return 403.

**duck-ui connection settings:**
- Host: `http://<host>/duckdb`
- Authentication: `api_key` with your API key

### MCP Endpoint

`POST /duckdb/mcp` — Model Context Protocol streamable-HTTP endpoint for LLM clients. Implements JSON-RPC 2.0 over HTTP.

See [docs/llms.txt](docs/llms.txt) for a complete LLM integration guide.

Available MCP tools:

| Tool | Description |
|------|-------------|
| `query` | Run read-only SQL, returns up to `max_mcp_rows` rows (default: 500) |
| `execute` | Run write SQL (requires `can_execute` permission) |
| `export` | Run SQL → server file → return URL (requires `exports_dir`) |
| `ggsql_chart` | Render a ggsql chart via the ggvisual sidecar → server file → return URL (requires `ggvisual_service_url`) |
| `list_tables` | List all non-internal tables |
| `list_macros` | Compact macro inventory: name, type, parameters, description |
| `list_extensions` | Installed/loaded DuckDB extensions with version |
| `describe` | Column schema for a table or view |
| `database_info` | Database statistics and metadata, including estimated row counts and export base URL |
| `schema` | Compact multi-table schema — use `table_pattern` to filter |
| `row_counts` | Row counts for all (or filtered) tables |
| `sample` | Reservoir sample from a table — better than LIMIT for exploration |
| `sample_by_id_range` | Sample rows within an ID range |
| `column_search` | Find which tables contain a column matching a name pattern |
| `value_counts` | Top-N distinct values with count, percentage, and cumulative percentage |
| `summarize` | Per-column statistics (min/max/avg/null%/approx_unique) |
| `explain` | Show the query plan for a SQL statement |
| `view_definition` | Show the SQL definition of a view or table macro |
| `relationships` | Infer foreign-key relationships from column naming patterns |
| `time_range` | Find min/max dates in timestamp columns across tables |
| `server_status` | DuckDB memory snapshot split in cache (`cache_bytes`, normally full, evictable) and working memory (`working_bytes`, `working_pct_of_limit`), `spill_bytes`, key settings and a plain-language `assessment` |
| `import_remote` | Download a parquet/csv/json file from an HTTPS URL and register it as a queryable table macro (`FROM alias()`) |
| `list_imports` | List all active remote imports with row counts, size, and expiry |
| `drop_import` | Remove a named remote import and delete the local file |
| `help` | DuckDB documentation browser — no args for TOC, keyword for a section |

MCP resources (read-only reference documents accessible at `duckdb://` URIs):

| Resource | Description |
|----------|-------------|
| `duckdb://docs/llms.txt` | Full LLM integration guide |
| `duckdb://docs/sql-syntax` | DuckDB SQL syntax reference |
| `duckdb://docs/functions` | DuckDB built-in functions reference |
| `duckdb://docs/data-types` | DuckDB data types reference |

```bash
# Initialize MCP session
curl -X POST http://localhost:8080/duckdb/mcp \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}'

# List available tools
curl -X POST http://localhost:8080/duckdb/mcp \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'

# Call the query tool
curl -X POST http://localhost:8080/duckdb/mcp \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"query","arguments":{"sql":"SELECT * FROM users LIMIT 5"}}}'
```

### Response Formats

Both `/api` and `/query` endpoints support multiple output formats:

| Format | Accept Header | File Extension | Best For |
|--------|---------------|----------------|----------|
| JSON | `application/json` | `.json` | Web APIs, debugging |
| CSV | `text/csv` | `.csv` | Spreadsheets, simple exports |
| Parquet | `application/parquet` | `.parquet` | Analytics, data lakes (5-10x smaller) |
| Arrow IPC | `application/vnd.apache.arrow.stream` | `.arrow` | Data pipelines, zero-copy transfers |

```bash
# Using Accept header
curl http://localhost:8080/duckdb/api/users -H "X-API-Key: key" -H "Accept: text/csv"
curl http://localhost:8080/duckdb/api/users -H "X-API-Key: key" -H "Accept: application/parquet" -o data.parquet

# Using file extension (GET query)
curl "http://localhost:8080/duckdb/query/SELECT%20*%20FROM%20users/result.parquet" -H "X-API-Key: key" -o data.parquet
```

## Security Features

1. **SQL Injection Protection**: All queries use parameterized statements
2. **Input Validation**: Table and column names are sanitized
3. **Internal Table Protection**: Auth tables (`api_keys`, `roles`, `permissions`, `trusted_users`) cannot be accessed via API
4. **API Key Hashing**: Keys are stored as bcrypt hashes
5. **Transactional Writes**: All modifications are atomic
6. **Query Timeouts**: Prevents long-running queries
7. **Role-Based Access**: Fine-grained permissions at table level
8. **Execute Permission**: Write SQL requires explicit `can_execute` grant (separate from read)
9. **CORS Preflight**: OPTIONS requests bypass auth; CORS origins are strictly enforced
10. **Request ID Tracing**: All requests include a unique request ID for distributed tracing

### Rate Limiting

Rate limiting is intentionally **not** implemented in this module. Caddy has excellent rate limiting plugins:

```caddyfile
:8080 {
    rate_limit {
        zone duckdb_api {
            key {remote_host}
            events 100
            window 1m
        }
    }

    route /duckdb/* {
        duckdb { # ... }
    }
}
```

### OpenAPI Specification

A complete OpenAPI 3.0 specification (API version 1.4.0) is available at `/duckdb/openapi.json`:

```bash
curl http://localhost:8080/duckdb/openapi.json
```

**Swagger UI** (interactive docs) is available at `/duckdb/docs/`.

For local development without Docker:

```bash
make swagger-ui    # Downloads to ./swagger-ui-dist
```

## Example Usage

### 1. Setup Auth Database

```bash
./tools/auth-db init -d data/auth.db
./tools/auth-db key add -d data/auth.db -r admin
# Output: ✓ API key created successfully!
#         API Key: <your-generated-key>
```

### 2. Start the Server

```bash
make run
```

### 3. Create a Table

```bash
curl -X POST http://localhost:8080/duckdb/query \
  -H "X-API-Key: my-admin-key" \
  -H "Content-Type: application/json" \
  -d '{
    "sql": "CREATE TABLE users (id INTEGER PRIMARY KEY, name VARCHAR, email VARCHAR, age INTEGER)"
  }'
```

### 4. Use CRUD Operations

See the [API Endpoints](#api-endpoints) section and [EXAMPLE_QUERIES.md](EXAMPLE_QUERIES.md) for full examples.

## Development

### Project Structure

```
caddy-duckdb-module/
├── module.go              # Caddy module entry point, ServeHTTP, config
├── config.go              # Configuration structs
├── database/
│   ├── manager.go         # Database connection manager, auth schema init
│   └── operations.go      # CRUD operations
├── auth/
│   ├── models.go          # Auth data structures (APIKey, Role, Permission, TrustedUser)
│   ├── authorizer.go      # API key + trusted user caching and lookup
│   └── middleware.go      # Auth middleware, internal table helpers
├── handlers/
│   ├── crud.go            # CRUD handlers
│   ├── query.go           # Query handler
│   ├── execute.go         # Execute handler (write SQL)
│   ├── export.go          # Export handler (SQL → file → URL)
│   ├── import.go          # Remote import handler (download → parquet → table macro)
│   ├── mcp.go             # MCP streamable-HTTP endpoint
│   ├── mcp_args.go        # MCP tool argument parsing helpers
│   ├── mcp_schema.go      # MCP tool JSON schema definitions
│   ├── httpserver.go      # httpserver-compatible handler (POST /)
│   ├── columns.go         # Column schema endpoint
│   ├── params.go          # Parameter parsing
│   ├── internal_tables.go # Shared helpers: containsInternalTables, stripSQLComments
│   └── openapi.go         # OpenAPI 3.0 specification handler
├── formats/
│   ├── json.go            # JSON formatter
│   ├── sanitize.go        # DuckDB type sanitization (Map, UUID, Decimal → JSON-safe)
│   ├── csv.go             # CSV formatter
│   ├── parquet.go         # Apache Parquet formatter
│   └── arrow.go           # Apache Arrow IPC formatter
├── tools/
│   └── auth-db-src/
│       └── main.go        # auth-db CLI tool source
├── docs/
│   └── llms.txt           # LLM integration guide (MCP + token-saving)
└── examples/
    └── Caddyfile.docker   # Reference Caddyfile for Docker with all env vars
```

### Make Targets

| Target | Description |
|--------|-------------|
| `make build` | Build the Caddy binary |
| `make build-tools` | Build the auth-db CLI tool |
| `make build-all` | Build both |
| `make run` | Build and run with example Caddyfile |
| `make test` | Run all tests |
| `make fmt` | Format code |
| `make vet` | Run go vet |
| `make lint` | Run fmt + vet |
| `make clean` | Remove build artifacts |
| `make swagger-ui` | Download Swagger UI to ./swagger-ui-dist |
| `make docker-build` | Build Docker image |
| `make docker-run` | Run with docker-compose |
| `make help` | Show all available targets |

### Running Tests

```bash
make test
# or directly:
go test ./...
```

Integration tests in `example_queries_test.go` cover all endpoints and features using an in-memory DuckDB instance.

## Concurrency and Multi-User Support

### Concurrent Operations

This module handles multiple simultaneous requests efficiently:

- **Concurrent Reads**: Multiple users can read simultaneously without blocking
- **Concurrent Inserts**: Multiple users can insert into the same or different tables
- **Mixed Read/Write**: Reads are never blocked by writes (DuckDB MVCC)
- **Connection Pooling**: Configured to support `threads * 2` concurrent connections

Write operations automatically retry on conflicts with exponential backoff (up to 3 attempts).

### Important Limitations

**Single-Process Only:**
DuckDB is designed for single-process access. This module works within one Caddy server instance but **does not support**:
- Multiple Caddy instances writing to the same database file
- Distributed deployments with shared database files

For multi-instance deployments:
1. Use **read-only replicas**: Configure additional instances with `access_mode read_only`
2. Use a **single writer** instance for all write operations

## Limitations

- **Multi-Process Writes**: Not supported — only one Caddy instance can write to a database file
- Internal auth tables (`api_keys`, `roles`, `permissions`, `trusted_users`) cannot be queried via the API
- DELETE operations require a WHERE clause for safety
- Network connectivity required for initial dependency download

## Contributing

Contributions are welcome! Please:

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests
5. Run `go fmt ./...` and `go vet ./...`
6. Submit a pull request

## License

[MIT License](LICENSE)

## Credits

Built with:
- [Caddy](https://caddyserver.com/)
- [DuckDB](https://duckdb.org/)
- [duckdb-go](https://github.com/duckdb/duckdb-go)
- [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)
