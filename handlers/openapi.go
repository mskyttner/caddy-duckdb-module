package handlers

import (
	"encoding/json"
	"net/http"
)

// OpenAPIHandler serves the OpenAPI specification.
type OpenAPIHandler struct{}

// NewOpenAPIHandler creates a new OpenAPI handler.
func NewOpenAPIHandler() *OpenAPIHandler {
	return &OpenAPIHandler{}
}

// ServeHTTP handles HTTP requests for the OpenAPI specification.
func (h *OpenAPIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error":   "Method Not Allowed",
			"message": "Only GET method is allowed for OpenAPI specification",
			"code":    405,
		})
		return
	}

	spec := h.generateOpenAPISpec()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(spec)
}

// generateOpenAPISpec generates the OpenAPI 3.0 specification.
func (h *OpenAPIHandler) generateOpenAPISpec() map[string]interface{} {
	return map[string]interface{}{
		"openapi": "3.0.3",
		"info": map[string]interface{}{
			"title":       "Caddy DuckDB REST API",
			"description": "A REST API for DuckDB database operations with built-in authentication and authorization.",
			"version":     "1.4.0",
			"contact": map[string]interface{}{
				"name": "GitHub Repository",
				"url":  "https://github.com/tobilg/caddy-duckdb-module",
			},
			"license": map[string]interface{}{
				"name": "MIT",
				"url":  "https://opensource.org/licenses/MIT",
			},
		},
		"servers": []map[string]interface{}{
			{
				"url":         "/duckdb",
				"description": "DuckDB API base path",
			},
		},
		"tags": []map[string]interface{}{
			{
				"name":        "CRUD",
				"description": "CRUD operations on database tables",
			},
			{
				"name":        "Query",
				"description": "Raw SQL query execution",
			},
			{
				"name":        "Macro",
				"description": "Execute table macros (api_* prefixed)",
			},
			{
				"name":        "View",
				"description": "Query views (api_* prefixed)",
			},
			{
				"name":        "Schema",
				"description": "Table and view column schema information",
			},
			{
				"name":        "Compatibility",
				"description": "DuckDB httpserver-compatible endpoint for tools like duck-ui",
			},
			{
				"name":        "OpenAPI",
				"description": "API documentation",
			},
			{
				"name":        "Admin",
				"description": "Live administration: reload init_file, and manage API keys/roles/permissions without a restart",
			},
		},
		"paths":      h.generatePaths(),
		"components": h.generateComponents(),
	}
}

// generatePaths generates the paths section of the OpenAPI spec.
func (h *OpenAPIHandler) generatePaths() map[string]interface{} {
	return map[string]interface{}{
		"/": map[string]interface{}{
			"post": h.generateHTTPServerPostOperation(),
			"head": h.generateHTTPServerHeadOperation(),
		},
		"/openapi.json": map[string]interface{}{
			"get": map[string]interface{}{
				"tags":        []string{"OpenAPI"},
				"summary":     "Get OpenAPI specification",
				"description": "Returns the OpenAPI 3.0 specification for this API",
				"operationId": "getOpenAPISpec",
				"responses": map[string]interface{}{
					"200": map[string]interface{}{
						"description": "OpenAPI specification",
						"content": map[string]interface{}{
							"application/json": map[string]interface{}{
								"schema": map[string]interface{}{
									"type": "object",
								},
							},
						},
					},
				},
			},
		},
		"/api": map[string]interface{}{
			"get": h.generateTableListOperation(),
		},
		"/api/{table}": map[string]interface{}{
			"get":    h.generateReadOperation(),
			"post":   h.generateCreateOperation(),
			"put":    h.generateUpdateOperation(),
			"delete": h.generateDeleteOperation(),
			"parameters": []map[string]interface{}{
				{
					"name":        "table",
					"in":          "path",
					"required":    true,
					"description": "Name of the database table",
					"schema": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
		"/query": map[string]interface{}{
			"post": h.generateQueryPostOperation(),
		},
		"/query/{sql}/result.{format}": map[string]interface{}{
			"get": h.generateQueryGetOperation(),
		},
		"/macro": map[string]interface{}{
			"get": h.generateMacroListOperation(),
		},
		"/macro/{name}": map[string]interface{}{
			"get": h.generateMacroExecuteOperation(),
		},
		"/view": map[string]interface{}{
			"get": h.generateViewListOperation(),
		},
		"/view/{name}": map[string]interface{}{
			"get": h.generateViewQueryOperation(),
		},
		"/api/{table}/columns": map[string]interface{}{
			"get": h.generateTableColumnsOperation(),
		},
		"/view/{name}/columns": map[string]interface{}{
			"get": h.generateViewColumnsOperation(),
		},
		"/execute": map[string]interface{}{
			"post": h.generateExecuteOperation(),
		},
		"/admin/reload-init": map[string]interface{}{
			"post": h.generateReloadInitOperation(),
		},
		"/admin/keys": map[string]interface{}{
			"post": h.generateCreateKeyOperation(),
			"get":  h.generateListKeysOperation(),
		},
		"/admin/keys/revoke": map[string]interface{}{
			"post": h.generateRevokeKeyOperation(),
		},
		"/admin/roles": map[string]interface{}{
			"post": h.generateCreateRoleOperation(),
			"get":  h.generateListRolesOperation(),
		},
		"/admin/roles/delete": map[string]interface{}{
			"post": h.generateDeleteRoleOperation(),
		},
		"/admin/permissions": map[string]interface{}{
			"post": h.generateCreatePermissionOperation(),
			"get":  h.generateListPermissionsOperation(),
		},
		"/admin/permissions/update": map[string]interface{}{
			"post": h.generateUpdatePermissionOperation(),
		},
		"/admin/permissions/delete": map[string]interface{}{
			"post": h.generateDeletePermissionOperation(),
		},
		"/ggsql": map[string]interface{}{
			"post": h.generateGgsqlOperation(),
		},
		"/export": map[string]interface{}{
			"post": h.generateExportOperation(),
		},
		"/exports/{filename}": map[string]interface{}{
			"get": h.generateExportDownloadOperation(),
		},
		"/public-exports/{filename}": map[string]interface{}{
			"get": h.generatePublicExportDownloadOperation(),
		},
		"/html/{table}/{id}": map[string]interface{}{
			"get": h.generateHTMLRecordOperation(),
		},
		"/html/{table}": map[string]interface{}{
			"get": h.generateHTMLListingOperation(),
		},
		"/mcp": map[string]interface{}{
			"post": h.generateMCPOperation(),
		},
	}
}

// generateTableListOperation generates the GET /api operation spec.
func (h *OpenAPIHandler) generateTableListOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"CRUD"},
		"summary":     "List available tables",
		"description": "Returns a list of all available database tables. Internal auth tables are excluded.",
		"operationId": "listTables",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "List of available tables",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/TableListResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateReadOperation generates the GET operation spec.
func (h *OpenAPIHandler) generateReadOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"CRUD"},
		"summary":     "Read records from a table",
		"description": "Retrieves records from the specified table with optional filtering, sorting, and pagination",
		"operationId": "readRecords",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "page",
				"in":          "query",
				"description": "Page number for pagination (starts at 1)",
				"schema": map[string]interface{}{
					"type":    "integer",
					"minimum": 1,
					"default": 1,
				},
			},
			{
				"name":        "limit",
				"in":          "query",
				"description": "Number of records per page",
				"schema": map[string]interface{}{
					"type":    "integer",
					"minimum": 1,
					"maximum": 10000,
					"default": 100,
				},
			},
			{
				"name":        "filter",
				"in":          "query",
				"description": "Filter conditions. Standard format: column:operator:value. Simplified format: column:>value, column:<value, column:!value. Operators: eq, ne, gt (>), gte (>=), lt (<), lte (<=), like, in. Comma-separated for multiple.",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "age:>18,status:active",
			},
			{
				"name":        "sort",
				"in":          "query",
				"description": "Sort order in format: column:direction (comma-separated for multiple). Direction: asc or desc",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "created_at:desc,name:asc",
			},
			{
				"name":        "links",
				"in":          "query",
				"description": "Include HATEOAS navigation links in response",
				"schema": map[string]interface{}{
					"type":    "boolean",
					"default": false,
				},
			},
			{
				"name":        "select",
				"in":          "query",
				"description": "Comma-separated list of columns to return (sparse fieldset). If omitted, all columns are returned.",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "id,name,email",
			},
			{
				"name":        "group_by",
				"in":          "query",
				"description": "Column to group results by. Returns aggregated counts per unique value instead of individual records.",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "status",
			},
			{
				"name":        "show_sql",
				"in":          "query",
				"description": "When true, includes a meta.sql field in the response echoing the literal SQL statement equivalent to this request's filter=/sort=/group_by= parameters.",
				"schema": map[string]interface{}{
					"type": "boolean",
				},
				"example": "true",
			},
			{
				"name":        "cursor",
				"in":          "query",
				"description": "Cursor for keyset pagination. Use '*' for initial request, then use next_cursor from response for subsequent pages. More efficient than offset pagination for large datasets.",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "*",
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Successful response with records",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ReadResponse",
						},
					},
					"text/csv": map[string]interface{}{
						"schema": map[string]interface{}{
							"type": "string",
						},
					},
					"application/parquet": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":   "string",
							"format": "binary",
						},
					},
					"application/vnd.apache.arrow.stream": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":   "string",
							"format": "binary",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"404": map[string]interface{}{
				"description": "Table not found",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateCreateOperation generates the POST operation spec.
func (h *OpenAPIHandler) generateCreateOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"CRUD"},
		"summary":     "Create a new record",
		"description": "Inserts a new record into the specified table",
		"operationId": "createRecord",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"requestBody": map[string]interface{}{
			"required":    true,
			"description": "Record data as key-value pairs",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"additionalProperties": map[string]interface{}{
							"oneOf": []map[string]interface{}{
								{"type": "string"},
								{"type": "number"},
								{"type": "boolean"},
							},
						},
					},
					"example": map[string]interface{}{
						"name":  "John Doe",
						"email": "john@example.com",
						"age":   30,
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"201": map[string]interface{}{
				"description": "Record created successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/SuccessResponse",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateUpdateOperation generates the PUT operation spec.
func (h *OpenAPIHandler) generateUpdateOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"CRUD"},
		"summary":     "Update records",
		"description": "Updates records matching the WHERE clause",
		"operationId": "updateRecords",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"requestBody": map[string]interface{}{
			"required":    true,
			"description": "Update specification with WHERE conditions and SET values",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"$ref": "#/components/schemas/UpdateRequest",
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Records updated successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/SuccessResponse",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateDeleteOperation generates the DELETE operation spec.
func (h *OpenAPIHandler) generateDeleteOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"CRUD"},
		"summary":     "Delete records",
		"description": "Deletes records matching the WHERE clause. Use dry_run=true to preview affected rows without deleting.",
		"operationId": "deleteRecords",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "where",
				"in":          "query",
				"required":    true,
				"description": "WHERE conditions in format: column:operator:value (comma-separated for multiple). Operators: eq, ne, gt, gte, lt, lte, like, in",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "status:eq:inactive",
			},
			{
				"name":        "dry_run",
				"in":          "query",
				"description": "If true, returns affected row count without actually deleting",
				"schema": map[string]interface{}{
					"type":    "boolean",
					"default": false,
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Records deleted successfully (or dry run result)",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"oneOf": []map[string]interface{}{
								{"$ref": "#/components/schemas/SuccessResponse"},
								{"$ref": "#/components/schemas/DryRunResponse"},
							},
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateQueryPostOperation generates the POST /query operation spec.
func (h *OpenAPIHandler) generateQueryPostOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Query"},
		"summary":     "Execute SQL query",
		"description": "Executes a raw SQL query with optional parameters. Requires can_query permission.",
		"operationId": "executeQuery",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"requestBody": map[string]interface{}{
			"required":    true,
			"description": "SQL query and optional parameters",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"$ref": "#/components/schemas/QueryRequest",
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Query executed successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/QueryResponse",
						},
					},
					"text/csv": map[string]interface{}{
						"schema": map[string]interface{}{
							"type": "string",
						},
					},
					"application/parquet": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":   "string",
							"format": "binary",
						},
					},
					"application/vnd.apache.arrow.stream": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":   "string",
							"format": "binary",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateQueryGetOperation generates the GET /query/{sql}/result.{format} operation spec.
