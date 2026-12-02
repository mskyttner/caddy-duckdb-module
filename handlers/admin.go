package handlers

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/tobilg/caddy-duckdb-module/auth"
	"github.com/tobilg/caddy-duckdb-module/database"
	"go.uber.org/zap"
)

// AdminHandler handles operational actions that change this server's live
// configuration without a restart: reloading init_file, and managing API
// keys/roles/permissions directly through the already-open auth database
// connection. Reuses the existing can_execute permission -- these actions
// are at least as sensitive as arbitrary write SQL, and this keeps the auth
// schema unchanged rather than adding a dedicated permission column.
// The RBAC endpoints are what let auth.db changes take effect without a
// restart: writes go through this server's own connection (auth.Authorizer
// already invalidates its caches on every write), not the separate auth-db
// CLI, which still exists for offline/bootstrap use only. See
// plans/reload-without-restart.md for why that plan's "reopen the DB
// handle after an external file swap" approach is unnecessary once writes
// happen in-process instead.
type AdminHandler struct {
	dbMgr      *database.Manager
	authorizer *auth.Authorizer
	logger     *zap.Logger
}

// NewAdminHandler creates a new admin handler.
func NewAdminHandler(dbMgr *database.Manager, authorizer *auth.Authorizer, logger *zap.Logger) *AdminHandler {
	return &AdminHandler{
		dbMgr:      dbMgr,
		authorizer: authorizer,
		logger:     logger,
	}
}

// rbacAdminTable is a reserved table_name sentinel (never a real table) used
// to gate RBAC administration separately from can_execute on '*' (raw SQL).
// Mirrors Hardcharger's split between object-level privileges and system
// privileges (CREATE USER/ROLE, etc.) -- see docs.hardcharger.gizmodata.com/
// guides/access-control: a role with full query/execute rights on data does
// not thereby gain the ability to manage keys, roles, or permissions.
const rbacAdminTable = "__rbac_admin__"

// checkAdminPermission verifies the caller's role has can_execute on
// rbacAdminTable, via an exact match (CheckExactPermission) rather than
// CheckPermission's normal '*' wildcard fallback -- a role granted
// can_execute on '*' for raw SQL must not thereby pass this check. On
// failure it writes the error response itself and returns ok=false.
func (h *AdminHandler) checkAdminPermission(w http.ResponseWriter, r *http.Request) (role, requestID string, ok bool) {
	requestID = auth.GetRequestIDFromContext(r.Context())
	role = auth.GetRoleFromContext(r.Context())

	allowed, err := h.authorizer.CheckExactPermission(role, rbacAdminTable, auth.OperationExecute)
	if err != nil {
		h.logger.Error("Failed to check execute permission", zap.Error(err), zap.String("request_id", requestID))
		h.sendError(w, "Failed to check permission", http.StatusInternalServerError)
		return role, requestID, false
	}
	if !allowed {
		h.sendError(w, "Forbidden: role does not have RBAC admin permission (run: auth-db permission add -r <role> -t '"+rbacAdminTable+"' -o e)", http.StatusForbidden)
		return role, requestID, false
	}
	return role, requestID, true
}

// ServeReloadInit handles POST /duckdb/admin/reload-init: re-runs the
// configured init_file against the live connection pool.
func (h *AdminHandler) ServeReloadInit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}

	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	statements, err := h.dbMgr.ReloadInitFile()
	if err != nil {
		h.logger.Error("Failed to reload init file", zap.Error(err), zap.String("request_id", requestID))
		h.sendError(w, "Reload failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.logger.Info("Init file reloaded",
		zap.Int("statements_executed", statements),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"statements_executed": statements,
	})
}

// generateAPIKey creates a new random API key -- same recipe as
// generateRandomKey() in tools/auth-db-src/main.go.
func generateAPIKey() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// maskAPIKey shortens a key for display, matching the CLI's `auth-db key
// list` default (without --show-keys).
func maskAPIKey(key string) string {
	if len(key) > 8 {
		return key[:8] + "..."
	}
	return key
}

type createKeyRequest struct {
	RoleName  string  `json:"role_name"`
	Note      string  `json:"note,omitempty"`
	ExpiresAt *string `json:"expires_at,omitempty"` // RFC3339
}

