-- init.sql for examples/compose.hardcharger.yaml -- passes queries through to a
-- remote Hardcharger/DuckDB server via the adbc_scanner extension + the
-- Hardcharger ADBC driver (both pre-installed into the image, see Dockerfile).
--
-- Unlike the DiVA example (examples/init.sql), this ATTACHes no local file --
-- the "database" is a live remote connection, reached per-query via
-- adbc_scan(). See analysis/swemetrics_adbc_hardcharger.sql in the demetrius
-- repo for the interactive DuckDB-CLI version this is adapted from.
--
-- HC_USER / HC_PASS must be set in the container environment (compose
-- `environment:`, from a .env file or the host env -- never hardcoded here).
-- The host:port below is deployment-specific, like the bind-mounted file
-- paths in examples/init.sql -- edit it for the target Hardcharger server.
--
-- Credentials use this module's own ${NAME} env-var expansion
-- (database/init.go, see PR #54) rather than DuckDB's getenv(): getenv()
-- needs the core_functions extension's catalog registration gated behind
-- enable_external_access, which this module's duckdb-go/v2 engine doesn't
-- expose (confirmed: "Cannot enable external access while database is
-- running" -- the setting can't be flipped post-connection). ${NAME} is
-- expanded by this module in Go, before the statement ever reaches
-- DuckDB, so it has no such dependency.

SET search_path='memory,main';

-- The query_farm repository is already registered at image-build time
-- (Dockerfile), but LOAD ... FROM query_farm needs it declared in this
-- session too -- see the matching comment in examples/init.sql.
SET allow_extension_repositories = 'allowed';
CREATE EXTENSION REPOSITORY IF NOT EXISTS query_farm WITH PREFIX 'https://duckdb-extensions.query.farm';
LOAD adbc_scanner FROM query_farm;

CREATE OR REPLACE SECRET hc (
    TYPE adbc,
    SCOPE 'hardcharger://db.swemetrics.se:443',
    driver 'hardcharger',
    uri 'hardcharger://db.swemetrics.se:443',
    username '${HC_USER}',
    password '${HC_PASS}'
);

ATTACH IF NOT EXISTS 'hardcharger://db.swemetrics.se:443' AS hc (TYPE adbc);

-- Hardcharger's stateful CONNECT/DISCONNECT session mode (which sends
-- following statements verbatim in Hardcharger's own dialect) does not fit
-- this module's one-shot prepare/execute-per-call model -- reproduced, it
-- corrupts the shared connection until the server is restarted, not just a
-- clean failure. The module itself now rejects CONNECT/DISCONNECT outright
-- (handlers/internal_tables.go's containsConnectStatement), so this is
-- enforced, not just documented -- use adbc_scan() per call instead. The
-- result comes back as a normal relation, so it can be filtered, joined
-- with local tables, or exported like any other query:
--
--   FROM adbc_scan('hc', 'FROM openalex.works ORDER BY cited_by_count DESC LIMIT 100')
--
-- A convenience macro so callers don't have to repeat the connection name
-- or write adbc_scan() directly:
CREATE OR REPLACE MACRO hardcharger(remote_sql) AS TABLE
    FROM adbc_scan('hc', remote_sql);

COMMENT ON MACRO TABLE hardcharger IS
    'Run a SQL query against the attached Hardcharger server (catalog.table names, e.g. openalex.works) and return the result as a local relation.';