func (h *OpenAPIHandler) generateQueryGetOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Query"},
		"summary":     "Execute read-only SQL query via URL",
		"description": "Executes a URL-encoded read-only SQL query (SELECT, SHOW, DESCRIBE, EXPLAIN only). Useful for bookmarkable queries and data exports.",
		"operationId": "executeQueryGet",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "sql",
				"in":          "path",
				"required":    true,
				"description": "URL-encoded SQL query",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "format",
				"in":          "path",
				"required":    true,
				"description": "Response format",
				"schema": map[string]interface{}{
					"type": "string",
					"enum": []string{"json", "csv", "parquet", "arrow"},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Query executed successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/QueryResponse",
						},
					},
					"text/csv": map[string]interface{}{
						"schema": map[string]interface{}{
							"type": "string",
						},
					},
					"application/parquet": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":   "string",
							"format": "binary",
						},
					},
					"application/vnd.apache.arrow.stream": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":   "string",
							"format": "binary",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"405": map[string]interface{}{
				"description": "Method not allowed (write queries not permitted via GET)",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateMacroListOperation generates the GET /macro operation spec.
func (h *OpenAPIHandler) generateMacroListOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Macro"},
		"summary":     "List available table macros",
		"description": "Returns a list of available table macros (api_* prefixed only). These are DuckDB table-generating functions that accept parameters.",
		"operationId": "listMacros",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "List of available macros",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/MacroListResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateMacroExecuteOperation generates the GET /macro/{name} operation spec.
func (h *OpenAPIHandler) generateMacroExecuteOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":    []string{"Macro"},
		"summary": "Execute a table macro",
		"description": "Executes a table macro with the provided parameters. Only api_* prefixed macros are accessible.\n\n" +
			"**Macro parameters** are passed as additional query string arguments alongside the standard pagination params.\n" +
			"Use `GET /macro` first to discover available macros and their parameter names.\n\n" +
			"Example: a macro defined as `api_find(search_query, result_limit := 10)` is called as:\n" +
			"`GET /macro/api_find?search_query=machine+learning&result_limit=5`",
		"operationId": "executeMacro",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "name",
				"in":          "path",
				"required":    true,
				"description": "Name of the macro to execute (must start with api_). Use GET /macro to list available macros and their parameters.",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "api_find",
			},
			{
				"name":        "limit",
				"in":          "query",
				"required":    false,
				"description": "Maximum number of rows to return.",
				"schema": map[string]interface{}{
					"type":    "integer",
					"default": 100,
				},
			},
			{
				"name":        "page",
				"in":          "query",
				"required":    false,
				"description": "Page number for offset pagination.",
				"schema": map[string]interface{}{
					"type":    "integer",
					"default": 1,
				},
			},
			{
				"name":        "select",
				"in":          "query",
				"required":    false,
				"description": "Comma-separated list of columns to return (sparse fieldset).",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "id,title,score",
			},
			{
				"name":        "links",
				"in":          "query",
				"required":    false,
				"description": "Set to true to include HATEOAS navigation links in the response.",
				"schema": map[string]interface{}{
					"type":    "boolean",
					"default": false,
				},
			},
			{
				"name": "<param>",
				"in":   "query",
				"description": "Macro-specific parameter. Any query string argument not listed above is forwarded to the macro as a named argument. " +
					"Call GET /macro first to discover parameter names for a given macro. " +
					"Example: `?search_query=climate+change&result_limit=20`",
				"required": false,
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Macro executed successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ReadResponse",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request (missing required parameters)",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"404": map[string]interface{}{
				"description": "Macro not found",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateViewListOperation generates the GET /view operation spec.
func (h *OpenAPIHandler) generateViewListOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"View"},
		"summary":     "List available views",
		"description": "Returns a list of available views (api_* prefixed only). Views are pre-defined queries that can be accessed like tables.",
		"operationId": "listViews",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "List of available views",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ViewListResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateViewQueryOperation generates the GET /view/{name} operation spec.
func (h *OpenAPIHandler) generateViewQueryOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"View"},
		"summary":     "Query a view",
		"description": "Queries a view with optional filtering, sorting, and pagination. Only api_* prefixed views are accessible.",
		"operationId": "queryView",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "name",
				"in":          "path",
				"required":    true,
				"description": "Name of the view to query (must start with api_)",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "api_active_users",
			},
			{
				"name":        "page",
				"in":          "query",
				"description": "Page number for pagination (starts at 1)",
				"schema": map[string]interface{}{
					"type":    "integer",
					"minimum": 1,
					"default": 1,
				},
			},
			{
				"name":        "limit",
				"in":          "query",
				"description": "Number of records per page",
				"schema": map[string]interface{}{
					"type":    "integer",
					"minimum": 1,
					"maximum": 10000,
					"default": 100,
				},
			},
			{
				"name":        "filter",
				"in":          "query",
				"description": "Filter conditions. Standard format: column:operator:value. Simplified format: column:>value, column:<value, column:!value.",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "email:like:%@gmail.com",
			},
			{
				"name":        "sort",
				"in":          "query",
				"description": "Sort order in format: column:direction",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "created_at:desc",
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "View queried successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ReadResponse",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"404": map[string]interface{}{
				"description": "View not found",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateTableColumnsOperation generates the GET /api/{table}/columns operation spec.
func (h *OpenAPIHandler) generateTableColumnsOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Schema"},
		"summary":     "Get table column schema",
		"description": "Returns column names, types, and optional statistics for a table. Use format=transform for json_transform() compatibility in DuckDB queries.",
		"operationId": "getTableColumns",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "table",
				"in":          "path",
				"required":    true,
				"description": "Name of the database table",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "format",
				"in":          "query",
				"description": "Response format: 'standard' (default) for LLMs/analysts, 'transform' for DuckDB json_transform(), 'summarize' for full statistics",
				"schema": map[string]interface{}{
					"type":    "string",
					"enum":    []string{"standard", "transform", "summarize"},
					"default": "standard",
				},
			},
			{
				"name":        "stats",
				"in":          "query",
				"description": "Include column statistics (min, max, approx_unique, null_percentage). Automatically true for format=summarize.",
				"schema": map[string]interface{}{
					"type":    "boolean",
					"default": false,
				},
			},
			{
				"name":        "sample",
				"in":          "query",
				"description": "Maximum rows to sample for statistics calculation",
				"schema": map[string]interface{}{
					"type":    "integer",
					"default": 10000,
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Column schema retrieved successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"oneOf": []map[string]interface{}{
								{"$ref": "#/components/schemas/StandardColumnsResponse"},
								{"$ref": "#/components/schemas/TransformColumnsResponse"},
								{"$ref": "#/components/schemas/SummarizeColumnsResponse"},
							},
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"404": map[string]interface{}{
				"description": "Table not found",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateViewColumnsOperation generates the GET /view/{name}/columns operation spec.
func (h *OpenAPIHandler) generateViewColumnsOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Schema"},
		"summary":     "Get view column schema",
		"description": "Returns column names, types, and optional statistics for a view. Only api_* prefixed views are accessible. Use format=transform for json_transform() compatibility.",
		"operationId": "getViewColumns",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "name",
				"in":          "path",
				"required":    true,
				"description": "Name of the view (must start with api_)",
				"schema": map[string]interface{}{
					"type": "string",
				},
				"example": "api_active_users",
			},
			{
				"name":        "format",
				"in":          "query",
				"description": "Response format: 'standard' (default) for LLMs/analysts, 'transform' for DuckDB json_transform(), 'summarize' for full statistics",
				"schema": map[string]interface{}{
					"type":    "string",
					"enum":    []string{"standard", "transform", "summarize"},
					"default": "standard",
				},
			},
			{
				"name":        "stats",
				"in":          "query",
				"description": "Include column statistics (min, max, approx_unique, null_percentage). Automatically true for format=summarize.",
				"schema": map[string]interface{}{
					"type":    "boolean",
					"default": false,
				},
			},
			{
				"name":        "sample",
				"in":          "query",
				"description": "Maximum rows to sample for statistics calculation",
				"schema": map[string]interface{}{
					"type":    "integer",
					"default": 10000,
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Column schema retrieved successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"oneOf": []map[string]interface{}{
								{"$ref": "#/components/schemas/StandardColumnsResponse"},
								{"$ref": "#/components/schemas/TransformColumnsResponse"},
								{"$ref": "#/components/schemas/SummarizeColumnsResponse"},
							},
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"404": map[string]interface{}{
				"description": "View not found",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateHTTPServerPostOperation generates the POST / operation spec.
func (h *OpenAPIHandler) generateHTTPServerPostOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Compatibility"},
		"summary":     "Execute a read-only SQL query (httpserver-compatible)",
		"description": "Accepts a raw SQL string as the request body. Compatible with DuckDB httpserver clients such as duck-ui. Only read-only queries (SELECT, WITH, FROM, SHOW, DESCRIBE, EXPLAIN, PRAGMA) are allowed. Defaults to JSONCompact output format.",
		"operationId": "httpserverQuery",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"parameters": []map[string]interface{}{
			{
				"name":        "default_format",
				"in":          "query",
				"description": "Output format override (e.g. JSONCompact, JSONEachRow, csv)",
				"schema": map[string]interface{}{
					"type": "string",
					"enum": []string{"JSONCompact", "JSONEachRow", "json", "compact", "meta", "csv"},
				},
			},
			{
				"name":        "format",
				"in":          "header",
				"description": "Output format (duck-ui sends this header, e.g. JSONCompact)",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "X-ClickHouse-Format",
				"in":          "header",
				"description": "Output format (ClickHouse/httpserver compatible header)",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
		},
		"requestBody": map[string]interface{}{
			"required":    true,
			"description": "Raw SQL query string",
			"content": map[string]interface{}{
				"application/x-www-form-urlencoded": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "string",
					},
				},
				"text/plain": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "string",
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Query results in requested format (default: JSONCompact)",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/JSONCompactResponse",
						},
					},
					"text/csv": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":   "string",
							"format": "binary",
						},
					},
				},
			},
			"400": map[string]interface{}{
				"description": "Bad request (empty body)",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
			"403": map[string]interface{}{
				"description": "Forbidden (write query or internal table access attempted)",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"$ref": "#/components/schemas/ErrorResponse",
						},
					},
				},
			},
		},
	}
}

