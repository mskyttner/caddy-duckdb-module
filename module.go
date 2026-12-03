package duckdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/caddyconfig/httpcaddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/google/uuid"
	"github.com/tobilg/caddy-duckdb-module/auth"
	"github.com/tobilg/caddy-duckdb-module/database"
	"github.com/tobilg/caddy-duckdb-module/handlers"
	"go.uber.org/zap"
)

func init() {
	caddy.RegisterModule(DuckDB{})
	httpcaddyfile.RegisterHandlerDirective("duckdb", parseCaddyfile)
}

// DuckDB is a Caddy module that provides a REST API for DuckDB operations.
type DuckDB struct {
	// DatabasePath is the path to the main DuckDB database file.
	// If empty, an in-memory database will be used.
	DatabasePath string `json:"database_path,omitempty"`

	// AuthDatabasePath is the path to the internal authentication database.
	// This is required and must be file-based for persistence.
	AuthDatabasePath string `json:"auth_database_path,omitempty"`

	// QueryTimeout is the maximum duration for query execution.
	// Default is 10 seconds.
	QueryTimeout caddy.Duration `json:"query_timeout,omitempty"`

	// MaxRowsPerPage is the default number of rows per page when pagination is used.
	// Default is 100.
	MaxRowsPerPage int `json:"max_rows_per_page,omitempty"`

	// AbsoluteMaxRows is the safety limit - the maximum number of rows that can be returned
	// in a single request, even when pagination is not requested.
	// Set to 0 to disable the limit (not recommended for production).
	// Default is 10000.
	AbsoluteMaxRows int `json:"absolute_max_rows,omitempty"`

	// Threads is the number of threads DuckDB should use.
	// Default is 4.
	Threads int `json:"threads,omitempty"`

	// AccessMode determines the access mode for the main database.
	// Valid values are "read_only" or "read_write" (default).
	AccessMode string `json:"access_mode,omitempty"`

	// MemoryLimit is the maximum memory DuckDB can use (e.g., "4GB", "512MB").
	// If empty, DuckDB defaults to 80% of available RAM.
	MemoryLimit string `json:"memory_limit,omitempty"`

	// EnableObjectCache enables DuckDB's object cache for faster repeated queries.
	// Default is false.
	EnableObjectCache bool `json:"enable_object_cache,omitempty"`

	// TempDirectory is the directory for DuckDB temporary files when spilling to disk.
	// If empty, uses system default.
	TempDirectory string `json:"temp_directory,omitempty"`

	// InitFilePath is the path to a SQL file to execute on database startup.
	// Use this to load extensions, configure settings, or run initialization queries.
	InitFilePath string `json:"init_file,omitempty"`

	// FTSServiceURL is the URL of the FTS sidecar service for full-text search.
	// If empty, the /find endpoint will not be available.
	// Example: "http://fts-sidecar:8701"
	FTSServiceURL string `json:"fts_service_url,omitempty"`

	// GgvisualServiceURL is the URL of the ggvisual sidecar service for rendering
	// ggsql (Grammar-of-Graphics SQL) charts. If empty, the /ggsql endpoint will
	// not be available. Example: "http://ggvisual:8080"
	GgvisualServiceURL string `json:"ggvisual_service_url,omitempty"`

	// TrustedUserHeader is the name of the HTTP header that carries a pre-authenticated
	// identity (e.g. "X-Vouch-User" set by vouch-proxy via forward_auth).
	// When set, requests with this header bypass API key auth and are looked up
	// in the trusted_users table. Both auth modes remain active simultaneously.
	TrustedUserHeader string `json:"trusted_user_header,omitempty"`

	// CORSOrigins is an optional list of allowed CORS origins for browser clients.
	// Use "*" to allow all origins, or list exact origins.
	// Example: ["http://localhost:5522", "https://ui.example.com"]
	CORSOrigins []string `json:"cors_origins,omitempty"`

	// ExportsDir is the filesystem directory where POST /duckdb/export writes result files.
	// If empty, the export endpoint returns 503. The directory is created if it does not exist.
	// Example: "/data/exports"
	ExportsDir string `json:"exports_dir,omitempty"`

	// ExportsURL is the URL prefix under which exported files are served.
	// Should match the file_server route in your Caddyfile.
	// Default: "<route_prefix>/exports"
	ExportsURL string `json:"exports_url,omitempty"`

	// ExportTTLMinutes is the default lifetime of exported files in minutes.
	// Files are removed by a background cleanup goroutine after this duration.
	// Default: 60
	ExportTTLMinutes int `json:"export_ttl_minutes,omitempty"`

	// MaxMCPRows is the maximum number of rows returned by the MCP query tool.
	// Larger result sets are truncated with a note directing the LLM to use the export tool.
	// Default: 500
	MaxMCPRows int `json:"max_mcp_rows,omitempty"`

	// MCPDocsDir is an optional directory of *.md files that are served as
	// additional MCP resources at duckdb://docs/<stem>. Use this to provide
	// deployment-specific documentation (schema guides, domain references,
	// query patterns) without recompiling the binary.
	// Env: DUCKDB_MCP_DOCS_DIR
	MCPDocsDir string `json:"mcp_docs_dir,omitempty"`

	// ImportsDir is the filesystem directory where import_remote stores downloaded files.
	// When set, the import_remote, list_imports, and drop_import MCP tools are available.
	// The directory is created on first use. Ensure adequate disk space.
	// Env: DUCKDB_IMPORTS_DIR
	ImportsDir string `json:"imports_dir,omitempty"`

	// PublicExportsDir is the filesystem directory for auth-free public export files.
	// When set, export(public=true) is available via the MCP tool and the files
	// are downloadable without authentication at PublicExportsURL.
	// Env: DUCKDB_PUBLIC_EXPORTS_DIR
	PublicExportsDir string `json:"public_exports_dir,omitempty"`

	// PublicExportsURL is the base URL under which auth-free public export
	// files are served. Defaults to "<route_prefix>/public-exports" when
	// PublicExportsDir is set. The database_info MCP tool advertises this URL
	// so partner instances know where to fetch exported files.
	// Example: "https://api.example.com/duckdb/public-exports"
	// Env: DUCKDB_PUBLIC_EXPORTS_URL
	PublicExportsURL string `json:"public_exports_url,omitempty"`

	logger            *zap.Logger
	dbMgr             *database.Manager
	authorizer        *auth.Authorizer
	authMw            *auth.Middleware
	crudHandler       *handlers.CRUDHandler
	queryHandler      *handlers.QueryHandler
	openAPIHandler    *handlers.OpenAPIHandler
	macroHandler      *handlers.MacroHandler
	viewHandler       *handlers.ViewHandler
	columnsHandler    *handlers.ColumnsHandler
	ftsHandler        *handlers.FTSHandler
	ggsqlHandler      *handlers.GgsqlHandler
	httpserverHandler *handlers.HTTPServerHandler
	executeHandler    *handlers.ExecuteHandler
	exportHandler     *handlers.ExportHandler
	importHandler     *handlers.ImportHandler
	htmlHandler       *handlers.HTMLHandler
	mcpHandler        *handlers.MCPHandler
	adminHandler      *handlers.AdminHandler
	routePrefix       string // set from DUCKDB_ROUTE_PREFIX env var, defaults to /duckdb
}

