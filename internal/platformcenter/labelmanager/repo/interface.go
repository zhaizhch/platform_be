// Package repo implements the unified database access layer for the label manager module.
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"gorm.io/gorm"
)

// LabelTaskRepoInterface defines DB operations for label tasks.
type LabelTaskRepoInterface interface {
	// Create inserts a new label task record.
	Create(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error

	// Update saves changes to an existing label task record.
	Update(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error

	// Delete soft-deletes a label task by setting deleted_at.
	Delete(ctx context.Context, db *gorm.DB, id types.UUID) error

	// Get retrieves a label task by its ID.
	Get(ctx context.Context, db *gorm.DB, id types.UUID) (*labelapi.LabelTaskPO, error)

	// GetTaskBasicInfo retrieves only essential fields for validation.
	// Returns *LabelTaskPO but only populates basic fields needed for state checks.
	GetTaskBasicInfo(ctx context.Context, db *gorm.DB, id types.UUID) (*labelapi.LabelTaskPO, error)

	// List queries label tasks with filter conditions and pagination.
	List(
		ctx context.Context,
		db *gorm.DB,
		params *labelapi.LabelTaskQueryParams,
	) ([]*labelapi.LabelTaskPO, int64, error)
}

type labelTaskRepo struct{}

// NewLabelTaskRepo creates a new LabelTaskRepoInterface implementation.
func NewLabelTaskRepo() LabelTaskRepoInterface {
	return &labelTaskRepo{}
}