// generateHTTPServerHeadOperation generates the HEAD / operation spec.
func (h *OpenAPIHandler) generateHTTPServerHeadOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Compatibility"},
		"summary":     "Check endpoint availability",
		"description": "Returns headers only (no body). Used by httpserver-compatible clients to probe endpoint availability and content type.",
		"operationId": "httpserverHead",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Endpoint available",
			},
			"401": map[string]interface{}{
				"description": "Unauthorized",
			},
		},
	}
}

// generateExecuteOperation generates the POST /execute operation spec.
func (h *OpenAPIHandler) generateExecuteOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Execute"},
		"summary":     "Execute a write SQL statement",
		"description": "Executes a raw SQL write statement (INSERT, UPDATE, DELETE, CREATE TABLE AS SELECT, COPY, etc.). Requires the `execute` permission on the caller's role. Read-only queries (SELECT, WITH, SHOW, DESCRIBE, EXPLAIN) are rejected — use POST / or GET /query instead. Access to internal auth tables is always blocked.",
		"operationId": "executeStatement",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"requestBody": map[string]interface{}{
			"required":    true,
			"description": "Raw SQL write statement",
			"content": map[string]interface{}{
				"text/plain": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":    "string",
						"example": "INSERT INTO logs (ts, msg) VALUES (now(), 'hello')",
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Statement executed successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"rows_affected": map[string]interface{}{
									"type":        "integer",
									"format":      "int64",
									"description": "Number of rows affected by the statement",
								},
							},
							"required": []string{"rows_affected"},
						},
					},
				},
			},
			"400": map[string]interface{}{"description": "Bad request (read-only query or empty body)"},
			"401": map[string]interface{}{"description": "Unauthorized"},
			"403": map[string]interface{}{"description": "Forbidden (no execute permission or internal table access)"},
			"500": map[string]interface{}{"description": "Execution error"},
		},
	}
}

// generateReloadInitOperation generates the POST /admin/reload-init operation spec.
func (h *OpenAPIHandler) generateReloadInitOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Execute"},
		"summary":     "Reload init_file without restarting",
		"description": "Re-runs the server's configured `init_file` against the live connection pool, without a restart. Requires the `execute` permission on the caller's role (reuses the same permission as `/execute` rather than a dedicated one). Also triggerable via `SIGHUP`. The init file's own statements must be idempotent to reload cleanly (`CREATE OR REPLACE`, `ATTACH IF NOT EXISTS`, `SET`, `INSTALL`/`LOAD`) — a bare `CREATE`/`ATTACH` will fail on the second reload. Not transactional across statements: a failure partway through leaves the already-applied statements in effect.",
		"operationId": "reloadInitFile",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Init file reloaded successfully",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"statements_executed": map[string]interface{}{
									"type":        "integer",
									"description": "Number of SQL statements executed from the init file",
								},
							},
							"required": []string{"statements_executed"},
						},
					},
				},
			},
			"401": map[string]interface{}{"description": "Unauthorized"},
			"403": map[string]interface{}{"description": "Forbidden (no execute permission)"},
			"405": map[string]interface{}{"description": "Method not allowed (use POST)"},
			"500": map[string]interface{}{"description": "Reload failed (no init_file configured, or a statement failed)"},
		},
	}
}

