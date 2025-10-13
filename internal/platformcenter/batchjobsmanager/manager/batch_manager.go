// Package manager 负责处理批处理任务的业务逻辑
package manager

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/repo"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// BatchJobsManager 实现 BatchJobsManagerInterface 接口
type BatchJobsManager struct {
	batchRepo repo.BatchJobsRepo
}

// NewBatchJobsManager 创建 BatchJobsManager 实例
func NewBatchJobsManager(db *gorm.DB) BatchJobsManagerInterface {
	return &BatchJobsManager{
		batchRepo: repo.NewBatchJobsRepo(db),
	}
}

// GetBatchJobDetail 根据ID获取批处理任务详情
func (m *BatchJobsManager) GetBatchJobDetail(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
	// 从数据库中获取批处理任务详情
	job, err := m.batchRepo.GetByID(ctx, jobID)
	if err != nil {
		// 处理数据库错误，如记录不存在等
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		zap.S().Errorf("failed to get batch job detail: %v", err)
		return nil, api.ErrInternal
	}

	return job, nil
}

// GetBatchJobDetailLite 根据ID获取批处理任务的轻量级详情，只包含状态和版本信息
func (m *BatchJobsManager) GetBatchJobDetailLite(
	ctx context.Context,
	jobID types.UUID,
) (*entity.BatchJobsEntity, error) {
	// 从数据库中获取批处理任务的轻量级详情
	job, err := m.batchRepo.GetByIDLite(ctx, jobID)
	if err != nil {
		// 处理数据库错误，如记录不存在等
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		zap.S().Errorf("failed to get batch job detail lite: %v", err)
	}

	return job, nil
}

// BatchGetJobsLite 根据ID列表批量获取批处理任务的轻量级详情
func (m *BatchJobsManager) BatchGetJobsLite(
	ctx context.Context,
	jobIDs []types.UUID,
) ([]*entity.BatchJobsEntity, error) {
	// 批量获取任务详情
	jobs, err := m.batchRepo.BatchGetJobsLite(ctx, jobIDs)
	if err != nil {
		// 处理数据库错误
		zap.S().Errorf("failed to get batch job detail lite: %v", err)
		return nil, api.ErrInternal
	}

	return jobs, nil
}

// ListBatchJobs 根据条件获取任务列表的通用方法
func (m *BatchJobsManager) ListBatchJobs(
	ctx context.Context,
	params *data.BatchJobListQueryParams,
) ([]*entity.BatchJobsEntity, int64, error) {
	jobs, count, err := m.batchRepo.List(ctx, params)
	if err != nil {
		// 处理数据库错误
		zap.S().Errorf("failed to list batch jobs: %v", err)

		return nil, 0, nil
	}

	return jobs, count, nil
}

// DeleteBatchJob 根据ID删除批处理任务
func (m *BatchJobsManager) DeleteBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error {
	// 调用仓库层的Delete方法删除任务
	if err := m.batchRepo.Delete(ctx, job.JobID); err != nil {
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}

		zap.S().Errorf("failed to delete batch job: %v", err)
		return api.ErrInternal
	}

	return nil
}

// BatchDeleteBatchJobs 批量删除批处理任务
func (m *BatchJobsManager) BatchDeleteBatchJobs(ctx context.Context, jobs []*entity.BatchJobsEntity) ([]string, error) {
	if len(jobs) == 0 {
		return nil, nil
	}

	// 收集任务ID
	jobIDs := make([]types.UUID, len(jobs))
	for i, job := range jobs {
		jobIDs[i] = job.JobID
	}

	// 调用仓库层的BatchDelete方法批量删除任务
	failedJobIDs, err := m.batchRepo.BatchDelete(ctx, jobIDs)
	if err != nil {
		// 处理数据库错误
		return nil, api.ErrInternal
	}

	// 转换失败任务ID为字符串列表
	var failedJobIDStrings []string
	if len(failedJobIDs) > 0 {
		failedJobIDStrings = make([]string, len(failedJobIDs))
		for i, jobID := range failedJobIDs {
			failedJobIDStrings[i] = jobID.String()
		}
	}

	return failedJobIDStrings, nil
}

// AddBatchJob 添加批处理任务
func (m *BatchJobsManager) AddBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error {
	// 调用仓库层的Create方法添加任务
	if err := m.batchRepo.Create(ctx, job); err != nil {
		zap.S().Errorf("failed to add batch job: %v", err)
		// 处理数据库错误
		return api.ErrInternal
	}

	return nil
}

// UpdateBatchJob 更新批处理任务
func (m *BatchJobsManager) UpdateBatchJob(ctx context.Context, job *entity.BatchJobsEntity) error {
	// 使用实体中的版本号进行乐观锁控制
	job.Version++

	// 调用仓库层的Update方法更新任务
	if err := m.batchRepo.Update(ctx, job); err != nil {
		zap.S().Errorf("failed to update batch job: %v", err)
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}
		return api.ErrInternal
	}

	return nil
}

// BatchUpdateBatchJobs 批量更新批处理任务
func (m *BatchJobsManager) BatchUpdateBatchJobs(
	ctx context.Context,
	jobs []*entity.BatchJobsEntity,
	status int32,
) ([]string, error) {
	if len(jobs) == 0 {
		return nil, nil
	}

	// 更新每个任务的版本号
	for _, job := range jobs {
		job.Version++
		job.Status = status
	}

	// 调用仓库层的BatchUpdateStatus方法批量更新任务状态
	failedJobs, err := m.batchRepo.BatchUpdateStatus(ctx, jobs)
	if err != nil {
		zap.S().Errorf("failed to batch update batch jobs: %v", err)
		// 处理数据库错误
		return nil, api.ErrInternal
	}

	// 收集更新失败的任务ID列表
	var failedJobIDs []string
	if len(failedJobs) > 0 {
		zap.S().Warnf("failed to update %d batch jobs", len(failedJobs))
		failedJobIDs = make([]string, len(failedJobs))
		for i, job := range failedJobs {
			failedJobIDs[i] = job.JobID.String()
		}
	}

	return failedJobIDs, nil
}
