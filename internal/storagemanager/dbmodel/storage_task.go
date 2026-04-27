// Package dbmodel holds the database models used by the storage manager
// module. DirectoryTask represents a single async directory create/delete
// request that has been accepted by the service and is (or has been) being
// processed by the workqueue.
package dbmodel

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Op is the enum of the operation a DirectoryTask performs.
type Op string

const (
	// OpCreate means the task creates the target directory.
	OpCreate Op = "create"
	// OpDelete means the task removes the target directory.
	OpDelete Op = "delete"
)

// IsValid returns whether the op value is a known operation.
func (o Op) IsValid() bool {
	return o == OpCreate || o == OpDelete
}

// Status is the lifecycle state machine of a DirectoryTask.
//
//	Pending ──► Processing ──► Succeeded / Failed / Cancelled
//	   ▲            │
//	   └────────────┘   (retryable failure)
type Status string

const (
	// StatusPending indicates the task is persisted but has not started yet.
	StatusPending Status = "pending"
	// StatusProcessing indicates a worker has picked up the task and is
	// actively invoking the filesystem.
	StatusProcessing Status = "processing"
	// StatusSucceeded is a terminal status meaning the filesystem operation
	// completed successfully.
	StatusSucceeded Status = "succeeded"
	// StatusFailed is a terminal status meaning the filesystem operation
	// exhausted all retries and will no longer be attempted automatically.
	StatusFailed Status = "failed"
	// StatusCancelled is a terminal status meaning the task was explicitly
	// cancelled by the caller before reaching another terminal status.
	StatusCancelled Status = "cancelled"
)

// IsTerminal reports whether the status is a terminal (non-retryable) state.
func (s Status) IsTerminal() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusCancelled
}

// DefaultMaxRetries is used when the caller does not request a custom value.
const DefaultMaxRetries int32 = 10

// StorageTask is the ORM representation of the storage_task table.
// For a given path, the manager runs non-terminal tasks in submission order
// (created_at, then id when timestamps tie).
type StorageTask struct {
	types.BaseModel
	Path        string     `gorm:"column:path"         json:"path"`
	Op          Op         `gorm:"column:op"           json:"op"`
	Status      Status     `gorm:"column:status"       json:"status"`
	RetryCount  int32      `gorm:"column:retry_count"  json:"retry_count"`
	MaxRetries  int32      `gorm:"column:max_retries"  json:"max_retries"`
	LastError   string     `gorm:"column:last_error"   json:"last_error"`
	CompletedAt *time.Time `gorm:"column:completed_at" json:"completed_at,omitempty"`
	Requester   string     `gorm:"column:requester"    json:"requester"`
}

// TableName returns the DB table name bound to this model.
func (*StorageTask) TableName() string {
	return "storage_task"
}