// adminAuthResponses is the common 401/403 response pair shared by every
// admin RBAC operation below, which all gate on the execute permission.
func adminAuthResponses() map[string]interface{} {
	return map[string]interface{}{
		"401": map[string]interface{}{"description": "Unauthorized"},
		"403": map[string]interface{}{"description": "Forbidden (no execute permission)"},
	}
}

// generateCreateKeyOperation generates the POST /admin/keys operation spec.
func (h *OpenAPIHandler) generateCreateKeyOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"201": map[string]interface{}{
			"description": "API key created. The raw key is returned once, in this response, and never logged.",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"key":        map[string]interface{}{"type": "string"},
							"role_name":  map[string]interface{}{"type": "string"},
							"note":       map[string]interface{}{"type": "string"},
							"expires_at": map[string]interface{}{"type": "string", "format": "date-time", "nullable": true},
						},
					},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing role_name, or invalid expires_at)"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "Create a new API key, live, no restart",
		"description": "Creates a new API key against the running server's own auth database connection. Takes effect immediately -- the authorizer's API key cache is invalidated on write, there is no restart or reload needed. Requires the `execute` permission on the caller's role.",
		"operationId": "createAPIKey",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"role_name":  map[string]interface{}{"type": "string"},
							"note":       map[string]interface{}{"type": "string"},
							"expires_at": map[string]interface{}{"type": "string", "format": "date-time", "description": "RFC3339, omit for no expiry"},
						},
						"required": []string{"role_name"},
					},
				},
			},
		},
		"responses": resp,
	}
}

// generateRevokeKeyOperation generates the POST /admin/keys/revoke operation spec.
func (h *OpenAPIHandler) generateRevokeKeyOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"200": map[string]interface{}{
			"description": "API key revoked",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{"revoked": map[string]interface{}{"type": "boolean"}},
					},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing key)"},
		"404": map[string]interface{}{"description": "API key not found"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "Revoke an API key, live, no restart",
		"description": "Sets `is_active = false` on the key and immediately invalidates it in the authorizer's cache -- the very next request using it is rejected, not just after the cache's 5-minute TTL. Requires the `execute` permission on the caller's role.",
		"operationId": "revokeAPIKey",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{"key": map[string]interface{}{"type": "string"}},
						"required":   []string{"key"},
					},
				},
			},
		},
		"responses": resp,
	}
}

// generateListKeysOperation generates the GET /admin/keys operation spec.
func (h *OpenAPIHandler) generateListKeysOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"200": map[string]interface{}{
			"description": "API keys, with each key value masked to its first 8 characters -- the raw value is only ever returned once, at creation.",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"keys": map[string]interface{}{
								"type": "array",
								"items": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"key":        map[string]interface{}{"type": "string"},
										"role_name":  map[string]interface{}{"type": "string"},
										"note":       map[string]interface{}{"type": "string"},
										"created_at": map[string]interface{}{"type": "string", "format": "date-time"},
										"expires_at": map[string]interface{}{"type": "string", "format": "date-time", "nullable": true},
										"is_active":  map[string]interface{}{"type": "boolean"},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "List all API keys",
		"description": "Requires the `execute` permission on the caller's role.",
		"operationId": "listAPIKeys",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"responses":   resp,
	}
}

// generateCreateRoleOperation generates the POST /admin/roles operation spec.
func (h *OpenAPIHandler) generateCreateRoleOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"201": map[string]interface{}{
			"description": "Role created",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"role_name":   map[string]interface{}{"type": "string"},
							"description": map[string]interface{}{"type": "string"},
						},
					},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing role_name)"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "Create a new role, live, no restart",
		"description": "Creates a role against the running server's own auth database connection. Requires the `execute` permission on the caller's role.",
		"operationId": "createRole",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"role_name":   map[string]interface{}{"type": "string"},
							"description": map[string]interface{}{"type": "string"},
						},
						"required": []string{"role_name"},
					},
				},
			},
		},
		"responses": resp,
	}
}

// generateDeleteRoleOperation generates the POST /admin/roles/delete operation spec.
func (h *OpenAPIHandler) generateDeleteRoleOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"200": map[string]interface{}{
			"description": "Role deleted, along with all its permissions and API keys",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{"deleted": map[string]interface{}{"type": "boolean"}},
					},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing role_name)"},
		"404": map[string]interface{}{"description": "Role not found"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "Delete a role, live, no restart",
		"description": "Deletes the role, all its permissions, and all its API keys in one call. Requires the `execute` permission on the caller's role.",
		"operationId": "deleteRole",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{"role_name": map[string]interface{}{"type": "string"}},
						"required":   []string{"role_name"},
					},
				},
			},
		},
		"responses": resp,
	}
}

// generateListRolesOperation generates the GET /admin/roles operation spec.
func (h *OpenAPIHandler) generateListRolesOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"200": map[string]interface{}{
			"description": "All roles",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"roles": map[string]interface{}{
								"type": "array",
								"items": map[string]interface{}{
									"type": "object",
									"properties": map[string]interface{}{
										"role_name":   map[string]interface{}{"type": "string"},
										"description": map[string]interface{}{"type": "string"},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "List all roles",
		"description": "Requires the `execute` permission on the caller's role.",
		"operationId": "listRoles",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"responses":   resp,
	}
}

// permissionSchemaProperties is the shared request/response body shape for
// the create/update permission operations.
func permissionSchemaProperties() map[string]interface{} {
	return map[string]interface{}{
		"role_name":   map[string]interface{}{"type": "string"},
		"table_name":  map[string]interface{}{"type": "string", "description": "A table name, or '*' for all tables"},
		"can_create":  map[string]interface{}{"type": "boolean"},
		"can_read":    map[string]interface{}{"type": "boolean"},
		"can_update":  map[string]interface{}{"type": "boolean"},
		"can_delete":  map[string]interface{}{"type": "boolean"},
		"can_query":   map[string]interface{}{"type": "boolean"},
		"can_execute": map[string]interface{}{"type": "boolean"},
	}
}

// generateCreatePermissionOperation generates the POST /admin/permissions operation spec.
func (h *OpenAPIHandler) generateCreatePermissionOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"201": map[string]interface{}{
			"description": "Permission created",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{"type": "object", "properties": permissionSchemaProperties()},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing role_name or table_name)"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "Grant a permission, live, no restart",
		"description": "Creates a permission row for a role/table pair against the running server's own auth database connection, then invalidates the permission cache. Requires the `execute` permission on the caller's role.",
		"operationId": "createPermission",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": permissionSchemaProperties(),
						"required":   []string{"role_name", "table_name"},
					},
				},
			},
		},
		"responses": resp,
	}
}

// generateUpdatePermissionOperation generates the POST /admin/permissions/update operation spec.
func (h *OpenAPIHandler) generateUpdatePermissionOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"200": map[string]interface{}{
			"description": "Permission updated",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{"type": "object", "properties": permissionSchemaProperties()},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing role_name or table_name)"},
		"404": map[string]interface{}{"description": "Permission not found for that role/table pair"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "Update a permission, live, no restart",
		"description": "Replaces the operation flags for an existing role/table permission row, then invalidates the permission cache. Requires the `execute` permission on the caller's role.",
		"operationId": "updatePermission",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": permissionSchemaProperties(),
						"required":   []string{"role_name", "table_name"},
					},
				},
			},
		},
		"responses": resp,
	}
}

// generateDeletePermissionOperation generates the POST /admin/permissions/delete operation spec.
func (h *OpenAPIHandler) generateDeletePermissionOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"200": map[string]interface{}{
			"description": "Permission deleted",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{"deleted": map[string]interface{}{"type": "boolean"}},
					},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing role_name or table_name)"},
		"404": map[string]interface{}{"description": "Permission not found for that role/table pair"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "Revoke a permission, live, no restart",
		"description": "Deletes the permission row for a role/table pair, then invalidates the permission cache. Requires the `execute` permission on the caller's role.",
		"operationId": "deletePermission",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":       "object",
						"properties": map[string]interface{}{"role_name": map[string]interface{}{"type": "string"}, "table_name": map[string]interface{}{"type": "string"}},
						"required":   []string{"role_name", "table_name"},
					},
				},
			},
		},
		"responses": resp,
	}
}

