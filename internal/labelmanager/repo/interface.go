// Package repo defines the read-write database access interface for the Label Manager Controller.
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"

	"gorm.io/gorm"
)

// LabelTaskControllerRepoInterface defines the read-write DB operations for label tasks
// used exclusively by the Controller.
type LabelTaskControllerRepoInterface interface {
	// Create inserts a new label task record.
	Create(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error

	// Update saves changes to an existing label task record.
	Update(ctx context.Context, db *gorm.DB, task *labelapi.LabelTaskPO) error

	// Delete soft-deletes a label task by setting deleted_at.
	Delete(ctx context.Context, db *gorm.DB, id types.UUID) error
}

type labelTaskControllerRepo struct{}

// NewLabelTaskControllerRepo creates a new LabelTaskControllerRepoInterface implementation.
func NewLabelTaskControllerRepo() LabelTaskControllerRepoInterface {
	return &labelTaskControllerRepo{}
}
