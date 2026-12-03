package handlers

import (
	"regexp"
	"strings"

	"github.com/tobilg/caddy-duckdb-module/database"
)

// Pre-compiled regexes for internal table protection (compiled once at package init)
var (
	// SQL comment patterns
	blockCommentRegex = regexp.MustCompile(`/\*[\s\S]*?\*/`)
	lineCommentRegex  = regexp.MustCompile(`--[^\n]*`)
	whitespaceRegex   = regexp.MustCompile(`\s+`)

	// Internal table patterns with word boundaries
	internalTablePatterns = []*regexp.Regexp{
		regexp.MustCompile(`\bapi_keys\b`),
		regexp.MustCompile(`\broles\b`),
		regexp.MustCompile(`\bpermissions\b`),
		regexp.MustCompile(`\btrusted_users\b`),
	}

	// CONNECT/DISCONNECT as the first keyword of a statement -- see
	// containsConnectStatement.
	connectStatementRegex = regexp.MustCompile(`(?i)^(connect|disconnect)\b`)
)

// containsConnectStatement reports whether sql contains a CONNECT or
// DISCONNECT statement. These route a DuckDB session to a remote database
// attached with TYPE adbc or a native quack: server (see
// https://duckdb.org/docs/2.0/sql/statements/connect) and forward every
// following statement on that physical connection to the remote's own
// dialect until DISCONNECT. That is fundamentally incompatible with this
// module's one-shot prepare/execute-per-call model over a pooled
// connection: reproduced against both a Hardcharger ADBC attachment and a
// native quack: server, CONNECT leaves the issuing connection (and in the
// quack case, apparently shared catalog state such as locally-defined
// macros) broken for every subsequent call, recoverable only by
// restarting the server -- regardless of which backend or role issued it.
// Blocked outright rather than merely documented, the same way
// containsInternalTables blocks access to auth tables.
func containsConnectStatement(sql string) bool {
	statements, err := database.ParseSQL(sql)
	if err != nil {
		return connectStatementRegex.MatchString(strings.TrimSpace(stripSQLComments(sql)))
	}
	for _, stmt := range statements {
		if connectStatementRegex.MatchString(strings.TrimSpace(stmt)) {
			return true
		}
	}
	return false
}

// containsInternalTables checks if the SQL query references internal auth tables.
// Uses comment stripping and word-boundary matching to prevent bypass attempts
// like SQL comments (api/**/keys) or whitespace variations.
func containsInternalTables(sql string) bool {
	// Strip SQL comments to prevent bypass via api/**/keys or similar
	cleaned := stripSQLComments(sql)

	// Normalize whitespace (collapse multiple spaces/tabs/newlines into single space)
	cleaned = whitespaceRegex.ReplaceAllString(cleaned, " ")

	// Convert to lowercase for case-insensitive matching
	lowerSQL := strings.ToLower(cleaned)

	// Check against pre-compiled patterns
	for _, pattern := range internalTablePatterns {
		if pattern.MatchString(lowerSQL) {
			return true
		}
	}

	return false
}

// stripSQLComments removes SQL comments from a query string.
// Handles both block comments (/* ... */) and line comments (-- ...).
func stripSQLComments(sql string) string {
	// Remove block comments /* ... */ (non-greedy to handle multiple comments)
	sql = blockCommentRegex.ReplaceAllString(sql, " ")

	// Remove line comments -- ... (everything from -- to end of line)
	sql = lineCommentRegex.ReplaceAllString(sql, " ")

	return sql
}
