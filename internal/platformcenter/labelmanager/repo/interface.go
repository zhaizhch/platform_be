// Package repo defines the read-only database access interface for the label manager APIServer.
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"gorm.io/gorm"
)

// LabelTaskRepoInterface defines read-only DB operations for label tasks on the APIServer side.
type LabelTaskRepoInterface interface {
	// Get retrieves a label task by its ID.
	Get(ctx context.Context, db *gorm.DB, id types.UUID) (*api.LabelTaskPO, error)

	// List queries label tasks with filter conditions and pagination.
	// Returns the list, total count, and any error.
	List(ctx context.Context, db *gorm.DB, params *api.LabelTaskQueryParams) ([]*api.LabelTaskPO, int64, error)
}

type labelTaskRepo struct{}

// NewLabelTaskRepo creates a new read-only LabelTaskRepoInterface implementation.
func NewLabelTaskRepo() LabelTaskRepoInterface {
	return &labelTaskRepo{}
}
