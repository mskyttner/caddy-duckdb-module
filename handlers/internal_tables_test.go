package handlers

import "testing"

func TestContainsConnectStatement(t *testing.T) {
	tests := []struct {
		name     string
		sql      string
		expected bool
	}{
		{
			name:     "bare CONNECT alias",
			sql:      "CONNECT hc",
			expected: true,
		},
		{
			name:     "bare DISCONNECT with no target",
			sql:      "DISCONNECT",
			expected: true,
		},
		{
			name:     "lowercase connect",
			sql:      "connect hc",
			expected: true,
		},
		{
			name:     "CONNECT followed by more statements",
			sql:      "CONNECT hc; SELECT count(*) FROM openalex.works; DISCONNECT;",
			expected: true,
		},
		{
			name:     "CONNECT as a later statement, not the first",
			sql:      "SELECT 1; CONNECT hc; SELECT 2;",
			expected: true,
		},
		{
			name:     "CONNECT to a quoted connection string",
			sql:      "CONNECT 'postgres:dbname=mydb host=localhost'",
			expected: true,
		},
		{
			name:     "ordinary SELECT",
			sql:      "SELECT * FROM openalex.works LIMIT 5",
			expected: false,
		},
		{
			name:     "a string literal mentioning connect is not a statement",
			sql:      "SELECT 'please connect later' AS note",
			expected: false,
		},
		{
			name:     "a column named disconnected_at is not a statement",
			sql:      "SELECT disconnected_at FROM sessions",
			expected: false,
		},
		{
			name:     "CONNECT hidden inside a remote_sql string argument is not a local statement",
			sql:      "FROM hardcharger('CONNECT hc')",
			expected: false,
		},
		{
			name:     "CONNECT after a line comment",
			sql:      "-- comment\nCONNECT hc",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := containsConnectStatement(tt.sql)
			if result != tt.expected {
				t.Errorf("containsConnectStatement(%q) = %v, want %v", tt.sql, result, tt.expected)
			}
		})
	}
}
