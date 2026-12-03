#!/bin/sh
# Entrypoint for the caddy-duckdb-module image.
#
# Seeds a fresh auth database with a default admin role + API key on first
# start, so new deployments don't need a host-side `auth-db init` step
# before `podman-compose up`. Strictly a first-start convenience: if
# $DUCKDB_AUTH_DATABASE_PATH already exists (any existing deployment,
# mounted or not), this is a no-op -- `auth-db init` itself also refuses to
# run against an existing file, so the check below is belt-and-suspenders,
# not the only guard.
#
# The generated key is never printed to stdout/logs (container logs are
# often shipped to a separate aggregator with its own retention/access
# policy); it is written only to a file next to auth.db, inside the same
# mounted directory an operator already has access to.
set -eu

AUTH_DB_PATH="${DUCKDB_AUTH_DATABASE_PATH:-/data/auth.db}"

if [ ! -f "$AUTH_DB_PATH" ]; then
    auth_dir=$(dirname "$AUTH_DB_PATH")
    mkdir -p "$auth_dir"

    auth-db init -d "$AUTH_DB_PATH"
    key_output=$(auth-db key add -d "$AUTH_DB_PATH" -r admin --note "auto-seeded on first start")

    key_file="$auth_dir/admin-api-key.txt"
    echo "$key_output" | sed -n 's/^[[:space:]]*API Key:[[:space:]]*//p' > "$key_file"
    chmod 600 "$key_file"

    echo "caddy-duckdb-module: seeded a new auth database at $AUTH_DB_PATH -- admin API key written to $key_file"
fi

exec "$@"