// generateListPermissionsOperation generates the GET /admin/permissions operation spec.
func (h *OpenAPIHandler) generateListPermissionsOperation() map[string]interface{} {
	resp := map[string]interface{}{
		"200": map[string]interface{}{
			"description": "Permissions for the given role",
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"permissions": map[string]interface{}{
								"type":  "array",
								"items": map[string]interface{}{"type": "object", "properties": permissionSchemaProperties()},
							},
						},
					},
				},
			},
		},
		"400": map[string]interface{}{"description": "Bad request (missing role_name query parameter)"},
	}
	for k, v := range adminAuthResponses() {
		resp[k] = v
	}
	return map[string]interface{}{
		"tags":        []string{"Admin"},
		"summary":     "List permissions for a role",
		"description": "Requires the `execute` permission on the caller's role.",
		"operationId": "listPermissions",
		"security":    []map[string]interface{}{{"ApiKeyAuth": []string{}}},
		"parameters": []map[string]interface{}{
			{
				"name":        "role_name",
				"in":          "query",
				"required":    true,
				"schema":      map[string]interface{}{"type": "string"},
				"description": "The role to list permissions for",
			},
		},
		"responses": resp,
	}
}

// generateGgsqlOperation generates the POST /ggsql operation spec.
func (h *OpenAPIHandler) generateGgsqlOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Visualization"},
		"summary":     "Render a ggsql chart via the ggvisual sidecar",
		"description": "Runs `sql` (a plain SELECT) against this server's own DuckDB engine, then sends the result to the `ggvisual` sidecar service to render the chart described by `visualise` (a ggsql VISUALISE/DRAW/SCALE/FACET/PROJECT/LABEL clause — see the `ggsql-syntax` MCP doc resource or `duckdb://docs/ggsql-syntax`). Requires `query` permission. Requires the `ggvisual_service_url` Caddyfile directive or `DUCKDB_GGVISUAL_SERVICE_URL` environment variable to be configured — returns 503 otherwise. For a single self-contained HTML chart file instead, see `POST /export` with `format=html`.",
		"operationId": "renderGgsqlChart",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"sql": map[string]interface{}{
								"type":        "string",
								"description": "Read-only SQL query whose result is the chart's data",
								"example":     "SELECT year, revenue FROM sales ORDER BY year",
							},
							"visualise": map[string]interface{}{
								"type":        "string",
								"description": "ggsql VISUALISE clause describing the chart (no FROM — it visualizes the sql result)",
								"example":     "VISUALISE year AS x, revenue AS y DRAW bar",
							},
							"format": map[string]interface{}{
								"type":        "string",
								"default":     "vegalite",
								"description": "Output format understood by the ggvisual sidecar (e.g. vegalite, png, svg, ansi, braille). See GET <ggvisual-service-url>/formats for the full list the deployed sidecar supports.",
								"example":     "vegalite",
							},
							"width": map[string]interface{}{
								"type":        "integer",
								"description": "Output width in characters, for character-grid formats (ansi, braille, svg, text, xterm*, cast*, ...). Omit for ggvisual's own per-format default. Clamped server-side to 500; ignored by vegalite/html and other spec-derived formats.",
							},
							"height": map[string]interface{}{
								"type":        "integer",
								"description": "Output height in characters, for character-grid formats. Omit for ggvisual's own per-format default. Clamped server-side to 500; ignored by vegalite/html and other spec-derived formats.",
							},
							"png_width": map[string]interface{}{
								"type":        "integer",
								"description": "Width in pixels of the intermediate PNG render; also format=png's own output width. Default 600, clamped server-side to 4000.",
							},
							"png_height": map[string]interface{}{
								"type":        "integer",
								"description": "Height in pixels of the intermediate PNG render; also format=png's own output height. Default 400, clamped server-side to 4000.",
							},
						},
						"required": []string{"sql", "visualise"},
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Rendered chart, in whichever Content-Type the requested `format` produces (e.g. application/json for vegalite, image/png, image/svg+xml, or text/plain for ansi/braille — never wrapped in JSON, to avoid corrupting escape codes).",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{"type": "object"},
					},
				},
			},
			"400": map[string]interface{}{"description": "Bad request (missing sql/visualise, invalid SQL, or ggvisual rejected the ggsql query)"},
			"401": map[string]interface{}{"description": "Unauthorized"},
			"403": map[string]interface{}{"description": "Forbidden (no query permission, or internal table access)"},
			"405": map[string]interface{}{"description": "Method not allowed (use POST)"},
			"500": map[string]interface{}{"description": "Internal error rendering the chart"},
			"503": map[string]interface{}{"description": "ggvisual sidecar not configured, unavailable, or interrupted mid-request (safe to retry)"},
			"504": map[string]interface{}{"description": "ggvisual sidecar timed out rendering the chart"},
		},
	}
}

// generateExportOperation generates the POST /export operation spec.
func (h *OpenAPIHandler) generateExportOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":        []string{"Export"},
		"summary":     "Export query results to a file",
		"description": "Executes a read-only SQL query and writes the results to a file in the server's export directory. Returns a URL to download the file rather than the row data, which avoids large payloads in API responses and LLM context windows. Requires `query` permission. Supported formats: parquet (default), csv, json, html. For format=html, `sql` must be a ggsql query (e.g. `FROM t VISUALIZE x, y DRAW bar`) — it renders a standalone interactive chart file instead of exporting rows. Set `public=true` to write to the public-exports directory and return an auth-free URL (UUID capability token) suitable for cross-domain imports — requires DUCKDB_PUBLIC_EXPORTS_DIR to be configured.",
		"operationId": "exportQuery",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"sql": map[string]interface{}{
								"type":        "string",
								"description": "SQL SELECT query to execute (or a ggsql query when format=html)",
								"example":     "SELECT * FROM publications WHERE year > 2020",
							},
							"format": map[string]interface{}{
								"type":        "string",
								"enum":        []string{"parquet", "csv", "json", "html"},
								"default":     "parquet",
								"description": "Output file format",
							},
							"ttl_minutes": map[string]interface{}{
								"type":        "integer",
								"description": "How long to keep the exported file (minutes). 0 = server default.",
								"default":     0,
							},
							"public": map[string]interface{}{
								"type":        "boolean",
								"description": "If true, write to the public-exports directory and return an auth-free URL (UUID capability token). Requires DUCKDB_PUBLIC_EXPORTS_DIR to be configured on the server.",
								"default":     false,
							},
						},
						"required": []string{"sql"},
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Export successful",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"url": map[string]interface{}{
									"type":        "string",
									"description": "URL to download the exported file",
								},
								"filename": map[string]interface{}{
									"type":        "string",
									"description": "Filename of the exported file",
								},
								"format": map[string]interface{}{
									"type":        "string",
									"description": "Format of the exported file",
								},
								"rows": map[string]interface{}{
									"type":        "integer",
									"format":      "int64",
									"description": "Number of rows exported",
								},
								"size_bytes": map[string]interface{}{
									"type":        "integer",
									"format":      "int64",
									"description": "Size of the exported file in bytes",
								},
								"expires_at": map[string]interface{}{
									"type":        "string",
									"format":      "date-time",
									"description": "When the exported file will be deleted",
								},
							},
							"required": []string{"url", "filename", "format", "rows", "size_bytes", "expires_at"},
						},
					},
				},
			},
			"400": map[string]interface{}{"description": "Bad request (missing sql, unsupported format)"},
			"401": map[string]interface{}{"description": "Unauthorized"},
			"403": map[string]interface{}{"description": "Forbidden"},
			"503": map[string]interface{}{"description": "Export directory not configured"},
			"500": map[string]interface{}{"description": "Query or file write error"},
		},
	}
}

// generateExportDownloadOperation generates the GET /exports/{filename} operation spec.
func (h *OpenAPIHandler) generateExportDownloadOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":    []string{"Export"},
		"summary": "Download an exported file",
		"description": "Downloads a previously exported file by filename. No authentication required — " +
			"the UUID filename acts as a capability token. Only files created by this server's export " +
			"endpoint are served (tracked server-side by expiry map). This makes the URL directly usable " +
			"from DuckDB clients: `SELECT * FROM read_parquet('http://host/duckdb/exports/file.parquet')`.",
		"operationId": "downloadExport",
		"security":    []interface{}{},
		"parameters": []map[string]interface{}{
			{
				"name":        "filename",
				"in":          "path",
				"required":    true,
				"description": "Filename returned by the POST /export response (e.g. 550e8400-e29b-41d4-a716-446655440000.parquet)",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "File download",
				"content": map[string]interface{}{
					"text/csv":                 map[string]interface{}{"schema": map[string]interface{}{"type": "string", "format": "binary"}},
					"application/json":         map[string]interface{}{"schema": map[string]interface{}{"type": "string", "format": "binary"}},
					"application/octet-stream": map[string]interface{}{"schema": map[string]interface{}{"type": "string", "format": "binary"}},
				},
			},
			"404": map[string]interface{}{"description": "File not found or expired"},
			"405": map[string]interface{}{"description": "Method not allowed"},
		},
	}
}

