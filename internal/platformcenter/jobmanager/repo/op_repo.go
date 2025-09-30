package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	"gorm.io/gorm"
)

type (
	// OpRepoInterface 任务操作仓库接口
	OpRepoInterface interface {
		GetOperation(ctx context.Context, tx *gorm.DB, id types.UUID) (*domain.JobOperation, error)
		AddOperation(ctx context.Context, tx *gorm.DB, op *domain.JobOperation) error
		UpdateOperation(ctx context.Context, tx *gorm.DB, op *domain.JobOperation) error
		ObsoleteOperation(ctx context.Context, tx *gorm.DB, op *domain.JobOperation) error
	}
)

type opRepo struct{}

// GetOperation implements OpRepoInterface.
func (o *opRepo) GetOperation(ctx context.Context, tx *gorm.DB, id types.UUID) (*domain.JobOperation, error) {
	var op domain.JobOperation
	if err := tx.WithContext(ctx).Where("id = ?", id).First(&op).Error; err != nil {
		return &op, err
	}
	return &op, nil
}

// ObsoleteOperation implements OpRepoInterface.
func (o *opRepo) ObsoleteOperation(ctx context.Context, tx *gorm.DB, op *domain.JobOperation) error {
	tx = tx.WithContext(ctx).Model(&domain.JobOperation{}).Where("id = ?", op.ID).Update("phase", "OP_OBSOLETE")
	rowsAffected, err := tx.RowsAffected, tx.Error
	if err != nil {
		return err
	}
	if rowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// AddOperation implements OpRepoInterface.
func (o *opRepo) AddOperation(ctx context.Context, tx *gorm.DB, op *domain.JobOperation) error {
	return tx.WithContext(ctx).Create(op).Error
}

// UpdateOperation implements OpRepoInterface.
func (o *opRepo) UpdateOperation(ctx context.Context, tx *gorm.DB, op *domain.JobOperation) error {
	return tx.WithContext(ctx).Save(op).Error
}

// OpRepo global var
var OpRepo OpRepoInterface = new(opRepo)