// ServeCreateKey handles POST /duckdb/admin/keys: creates a new API key.
// The raw key is returned once, in this response, and never logged.
func (h *AdminHandler) ServeCreateKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}
	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	var req createKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.RoleName == "" {
		h.sendError(w, "role_name is required", http.StatusBadRequest)
		return
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			h.sendError(w, "expires_at must be RFC3339: "+err.Error(), http.StatusBadRequest)
			return
		}
		expiresAt = &t
	}

	key, err := generateAPIKey()
	if err != nil {
		h.logger.Error("Failed to generate API key", zap.Error(err), zap.String("request_id", requestID))
		h.sendError(w, "Failed to generate API key", http.StatusInternalServerError)
		return
	}

	if err := h.authorizer.CreateAPIKeyWithNote(key, req.RoleName, req.Note, expiresAt); err != nil {
		h.sendError(w, "Failed to create API key: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.logger.Info("API key created",
		zap.String("target_role", req.RoleName),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"key":        key,
		"role_name":  req.RoleName,
		"note":       req.Note,
		"expires_at": req.ExpiresAt,
	})
}

type revokeKeyRequest struct {
	Key string `json:"key"`
}

// ServeRevokeKey handles POST /duckdb/admin/keys/revoke.
func (h *AdminHandler) ServeRevokeKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}
	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	var req revokeKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.Key == "" {
		h.sendError(w, "key is required", http.StatusBadRequest)
		return
	}

	if err := h.authorizer.RevokeAPIKey(req.Key); err != nil {
		h.sendError(w, "Failed to revoke API key: "+err.Error(), http.StatusNotFound)
		return
	}

	h.logger.Info("API key revoked",
		zap.String("target_key", maskAPIKey(req.Key)),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"revoked": true})
}

// ServeListKeys handles GET /duckdb/admin/keys. Keys are always masked --
// the raw value is only ever returned once, at creation.
func (h *AdminHandler) ServeListKeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendError(w, "Method not allowed. Use GET.", http.StatusMethodNotAllowed)
		return
	}
	if _, _, ok := h.checkAdminPermission(w, r); !ok {
		return
	}

	keys, err := h.authorizer.ListAPIKeys()
	if err != nil {
		h.sendError(w, "Failed to list API keys: "+err.Error(), http.StatusInternalServerError)
		return
	}

	type keyView struct {
		Key       string     `json:"key"`
		RoleName  string     `json:"role_name"`
		Note      string     `json:"note"`
		CreatedAt time.Time  `json:"created_at"`
		ExpiresAt *time.Time `json:"expires_at,omitempty"`
		IsActive  bool       `json:"is_active"`
	}
	views := make([]keyView, 0, len(keys))
	for _, k := range keys {
		views = append(views, keyView{
			Key:       maskAPIKey(k.Key),
			RoleName:  k.RoleName,
			Note:      k.Note,
			CreatedAt: k.CreatedAt,
			ExpiresAt: k.ExpiresAt,
			IsActive:  k.IsActive,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"keys": views})
}

type roleRequest struct {
	RoleName    string `json:"role_name"`
	Description string `json:"description,omitempty"`
}

// ServeCreateRole handles POST /duckdb/admin/roles.
func (h *AdminHandler) ServeCreateRole(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}
	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	var req roleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.RoleName == "" {
		h.sendError(w, "role_name is required", http.StatusBadRequest)
		return
	}

	if err := h.authorizer.CreateRole(req.RoleName, req.Description); err != nil {
		h.sendError(w, "Failed to create role: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.logger.Info("Role created",
		zap.String("target_role", req.RoleName),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"role_name":   req.RoleName,
		"description": req.Description,
	})
}

// ServeDeleteRole handles POST /duckdb/admin/roles/delete.
func (h *AdminHandler) ServeDeleteRole(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}
	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	var req roleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.RoleName == "" {
		h.sendError(w, "role_name is required", http.StatusBadRequest)
		return
	}

	if err := h.authorizer.DeleteRole(req.RoleName); err != nil {
		h.sendError(w, "Failed to delete role: "+err.Error(), http.StatusNotFound)
		return
	}

	h.logger.Info("Role deleted",
		zap.String("target_role", req.RoleName),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"deleted": true})
}

