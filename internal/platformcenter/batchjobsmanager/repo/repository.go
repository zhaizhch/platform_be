// Package repo 定义了批处理任务的数据访问接口
package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
)

// BatchJobsRepo 批处理任务数据访问接口
type BatchJobsRepo interface {
	// Create 创建批处理任务
	Create(ctx context.Context, job *entity.BatchJobsEntity) error

	// GetByID 根据ID获取批处理任务详情
	GetByID(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error)

	// GetByIDLite 根据ID获取批处理任务的轻量级详情，只包含少量必要信息
	GetByIDLite(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error)

	// BatchGetJobsLite 批量获取批处理任务的轻量级详情
	BatchGetJobsLite(
		ctx context.Context,
		jobIDs []types.UUID,
	) ([]*entity.BatchJobsEntity, error)

	// Update 更新批处理任务
	Update(ctx context.Context, job *entity.BatchJobsEntity) error

	// Delete 删除批处理任务(软删除)
	Delete(ctx context.Context, jobID types.UUID) error

	// BatchUpdateStatus 批量更新状态
	BatchUpdateStatus(ctx context.Context, jobs []*entity.BatchJobsEntity) ([]*entity.BatchJobsEntity, error)

	// BatchDelete 批量删除批处理任务(软删除)
	BatchDelete(ctx context.Context, jobIDs []types.UUID) ([]types.UUID, error)

	// List 查询批处理任务列表
	List(ctx context.Context, param *data.BatchJobListQueryParams) ([]*entity.BatchJobsEntity, int64, error)
}