// generatePublicExportDownloadOperation generates the GET /public-exports/{filename} operation spec.
func (h *OpenAPIHandler) generatePublicExportDownloadOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":    []string{"Export"},
		"summary": "Download a public (auth-free) exported file",
		"description": "Downloads a previously exported file from the public-exports directory. " +
			"No authentication required — the UUID filename acts as a capability token. " +
			"Only available when the server is configured with DUCKDB_PUBLIC_EXPORTS_DIR. " +
			"Only files created via POST /export with public=true are served (tracked server-side by expiry map). " +
			"This URL is safe to share cross-domain: `SELECT * FROM read_parquet('http://host/duckdb/public-exports/file.parquet')`.",
		"operationId": "downloadPublicExport",
		"security":    []interface{}{},
		"parameters": []map[string]interface{}{
			{
				"name":        "filename",
				"in":          "path",
				"required":    true,
				"description": "Filename returned by the POST /export response (e.g. 550e8400-e29b-41d4-a716-446655440000.parquet)",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "File download",
				"content": map[string]interface{}{
					"text/csv":                 map[string]interface{}{"schema": map[string]interface{}{"type": "string", "format": "binary"}},
					"application/json":         map[string]interface{}{"schema": map[string]interface{}{"type": "string", "format": "binary"}},
					"application/octet-stream": map[string]interface{}{"schema": map[string]interface{}{"type": "string", "format": "binary"}},
				},
			},
			"404": map[string]interface{}{"description": "File not found or expired"},
			"405": map[string]interface{}{"description": "Method not allowed"},
		},
	}
}

// generateHTMLRecordOperation generates the GET /html/{table}/{id} operation spec.
func (h *OpenAPIHandler) generateHTMLRecordOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":    []string{"HTML"},
		"summary": "Serve a table row as an HTML document",
		"description": "Serves a single row's rendered HTML column as a browser-facing document, with ETag-based " +
			"conditional GET support (`If-None-Match` -> `304`). Reads the `html` column matched against the `id` " +
			"column by default; override with `html_column`/`id_column` query parameters. If a table macro named " +
			"`{table}_html` exists, it's called instead of reading the column directly (`SELECT html FROM {table}_html($1)` " +
			"with `id` bound), enabling on-the-fly rendering, e.g. via the DuckDB `tera` community extension. " +
			"Access is gated by the same `can_read` permission `GET /api/{table}` checks. An API key is optional: " +
			"an unauthenticated request is checked against a reserved `public` role instead, so a table an admin has " +
			"granted `public` read access to is servable with no credentials at all.",
		"operationId": "getHTMLRecord",
		"parameters": []map[string]interface{}{
			{
				"name":        "table",
				"in":          "path",
				"required":    true,
				"description": "Name of the database table",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "id",
				"in":          "path",
				"required":    true,
				"description": "Row identifier, matched against id_column",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "html_column",
				"in":          "query",
				"required":    false,
				"description": "Column (or table macro's output column) holding the rendered HTML. Defaults to `html`.",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "id_column",
				"in":          "query",
				"required":    false,
				"description": "Column to match the id path parameter against (ignored when a `{table}_html` macro is used). Defaults to `id`.",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Rendered HTML document",
				"content": map[string]interface{}{
					"text/html": map[string]interface{}{"schema": map[string]interface{}{"type": "string"}},
				},
			},
			"304": map[string]interface{}{"description": "Not Modified (If-None-Match matched the current ETag)"},
			"400": map[string]interface{}{"description": "Invalid table/column name or missing id"},
			"401": map[string]interface{}{"description": "No API key and the table is not granted to the public role"},
			"403": map[string]interface{}{"description": "Authenticated but insufficient permissions, or internal table"},
			"404": map[string]interface{}{"description": "Table or row not found"},
			"405": map[string]interface{}{"description": "Method not allowed"},
		},
	}
}

// generateHTMLListingOperation generates the GET /html/{table} operation spec.
func (h *OpenAPIHandler) generateHTMLListingOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":    []string{"HTML"},
		"summary": "Serve an index or search-results page for a table",
		"description": "Serves an index or search-results page, with the same ETag-based conditional GET support " +
			"as GET /html/{table}/{id}. If `q` is present and a table macro named `{table}_html_search` exists, " +
			"it's called with `q` bound as the sole parameter. Otherwise, if a table macro named `{table}_html_index` " +
			"exists, it's called with `page` (default `1`) bound as the sole parameter. If neither macro exists, " +
			"returns 404 -- there's no static-column fallback for a listing. Access is gated by the same `can_read` " +
			"permission the record endpoint and `GET /api/{table}` check, including the optional `public`-role fallback.",
		"operationId": "getHTMLListing",
		"parameters": []map[string]interface{}{
			{
				"name":        "table",
				"in":          "path",
				"required":    true,
				"description": "Name of the database table",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "q",
				"in":          "query",
				"required":    false,
				"description": "Search term. Dispatches to `{table}_html_search` if present and that macro exists.",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "page",
				"in":          "query",
				"required":    false,
				"description": "Page number, bound into `{table}_html_index`. Defaults to `1`.",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
			{
				"name":        "html_column",
				"in":          "query",
				"required":    false,
				"description": "The listing macro's output column holding the rendered HTML. Defaults to `html`.",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "Rendered HTML listing page",
				"content": map[string]interface{}{
					"text/html": map[string]interface{}{"schema": map[string]interface{}{"type": "string"}},
				},
			},
			"304": map[string]interface{}{"description": "Not Modified (If-None-Match matched the current ETag)"},
			"400": map[string]interface{}{"description": "Invalid table/column name"},
			"401": map[string]interface{}{"description": "No API key and the table is not granted to the public role"},
			"403": map[string]interface{}{"description": "Authenticated but insufficient permissions, or internal table"},
			"404": map[string]interface{}{"description": "Table not found, or no index/search macro defined for it"},
			"405": map[string]interface{}{"description": "Method not allowed"},
		},
	}
}

// generateMCPOperation generates the POST /mcp operation spec.
func (h *OpenAPIHandler) generateMCPOperation() map[string]interface{} {
	return map[string]interface{}{
		"tags":    []string{"MCP"},
		"summary": "MCP streamable-HTTP endpoint",
		"description": "Model Context Protocol (MCP) endpoint using the streamable-HTTP transport. " +
			"LLM clients send JSON-RPC 2.0 messages to interact with the following tools: " +
			"`query` (read-only SQL), `execute` (write SQL, requires execute permission), " +
			"`export` (write results to file; set public=true for auth-free URL), `list_tables`, `describe`, " +
			"`database_info`, `schema`, `row_counts`, `sample`, `sample_by_id_range`, `column_search`, " +
			"`value_counts`, `summarize`, `explain`, `view_definition`, `relationships`, `time_range`, " +
			"`server_status`, `import_remote`, `list_imports`, `drop_import`, `help`. " +
			"Auth is identical to the REST API: pass X-API-Key (or use Basic auth / api_key query param). " +
			"Compatible with any MCP client that supports the streamable-HTTP transport (e.g. Claude Desktop).",
		"operationId": "mcpStreamableHTTP",
		"security": []map[string]interface{}{
			{"ApiKeyAuth": []string{}},
		},
		"requestBody": map[string]interface{}{
			"required": true,
			"content": map[string]interface{}{
				"application/json": map[string]interface{}{
					"schema": map[string]interface{}{
						"type":        "object",
						"description": "JSON-RPC 2.0 message (initialize, tools/list, tools/call, …)",
						"properties": map[string]interface{}{
							"jsonrpc": map[string]interface{}{
								"type":    "string",
								"example": "2.0",
							},
							"method": map[string]interface{}{
								"type":    "string",
								"example": "tools/call",
							},
							"id": map[string]interface{}{
								"type":    "integer",
								"example": 1,
							},
							"params": map[string]interface{}{
								"type":        "object",
								"description": "Method-specific parameters",
							},
						},
					},
				},
			},
		},
		"responses": map[string]interface{}{
			"200": map[string]interface{}{
				"description": "JSON-RPC 2.0 response or SSE stream (depending on Accept header)",
				"content": map[string]interface{}{
					"application/json": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":        "object",
							"description": "JSON-RPC 2.0 response envelope",
						},
					},
					"text/event-stream": map[string]interface{}{
						"schema": map[string]interface{}{
							"type":        "string",
							"description": "Server-sent events stream for streaming responses",
						},
					},
				},
			},
			"401": map[string]interface{}{"description": "Unauthorized"},
			"403": map[string]interface{}{"description": "Forbidden"},
		},
	}
}