// ServeListRoles handles GET /duckdb/admin/roles.
func (h *AdminHandler) ServeListRoles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendError(w, "Method not allowed. Use GET.", http.StatusMethodNotAllowed)
		return
	}
	if _, _, ok := h.checkAdminPermission(w, r); !ok {
		return
	}

	roles, err := h.authorizer.ListRoles()
	if err != nil {
		h.sendError(w, "Failed to list roles: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"roles": roles})
}

type permissionRequest struct {
	RoleName   string `json:"role_name"`
	TableName  string `json:"table_name"`
	CanCreate  bool   `json:"can_create"`
	CanRead    bool   `json:"can_read"`
	CanUpdate  bool   `json:"can_update"`
	CanDelete  bool   `json:"can_delete"`
	CanQuery   bool   `json:"can_query"`
	CanExecute bool   `json:"can_execute"`
}

func (req permissionRequest) toPermission() auth.Permission {
	return auth.Permission{
		RoleName:   req.RoleName,
		TableName:  req.TableName,
		CanCreate:  req.CanCreate,
		CanRead:    req.CanRead,
		CanUpdate:  req.CanUpdate,
		CanDelete:  req.CanDelete,
		CanQuery:   req.CanQuery,
		CanExecute: req.CanExecute,
	}
}

// decodePermissionRequest decodes and validates a permissionRequest body.
func (h *AdminHandler) decodePermissionRequest(w http.ResponseWriter, r *http.Request) (permissionRequest, bool) {
	var req permissionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return req, false
	}
	if req.RoleName == "" || req.TableName == "" {
		h.sendError(w, "role_name and table_name are required", http.StatusBadRequest)
		return req, false
	}
	return req, true
}

// ServeCreatePermission handles POST /duckdb/admin/permissions.
func (h *AdminHandler) ServeCreatePermission(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}
	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	req, ok := h.decodePermissionRequest(w, r)
	if !ok {
		return
	}

	if err := h.authorizer.CreatePermission(req.toPermission()); err != nil {
		h.sendError(w, "Failed to create permission: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.logger.Info("Permission created",
		zap.String("target_role", req.RoleName),
		zap.String("table", req.TableName),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(req)
}

// ServeUpdatePermission handles POST /duckdb/admin/permissions/update.
func (h *AdminHandler) ServeUpdatePermission(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}
	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	req, ok := h.decodePermissionRequest(w, r)
	if !ok {
		return
	}

	if err := h.authorizer.UpdatePermission(req.toPermission()); err != nil {
		h.sendError(w, "Failed to update permission: "+err.Error(), http.StatusNotFound)
		return
	}

	h.logger.Info("Permission updated",
		zap.String("target_role", req.RoleName),
		zap.String("table", req.TableName),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(req)
}

type deletePermissionRequest struct {
	RoleName  string `json:"role_name"`
	TableName string `json:"table_name"`
}

// ServeDeletePermission handles POST /duckdb/admin/permissions/delete.
func (h *AdminHandler) ServeDeletePermission(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.sendError(w, "Method not allowed. Use POST.", http.StatusMethodNotAllowed)
		return
	}
	role, requestID, ok := h.checkAdminPermission(w, r)
	if !ok {
		return
	}

	var req deletePermissionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "Invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.RoleName == "" || req.TableName == "" {
		h.sendError(w, "role_name and table_name are required", http.StatusBadRequest)
		return
	}

	if err := h.authorizer.DeletePermission(req.RoleName, req.TableName); err != nil {
		h.sendError(w, "Failed to delete permission: "+err.Error(), http.StatusNotFound)
		return
	}

	h.logger.Info("Permission deleted",
		zap.String("target_role", req.RoleName),
		zap.String("table", req.TableName),
		zap.String("role", role),
		zap.String("request_id", requestID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"deleted": true})
}

// ServeListPermissions handles GET /duckdb/admin/permissions?role_name=....
func (h *AdminHandler) ServeListPermissions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendError(w, "Method not allowed. Use GET.", http.StatusMethodNotAllowed)
		return
	}
	if _, _, ok := h.checkAdminPermission(w, r); !ok {
		return
	}

	roleName := r.URL.Query().Get("role_name")
	if roleName == "" {
		h.sendError(w, "role_name query parameter is required", http.StatusBadRequest)
		return
	}

	permissions, err := h.authorizer.GetPermissions(roleName)
	if err != nil {
		h.sendError(w, "Failed to list permissions: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"permissions": permissions})
}

func (h *AdminHandler) sendError(w http.ResponseWriter, message string, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error":   http.StatusText(statusCode),
		"message": message,
		"code":    statusCode,
	})
}