// CaddyModule returns the Caddy module information.
func (DuckDB) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "http.handlers.duckdb",
		New: func() caddy.Module { return new(DuckDB) },
	}
}

// Provision sets up the DuckDB module.
func (d *DuckDB) Provision(ctx caddy.Context) error {
	d.logger = ctx.Logger(d)

	// Set route prefix from environment variable, with /duckdb as default
	if envPrefix := os.Getenv("DUCKDB_ROUTE_PREFIX"); envPrefix != "" {
		d.routePrefix = envPrefix
	} else {
		d.routePrefix = "/duckdb"
	}
	// Ensure route prefix starts with /
	if !strings.HasPrefix(d.routePrefix, "/") {
		d.routePrefix = "/" + d.routePrefix
	}
	// Remove trailing slash if present
	d.routePrefix = strings.TrimSuffix(d.routePrefix, "/")

	if d.QueryTimeout == 0 {
		d.QueryTimeout = caddy.Duration(10_000_000_000) // 10 seconds in nanoseconds
	}
	if d.MaxRowsPerPage == 0 {
		d.MaxRowsPerPage = 100
	}
	if d.AbsoluteMaxRows == 0 {
		d.AbsoluteMaxRows = 10000
	}
	if d.Threads == 0 {
		d.Threads = 4
	}
	if d.AccessMode == "" {
		d.AccessMode = "read_write"
	}

	// Set optional settings from environment variables if not configured
	if d.InitFilePath == "" {
		if envInitFile := os.Getenv("DUCKDB_INIT_FILE"); envInitFile != "" {
			d.InitFilePath = envInitFile
		}
	}
	if d.MemoryLimit == "" {
		if envMemLimit := os.Getenv("DUCKDB_MEMORY_LIMIT"); envMemLimit != "" {
			d.MemoryLimit = envMemLimit
		}
	}
	if d.TempDirectory == "" {
		if envTempDir := os.Getenv("DUCKDB_TEMP_DIRECTORY"); envTempDir != "" {
			d.TempDirectory = envTempDir
		}
	}
	if len(d.CORSOrigins) == 0 {
		if envCORS := os.Getenv("DUCKDB_CORS_ORIGINS"); envCORS != "" {
			d.CORSOrigins = strings.Fields(envCORS)
		}
	}

	// Validate AuthDatabasePath
	if d.AuthDatabasePath == "" {
		return fmt.Errorf("auth_database_path is required")
	}

	// Initialize database manager
	var err error
	d.dbMgr, err = database.NewManager(database.Config{
		MainDBPath:        d.DatabasePath,
		AuthDBPath:        d.AuthDatabasePath,
		Threads:           d.Threads,
		AccessMode:        d.AccessMode,
		MemoryLimit:       d.MemoryLimit,
		EnableObjectCache: d.EnableObjectCache,
		TempDirectory:     d.TempDirectory,
		InitFilePath:      d.InitFilePath,
		QueryTimeout:      time.Duration(d.QueryTimeout),
		Logger:            d.logger,
	})
	if err != nil {
		return fmt.Errorf("failed to initialize database manager: %v", err)
	}

	// Initialize authorizer
	d.authorizer = auth.NewAuthorizer(d.dbMgr.AuthDB())
	d.authMw = auth.NewMiddleware(d.authorizer)

	// Initialize handlers
	d.crudHandler = handlers.NewCRUDHandler(d.dbMgr, d.authorizer, d.MaxRowsPerPage, d.AbsoluteMaxRows, d.logger)
	d.queryHandler = handlers.NewQueryHandler(d.dbMgr, d.authorizer, d.logger)
	d.openAPIHandler = handlers.NewOpenAPIHandler()
	d.macroHandler = handlers.NewMacroHandler(d.dbMgr, d.authorizer, d.MaxRowsPerPage, d.AbsoluteMaxRows, d.logger)
	d.viewHandler = handlers.NewViewHandler(d.dbMgr, d.authorizer, d.MaxRowsPerPage, d.AbsoluteMaxRows, d.logger)
	d.columnsHandler = handlers.NewColumnsHandler(d.dbMgr, d.authorizer, d.logger)
	d.httpserverHandler = handlers.NewHTTPServerHandler(d.dbMgr, d.authorizer, d.logger)
	d.executeHandler = handlers.NewExecuteHandler(d.dbMgr, d.authorizer, d.logger)
	d.adminHandler = handlers.NewAdminHandler(d.dbMgr, d.authorizer, d.logger)
	d.htmlHandler = handlers.NewHTMLHandler(d.dbMgr, d.authorizer, d.logger)

	// Initialize export handler (env var fallbacks for optional settings)
	if d.ExportsDir == "" {
		if envExportsDir := os.Getenv("DUCKDB_EXPORTS_DIR"); envExportsDir != "" {
			d.ExportsDir = envExportsDir
		}
	}
	exportsURL := d.ExportsURL
	if exportsURL == "" {
		if envExportsURL := os.Getenv("DUCKDB_EXPORTS_URL"); envExportsURL != "" {
			exportsURL = envExportsURL
		} else {
			exportsURL = d.routePrefix + "/exports"
		}
	}
	if d.ExportTTLMinutes == 0 {
		if envTTL := os.Getenv("DUCKDB_EXPORT_TTL_MINUTES"); envTTL != "" {
			if ttl, err := strconv.Atoi(envTTL); err == nil {
				d.ExportTTLMinutes = ttl
			}
		}
	}
	exportTTL := time.Duration(d.ExportTTLMinutes) * time.Minute
	if exportTTL == 0 {
		exportTTL = time.Hour
	}
	if d.MaxMCPRows == 0 {
		if envMaxRows := os.Getenv("DUCKDB_MAX_MCP_ROWS"); envMaxRows != "" {
			if rows, err := strconv.Atoi(envMaxRows); err == nil {
				d.MaxMCPRows = rows
			}
		}
	}
	if d.MCPDocsDir == "" {
		d.MCPDocsDir = os.Getenv("DUCKDB_MCP_DOCS_DIR")
	}
	// Public exports: only enabled when PublicExportsDir is configured.
	if d.PublicExportsDir == "" {
		d.PublicExportsDir = os.Getenv("DUCKDB_PUBLIC_EXPORTS_DIR")
	}
	// pubExportsURL is only computed (non-empty) when the feature is active.
	// An empty value suppresses export_base_url from database_info output.
	var pubExportsURL string
	if d.PublicExportsDir != "" {
		pubExportsURL = d.PublicExportsURL
		if pubExportsURL == "" {
			if envPubURL := os.Getenv("DUCKDB_PUBLIC_EXPORTS_URL"); envPubURL != "" {
				pubExportsURL = envPubURL
			} else {
				pubExportsURL = d.routePrefix + "/public-exports"
			}
		}
		d.PublicExportsURL = pubExportsURL // store resolved value
	}
	d.exportHandler = handlers.NewExportHandler(d.dbMgr, d.authorizer, d.logger, d.ExportsDir, exportsURL, d.PublicExportsDir, pubExportsURL, exportTTL)
	if d.ExportsDir != "" {
		d.exportHandler.StartCleanup(ctx, 10*time.Minute)
		d.logger.Info("Export handler initialized",
			zap.String("exports_dir", d.ExportsDir),
			zap.String("exports_url", exportsURL),
			zap.Duration("export_ttl", exportTTL),
		)
	}

	// Initialize import handler (for import_remote / list_imports / drop_import MCP tools).
	if d.ImportsDir == "" {
		d.ImportsDir = os.Getenv("DUCKDB_IMPORTS_DIR")
	}
	d.importHandler = handlers.NewImportHandler(d.dbMgr, d.logger, d.ImportsDir, exportTTL)
	if d.ImportsDir != "" {
		d.importHandler.StartCleanup(ctx, 5*time.Minute)
		d.logger.Info("Import handler initialized", zap.String("imports_dir", d.ImportsDir))
	}

	// Reload init_file on SIGHUP, without restarting -- see plans/reload-without-restart.md.
	// Caddy's own process-wide signal handler also listens for SIGHUP (as a documented
	// no-op), and Go delivers a signal to every registered channel, so this doesn't
	// conflict with it. Also reachable via POST /duckdb/admin/reload-init for automation
	// that can't send signals.
	if d.InitFilePath != "" {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGHUP)
		go func() {
			defer signal.Stop(sigChan)
			for {
				select {
				case <-ctx.Done():
					return
				case <-sigChan:
					statements, err := d.dbMgr.ReloadInitFile()
					if err != nil {
						d.logger.Error("Failed to reload init file on SIGHUP", zap.Error(err))
						continue
					}
					d.logger.Info("Reloaded init file on SIGHUP", zap.Int("statements_executed", statements))
				}
			}
		}()
		d.logger.Info("SIGHUP reload handler registered", zap.String("init_file", d.InitFilePath))
	}

	// Initialize FTS handler if service URL is configured
	if d.FTSServiceURL == "" {
		if envFTSURL := os.Getenv("DUCKDB_FTS_SERVICE_URL"); envFTSURL != "" {
			d.FTSServiceURL = envFTSURL
		}
	}
	if d.FTSServiceURL != "" {
		d.ftsHandler = handlers.NewFTSHandler(d.FTSServiceURL, d.authorizer, d.logger)
		d.logger.Info("FTS handler initialized", zap.String("service_url", d.FTSServiceURL))
	}

	// Initialize ggsql handler if the ggvisual sidecar service URL is configured.
	// Must happen before NewMCPHandler, which registers the ggsql_chart tool against it.
	if d.GgvisualServiceURL == "" {
		if envGgvisualURL := os.Getenv("DUCKDB_GGVISUAL_SERVICE_URL"); envGgvisualURL != "" {
			d.GgvisualServiceURL = envGgvisualURL
		}
	}
	if d.GgvisualServiceURL != "" {
		d.ggsqlHandler = handlers.NewGgsqlHandler(d.dbMgr, d.authorizer, d.GgvisualServiceURL, d.AbsoluteMaxRows, d.logger)
		d.logger.Info("ggsql handler initialized", zap.String("service_url", d.GgvisualServiceURL))
	}

	// Initialize MCP handler
	d.mcpHandler = handlers.NewMCPHandler(d.dbMgr, d.authorizer, d.exportHandler, d.importHandler, d.ggsqlHandler, d.logger, d.MaxMCPRows, d.MCPDocsDir, d.PublicExportsURL)

	d.logger.Info("DuckDB module provisioned",
		zap.String("route_prefix", d.routePrefix),
		zap.String("main_db", d.DatabasePath),
		zap.String("auth_db", d.AuthDatabasePath),
		zap.Duration("query_timeout", time.Duration(d.QueryTimeout)),
		zap.Int("max_rows_per_page", d.MaxRowsPerPage),
		zap.Int("absolute_max_rows", d.AbsoluteMaxRows),
		zap.Int("threads", d.Threads),
		zap.String("access_mode", d.AccessMode),
		zap.String("memory_limit", d.MemoryLimit),
		zap.Bool("enable_object_cache", d.EnableObjectCache),
		zap.String("temp_directory", d.TempDirectory),
		zap.String("init_file", d.InitFilePath),
		zap.String("fts_service_url", d.FTSServiceURL),
	)

	return nil
}