// generateComponents generates the components section of the OpenAPI spec.
func (h *OpenAPIHandler) generateComponents() map[string]interface{} {
	return map[string]interface{}{
		"securitySchemes": map[string]interface{}{
			"ApiKeyAuth": map[string]interface{}{
				"type":        "apiKey",
				"in":          "header",
				"name":        "X-API-Key",
				"description": "API key for authentication. Alternative methods: 'api_key' query parameter, or HTTP Basic auth with username 'apikey' and API key as password (e.g., https://apikey:YOUR_KEY@host/path).",
			},
		},
		"schemas": map[string]interface{}{
			"JSONCompactResponse": map[string]interface{}{
				"type":        "object",
				"description": "DuckDB httpserver JSONCompact format response",
				"required":    []string{"meta", "data", "rows"},
				"properties": map[string]interface{}{
					"meta": map[string]interface{}{
						"type":        "array",
						"description": "Column metadata",
						"items": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"name": map[string]interface{}{
									"type":    "string",
									"example": "answer",
								},
								"type": map[string]interface{}{
									"type":    "string",
									"example": "INTEGER",
								},
							},
						},
					},
					"data": map[string]interface{}{
						"type":        "array",
						"description": "Row data as arrays of values (one array per row)",
						"items": map[string]interface{}{
							"type":  "array",
							"items": map[string]interface{}{"nullable": true},
						},
					},
					"rows": map[string]interface{}{
						"type":        "integer",
						"description": "Number of rows returned",
						"example":     1,
					},
					"statistics": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"elapsed": map[string]interface{}{
								"type":    "number",
								"example": 0.000178,
							},
							"rows_read": map[string]interface{}{
								"type":    "integer",
								"example": 1,
							},
							"bytes_read": map[string]interface{}{
								"type":    "integer",
								"example": 0,
							},
						},
					},
				},
			},
			"ErrorResponse": map[string]interface{}{
				"type":     "object",
				"required": []string{"error", "message", "code", "request_id"},
				"properties": map[string]interface{}{
					"error": map[string]interface{}{
						"type":        "string",
						"description": "HTTP status text",
						"example":     "Bad Request",
					},
					"message": map[string]interface{}{
						"type":        "string",
						"description": "Detailed error message",
						"example":     "Invalid JSON in request body",
					},
					"code": map[string]interface{}{
						"type":        "integer",
						"description": "HTTP status code",
						"example":     400,
					},
					"request_id": map[string]interface{}{
						"type":        "string",
						"description": "Unique request identifier for tracing",
						"example":     "550e8400-e29b-41d4-a716-446655440000",
					},
				},
			},
			"SuccessResponse": map[string]interface{}{
				"type":     "object",
				"required": []string{"success", "rows_affected", "request_id"},
				"properties": map[string]interface{}{
					"success": map[string]interface{}{
						"type":    "boolean",
						"example": true,
					},
					"rows_affected": map[string]interface{}{
						"type":        "integer",
						"description": "Number of rows affected by the operation",
						"example":     1,
					},
					"request_id": map[string]interface{}{
						"type":        "string",
						"description": "Unique request identifier for tracing",
						"example":     "550e8400-e29b-41d4-a716-446655440000",
					},
				},
			},
			"DryRunResponse": map[string]interface{}{
				"type":     "object",
				"required": []string{"dry_run", "affected_rows", "request_id"},
				"properties": map[string]interface{}{
					"dry_run": map[string]interface{}{
						"type":    "boolean",
						"example": true,
					},
					"affected_rows": map[string]interface{}{
						"type":        "integer",
						"description": "Number of rows that would be affected",
						"example":     42,
					},
					"request_id": map[string]interface{}{
						"type":        "string",
						"description": "Unique request identifier for tracing",
						"example":     "550e8400-e29b-41d4-a716-446655440000",
					},
				},
			},
			"ReadResponse": map[string]interface{}{
				"type":     "object",
				"required": []string{"data"},
				"properties": map[string]interface{}{
					"data": map[string]interface{}{
						"type":        "array",
						"description": "Array of records",
						"items": map[string]interface{}{
							"type":                 "object",
							"additionalProperties": true,
						},
					},
					"pagination": map[string]interface{}{
						"$ref": "#/components/schemas/Pagination",
					},
					"meta": map[string]interface{}{
						"type":        "object",
						"description": "Present only when show_sql=true was passed on the request.",
						"properties": map[string]interface{}{
							"sql": map[string]interface{}{
								"type":        "string",
								"description": "The literal SQL statement equivalent to this request",
								"example":     "SELECT * FROM users WHERE status = 'active' ORDER BY id DESC LIMIT 5",
							},
						},
					},
					"_links": map[string]interface{}{
						"$ref": "#/components/schemas/HATEOASLinks",
					},
					"truncated": map[string]interface{}{
						"type":        "boolean",
						"description": "Indicates if results were truncated by safety limit",
					},
					"message": map[string]interface{}{
						"type":        "string",
						"description": "Message about truncation if applicable",
					},
					"total_available": map[string]interface{}{
						"type":        "integer",
						"description": "Total rows available when results are truncated",
					},
					"request_id": map[string]interface{}{
						"type":        "string",
						"description": "Unique request identifier for tracing",
						"example":     "550e8400-e29b-41d4-a716-446655440000",
					},
				},
			},
			"Pagination": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"page": map[string]interface{}{
						"type":        "integer",
						"description": "Current page number",
						"example":     1,
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "Records per page",
						"example":     100,
					},
					"total_rows": map[string]interface{}{
						"type":        "integer",
						"description": "Total number of records",
						"example":     250,
					},
					"total_pages": map[string]interface{}{
						"type":        "integer",
						"description": "Total number of pages",
						"example":     3,
					},
				},
			},
			"HATEOASLinks": map[string]interface{}{
				"type":        "object",
				"description": "Navigation links for pagination (included when links=true)",
				"properties": map[string]interface{}{
					"self": map[string]interface{}{
						"type":        "string",
						"description": "Current page URL",
					},
					"first": map[string]interface{}{
						"type":        "string",
						"description": "First page URL",
					},
					"prev": map[string]interface{}{
						"type":        "string",
						"description": "Previous page URL (if not on first page)",
					},
					"next": map[string]interface{}{
						"type":        "string",
						"description": "Next page URL (if not on last page)",
					},
					"last": map[string]interface{}{
						"type":        "string",
						"description": "Last page URL",
					},
				},
			},
			"UpdateRequest": map[string]interface{}{
				"type":     "object",
				"required": []string{"where", "set"},
				"properties": map[string]interface{}{
					"where": map[string]interface{}{
						"type":        "array",
						"description": "WHERE conditions for filtering records to update",
						"items": map[string]interface{}{
							"$ref": "#/components/schemas/FilterCondition",
						},
					},
					"set": map[string]interface{}{
						"type":        "object",
						"description": "Column-value pairs to update",
						"additionalProperties": map[string]interface{}{
							"oneOf": []map[string]interface{}{
								{"type": "string"},
								{"type": "number"},
								{"type": "boolean"},
							},
						},
					},
				},
				"example": map[string]interface{}{
					"where": []map[string]interface{}{
						{"column": "age", "op": "gt", "value": 18},
						{"column": "status", "op": "eq", "value": "pending"},
					},
					"set": map[string]interface{}{
						"status": "adult",
					},
				},
			},
			"FilterCondition": map[string]interface{}{
				"type":     "object",
				"required": []string{"column", "op", "value"},
				"properties": map[string]interface{}{
					"column": map[string]interface{}{
						"type":        "string",
						"description": "Column name",
					},
					"op": map[string]interface{}{
						"type":        "string",
						"description": "Comparison operator",
						"enum":        []string{"eq", "ne", "gt", "gte", "lt", "lte", "like", "in"},
					},
					"value": map[string]interface{}{
						"description": "Value to compare against",
						"oneOf": []map[string]interface{}{
							{"type": "string"},
							{"type": "number"},
							{"type": "boolean"},
							{"type": "array", "items": map[string]interface{}{"type": "string"}},
						},
					},
				},
			},
			"QueryRequest": map[string]interface{}{
				"type":     "object",
				"required": []string{"sql"},
				"properties": map[string]interface{}{
					"sql": map[string]interface{}{
						"type":        "string",
						"description": "SQL query to execute",
						"example":     "SELECT * FROM users WHERE age > ? ORDER BY name",
					},
					"params": map[string]interface{}{
						"type":        "array",
						"description": "Query parameters for parameterized queries",
						"items": map[string]interface{}{
							"oneOf": []map[string]interface{}{
								{"type": "string"},
								{"type": "number"},
								{"type": "boolean"},
							},
						},
						"example": []interface{}{18},
					},
				},
			},
			"QueryResponse": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"columns": map[string]interface{}{
						"type":        "array",
						"description": "Column names",
						"items": map[string]interface{}{
							"type": "string",
						},
						"example": []string{"id", "name", "email", "age"},
					},
					"data": map[string]interface{}{
						"type":        "array",
						"description": "Query results as array of arrays",
						"items": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"oneOf": []map[string]interface{}{
									{"type": "string"},
									{"type": "number"},
									{"type": "boolean"},
								},
							},
						},
					},
					"rows_affected": map[string]interface{}{
						"type":        "integer",
						"description": "Number of rows returned or affected",
						"example":     1,
					},
					"execution_time_ms": map[string]interface{}{
						"type":        "integer",
						"description": "Query execution time in milliseconds",
						"example":     45,
					},
					"request_id": map[string]interface{}{
						"type":        "string",
						"description": "Unique request identifier for tracing",
						"example":     "550e8400-e29b-41d4-a716-446655440000",
					},
				},
			},
			"MacroListResponse": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"macros": map[string]interface{}{
						"type":        "array",
						"description": "List of available table macros",
						"items": map[string]interface{}{
							"$ref": "#/components/schemas/MacroInfo",
						},
					},
				},
			},
			"MacroInfo": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type":        "string",
						"description": "Macro name",
						"example":     "api_search_products",
					},
					"parameters": map[string]interface{}{
						"type":        "array",
						"description": "List of parameter names",
						"items": map[string]interface{}{
							"type": "string",
						},
						"example": []string{"query", "min_price"},
					},
				},
			},
			"ViewListResponse": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"views": map[string]interface{}{
						"type":        "array",
						"description": "List of available views",
						"items": map[string]interface{}{
							"$ref": "#/components/schemas/ViewInfo",
						},
					},
				},
			},
			"ViewInfo": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type":        "string",
						"description": "View name",
						"example":     "api_active_users",
					},
				},
			},
			"TableListResponse": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"tables": map[string]interface{}{
						"type":        "array",
						"description": "List of available tables",
						"items": map[string]interface{}{
							"$ref": "#/components/schemas/TableInfo",
						},
					},
				},
			},
			"TableInfo": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type":        "string",
						"description": "Table name",
						"example":     "users",
					},
				},
			},
			"GroupByResponse": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"group_by": map[string]interface{}{
						"type":        "array",
						"description": "Aggregated results grouped by the specified column",
						"items": map[string]interface{}{
							"$ref": "#/components/schemas/GroupByResult",
						},
					},
					"meta": map[string]interface{}{
						"type":        "object",
						"description": "Present only when show_sql=true was passed on the request.",
						"properties": map[string]interface{}{
							"sql": map[string]interface{}{
								"type":        "string",
								"description": "The literal SQL statement equivalent to this request",
								"example":     "SELECT status, COUNT(*) as count FROM users WHERE status = 'active' GROUP BY status ORDER BY count DESC",
							},
						},
					},
				},
			},
			"GroupByResult": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"key": map[string]interface{}{
						"description": "The unique value of the grouped column",
						"oneOf": []map[string]interface{}{
							{"type": "string"},
							{"type": "number"},
							{"type": "boolean"},
						},
					},
					"key_display_name": map[string]interface{}{
						"type":        "string",
						"description": "Human-readable display name for the key",
					},
					"count": map[string]interface{}{
						"type":        "integer",
						"description": "Number of records with this value",
						"example":     150,
					},
				},
			},
			"CursorResponse": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"data": map[string]interface{}{
						"type":        "array",
						"description": "Array of records",
						"items": map[string]interface{}{
							"type":                 "object",
							"additionalProperties": true,
						},
					},
					"meta": map[string]interface{}{
						"$ref": "#/components/schemas/CursorMeta",
					},
				},
			},
			"CursorMeta": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"count": map[string]interface{}{
						"type":        "integer",
						"description": "Number of records in this response",
						"example":     100,
					},
					"next_cursor": map[string]interface{}{
						"type":        "string",
						"description": "Cursor for fetching the next page. Empty if no more results.",
						"example":     "eyJzIjpbImlkIl0sInYiOlsxMDBdLCJkIjpbImFzYyJdLCJvIjowfQ==",
					},
					"per_page": map[string]interface{}{
						"type":        "integer",
						"description": "Number of records per page",
						"example":     100,
					},
				},
			},
			"StandardColumnsResponse": map[string]interface{}{
				"type":        "object",
				"description": "Standard format for LLMs and analysts discovering table structure",
				"required":    []string{"table", "columns"},
				"properties": map[string]interface{}{
					"table": map[string]interface{}{
						"type":        "string",
						"description": "Table or view name",
						"example":     "works",
					},
					"columns": map[string]interface{}{
						"type":        "array",
						"description": "List of column information",
						"items": map[string]interface{}{
							"$ref": "#/components/schemas/ColumnInfo",
						},
					},
				},
			},
			"TransformColumnsResponse": map[string]interface{}{
				"type":        "object",
				"description": "Transform format for DuckDB json_transform() structure parameter",
				"required":    []string{"table", "columns"},
				"properties": map[string]interface{}{
					"table": map[string]interface{}{
						"type":        "string",
						"description": "Table or view name",
						"example":     "works",
					},
					"columns": map[string]interface{}{
						"type":        "object",
						"description": "Column names mapped to DuckDB type strings",
						"additionalProperties": map[string]interface{}{
							"type": "string",
						},
						"example": map[string]interface{}{
							"work_id":        "BIGINT",
							"title":          "VARCHAR",
							"cited_by_count": "INTEGER",
						},
					},
				},
			},
			"SummarizeColumnsResponse": map[string]interface{}{
				"type":        "object",
				"description": "Summarize format with full statistics from SUMMARIZE",
				"required":    []string{"table", "total_rows", "sample_size", "columns"},
				"properties": map[string]interface{}{
					"table": map[string]interface{}{
						"type":        "string",
						"description": "Table or view name",
						"example":     "works",
					},
					"total_rows": map[string]interface{}{
						"type":        "integer",
						"description": "Total number of rows in the table",
						"example":     476951866,
					},
					"sample_size": map[string]interface{}{
						"type":        "integer",
						"description": "Number of rows sampled for statistics",
						"example":     10000,
					},
					"columns": map[string]interface{}{
						"type":        "array",
						"description": "List of column information with statistics",
						"items": map[string]interface{}{
							"$ref": "#/components/schemas/ColumnInfoWithStats",
						},
					},
				},
			},
			"ColumnInfo": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type":        "string",
						"description": "Column name",
						"example":     "work_id",
					},
					"type": map[string]interface{}{
						"type":        "string",
						"description": "DuckDB data type",
						"example":     "BIGINT",
					},
					"nullable": map[string]interface{}{
						"type":        "boolean",
						"description": "Whether the column allows NULL values",
						"example":     false,
					},
				},
			},
			"ColumnInfoWithStats": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"name": map[string]interface{}{
						"type":        "string",
						"description": "Column name",
						"example":     "work_id",
					},
					"type": map[string]interface{}{
						"type":        "string",
						"description": "DuckDB data type",
						"example":     "BIGINT",
					},
					"nullable": map[string]interface{}{
						"type":        "boolean",
						"description": "Whether the column allows NULL values",
						"example":     false,
					},
					"stats": map[string]interface{}{
						"$ref": "#/components/schemas/ColumnStats",
					},
				},
			},
			"ColumnStats": map[string]interface{}{
				"type":        "object",
				"description": "Column statistics from SUMMARIZE",
				"properties": map[string]interface{}{
					"min": map[string]interface{}{
						"description": "Minimum value in the column",
					},
					"max": map[string]interface{}{
						"description": "Maximum value in the column",
					},
					"approx_unique": map[string]interface{}{
						"type":        "integer",
						"description": "Approximate number of unique values",
						"example":     10000,
					},
					"count_sample": map[string]interface{}{
						"type":        "integer",
						"description": "Number of non-null values in the sample",
						"example":     10000,
					},
					"avg": map[string]interface{}{
						"type":        "number",
						"description": "Average value (numeric columns only)",
						"example":     500000.5,
					},
					"std": map[string]interface{}{
						"type":        "number",
						"description": "Standard deviation (numeric columns only)",
					},
					"q25": map[string]interface{}{
						"description": "25th percentile value",
					},
					"q50": map[string]interface{}{
						"description": "50th percentile (median) value",
					},
					"q75": map[string]interface{}{
						"description": "75th percentile value",
					},
					"null_percentage": map[string]interface{}{
						"type":        "number",
						"description": "Percentage of NULL values (0.0 to 100.0)",
						"example":     0.0,
					},
				},
			},
		},
		"headers": map[string]interface{}{
			"X-Request-ID": map[string]interface{}{
				"description": "Unique request identifier for tracing. If provided in request, will be echoed back. Otherwise, a UUID is generated.",
				"schema": map[string]interface{}{
					"type": "string",
				},
			},
		},
	}
}
