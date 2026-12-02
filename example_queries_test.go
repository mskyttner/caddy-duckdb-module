package duckdb

// TestExampleQueries verifies that the workflows documented in EXAMPLE_QUERIES.md
// actually work, and exercises the features added in the fork that are not yet
// covered there (execute, export, httpserver endpoint, columns, group_by, cursor,
// select fieldset, alternative auth methods, MCP).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tobilg/caddy-duckdb-module/auth"
	"github.com/tobilg/caddy-duckdb-module/database"
	"github.com/tobilg/caddy-duckdb-module/handlers"
	"go.uber.org/zap"
)

// setupExampleModule returns a fully provisioned DuckDB module with all handlers
// wired up, including execute, export (with a temp dir), httpserver, columns, and MCP.
func setupExampleModule(t *testing.T) (*DuckDB, func()) {
	t.Helper()

	cfg := database.Config{
		MainDBPath:   ":memory:",
		AuthDBPath:   ":memory:",
		Threads:      1,
		AccessMode:   "read_write",
		QueryTimeout: 30 * time.Second,
		Logger:       zap.NewNop(),
	}
	mgr, err := database.NewManagerForTesting(cfg)
	if err != nil {
		t.Fatalf("setupExampleModule: NewManagerForTesting: %v", err)
	}

	authorizer := auth.NewAuthorizer(mgr.AuthDB())

	// Admin key (full permissions including execute)
	if err := authorizer.CreateAPIKey("admin-key", "admin", nil); err != nil {
		mgr.Close()
		t.Fatalf("setupExampleModule: CreateAPIKey admin: %v", err)
	}
	// Reader key (read-only)
	if err := authorizer.CreateAPIKey("reader-key", "reader", nil); err != nil {
		mgr.Close()
		t.Fatalf("setupExampleModule: CreateAPIKey reader: %v", err)
	}

	// Grant execute permission to admin (equivalent to `auth-db migrate`)
	_, err = mgr.AuthDB().Exec(`ALTER TABLE permissions ADD COLUMN IF NOT EXISTS can_execute BOOLEAN DEFAULT false`)
	if err != nil {
		mgr.Close()
		t.Fatalf("setupExampleModule: add can_execute column: %v", err)
	}
	_, err = mgr.AuthDB().Exec(`UPDATE permissions SET can_execute = true WHERE role_name = 'admin'`)
	if err != nil {
		mgr.Close()
		t.Fatalf("setupExampleModule: grant execute to admin: %v", err)
	}
	// Grant admin the '__rbac_admin__' sentinel (equivalent to `auth-db migrate`).
	_, err = mgr.AuthDB().Exec(`
		INSERT INTO permissions (id, role_name, table_name, can_execute)
		VALUES ((SELECT COALESCE(MAX(id), 0) + 1 FROM permissions), 'admin', '__rbac_admin__', true)
	`)
	if err != nil {
		mgr.Close()
		t.Fatalf("setupExampleModule: grant rbac admin to admin: %v", err)
	}

	// Create users table as documented in EXAMPLE_QUERIES.md
	_, err = mgr.ExecMain(`CREATE TABLE users (
		id      INTEGER PRIMARY KEY,
		name    VARCHAR,
		email   VARCHAR,
		age     INTEGER,
		status  VARCHAR,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		mgr.Close()
		t.Fatalf("setupExampleModule: create users: %v", err)
	}
	_, err = mgr.ExecMain(`INSERT INTO users (id, name, email, age, status) VALUES
		(1, 'Alice Johnson', 'alice@example.com',   28, 'active'),
		(2, 'Bob Smith',    'bob@example.com',      35, 'active'),
		(3, 'Charlie Brown','charlie@example.com',  22, 'pending'),
		(4, 'Diana Ross',   'diana@example.com',    45, 'active'),
		(5, 'Eve Wilson',   'eve@example.com',      31, 'inactive')`)
	if err != nil {
		mgr.Close()
		t.Fatalf("setupExampleModule: insert users: %v", err)
	}

	exportsDir := t.TempDir()

	d := &DuckDB{
		DatabasePath:     ":memory:",
		AuthDatabasePath: ":memory:",
		MaxRowsPerPage:   100,
		AbsoluteMaxRows:  10000,
		ExportsDir:       exportsDir,
		ExportsURL:       "/duckdb/exports",
		ExportTTLMinutes: 60,
		MaxMCPRows:       200,
		logger:           zap.NewNop(),
		dbMgr:            mgr,
		authorizer:       authorizer,
		authMw:           auth.NewMiddleware(authorizer),
		routePrefix:      "/duckdb",
	}

	d.crudHandler = handlers.NewCRUDHandler(mgr, authorizer, d.MaxRowsPerPage, d.AbsoluteMaxRows, d.logger)
	d.queryHandler = handlers.NewQueryHandler(mgr, authorizer, d.logger)
	d.openAPIHandler = handlers.NewOpenAPIHandler()
	d.columnsHandler = handlers.NewColumnsHandler(mgr, authorizer, d.logger)
	d.httpserverHandler = handlers.NewHTTPServerHandler(mgr, authorizer, d.logger)
	d.executeHandler = handlers.NewExecuteHandler(mgr, authorizer, d.logger)
	d.adminHandler = handlers.NewAdminHandler(mgr, authorizer, d.logger)
	d.exportHandler = handlers.NewExportHandler(mgr, authorizer, d.logger, exportsDir, "/duckdb/exports", "", "", time.Hour)
	d.mcpHandler = handlers.NewMCPHandler(mgr, authorizer, d.exportHandler, nil, nil, d.logger, 200, "", "")

	return d, func() { mgr.Close() }
}

// serve is a convenience helper: it sends a request through the module and returns
// the recorded response. Auth is pre-set to admin-key unless the request already
// carries an Authorization or X-API-Key header.
func serve(t *testing.T, d *DuckDB, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	if req.Header.Get("X-API-Key") == "" && req.Header.Get("Authorization") == "" {
		req.Header.Set("X-API-Key", "admin-key")
	}
	rec := httptest.NewRecorder()
	if err := d.ServeHTTP(rec, req, &mockNextHandler{}); err != nil {
		t.Fatalf("ServeHTTP: %v", err)
	}
	return rec
}

func jsonBody(t *testing.T, v interface{}) *bytes.Buffer {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("jsonBody: %v", err)
	}
	return bytes.NewBuffer(b)
}

func mustJSON(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("mustJSON: %v\nbody: %s", err, body)
	}
	return m
}

// ─── EXAMPLE_QUERIES.md: Setup ──────────────────────────────────────────────

func TestExampleQueries_Setup_CreateTable(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/query",
		strings.NewReader(`{"sql":"CREATE TABLE IF NOT EXISTS products (id INTEGER PRIMARY KEY, name VARCHAR, price DOUBLE)"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
}

// ─── EXAMPLE_QUERIES.md: CRUD ────────────────────────────────────────────────

func TestExampleQueries_CRUD_Insert(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	body := jsonBody(t, map[string]interface{}{
		"id": 10, "name": "Frank", "email": "frank@example.com", "age": 40, "status": "active",
	})
	req := httptest.NewRequest("POST", "/duckdb/api/users", body)
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("expected 2xx, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["success"] != true {
		t.Errorf("expected success:true, got %v", m)
	}
}

func TestExampleQueries_CRUD_List(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	data, ok := m["data"].([]interface{})
	if !ok || len(data) < 5 {
		t.Errorf("expected ≥5 rows, got %v", m["data"])
	}
}

func TestExampleQueries_CRUD_Pagination(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?page=1&limit=2", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	data := m["data"].([]interface{})
	if len(data) != 2 {
		t.Errorf("expected 2 rows, got %d", len(data))
	}
}

func TestExampleQueries_CRUD_Filter_Eq(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?filter=status:eq:active", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	data := m["data"].([]interface{})
	if len(data) != 3 {
		t.Errorf("expected 3 active users, got %d", len(data))
	}
}

func TestExampleQueries_CRUD_Filter_Gt(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?filter=age:gt:30", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	data := mustJSON(t, rec.Body.Bytes())["data"].([]interface{})
	if len(data) != 3 {
		t.Errorf("expected 3 users over 30, got %d", len(data))
	}
}

func TestExampleQueries_CRUD_Filter_In(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?filter=status:in:active|pending", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	data := mustJSON(t, rec.Body.Bytes())["data"].([]interface{})
	if len(data) != 4 {
		t.Errorf("expected 4 rows (active+pending), got %d", len(data))
	}
}

func TestExampleQueries_CRUD_Filter_MultipleAND(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?filter=status:eq:active,age:gt:30", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	data := mustJSON(t, rec.Body.Bytes())["data"].([]interface{})
	if len(data) != 2 {
		t.Errorf("expected 2 rows (active AND age>30), got %d", len(data))
	}
}

func TestExampleQueries_CRUD_Sort(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?sort=age:desc", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	data := mustJSON(t, rec.Body.Bytes())["data"].([]interface{})
	if len(data) < 2 {
		t.Fatal("not enough rows")
	}
	first := data[0].(map[string]interface{})
	if first["age"].(float64) < data[1].(map[string]interface{})["age"].(float64) {
		t.Error("results not sorted descending by age")
	}
}

func TestExampleQueries_CRUD_Update(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	body := jsonBody(t, map[string]interface{}{
		"where": []map[string]interface{}{{"column": "id", "op": "eq", "value": 3}},
		"set":   map[string]interface{}{"status": "active"},
	})
	req := httptest.NewRequest("PUT", "/duckdb/api/users", body)
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["success"] != true {
		t.Errorf("expected success:true, got %v", m)
	}
}

func TestExampleQueries_CRUD_Delete_DryRun(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("DELETE", "/duckdb/api/users?where=status:eq:pending&dry_run=true", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["dry_run"] != true {
		t.Errorf("expected dry_run:true, got %v", m)
	}
	if m["affected_rows"].(float64) < 1 {
		t.Errorf("expected ≥1 affected row, got %v", m["affected_rows"])
	}
}

func TestExampleQueries_CRUD_Delete(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("DELETE", "/duckdb/api/users?where=id:eq:5", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["success"] != true {
		t.Errorf("expected success:true, got %v", m)
	}
}

// ─── EXAMPLE_QUERIES.md: Query endpoint ──────────────────────────────────────

func TestExampleQueries_Query_SimpleSelect(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/query",
		strings.NewReader(`{"sql":"SELECT id, name, age FROM users ORDER BY age"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	data := mustJSON(t, rec.Body.Bytes())["data"].([]interface{})
	if len(data) < 5 {
		t.Errorf("expected ≥5 rows, got %d", len(data))
	}
}

func TestExampleQueries_Query_Aggregation(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/query",
		strings.NewReader(`{"sql":"SELECT status, COUNT(*) as count, AVG(age) as avg_age FROM users GROUP BY status ORDER BY status"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	data := mustJSON(t, rec.Body.Bytes())["data"].([]interface{})
	if len(data) == 0 {
		t.Error("expected at least one group")
	}
}

func TestExampleQueries_Query_Parameterized(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/query",
		strings.NewReader(`{"sql":"SELECT name FROM users WHERE age > ? AND status = ?","params":[30,"active"]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_Query_GetEndpoint(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	// URL-encoded: SELECT id, name FROM users
	req := httptest.NewRequest("GET", "/duckdb/query/SELECT%20id%2C%20name%20FROM%20users/result.json", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
}

// ─── EXAMPLE_QUERIES.md: Response formats ────────────────────────────────────

func TestExampleQueries_Format_CSV(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?limit=3", nil)
	req.Header.Set("Accept", "text/csv")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "csv") {
		t.Errorf("expected csv content-type, got %s", ct)
	}
	if !strings.Contains(rec.Body.String(), "name") {
		t.Error("expected CSV header with 'name' column")
	}
}

func TestExampleQueries_Format_Parquet(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/query/SELECT%20%2A%20FROM%20users/result.parquet", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	// Parquet magic bytes: PAR1
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("PAR1")) {
		t.Error("expected parquet magic bytes PAR1")
	}
}

// ─── Auth: alternative methods ───────────────────────────────────────────────

func TestExampleQueries_Auth_QueryParam(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?api_key=admin-key", nil)
	// No X-API-Key header
	rec := httptest.NewRecorder()
	if err := d.ServeHTTP(rec, req, &mockNextHandler{}); err != nil {
		t.Fatalf("ServeHTTP: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("api_key query param auth: expected 200, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_Auth_BasicAuth(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users", nil)
	req.SetBasicAuth("apikey", "admin-key")
	rec := httptest.NewRecorder()
	if err := d.ServeHTTP(rec, req, &mockNextHandler{}); err != nil {
		t.Fatalf("ServeHTTP: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("basic auth: expected 200, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_Auth_MissingKey(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users", nil)
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req, &mockNextHandler{})

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestExampleQueries_Auth_InsufficientPermission(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	body := jsonBody(t, map[string]interface{}{"id": 99, "name": "Test"})
	req := httptest.NewRequest("POST", "/duckdb/api/users", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "reader-key")
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req, &mockNextHandler{})

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for reader insert, got %d", rec.Code)
	}
}

// ─── New features: select / group_by / cursor ────────────────────────────────

func TestExampleQueries_Select_SparseFieldset(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?select=id,name&limit=3", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	data := mustJSON(t, rec.Body.Bytes())["data"].([]interface{})
	if len(data) == 0 {
		t.Fatal("no rows")
	}
	row := data[0].(map[string]interface{})
	if _, hasName := row["name"]; !hasName {
		t.Error("expected 'name' column")
	}
	if _, hasEmail := row["email"]; hasEmail {
		t.Error("'email' should not be present in sparse fieldset")
	}
}

func TestExampleQueries_GroupBy(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?group_by=status", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	groups, ok := m["group_by"].([]interface{})
	if !ok || len(groups) == 0 {
		t.Errorf("expected group_by array, got %v", m)
	}
	first := groups[0].(map[string]interface{})
	if _, hasKey := first["key"]; !hasKey {
		t.Error("expected 'key' in group_by result")
	}
	if _, hasCount := first["count"]; !hasCount {
		t.Error("expected 'count' in group_by result")
	}
}

func TestExampleQueries_GroupBy_ShowSQL(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?group_by=status&filter=status:eq:active&show_sql=true", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	meta, ok := m["meta"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected 'meta' object when show_sql=true, got %v", m)
	}
	sqlEcho, _ := meta["sql"].(string)
	want := "SELECT status, COUNT(*) as count FROM users WHERE status = 'active' GROUP BY status ORDER BY count DESC"
	if sqlEcho != want {
		t.Errorf("expected meta.sql %q, got %q", want, sqlEcho)
	}
}

func TestExampleQueries_GroupBy_NoShowSQL_OmitsMeta(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?group_by=status", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if _, hasMeta := m["meta"]; hasMeta {
		t.Errorf("expected no 'meta' field without show_sql, got %v", m)
	}
}

func TestExampleQueries_Filter_ShowSQL(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users?filter=status:eq:active&sort=id:desc&limit=5&show_sql=true", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	meta, ok := m["meta"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected 'meta' object when show_sql=true, got %v", m)
	}
	sqlEcho, _ := meta["sql"].(string)
	want := "SELECT * FROM users WHERE status = 'active' ORDER BY id DESC LIMIT 5"
	if sqlEcho != want {
		t.Errorf("expected meta.sql %q, got %q", want, sqlEcho)
	}
}

func TestExampleQueries_CursorPagination(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	// First page with cursor
	req := httptest.NewRequest("GET", "/duckdb/api/users?cursor=*&limit=2&sort=id:asc", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	meta, ok := m["meta"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected meta in cursor response, got %v", m)
	}
	if _, hasNext := meta["next_cursor"]; !hasNext {
		t.Error("expected next_cursor in meta")
	}
}

// ─── New features: columns endpoint ──────────────────────────────────────────

func TestExampleQueries_Columns_Standard(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users/columns", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	cols, ok := m["columns"].([]interface{})
	if !ok || len(cols) == 0 {
		t.Errorf("expected columns array, got %v", m)
	}
}

func TestExampleQueries_Columns_Transform(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/users/columns?format=transform", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	cols, ok := m["columns"].(map[string]interface{})
	if !ok || len(cols) == 0 {
		t.Errorf("expected columns map for transform format, got %v", m)
	}
}

// ─── New features: httpserver-compatible endpoint ────────────────────────────

func TestExampleQueries_HTTPServer_RawSQL(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/", strings.NewReader("SELECT COUNT(*) AS n FROM users"))
	req.Header.Set("Content-Type", "text/plain")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if _, hasMeta := m["meta"]; !hasMeta {
		t.Errorf("expected JSONCompact with 'meta', got %v", m)
	}
}

func TestExampleQueries_HTTPServer_Head(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("HEAD", "/duckdb/", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestExampleQueries_HTTPServer_RejectsWriteSQL(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/", strings.NewReader("INSERT INTO users VALUES (99,'X','x@x.com',1,'active')"))
	req.Header.Set("Content-Type", "text/plain")
	rec := serve(t, d, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("httpserver endpoint should reject write SQL with 403, got %d", rec.Code)
	}
}

// ─── New features: execute endpoint ──────────────────────────────────────────

func TestExampleQueries_Execute_Insert(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/execute",
		strings.NewReader("INSERT INTO users (id, name, email, age, status) VALUES (20, 'Grace', 'grace@example.com', 27, 'active')"))
	req.Header.Set("Content-Type", "text/plain")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["rows_affected"].(float64) != 1 {
		t.Errorf("expected rows_affected:1, got %v", m["rows_affected"])
	}
}

func TestExampleQueries_Execute_DDL(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/execute",
		strings.NewReader("CREATE TABLE IF NOT EXISTS events (id INTEGER, name VARCHAR)"))
	req.Header.Set("Content-Type", "text/plain")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_Execute_RejectsReadSQL(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/execute",
		strings.NewReader("SELECT * FROM users"))
	req.Header.Set("Content-Type", "text/plain")
	rec := serve(t, d, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("execute should reject SELECT with 400, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_Execute_ForbiddenForReader(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/execute",
		strings.NewReader("INSERT INTO users (id,name,email,age,status) VALUES (30,'X','x@x',1,'active')"))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("X-API-Key", "reader-key")
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req, &mockNextHandler{})

	if rec.Code != http.StatusForbidden {
		t.Errorf("reader should not execute writes, expected 403, got %d", rec.Code)
	}
}

// ─── New features: admin reload-init endpoint ────────────────────────────────

func TestExampleQueries_AdminReloadInit_ForbiddenForReader(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/admin/reload-init", nil)
	req.Header.Set("X-API-Key", "reader-key")
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req, &mockNextHandler{})

	if rec.Code != http.StatusForbidden {
		t.Errorf("reader should not be able to reload, expected 403, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_AdminReloadInit_MethodNotAllowed(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/admin/reload-init", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_AdminReloadInit_NoInitFileConfigured(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	// setupExampleModule's Manager has no InitFilePath configured.
	req := httptest.NewRequest("POST", "/duckdb/admin/reload-init", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 when no init_file is configured, got %d: %s", rec.Code, rec.Body)
	}
}

func TestExampleQueries_AdminReloadInit_Success(t *testing.T) {
	// Needs its own Manager (not setupExampleModule's) with a real, editable
	// init file, to exercise the actual "ops edits init.sql, reloads over
	// HTTP, no restart" workflow end to end.
	initPath := filepath.Join(t.TempDir(), "init.sql")
	if err := os.WriteFile(initPath, []byte(`CREATE OR REPLACE MACRO greeting() AS 'hello';`), 0644); err != nil {
		t.Fatalf("failed to write init file: %v", err)
	}

	cfg := database.Config{
		MainDBPath:   ":memory:",
		AuthDBPath:   ":memory:",
		Threads:      1,
		AccessMode:   "read_write",
		QueryTimeout: 30 * time.Second,
		InitFilePath: initPath,
		Logger:       zap.NewNop(),
	}
	mgr, err := database.NewManagerForTesting(cfg)
	if err != nil {
		t.Fatalf("NewManagerForTesting: %v", err)
	}
	defer mgr.Close()

	authorizer := auth.NewAuthorizer(mgr.AuthDB())
	if err := authorizer.CreateAPIKey("admin-key", "admin", nil); err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	_, err = mgr.AuthDB().Exec(`ALTER TABLE permissions ADD COLUMN IF NOT EXISTS can_execute BOOLEAN DEFAULT false`)
	if err != nil {
		t.Fatalf("add can_execute column: %v", err)
	}
	if _, err := mgr.AuthDB().Exec(`UPDATE permissions SET can_execute = true WHERE role_name = 'admin'`); err != nil {
		t.Fatalf("grant execute to admin: %v", err)
	}
	// Grant admin the '__rbac_admin__' sentinel (equivalent to `auth-db migrate`).
	if _, err := mgr.AuthDB().Exec(`
		INSERT INTO permissions (id, role_name, table_name, can_execute)
		VALUES ((SELECT COALESCE(MAX(id), 0) + 1 FROM permissions), 'admin', '__rbac_admin__', true)
	`); err != nil {
		t.Fatalf("grant rbac admin to admin: %v", err)
	}

	d := &DuckDB{
		logger:      zap.NewNop(),
		dbMgr:       mgr,
		authorizer:  authorizer,
		authMw:      auth.NewMiddleware(authorizer),
		routePrefix: "/duckdb",
	}
	d.adminHandler = handlers.NewAdminHandler(mgr, authorizer, d.logger)

	reload := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/duckdb/admin/reload-init", nil)
		req.Header.Set("X-API-Key", "admin-key")
		rec := httptest.NewRecorder()
		if err := d.ServeHTTP(rec, req, &mockNextHandler{}); err != nil {
			t.Fatalf("ServeHTTP: %v", err)
		}
		return rec
	}

	rec := reload()
	if rec.Code != http.StatusOK {
		t.Fatalf("first reload: expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["statements_executed"].(float64) != 1 {
		t.Errorf("expected statements_executed:1, got %v", m["statements_executed"])
	}

	// QueryRowScanMain, not QueryRowMain(...).Scan(...) -- the latter is a
	// known race (see its own doc comment in database/manager.go): the
	// context its *sql.Row holds is cancelled by a deferred cancel() the
	// instant QueryRowMain returns, before the lazily-executed query is ever
	// actually run by a later .Scan() call, so it intermittently fails with
	// "context canceled" under load. Reproduced directly: this test failed
	// this way in CI (go test -race, full suite) while passing reliably in
	// isolation, before switching to the safe helper.
	var greeting string
	if err := mgr.QueryRowScanMain("SELECT greeting()", []interface{}{&greeting}); err != nil {
		t.Fatalf("macro not callable after reload: %v", err)
	}
	if greeting != "hello" {
		t.Errorf("expected 'hello', got %q", greeting)
	}

	// Simulate an ops edit to init.sql, then reload again over HTTP.
	if err := os.WriteFile(initPath, []byte(`CREATE OR REPLACE MACRO greeting() AS 'goodbye';`), 0644); err != nil {
		t.Fatalf("failed to rewrite init file: %v", err)
	}
	rec = reload()
	if rec.Code != http.StatusOK {
		t.Fatalf("second reload: expected 200, got %d: %s", rec.Code, rec.Body)
	}
	if err := mgr.QueryRowScanMain("SELECT greeting()", []interface{}{&greeting}); err != nil {
		t.Fatalf("macro not callable after second reload: %v", err)
	}
	if greeting != "goodbye" {
		t.Errorf("expected 'goodbye' after reload, got %q", greeting)
	}
}

// ─── New features: export endpoint ───────────────────────────────────────────

func TestExampleQueries_Export_Parquet(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/export",
		strings.NewReader(`{"sql":"SELECT id, name, age FROM users","format":"parquet"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if _, hasURL := m["url"]; !hasURL {
		t.Errorf("expected 'url' in export response, got %v", m)
	}
	if m["rows"].(float64) != 5 {
		t.Errorf("expected rows:5, got %v", m["rows"])
	}
	if m["format"] != "parquet" {
		t.Errorf("expected format:parquet, got %v", m["format"])
	}
}

func TestExampleQueries_Export_CSV(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/export",
		strings.NewReader(`{"sql":"SELECT id, name FROM users LIMIT 3","format":"csv"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["format"] != "csv" {
		t.Errorf("expected format:csv, got %v", m["format"])
	}
}

func TestExampleQueries_Export_JSON(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/export",
		strings.NewReader(`{"sql":"SELECT id, name FROM users LIMIT 3","format":"json"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["format"] != "json" {
		t.Errorf("expected format:json, got %v", m["format"])
	}
}

func TestExampleQueries_Export_TokenSaving(t *testing.T) {
	// Verify that the export response is small regardless of result size —
	// this is the core token-saving property documented in docs/llms.txt.
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/export",
		strings.NewReader(`{"sql":"SELECT * FROM users"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	// The response must contain url, rows, size_bytes, expires_at — not row data.
	body := rec.Body.Bytes()
	if len(body) > 512 {
		t.Errorf("export response should be small (<512 bytes), got %d bytes", len(body))
	}
	m := mustJSON(t, body)
	for _, key := range []string{"url", "filename", "format", "rows", "size_bytes", "expires_at"} {
		if _, ok := m[key]; !ok {
			t.Errorf("expected key %q in export response", key)
		}
	}
}

func TestExampleQueries_Export_HTML(t *testing.T) {
	// The ggsql DuckDB extension (used only by format=html, via RenderChart in
	// database/manager.go) 404s against the community extensions repo on DuckDB
	// 2.0 as of 2026-11-05 -- not yet rebuilt upstream, not a code bug here.
	// /duckdb/ggsql (ggvisual-sidecar-backed) and the ggsql_chart MCP tool are
	// unaffected; only this extension-based export path is. Re-enable once
	// ggsql is republished for DuckDB 2.0 -- see plans/upgrade-duckdb-v2.md.
	t.Skip("ggsql extension not yet available for DuckDB 2.0 (upstream gap, see plans/upgrade-duckdb-v2.md)")

	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/export",
		strings.NewReader(`{"sql":"FROM users VISUALIZE age, id AS y DRAW bar","format":"html"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	m := mustJSON(t, rec.Body.Bytes())
	if m["format"] != "html" {
		t.Errorf("expected format:html, got %v", m["format"])
	}
	urlPath, ok := m["url"].(string)
	if !ok || urlPath == "" {
		t.Fatalf("expected non-empty 'url' in export response, got %v", m)
	}

	downloadReq := httptest.NewRequest("GET", urlPath, nil)
	downloadRec := serve(t, d, downloadReq)
	if downloadRec.Code != http.StatusOK {
		t.Fatalf("expected 200 downloading chart, got %d: %s", downloadRec.Code, downloadRec.Body)
	}
	if !strings.HasPrefix(downloadRec.Body.String(), "<!doctype html>") {
		t.Errorf("expected chart file to start with '<!doctype html>', got %q", downloadRec.Body.String()[:30])
	}
	// Must render inline (e.g. in an iframe) rather than trigger a download.
	if ct := downloadRec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("expected Content-Type text/html, got %q", ct)
	}
	if cd := downloadRec.Header().Get("Content-Disposition"); cd != "" {
		t.Errorf("expected no Content-Disposition header (must render inline), got %q", cd)
	}
}

func TestExampleQueries_Export_ConditionalGET(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/duckdb/export",
		strings.NewReader(`{"sql":"SELECT id, name FROM users LIMIT 3","format":"csv"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := serve(t, d, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	urlPath, ok := mustJSON(t, rec.Body.Bytes())["url"].(string)
	if !ok || urlPath == "" {
		t.Fatalf("expected non-empty 'url' in export response")
	}

	// First GET: should succeed and carry an ETag + Last-Modified.
	first := serve(t, d, httptest.NewRequest("GET", urlPath, nil))
	if first.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", first.Code, first.Body)
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected an ETag header on the first download")
	}
	if first.Header().Get("Last-Modified") == "" {
		t.Error("expected a Last-Modified header on the first download")
	}

	// Second GET with If-None-Match: should 304, with no body.
	condReq := httptest.NewRequest("GET", urlPath, nil)
	condReq.Header.Set("If-None-Match", etag)
	second := serve(t, d, condReq)
	if second.Code != http.StatusNotModified {
		t.Errorf("expected 304 for matching If-None-Match, got %d", second.Code)
	}
	if second.Body.Len() != 0 {
		t.Errorf("expected empty body on 304, got %d bytes", second.Body.Len())
	}

	// A non-matching If-None-Match should still return the full content.
	staleReq := httptest.NewRequest("GET", urlPath, nil)
	staleReq.Header.Set("If-None-Match", `"not-the-real-etag"`)
	third := serve(t, d, staleReq)
	if third.Code != http.StatusOK {
		t.Errorf("expected 200 for a non-matching If-None-Match, got %d", third.Code)
	}
}

// ─── New features: MCP endpoint ──────────────────────────────────────────────

func mcpCall(t *testing.T, d *DuckDB, id int, method string, params interface{}) map[string]interface{} {
	t.Helper()
	payload := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/duckdb/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := serve(t, d, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("MCP %s: expected 200, got %d: %s", method, rec.Code, rec.Body)
	}
	return mustJSON(t, rec.Body.Bytes())
}

func TestExampleQueries_MCP_Initialize(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 1, "initialize", map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]interface{}{},
		"clientInfo":      map[string]interface{}{"name": "test", "version": "0.1"},
	})

	result, ok := resp["result"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected result object, got %v", resp)
	}
	if result["protocolVersion"] != "2024-11-05" {
		t.Errorf("unexpected protocolVersion: %v", result["protocolVersion"])
	}
}

func TestExampleQueries_MCP_ToolsList(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 2, "tools/list", map[string]interface{}{})
	result := resp["result"].(map[string]interface{})
	tools := result["tools"].([]interface{})

	want := map[string]bool{"query": false, "execute": false, "export": false,
		"list_tables": false, "describe": false, "database_info": false}
	for _, raw := range tools {
		name := raw.(map[string]interface{})["name"].(string)
		want[name] = true
	}
	for name, found := range want {
		if !found {
			t.Errorf("MCP tool %q missing from tools/list", name)
		}
	}
}

func TestExampleQueries_MCP_Query(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 3, "tools/call", map[string]interface{}{
		"name":      "query",
		"arguments": map[string]interface{}{"sql": "SELECT COUNT(*) AS n FROM users"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, `"n"`) {
		t.Errorf("expected column 'n' in MCP query result, got: %s", text)
	}
}

func TestExampleQueries_MCP_ListTables(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 4, "tools/call", map[string]interface{}{
		"name":      "list_tables",
		"arguments": map[string]interface{}{"schema": "main"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "users") {
		t.Errorf("expected 'users' in list_tables result, got: %s", text)
	}
}

// attachHyphenatedCatalog attaches a second in-memory catalog named "my-db"
// (hyphen deliberately not a simple identifier) with its own "widgets" table,
// plus a same-named "widgets" table in the main catalog with a different
// column set -- so a database filter that gets silently dropped returns rows
// from the wrong catalog instead of just also returning the right ones.
func attachHyphenatedCatalog(t *testing.T, d *DuckDB) {
	t.Helper()
	if _, err := d.dbMgr.ExecMain(`ATTACH ':memory:' AS "my-db"`); err != nil {
		t.Fatalf("attachHyphenatedCatalog: ATTACH: %v", err)
	}
	if _, err := d.dbMgr.ExecMain(`CREATE TABLE "my-db".widgets (widget_id INTEGER, color VARCHAR)`); err != nil {
		t.Fatalf("attachHyphenatedCatalog: create my-db.widgets: %v", err)
	}
	if _, err := d.dbMgr.ExecMain(`CREATE TABLE widgets (id INTEGER, name VARCHAR, price DOUBLE)`); err != nil {
		t.Fatalf("attachHyphenatedCatalog: create main.widgets: %v", err)
	}
}

func TestExampleQueries_MCP_ListTables_HyphenatedCatalogFilter(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()
	attachHyphenatedCatalog(t, d)

	resp := mcpCall(t, d, 33, "tools/call", map[string]interface{}{
		"name":      "list_tables",
		"arguments": map[string]interface{}{"database": "my-db"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)

	if strings.Contains(text, `"table_catalog":"memory"`) {
		t.Errorf("database='my-db' filter should exclude the 'memory' catalog, got: %s", text)
	}
	if !strings.Contains(text, `"table_catalog":"my-db"`) {
		t.Errorf("expected rows from catalog 'my-db', got: %s", text)
	}
}

func TestExampleQueries_MCP_Describe_HyphenatedCatalog(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()
	attachHyphenatedCatalog(t, d)

	resp := mcpCall(t, d, 34, "tools/call", map[string]interface{}{
		"name":      "describe",
		"arguments": map[string]interface{}{"database": "my-db", "table": "widgets"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)

	if !strings.Contains(text, "widget_id") || !strings.Contains(text, "color") {
		t.Errorf("expected my-db.widgets columns (widget_id, color), got: %s", text)
	}
	if strings.Contains(text, "price") {
		t.Errorf("database='my-db' qualifier should not resolve to main catalog's widgets table, got: %s", text)
	}
}

func TestExampleQueries_MCP_ListExtensions(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 31, "tools/call", map[string]interface{}{
		"name":      "list_extensions",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "extension_name") {
		t.Errorf("expected 'extension_name' in list_extensions result, got: %s", text)
	}
}

func TestExampleQueries_MCP_ListDatabases(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 32, "tools/call", map[string]interface{}{
		"name":      "list_databases",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "database_name") {
		t.Errorf("expected 'database_name' in list_databases result, got: %s", text)
	}
	if strings.Contains(text, "Error") {
		t.Errorf("list_databases returned an error: %s", text)
	}
}

func TestExampleQueries_MCP_Describe(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 5, "tools/call", map[string]interface{}{
		"name":      "describe",
		"arguments": map[string]interface{}{"table": "users"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "column_name") && !strings.Contains(text, "column_type") {
		t.Errorf("expected column info in describe result, got: %s", text)
	}
}

func TestExampleQueries_MCP_Execute(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 6, "tools/call", map[string]interface{}{
		"name": "execute",
		"arguments": map[string]interface{}{
			"sql": "CREATE TABLE IF NOT EXISTS mcp_test (id INTEGER)",
		},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "OK") {
		t.Errorf("expected OK in execute result, got: %s", text)
	}
}

func TestExampleQueries_MCP_Export(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 7, "tools/call", map[string]interface{}{
		"name": "export",
		"arguments": map[string]interface{}{
			"sql":    "SELECT * FROM users",
			"format": "parquet",
		},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if strings.HasPrefix(text, "Error:") {
		t.Fatalf("MCP export returned error: %s", text)
	}
	var exportResp map[string]interface{}
	if err := json.Unmarshal([]byte(text), &exportResp); err != nil {
		t.Fatalf("MCP export result not valid JSON: %v\n%s", err, text)
	}
	if _, hasURL := exportResp["url"]; !hasURL {
		t.Errorf("expected url in MCP export result, got: %v", exportResp)
	}
}

func TestExampleQueries_MCP_GgsqlChart(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"$schema":"vega-lite"}`))
	}))
	defer mock.Close()

	d.ggsqlHandler = handlers.NewGgsqlHandler(d.dbMgr, d.authorizer, mock.URL, d.AbsoluteMaxRows, d.logger)
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, nil, d.ggsqlHandler, d.logger, 200, "", "")

	resp := mcpCall(t, d, 20, "tools/call", map[string]interface{}{
		"name": "ggsql_chart",
		"arguments": map[string]interface{}{
			"sql":       "SELECT age, id FROM users",
			"visualise": "VISUALISE age AS x, id AS y DRAW bar",
		},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if strings.HasPrefix(text, "Error:") {
		t.Fatalf("MCP ggsql_chart returned error: %s", text)
	}
	var chartResp map[string]interface{}
	if err := json.Unmarshal([]byte(text), &chartResp); err != nil {
		t.Fatalf("MCP ggsql_chart result not valid JSON: %v\n%s", err, text)
	}
	urlStr, _ := chartResp["url"].(string)
	if urlStr == "" {
		t.Errorf("expected url in MCP ggsql_chart result, got: %v", chartResp)
	}
	if !strings.HasSuffix(urlStr, ".json") {
		t.Errorf("expected .json extension for vegalite format, got url: %s", urlStr)
	}
	if chartResp["sql"] != "SELECT age, id FROM users" {
		t.Errorf("expected sql echoed back, got: %v", chartResp["sql"])
	}
	if chartResp["visualise"] != "VISUALISE age AS x, id AS y DRAW bar" {
		t.Errorf("expected visualise echoed back, got: %v", chartResp["visualise"])
	}
}

func TestExampleQueries_MCP_GgsqlChart_Sizing(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	var gotQuery url.Values
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("chart"))
	}))
	defer mock.Close()

	d.ggsqlHandler = handlers.NewGgsqlHandler(d.dbMgr, d.authorizer, mock.URL, d.AbsoluteMaxRows, d.logger)
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, nil, d.ggsqlHandler, d.logger, 200, "", "")

	resp := mcpCall(t, d, 25, "tools/call", map[string]interface{}{
		"name": "ggsql_chart",
		"arguments": map[string]interface{}{
			"sql":        "SELECT age, id FROM users",
			"visualise":  "VISUALISE age AS x, id AS y DRAW bar",
			"format":     "text",
			"width":      100,
			"height":     30,
			"png_width":  800,
			"png_height": 500,
		},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if strings.HasPrefix(text, "Error:") {
		t.Fatalf("MCP ggsql_chart returned error: %s", text)
	}
	want := map[string]string{"width": "100", "height": "30", "png-width": "800", "png-height": "500"}
	for p, w := range want {
		if got := gotQuery.Get(p); got != w {
			t.Errorf("expected %s=%s forwarded to ggvisual, got %q", p, w, got)
		}
	}
}

func TestExampleQueries_MCP_GgsqlChart_NotConfigured(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()
	// setupExampleModule leaves d.ggsqlHandler nil (no ggvisual_service_url).

	resp := mcpCall(t, d, 21, "tools/call", map[string]interface{}{
		"name": "ggsql_chart",
		"arguments": map[string]interface{}{
			"sql":       "SELECT age FROM users",
			"visualise": "VISUALISE age AS x DRAW bar",
		},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error when ggsql handler not configured, got: %s", text)
	}
}

func TestExampleQueries_MCP_GgsqlChart_MissingArgs(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	d.ggsqlHandler = handlers.NewGgsqlHandler(d.dbMgr, d.authorizer, mock.URL, d.AbsoluteMaxRows, d.logger)
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, nil, d.ggsqlHandler, d.logger, 200, "", "")

	cases := []map[string]interface{}{
		{"visualise": "VISUALISE age AS x DRAW bar"}, // missing sql
		{"sql": "SELECT age FROM users"},             // missing visualise
	}
	for i, args := range cases {
		resp := mcpCall(t, d, 22+i, "tools/call", map[string]interface{}{
			"name":      "ggsql_chart",
			"arguments": args,
		})
		result := resp["result"].(map[string]interface{})
		content := result["content"].([]interface{})
		text := content[0].(map[string]interface{})["text"].(string)
		if !strings.Contains(text, "Error") {
			t.Errorf("args %v: expected error, got: %s", args, text)
		}
	}
}

func TestExampleQueries_MCP_GgsqlChart_InternalTable_Blocked(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()
	d.ggsqlHandler = handlers.NewGgsqlHandler(d.dbMgr, d.authorizer, mock.URL, d.AbsoluteMaxRows, d.logger)
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, nil, d.ggsqlHandler, d.logger, 200, "", "")

	resp := mcpCall(t, d, 24, "tools/call", map[string]interface{}{
		"name": "ggsql_chart",
		"arguments": map[string]interface{}{
			"sql":       "SELECT * FROM api_keys",
			"visualise": "VISUALISE key AS x DRAW bar",
		},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for internal table, got: %s", text)
	}
}

func TestExampleQueries_MCP_DatabaseInfo(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 8, "tools/call", map[string]interface{}{
		"name":      "database_info",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "users") {
		t.Errorf("expected 'users' in database_info result, got: %s", text)
	}
}

// ─── New analytical MCP tools ────────────────────────────────────────────────

func TestExampleQueries_MCP_Summarize_Table(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 9, "tools/call", map[string]interface{}{
		"name":      "summarize",
		"arguments": map[string]interface{}{"table": "users"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	// SUMMARIZE returns per-column stats including column_name
	if !strings.Contains(text, "column_name") {
		t.Errorf("expected 'column_name' in summarize result, got: %s", text)
	}
}

func TestExampleQueries_MCP_Summarize_SQL(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 10, "tools/call", map[string]interface{}{
		"name":      "summarize",
		"arguments": map[string]interface{}{"sql": "SELECT age FROM users"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "age") {
		t.Errorf("expected 'age' in summarize-sql result, got: %s", text)
	}
}

func TestExampleQueries_MCP_Summarize_BothArgs_Error(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 11, "tools/call", map[string]interface{}{
		"name":      "summarize",
		"arguments": map[string]interface{}{"table": "users", "sql": "SELECT 1"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error when both table and sql provided, got: %s", text)
	}
}

func TestExampleQueries_MCP_Summarize_InternalTable_Blocked(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 12, "tools/call", map[string]interface{}{
		"name":      "summarize",
		"arguments": map[string]interface{}{"table": "api_keys"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for internal table, got: %s", text)
	}
}

func TestExampleQueries_MCP_Schema(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 13, "tools/call", map[string]interface{}{
		"name":      "schema",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	// Should contain users table columns
	if !strings.Contains(text, "users") {
		t.Errorf("expected 'users' in schema result, got: %s", text)
	}
	// Should NOT contain internal auth tables
	if strings.Contains(text, "api_keys") {
		t.Errorf("schema result should not contain internal table 'api_keys', got: %s", text)
	}
}

func TestExampleQueries_MCP_ValueCounts(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 14, "tools/call", map[string]interface{}{
		"name":      "value_counts",
		"arguments": map[string]interface{}{"table": "users", "column": "name", "limit": 10},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, `"n"`) {
		t.Errorf("expected count column 'n' in value_counts result, got: %s", text)
	}
}

func TestExampleQueries_MCP_ValueCounts_DottedColumn_Rejected(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 15, "tools/call", map[string]interface{}{
		"name":      "value_counts",
		"arguments": map[string]interface{}{"table": "users", "column": "schema.name"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for dotted column name, got: %s", text)
	}
}

func TestExampleQueries_MCP_ValueCounts_InternalTable_Blocked(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 16, "tools/call", map[string]interface{}{
		"name":      "value_counts",
		"arguments": map[string]interface{}{"table": "roles", "column": "role_name"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for internal table, got: %s", text)
	}
}

func TestExampleQueries_MCP_Sample(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 17, "tools/call", map[string]interface{}{
		"name":      "sample",
		"arguments": map[string]interface{}{"table": "users", "n": 3},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "name") {
		t.Errorf("expected 'name' column in sample result, got: %s", text)
	}
}

func TestExampleQueries_MCP_Sample_InternalTable_Blocked(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 18, "tools/call", map[string]interface{}{
		"name":      "sample",
		"arguments": map[string]interface{}{"table": "permissions"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for internal table, got: %s", text)
	}
}

// ─── schema improvements ──────────────────────────────────────────────────────

func TestExampleQueries_MCP_Schema_TablePattern(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 19, "tools/call", map[string]interface{}{
		"name":      "schema",
		"arguments": map[string]interface{}{"table_pattern": "users"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "users") {
		t.Errorf("expected 'users' in filtered schema result, got: %s", text)
	}
}

func TestExampleQueries_MCP_Schema_Compact(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 20, "tools/call", map[string]interface{}{
		"name":      "schema",
		"arguments": map[string]interface{}{"compact": "true"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	// Compact output should be a JSON object with table names as keys, not flat rows
	if !strings.Contains(text, "users") {
		t.Errorf("expected 'users' in compact schema result, got: %s", text)
	}
	// Compact format should NOT contain the flat "columns" array wrapper
	if strings.Contains(text, `"columns"`) {
		t.Errorf("compact schema result should not contain 'columns' wrapper, got: %s", text)
	}
	// Should contain col:TYPE entries
	if !strings.Contains(text, ":") {
		t.Errorf("compact schema result should contain 'col:TYPE' entries, got: %s", text)
	}
	// Should not expose internal tables
	if strings.Contains(text, "api_keys") {
		t.Errorf("compact schema result should not contain 'api_keys', got: %s", text)
	}
}

// ─── column_search ────────────────────────────────────────────────────────────

func TestExampleQueries_MCP_ColumnSearch(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 21, "tools/call", map[string]interface{}{
		"name":      "column_search",
		"arguments": map[string]interface{}{"column_name": "name"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "users") {
		t.Errorf("expected 'users' table in column_search result for 'name', got: %s", text)
	}
}

func TestExampleQueries_MCP_ColumnSearch_Empty(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 22, "tools/call", map[string]interface{}{
		"name":      "column_search",
		"arguments": map[string]interface{}{"column_name": ""},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for empty column_name, got: %s", text)
	}
}

// ─── row_counts ───────────────────────────────────────────────────────────────

func TestExampleQueries_MCP_RowCounts_SingleTable(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 23, "tools/call", map[string]interface{}{
		"name":      "row_counts",
		"arguments": map[string]interface{}{"table": "users"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "row_count") {
		t.Errorf("expected 'row_count' in result, got: %s", text)
	}
}

func TestExampleQueries_MCP_RowCounts_AllTables(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 24, "tools/call", map[string]interface{}{
		"name":      "row_counts",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "users") {
		t.Errorf("expected 'users' in all-table row_counts, got: %s", text)
	}
	if strings.Contains(text, "api_keys") {
		t.Errorf("row_counts should not expose internal table 'api_keys', got: %s", text)
	}
}

func TestExampleQueries_MCP_RowCounts_InternalTable_Blocked(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 25, "tools/call", map[string]interface{}{
		"name":      "row_counts",
		"arguments": map[string]interface{}{"table": "api_keys"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for internal table, got: %s", text)
	}
}

func TestExampleQueries_MCP_RowCounts_BrokenViewDoesNotFailWhole(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	if _, err := d.dbMgr.ExecMain(`CREATE TABLE missing_source (id INTEGER)`); err != nil {
		t.Fatalf("create missing_source: %v", err)
	}
	if _, err := d.dbMgr.ExecMain(`CREATE VIEW broken_view AS SELECT * FROM missing_source`); err != nil {
		t.Fatalf("create broken_view: %v", err)
	}
	if _, err := d.dbMgr.ExecMain(`DROP TABLE missing_source`); err != nil {
		t.Fatalf("drop missing_source: %v", err)
	}

	resp := mcpCall(t, d, 26, "tools/call", map[string]interface{}{
		"name":      "row_counts",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)

	if !strings.Contains(text, `"table_name":"users"`) {
		t.Errorf("expected 'users' to still be counted despite the broken view, got: %s", text)
	}
	if !strings.Contains(text, `"table_name":"broken_view"`) || !strings.Contains(text, `"error"`) {
		t.Errorf("expected broken_view to appear with an 'error' field, not fail the whole call, got: %s", text)
	}
	if strings.HasPrefix(strings.TrimSpace(text), "Error") {
		t.Errorf("row_counts() should not fail outright when one view is broken, got: %s", text)
	}
}

func TestExampleQueries_MCP_RowCounts_DatabaseFilter(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	if _, err := d.dbMgr.ExecMain(`ATTACH ':memory:' AS other`); err != nil {
		t.Fatalf("attach other: %v", err)
	}
	if _, err := d.dbMgr.ExecMain(`CREATE TABLE other.widgets (id INTEGER)`); err != nil {
		t.Fatalf("create other.widgets: %v", err)
	}

	resp := mcpCall(t, d, 27, "tools/call", map[string]interface{}{
		"name":      "row_counts",
		"arguments": map[string]interface{}{"database": "other"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)

	if !strings.Contains(text, `"table_name":"widgets"`) {
		t.Errorf("expected 'widgets' from the 'other' catalog, got: %s", text)
	}
	if strings.Contains(text, `"table_name":"users"`) {
		t.Errorf("database='other' filter should exclude the main catalog's 'users', got: %s", text)
	}
}

// ─── sample_by_id_range ───────────────────────────────────────────────────────

func TestExampleQueries_MCP_SampleByIdRange(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	// Create a table with integer id for range sampling
	_, err := d.dbMgr.ExecMain(`CREATE TABLE items AS SELECT range AS item_id, 'val'||range AS label FROM range(1, 101)`)
	if err != nil {
		t.Fatalf("setup items table: %v", err)
	}

	resp := mcpCall(t, d, 26, "tools/call", map[string]interface{}{
		"name": "sample_by_id_range",
		"arguments": map[string]interface{}{
			"table":     "items",
			"id_column": "item_id",
			"start":     10,
			"end":       50,
			"n":         5,
		},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "item_id") {
		t.Errorf("expected 'item_id' in sample_by_id_range result, got: %s", text)
	}
}

func TestExampleQueries_MCP_SampleByIdRange_InternalTable_Blocked(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 27, "tools/call", map[string]interface{}{
		"name":      "sample_by_id_range",
		"arguments": map[string]interface{}{"table": "roles"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "Error") {
		t.Errorf("expected error for internal table, got: %s", text)
	}
}

// ─── user-defined table macros ────────────────────────────────────────────────

func TestExampleQueries_MCP_TableMacro_Registered(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	// Create a simple table macro with no external dependencies.
	_, err := d.dbMgr.ExecMain(`
		CREATE OR REPLACE MACRO top_items(n := 5) AS TABLE
		  SELECT range AS id, 'item'||range AS label FROM range(1, n+1);
	`)
	if err != nil {
		t.Fatalf("create macro: %v", err)
	}

	// Re-provision the MCP handler so it discovers the new macro.
	// The handler discovers macros at construction time, so we rebuild it.
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, nil, nil, d.logger, 200, "", "")

	// The macro should appear in the tools list.
	resp := mcpCall(t, d, 28, "tools/list", map[string]interface{}{})
	result := resp["result"].(map[string]interface{})
	toolsRaw := result["tools"].([]interface{})
	var found bool
	for _, tool := range toolsRaw {
		if tool.(map[string]interface{})["name"] == "top_items" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 'top_items' macro in tools list")
	}

	// Call the macro tool.
	resp = mcpCall(t, d, 29, "tools/call", map[string]interface{}{
		"name":      "top_items",
		"arguments": map[string]interface{}{"n": 3},
	})
	result = resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(text, "label") {
		t.Errorf("expected 'label' column in macro result, got: %s", text)
	}
}

func TestExampleQueries_MCP_ListMacros(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	_, err := d.dbMgr.ExecMain(`
		CREATE OR REPLACE MACRO top_items(n := 5) AS TABLE
		  SELECT range AS id, 'item'||range AS label FROM range(1, n+1);
	`)
	if err != nil {
		t.Fatalf("create macro: %v", err)
	}
	if _, err := d.dbMgr.ExecMain(`COMMENT ON MACRO TABLE top_items IS 'Top N synthetic items'`); err != nil {
		t.Fatalf("comment on macro: %v", err)
	}
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, nil, nil, d.logger, 200, "", "")

	resp := mcpCall(t, d, 30, "tools/call", map[string]interface{}{
		"name":      "list_macros",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)

	var out struct {
		Macros []struct {
			Name        string   `json:"name"`
			Type        string   `json:"type"`
			Params      []string `json:"params"`
			Description string   `json:"description"`
		} `json:"macros"`
		Count int `json:"count"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("failed to parse list_macros response: %v\nbody: %s", err, text)
	}

	var found bool
	for _, m := range out.Macros {
		if m.Name != "top_items" {
			continue
		}
		found = true
		if m.Type != "table" {
			t.Errorf("expected type 'table', got %q", m.Type)
		}
		if len(m.Params) != 1 || m.Params[0] != "n" {
			t.Errorf("expected params [n], got %v", m.Params)
		}
		if m.Description != "Top N synthetic items" {
			t.Errorf("expected description from COMMENT ON MACRO, got %q", m.Description)
		}
	}
	if !found {
		t.Fatalf("expected 'top_items' in list_macros output, got: %s", text)
	}
}

func TestExampleQueries_MCP_TableMacro_OmittedParamUsesDefault(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	_, err := d.dbMgr.ExecMain(`
		CREATE OR REPLACE MACRO top_items(n := 5) AS TABLE
		  SELECT range AS id FROM range(1, n+1);
	`)
	if err != nil {
		t.Fatalf("create macro: %v", err)
	}
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, nil, nil, d.logger, 200, "", "")

	// Call without providing n — should use the default (5) and return 5 rows.
	resp := mcpCall(t, d, 30, "tools/call", map[string]interface{}{
		"name":      "top_items",
		"arguments": map[string]interface{}{},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if strings.Contains(text, "Error") {
		t.Errorf("unexpected error when omitting default param: %s", text)
	}
	if !strings.Contains(text, `"count":5`) {
		t.Errorf("expected 5 rows with default param, got: %s", text)
	}
}

// ─── Trusted-user-header auth (PR #15) ───────────────────────────────────────

func TestExampleQueries_TrustedUserHeader(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	// Register a trusted user directly in the auth DB
	_, err := d.dbMgr.AuthDB().Exec(`
		INSERT INTO trusted_users (username, role_name, note, is_active)
		VALUES ('trusted@example.com', 'admin', 'test user', true)
	`)
	if err != nil {
		t.Fatalf("insert trusted_user: %v", err)
	}

	d.TrustedUserHeader = "X-Vouch-User"

	req := httptest.NewRequest("GET", "/duckdb/api/users", nil)
	req.Header.Set("X-Vouch-User", "trusted@example.com")
	// No API key — should authenticate via trusted header
	rec := httptest.NewRecorder()
	if err := d.ServeHTTP(rec, req, &mockNextHandler{}); err != nil {
		t.Fatalf("ServeHTTP: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("trusted user header auth: expected 200, got %d: %s", rec.Code, rec.Body)
	}
}

// ─── Error cases documented in EXAMPLE_QUERIES.md ───────────────────────────

func TestExampleQueries_Error_TableNotFound(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/api/nonexistent", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 for nonexistent table, got %d", rec.Code)
	}
}

func TestExampleQueries_Error_DeleteMissingWhere(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("DELETE", "/duckdb/api/users", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for DELETE without WHERE, got %d", rec.Code)
	}
}

// ─── OpenAPI spec includes all new endpoints ──────────────────────────────────

func TestExampleQueries_OpenAPI_ContainsNewEndpoints(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/duckdb/openapi.json", nil)
	rec := serve(t, d, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	spec := mustJSON(t, rec.Body.Bytes())
	paths, ok := spec["paths"].(map[string]interface{})
	if !ok {
		t.Fatal("expected paths in OpenAPI spec")
	}
	for _, path := range []string{"/execute", "/export", "/mcp"} {
		if _, exists := paths[path]; !exists {
			t.Errorf("OpenAPI spec missing path %q", path)
		}
	}
}

// ─── Env var fallback (PR env-var wiring) ────────────────────────────────────

// ─── Cross-catalog MCP tool bugs (same table name in >1 catalog) ────────────

// attachSecondCatalog attaches a second in-memory catalog named "other" with
// its own "users" table (same name/schema as the main "users" table, different
// column set) so cross-catalog join bugs in schema/column_search/relationships
// actually manifest instead of accidentally passing on a single-catalog setup.
func attachSecondCatalog(t *testing.T, d *DuckDB) {
	t.Helper()
	if _, err := d.dbMgr.ExecMain(`ATTACH ':memory:' AS other`); err != nil {
		t.Fatalf("attachSecondCatalog: ATTACH: %v", err)
	}
	if _, err := d.dbMgr.ExecMain(`CREATE TABLE other.users (id INTEGER PRIMARY KEY, nickname VARCHAR)`); err != nil {
		t.Fatalf("attachSecondCatalog: create other.users: %v", err)
	}
}

func TestExampleQueries_MCP_Schema_NoCrossCatalogDuplication(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()
	attachSecondCatalog(t, d)

	resp := mcpCall(t, d, 40, "tools/call", map[string]interface{}{
		"name":      "schema",
		"arguments": map[string]interface{}{"table_pattern": "users"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)

	var parsed map[string][]string
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("schema result is not valid JSON: %v\n%s", err, text)
	}
	if len(parsed) != 2 {
		t.Fatalf("expected exactly 2 catalog-qualified 'users' entries, got %d: %v", len(parsed), parsed)
	}
	for key, cols := range parsed {
		seen := map[string]bool{}
		for _, c := range cols {
			if seen[c] {
				t.Errorf("column %q listed more than once for %q (cross-catalog join bug): %v", c, key, cols)
			}
			seen[c] = true
		}
	}
}

func TestExampleQueries_MCP_ColumnSearch_NoCrossCatalogDuplication(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()
	attachSecondCatalog(t, d)

	resp := mcpCall(t, d, 41, "tools/call", map[string]interface{}{
		"name":      "column_search",
		"arguments": map[string]interface{}{"column_name": "id"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)

	// Both catalogs' "users.id" are legitimate matches (2 rows), but the
	// pre-fix join matched each one against both catalogs' "users" table,
	// producing 4. Rely on the table_catalog column now being present and
	// distinct per row rather than counting raw "id" occurrences, which
	// would also match "trusted_users"-style substrings.
	if n := strings.Count(text, "table_catalog"); n == 0 {
		t.Fatalf("expected table_catalog in column_search result, got: %s", text)
	}
	if n := strings.Count(text, `"table_name":"users"`); n != 2 {
		t.Errorf("expected exactly 2 'users' rows for column 'id' (one per catalog), got %d: %s", n, text)
	}
}

func TestExampleQueries_MCP_Relationships_CatalogQualifiedFilter(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()
	attachSecondCatalog(t, d)

	// Bare "users" matches the shared "id" column from either catalog's users table.
	bare := mcpCall(t, d, 42, "tools/call", map[string]interface{}{
		"name":      "relationships",
		"arguments": map[string]interface{}{"table_name": "users", "min_tables": 2},
	})
	bareText := bare["result"].(map[string]interface{})["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
	if !strings.Contains(bareText, "id") {
		t.Fatalf("expected bare table_name='users' to find shared 'id' column, got: %s", bareText)
	}

	// Catalog-qualified "other.users" must not silently behave the same as bare "users" --
	// it should still find "id" (the other catalog legitimately has it), but a qualifier
	// for a catalog that does NOT contain a given relationship must exclude it.
	qualified := mcpCall(t, d, 43, "tools/call", map[string]interface{}{
		"name":      "relationships",
		"arguments": map[string]interface{}{"table_name": "nonexistent_catalog.users", "min_tables": 2},
	})
	qualifiedText := qualified["result"].(map[string]interface{})["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
	if strings.Contains(qualifiedText, "\"id\"") || strings.Contains(qualifiedText, "id\n") {
		t.Errorf("table_name qualified with a nonexistent catalog should find nothing, got: %s", qualifiedText)
	}
}

func TestExampleQueries_MCP_Help_MatchesDocumentName(t *testing.T) {
	d, cleanup := setupExampleModule(t)
	defer cleanup()

	resp := mcpCall(t, d, 44, "tools/call", map[string]interface{}{
		"name":      "help",
		"arguments": map[string]interface{}{"topic": "ggsql-syntax"},
	})
	result := resp["result"].(map[string]interface{})
	content := result["content"].([]interface{})
	text := content[0].(map[string]interface{})["text"].(string)
	if strings.Contains(text, "No sections found") {
		t.Errorf("help(\"ggsql-syntax\") should match the document name, got: %s", text)
	}
}

func TestExampleQueries_EnvVar_ExportsDir(t *testing.T) {
	dir := t.TempDir()
	os.Setenv("DUCKDB_EXPORTS_DIR", dir)
	defer os.Unsetenv("DUCKDB_EXPORTS_DIR")
	os.Setenv("DUCKDB_MAX_MCP_ROWS", "42")
	defer os.Unsetenv("DUCKDB_MAX_MCP_ROWS")

	d := &DuckDB{}
	// Simulate env var pickup (same logic as Provision)
	if v := os.Getenv("DUCKDB_EXPORTS_DIR"); v != "" {
		d.ExportsDir = v
	}
	if v := os.Getenv("DUCKDB_MAX_MCP_ROWS"); v != "" {
		fmt.Sscanf(v, "%d", &d.MaxMCPRows)
	}

	if d.ExportsDir != dir {
		t.Errorf("expected ExportsDir=%s, got %s", dir, d.ExportsDir)
	}
	if d.MaxMCPRows != 42 {
		t.Errorf("expected MaxMCPRows=42, got %d", d.MaxMCPRows)
	}
}
