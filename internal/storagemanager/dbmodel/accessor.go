package dbmodel

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/gorm"
)

// Accessor defines the persistence operations the storage manager needs on
// DirectoryTask. It is an interface so tests can stub it independently of
// GORM / a real database.
type Accessor interface {
	// Create inserts a new task row; if task.ID is empty the gorm BeforeCreate
	// hook will populate it. Callers should read back the generated id.
	Create(db *gorm.DB, task *StorageTask) error

	// Get fetches a task by id. Returns gorm.ErrRecordNotFound when missing.
	Get(db *gorm.DB, id types.UUID) (*StorageTask, error)

	// UpdateStatus updates the status and mutable runtime fields of a task.
	// completedAt may be nil for non-terminal states.
	UpdateStatus(db *gorm.DB,
		id types.UUID,
		status Status,
		retryCount int32,
		lastError string,
		completedAt *time.Time,
	) error

	// ListByStatuses returns all tasks whose status is one of the requested
	// values. Used by the failover path to recover in-flight work.
	ListByStatuses(db *gorm.DB, statuses []Status) ([]*StorageTask, error)

	// HasPriorNonTerminalTaskOnPath is true if another task on the same path
	// (excluding id) is still pending or processing and is strictly before
	// this task in submission order: (created_at, id) tuple order.
	// Used to enforce per-path serial execution in creation order.
	HasPriorNonTerminalTaskOnPath(
		db *gorm.DB, path string, id types.UUID, createdAt time.Time,
	) (bool, error)
}

// NewAccessor creates the default GORM-backed Accessor.
func NewAccessor() Accessor {
	return &gormAccessor{}
}

type gormAccessor struct{}

func (*gormAccessor) Create(db *gorm.DB, task *StorageTask) error {
	return db.Create(task).Error
}

func (*gormAccessor) Get(db *gorm.DB, id types.UUID) (*StorageTask, error) {
	var task StorageTask
	if err := db.Where("id = ?", id).First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

func (*gormAccessor) UpdateStatus(db *gorm.DB,
	id types.UUID,
	status Status,
	retryCount int32,
	lastError string,
	completedAt *time.Time,
) error {
	updates := map[string]any{
		"status":      status,
		"retry_count": retryCount,
		"last_error":  lastError,
		"updated_at":  time.Now(),
	}
	// only write completed_at when the caller wants it set; a nil value
	// means "do not modify" (so non-terminal transitions don't clobber it).
	if completedAt != nil {
		updates["completed_at"] = *completedAt
	}
	return db.Model(&StorageTask{}).Where("id = ?", id).Updates(updates).Error
}

func (*gormAccessor) ListByStatuses(db *gorm.DB, statuses []Status) ([]*StorageTask, error) {
	var out []*StorageTask
	if len(statuses) == 0 {
		return out, nil
	}
	err := db.Where("status IN ?", statuses).Find(&out).Error
	return out, err
}

func (*gormAccessor) HasPriorNonTerminalTaskOnPath(
	db *gorm.DB, path string, id types.UUID, createdAt time.Time,
) (bool, error) {
	if path == "" {
		return false, nil
	}
	var n int64
	// (created_at, id) lexicographic order: earlier submission must finish first.
	err := db.Model(&StorageTask{}).
		Where("path = ? AND id <> ?", path, id).
		Where("status IN ?", []Status{StatusPending, StatusProcessing}).
		Where("(created_at < ?) OR (created_at = ? AND id < ?)", createdAt, createdAt, id).
		Count(&n).Error
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
