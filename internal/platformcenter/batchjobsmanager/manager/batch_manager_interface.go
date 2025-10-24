// Package manager 定义批处理任务管理接口
package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
)

// BatchJobsManagerInterface 定义批处理任务管理接口
type BatchJobsManagerInterface interface {
	// GetBatchJobDetail 根据ID获取批处理任务详情
	GetBatchJobDetail(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error)

	// GetBatchJobDetailLite 根据ID获取批处理任务的轻量级详情，只包含状态和版本信息
	GetBatchJobDetailLite(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error)

	// BatchGetJobsLite 批量获取批处理任务的轻量级详情
	BatchGetJobsLite(
		ctx context.Context,
		jobIDs []types.UUID,
	) ([]*entity.BatchJobsEntity, error)

	// ListBatchJobs 根据条件获取任务列表
	ListBatchJobs(
		ctx context.Context,
		params *data.BatchJobListQueryParams,
	) ([]*entity.BatchJobsEntity, int64, error)

	// DeleteBatchJob 根据ID删除批处理任务
	DeleteBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error

	// BatchDeleteBatchJobs 批量删除批处理任务
	BatchDeleteBatchJobs(ctx context.Context, jobs []*entity.BatchJobsEntity) ([]string, error)

	// AddBatchJob 添加批处理任务
	AddBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error

	// UpdateBatchJob 更新批处理任务
	UpdateBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error

	// BatchUpdateBatchJobs 批量更新批处理任务
	BatchUpdateBatchJobs(ctx context.Context, jobs []*entity.BatchJobsEntity, status int32) ([]string, error)
}