// Validate ensures the module configuration is valid.
func (d *DuckDB) Validate() error {
	if d.AccessMode != "read_only" && d.AccessMode != "read_write" {
		return fmt.Errorf("invalid access_mode: %s (must be 'read_only' or 'read_write')", d.AccessMode)
	}
	if d.MaxRowsPerPage <= 0 {
		return fmt.Errorf("max_rows_per_page must be greater than 0")
	}
	if d.AbsoluteMaxRows < 0 {
		return fmt.Errorf("absolute_max_rows must be >= 0 (0 disables the limit)")
	}
	if d.Threads <= 0 {
		return fmt.Errorf("threads must be greater than 0")
	}
	return nil
}

// ServeHTTP implements the caddyhttp.MiddlewareHandler interface.
func (d *DuckDB) ServeHTTP(w http.ResponseWriter, r *http.Request, next caddyhttp.Handler) error {
	// Check if this is a DuckDB endpoint
	if !strings.HasPrefix(r.URL.Path, d.routePrefix) {
		return next.ServeHTTP(w, r)
	}

	// Extract or generate request ID for tracing
	requestID := r.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = uuid.New().String()
	}
	// Add request ID to context and response header
	ctx := auth.SetRequestID(r.Context(), requestID)
	r = r.WithContext(ctx)
	w.Header().Set("X-Request-ID", requestID)

	// CORS: inject headers on all responses; handle OPTIONS preflight before auth
	if len(d.CORSOrigins) > 0 {
		origin := r.Header.Get("Origin")
		if d.corsAllowed(origin) {
			allowOrigin := origin
			if allowOrigin == "" {
				allowOrigin = "*"
			}
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, HEAD, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers",
				"X-API-Key, Authorization, Content-Type, Accept, format, "+
					"X-ClickHouse-Format, X-Request-ID")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")
			w.Header().Set("Access-Control-Max-Age", "86400")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return nil // OPTIONS handled before auth — no key needed for preflight
		}
	}

	// Health check endpoint (no authentication required)
	if r.URL.Path == d.routePrefix+"/health" {
		d.serveHealth(w, r)
		return nil
	}

	// OpenAPI specification endpoint (no authentication required)
	if r.URL.Path == d.routePrefix+"/openapi.json" {
		d.openAPIHandler.ServeHTTP(w, r)
		return nil
	}

	// Export file downloads (no authentication required).
	// The UUID filename acts as a capability token; only files created by this
	// server instance are served (gated by the in-memory expiry map).
	if strings.HasPrefix(r.URL.Path, d.routePrefix+"/exports/") {
		d.exportHandler.ServeDownload(w, r, d.routePrefix+"/exports")
		return nil
	}

	// Public export file downloads (no authentication required).
	// Files are placed here by export(public=true) via the MCP tool.
	// The UUID filename is the capability token; only tracked files are served.
	if strings.HasPrefix(r.URL.Path, d.routePrefix+"/public-exports/") {
		d.exportHandler.ServePublicDownload(w, r, d.routePrefix+"/public-exports")
		return nil
	}

	// Authenticate all other requests.
	// Two modes operate simultaneously:
	//  1. Trusted user header (vouch-proxy / forward_auth integration) — checked first
	//  2. API key (X-API-Key header, api_key query param, or Basic auth)
	authenticated := false

	// --- Trusted user header auth ---
	if d.TrustedUserHeader != "" {
		if username := r.Header.Get(d.TrustedUserHeader); username != "" {
			roleName, err := d.authorizer.GetRoleForTrustedUser(username)
			if err == nil {
				syntheticKey := &auth.APIKey{
					Key:      username,
					RoleName: roleName,
					IsActive: true,
				}
				r = r.WithContext(auth.SetContextValues(r.Context(), syntheticKey, roleName))
				authenticated = true
			}
			// If err != nil: unknown/inactive user — fall through to API key auth
		}
	}

	// --- API key auth ---
	if !authenticated {
		apiKey := r.Header.Get("X-API-Key")
		if apiKey == "" {
			apiKey = r.URL.Query().Get("api_key")
		}
		if apiKey == "" {
			// Check for Basic auth - username must be "apikey", password is the API key
			if username, password, ok := r.BasicAuth(); ok && username == "apikey" {
				apiKey = password
			}
		}
		if apiKey != "" {
			key, err := d.authorizer.AuthenticateAPIKey(apiKey)
			if err == nil && key != nil {
				r = r.WithContext(auth.SetContextValues(r.Context(), key, key.RoleName))
				authenticated = true
			}
		}
	}

	// --- Public HTML fallback ---
	// /html/{table}/{id} tolerates missing credentials: an unauthenticated
	// request is treated as the reserved "public" role rather than rejected
	// outright. HTMLHandler's own per-table CheckPermission(role, table,
	// OperationRead) call still gates access -- "public" only reads tables
	// an admin explicitly granted it can_read on. See handlers/html.go and
	// plans/integrate-caddy-html-duckdb.md.
	if !authenticated && strings.HasPrefix(r.URL.Path, d.routePrefix+"/html/") {
		syntheticKey := &auth.APIKey{Key: "", RoleName: "public", IsActive: true}
		r = r.WithContext(auth.SetContextValues(r.Context(), syntheticKey, "public"))
		authenticated = true
	}

	if !authenticated {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"Unauthorized","message":"Missing API key: use X-API-Key header, api_key query parameter, or Basic auth with username 'apikey'","code":401}`))
		return nil
	}

	// Route based on path

	// httpserver-compatible root endpoint: raw SQL POST to /duckdb/
	if r.URL.Path == d.routePrefix || r.URL.Path == d.routePrefix+"/" {
		d.httpserverHandler.ServeHTTP(w, r)
		return nil
	}

	if strings.HasPrefix(r.URL.Path, d.routePrefix+"/find") {
		// Full-text search endpoint (requires FTS sidecar)
		if d.ftsHandler == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"error":"Service Unavailable","message":"FTS service not configured. Set fts_service_url in Caddyfile or DUCKDB_FTS_SERVICE_URL environment variable.","code":503}`))
			return nil
		}
		d.ftsHandler.ServeHTTP(w, r)
		return nil
	} else if strings.HasPrefix(r.URL.Path, d.routePrefix+"/ggsql") {
		// ggsql chart rendering endpoint (requires ggvisual sidecar)
		if d.ggsqlHandler == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`{"error":"Service Unavailable","message":"ggvisual service not configured. Set ggvisual_service_url in Caddyfile or DUCKDB_GGVISUAL_SERVICE_URL environment variable.","code":503}`))
			return nil
		}
		d.ggsqlHandler.ServeHTTP(w, r)
		return nil
	} else if strings.HasPrefix(r.URL.Path, d.routePrefix+"/query") {
		// Raw SQL query endpoint
		d.queryHandler.ServeHTTP(w, r)
		return nil
	} else if strings.HasPrefix(r.URL.Path, d.routePrefix+"/macro") {
		// Macro execution endpoint
		d.macroHandler.ServeHTTP(w, r)
		return nil
	} else if strings.HasPrefix(r.URL.Path, d.routePrefix+"/view/") {
		// Check for /columns suffix BEFORE routing to view handler
		if strings.HasSuffix(r.URL.Path, "/columns") {
			d.columnsHandler.ServeHTTP(w, r)
			return nil
		}
		// View query endpoint
		d.viewHandler.ServeHTTP(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/api" || strings.HasPrefix(r.URL.Path, d.routePrefix+"/api/") {
		// Check for /columns suffix BEFORE routing to CRUD handler
		if strings.HasSuffix(r.URL.Path, "/columns") {
			d.columnsHandler.ServeHTTP(w, r)
			return nil
		}
		// CRUD operations endpoint
		d.crudHandler.ServeHTTP(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/execute" {
		// Raw SQL write endpoint (requires execute permission)
		d.executeHandler.ServeHTTP(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/reload-init" {
		// Reload init_file without restarting (requires execute permission)
		d.adminHandler.ServeReloadInit(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/keys" {
		// Create (POST) or list (GET) API keys, live, no restart
		if r.Method == http.MethodGet {
			d.adminHandler.ServeListKeys(w, r)
		} else {
			d.adminHandler.ServeCreateKey(w, r)
		}
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/keys/revoke" {
		d.adminHandler.ServeRevokeKey(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/roles" {
		// Create (POST) or list (GET) roles, live, no restart
		if r.Method == http.MethodGet {
			d.adminHandler.ServeListRoles(w, r)
		} else {
			d.adminHandler.ServeCreateRole(w, r)
		}
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/roles/delete" {
		d.adminHandler.ServeDeleteRole(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/permissions" {
		// Create (POST) or list (GET) permissions, live, no restart
		if r.Method == http.MethodGet {
			d.adminHandler.ServeListPermissions(w, r)
		} else {
			d.adminHandler.ServeCreatePermission(w, r)
		}
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/permissions/update" {
		d.adminHandler.ServeUpdatePermission(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/admin/permissions/delete" {
		d.adminHandler.ServeDeletePermission(w, r)
		return nil
	} else if r.URL.Path == d.routePrefix+"/export" {
		// Export query results to file (returns URL, not row data)
		d.exportHandler.ServeHTTP(w, r)
		return nil
	} else if strings.HasPrefix(r.URL.Path, d.routePrefix+"/exports/") {
		// Download a previously exported file
		d.exportHandler.ServeDownload(w, r, d.routePrefix+"/exports")
		return nil
	} else if strings.HasPrefix(r.URL.Path, d.routePrefix+"/html/") {
		// Serve a single table row's rendered HTML column (or a dynamic
		// "{table}_html" macro, if one exists) as a browser-facing document
		d.htmlHandler.ServeHTTP(w, r, d.routePrefix+"/html")
		return nil
	} else if strings.HasPrefix(r.URL.Path, d.routePrefix+"/mcp") {
		// MCP streamable-HTTP endpoint for LLM clients
		d.mcpHandler.ServeHTTP(w, r)
		return nil
	}

	// Unknown endpoint
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(`{"error":"Not Found","message":"Unknown DuckDB endpoint","code":404}`))
	return nil
}

// Cleanup performs cleanup when the module is unloaded.
func (d *DuckDB) Cleanup() error {
	if d.dbMgr != nil {
		return d.dbMgr.Close()
	}
	return nil
}

// healthCheckResult is one component's result in the /health response.
type healthCheckResult struct {
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms,omitempty"`
	Error     string `json:"error,omitempty"`
}

// healthPoolStats mirrors database/sql.DBStats' most operationally useful fields.
type healthPoolStats struct {
	OpenConnections int `json:"open_connections"`
	InUse           int `json:"in_use"`
	Idle            int `json:"idle"`
}

// healthResponse is the POST /health response body.
type healthResponse struct {
	Status string                        `json:"status"`
	Checks map[string]*healthCheckResult `json:"checks"`
	Pool   *healthPoolStats              `json:"pool,omitempty"`
}

// timedCheck runs check and reports it as "ok" or "error" with latency,
// shared by every component below.
func timedCheck(check func() error) *healthCheckResult {
	start := time.Now()
	err := check()
	result := &healthCheckResult{LatencyMs: time.Since(start).Milliseconds()}
	if err != nil {
		result.Status = "error"
		result.Error = err.Error()
		return result
	}
	result.Status = "ok"
	return result
}

// serveHealth reports this server's own health plus every optional subsystem
// that's actually configured (main/auth database connectivity, the FTS and
// ggvisual sidecars if their service URLs are set) -- replacing the previous
// static {"status":"ok"} response, which never actually checked anything.
// No authentication required, matching the previous behavior.
func (d *DuckDB) serveHealth(w http.ResponseWriter, r *http.Request) {
	response := healthResponse{Status: "healthy", Checks: make(map[string]*healthCheckResult)}
	allHealthy := true

	record := func(name string, result *healthCheckResult) {
		response.Checks[name] = result
		if result.Status != "ok" {
			allHealthy = false
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	record("main_database", timedCheck(func() error {
		return d.dbMgr.MainDB().PingContext(ctx)
	}))
	record("auth_database", timedCheck(func() error {
		return d.dbMgr.AuthDB().PingContext(ctx)
	}))
	if d.ftsHandler != nil {
		record("fts_sidecar", timedCheck(func() error {
			ok, err := d.ftsHandler.CheckHealth()
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("sidecar reported unhealthy")
			}
			return nil
		}))
	}
	if d.ggsqlHandler != nil {
		record("ggvisual_sidecar", timedCheck(func() error {
			ok, err := d.ggsqlHandler.CheckHealth()
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("sidecar reported unhealthy")
			}
			return nil
		}))
	}

	if !allHealthy {
		response.Status = "unhealthy"
	}

	stats := d.dbMgr.MainDB().Stats()
	response.Pool = &healthPoolStats{
		OpenConnections: stats.OpenConnections,
		InUse:           stats.InUse,
		Idle:            stats.Idle,
	}

	statusCode := http.StatusOK
	if !allHealthy {
		statusCode = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(response)
}

// UnmarshalCaddyfile implements caddyfile.Unmarshaler.
func (d *DuckDB) UnmarshalCaddyfile(dispenser *caddyfile.Dispenser) error {
	for dispenser.Next() {
		for dispenser.NextBlock(0) {
			switch dispenser.Val() {
			case "database_path":
				if !dispenser.Args(&d.DatabasePath) {
					return dispenser.ArgErr()
				}
			case "auth_database_path":
				if !dispenser.Args(&d.AuthDatabasePath) {
					return dispenser.ArgErr()
				}
			case "query_timeout":
				var timeout string
				if !dispenser.Args(&timeout) {
					return dispenser.ArgErr()
				}
				duration, err := caddy.ParseDuration(timeout)
				if err != nil {
					return dispenser.Errf("invalid query_timeout: %v", err)
				}
				d.QueryTimeout = caddy.Duration(duration)
			case "max_rows_per_page":
				var maxRowsStr string
				if !dispenser.Args(&maxRowsStr) {
					return dispenser.ArgErr()
				}
				maxRows, err := strconv.Atoi(maxRowsStr)
				if err != nil {
					return dispenser.Errf("invalid max_rows_per_page: %v", err)
				}
				d.MaxRowsPerPage = maxRows
			case "absolute_max_rows":
				var absMaxRowsStr string
				if !dispenser.Args(&absMaxRowsStr) {
					return dispenser.ArgErr()
				}
				absMaxRows, err := strconv.Atoi(absMaxRowsStr)
				if err != nil {
					return dispenser.Errf("invalid absolute_max_rows: %v", err)
				}
				d.AbsoluteMaxRows = absMaxRows
			case "threads":
				var threadsStr string
				if !dispenser.Args(&threadsStr) {
					return dispenser.ArgErr()
				}
				threads, err := strconv.Atoi(threadsStr)
				if err != nil {
					return dispenser.Errf("invalid threads: %v", err)
				}
				d.Threads = threads
			case "access_mode":
				if !dispenser.Args(&d.AccessMode) {
					return dispenser.ArgErr()
				}
			case "memory_limit":
				if !dispenser.Args(&d.MemoryLimit) {
					return dispenser.ArgErr()
				}
			case "enable_object_cache":
				var enableStr string
				if !dispenser.Args(&enableStr) {
					return dispenser.ArgErr()
				}
				enableStr = strings.ToLower(enableStr)
				d.EnableObjectCache = enableStr == "true" || enableStr == "yes" || enableStr == "1"
			case "temp_directory":
				if !dispenser.Args(&d.TempDirectory) {
					return dispenser.ArgErr()
				}
			case "init_file":
				if !dispenser.Args(&d.InitFilePath) {
					return dispenser.ArgErr()
				}
			case "fts_service_url":
				if !dispenser.Args(&d.FTSServiceURL) {
					return dispenser.ArgErr()
				}
			case "ggvisual_service_url":
				if !dispenser.Args(&d.GgvisualServiceURL) {
					return dispenser.ArgErr()
				}
			case "trusted_user_header":
				if !dispenser.Args(&d.TrustedUserHeader) {
					return dispenser.ArgErr()
				}
			case "cors_origins":
				d.CORSOrigins = dispenser.RemainingArgs()
				if len(d.CORSOrigins) == 0 {
					return dispenser.ArgErr()
				}
			case "exports_dir":
				if !dispenser.Args(&d.ExportsDir) {
					return dispenser.ArgErr()
				}
			case "exports_url":
				if !dispenser.Args(&d.ExportsURL) {
					return dispenser.ArgErr()
				}
			case "export_ttl_minutes":
				var ttlStr string
				if !dispenser.Args(&ttlStr) {
					return dispenser.ArgErr()
				}
				ttl, err := strconv.Atoi(ttlStr)
				if err != nil {
					return dispenser.Errf("invalid export_ttl_minutes: %v", err)
				}
				d.ExportTTLMinutes = ttl
			case "max_mcp_rows":
				var rowsStr string
				if !dispenser.Args(&rowsStr) {
					return dispenser.ArgErr()
				}
				rows, err := strconv.Atoi(rowsStr)
				if err != nil {
					return dispenser.Errf("invalid max_mcp_rows: %v", err)
				}
				d.MaxMCPRows = rows
			case "mcp_docs_dir":
				if !dispenser.Args(&d.MCPDocsDir) {
					return dispenser.ArgErr()
				}
			default:
				return dispenser.Errf("unknown subdirective: %s", dispenser.Val())
			}
		}
	}
	return nil
}

// parseCaddyfile unmarshals tokens from h into a new Middleware.
func parseCaddyfile(h httpcaddyfile.Helper) (caddyhttp.MiddlewareHandler, error) {
	var d DuckDB
	err := d.UnmarshalCaddyfile(h.Dispenser)
	return &d, err
}

// corsAllowed reports whether the given origin is permitted by the configured CORS policy.
func (d *DuckDB) corsAllowed(origin string) bool {
	for _, o := range d.CORSOrigins {
		if o == "*" || o == origin {
			return true
		}
	}
	return false
}

// Interface guards
var (
	_ caddy.Module                = (*DuckDB)(nil)
	_ caddy.Provisioner           = (*DuckDB)(nil)
	_ caddy.Validator             = (*DuckDB)(nil)
	_ caddy.CleanerUpper          = (*DuckDB)(nil)
	_ caddyhttp.MiddlewareHandler = (*DuckDB)(nil)
	_ caddyfile.Unmarshaler       = (*DuckDB)(nil)
)
