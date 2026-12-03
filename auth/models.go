package auth

import "time"

// APIKey represents an API key in the system.
type APIKey struct {
	Key       string
	RoleName  string
	Note      string
	CreatedAt time.Time
	ExpiresAt *time.Time
	IsActive  bool
}

// Role represents a role in the system.
type Role struct {
	RoleName    string `json:"role_name"`
	Description string `json:"description"`
}

// Permission represents a permission for a role on a table.
type Permission struct {
	ID         int    `json:"id"`
	RoleName   string `json:"role_name"`
	TableName  string `json:"table_name"`
	CanCreate  bool   `json:"can_create"`
	CanRead    bool   `json:"can_read"`
	CanUpdate  bool   `json:"can_update"`
	CanDelete  bool   `json:"can_delete"`
	CanQuery   bool   `json:"can_query"`
	CanExecute bool   `json:"can_execute"`
}

// TrustedUser maps an upstream identity (e.g. email from X-Vouch-User) to a role.
type TrustedUser struct {
	Username  string
	RoleName  string
	Note      string
	IsActive  bool
	CreatedAt time.Time
}

// Operation represents a database operation type.
type Operation string

const (
	OperationCreate  Operation = "create"
	OperationRead    Operation = "read"
	OperationUpdate  Operation = "update"
	OperationDelete  Operation = "delete"
	OperationQuery   Operation = "query"
	OperationExecute Operation = "execute"
)
