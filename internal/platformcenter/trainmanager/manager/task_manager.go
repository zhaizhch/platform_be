// Package manager 负责处理训练任务的业务逻辑
package manager

import (
	"context"
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/repo"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TrainTaskManager 实现 TrainTaskManagerInterface 接口
type TrainTaskManager struct {
	trainRepo   repo.TrainServiceRepoInterface
	metricsRepo repo.MetricsServiceInterface
	db          *gorm.DB
}

// NewTrainTaskManager 创建 TrainTaskManager 实例
func NewTrainTaskManager(db *gorm.DB) TrainTaskManagerInterface {
	return &TrainTaskManager{
		trainRepo:   repo.NewTrainServiceRepo(),
		metricsRepo: repo.NewMetricsServiceRepo(),
		db:          db,
	}
}

// GetTrainDetail 根据训练ID获取训练任务详情
func (m *TrainTaskManager) GetTrainDetail(ctx context.Context, trainID types.UUID) (*entity.TrainDetailEntity, error) {
	// 从数据库中获取训练任务详情
	task, err := m.trainRepo.Get(ctx, m.db, trainID)
	if err != nil {
		// 处理数据库错误，如记录不存在等
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound // 转换为业务层的"未找到"错误
		}
		zap.S().Errorf("failed to get train task: %v", err)
		// 其他数据库错误统一返回内部错误
		return nil, api.ErrInternal
	}

	return task, nil
}

// GetTrainDetailLite 根据训练ID获取训练任务的轻量级详情，只包含状态和版本信息
func (m *TrainTaskManager) GetTrainDetailLite(
	ctx context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	// 从数据库中获取训练任务的轻量级详情
	task, err := m.trainRepo.GetLite(ctx, m.db, trainID)
	if err != nil {
		// 处理数据库错误，如记录不存在等
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound // 转换为业务层的"未找到"错误
		}
		zap.S().Errorf("failed to get train task lite: %v", err)
		return nil, api.ErrInternal
	}

	return task, nil
}

// BatchGetTrainDetailLite 根据训练ID列表获取训练任务的轻量级详情，封装repo层的BatchGetLite接口
func (m *TrainTaskManager) BatchGetTrainDetailLite(
	ctx context.Context,
	trainIDs types.UUIDList,
) ([]*entity.TrainDetailEntity, error) {
	// 从数据库中批量获取训练任务的轻量级详情
	tasks, err := m.trainRepo.BatchGetLite(ctx, m.db, trainIDs)
	if err != nil {
		zap.S().Errorf("failed to batch get train task lite: %v", err)
		return nil, api.ErrInternal
	}

	return tasks, nil
}

// ListTasks 根据条件获取任务列表的通用方法
func (m *TrainTaskManager) ListTasks(
	ctx context.Context,
	params *common.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	tasks, count, err := m.trainRepo.List(ctx, m.db, params)
	if err != nil {
		zap.S().Errorf("failed to list train tasks: %v", err)
		// 其他数据库错误统一返回内部错误
		return nil, 0, api.ErrInternal
	}

	return tasks, count, nil
}

// DeleteTrainTask 根据训练ID删除训练任务
func (m *TrainTaskManager) DeleteTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	// 更新任务的删除时间，实现软删除
	// 删除任务，使用实体中的版本号进行乐观锁控制
	task.Version++
	task.UpdatedAt = time.Now()
	// 调用仓库层的Delete方法删除任务
	if err := m.trainRepo.Delete(ctx, m.db, task); err != nil {
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}
		zap.S().Errorf("failed to delete train task: %v", err)
		// 其他数据库错误统一返回内部错误
		return api.ErrInternal
	}

	return nil
}

// CancelTrainTask 根据训练ID取消训练任务
func (m *TrainTaskManager) CancelTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	// 更新任务状态为取消中
	task.Version++
	task.UpdatedAt = time.Now()
	task.TrainStatus = int32(types.Canceling)
	// 调用仓库层的Update方法更新任务状态
	if err := m.trainRepo.Update(ctx, m.db, task); err != nil {
		zap.S().Errorf("failed to cancel train task: %v", err)
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}
		zap.S().Errorf("failed to cancel train task: %v", err)
		// 其他数据库错误统一返回内部错误
		return api.ErrInternal
	}

	return nil
}

// AddTrainTask 添加训练任务
func (m *TrainTaskManager) AddTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	// 调用仓库层的Add方法添加任务
	if err := m.trainRepo.Add(ctx, m.db, task); err != nil {
		zap.S().Errorf("failed to add train task: %v", err)
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}
		zap.S().Errorf("failed to add train task: %v", err)
		// 其他数据库错误统一返回内部错误
		return api.ErrInternal
	}

	return nil
}

// UpdateTrainTask 更新训练任务
func (m *TrainTaskManager) UpdateTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	// 使用实体中的版本号进行乐观锁控制
	task.Version++
	task.UpdatedAt = time.Now()
	// 调用仓库层的Update方法更新任务
	if err := m.trainRepo.Update(ctx, m.db, task); err != nil {
		zap.S().Errorf("failed to update train task: %v", err)
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return api.ErrNotFound
		}
		zap.S().Errorf("failed to update train task: %v", err)
		// 其他数据库错误统一返回内部错误
		return api.ErrInternal
	}

	return nil
}

// BatchUpdateStatus 批量更新任务状态
func (m *TrainTaskManager) BatchUpdateStatus(
	ctx context.Context,
	jobs []*entity.TrainDetailEntity,
) ([]*entity.TrainDetailEntity, error) {
	// 将所有任务的版本号增加1，以符合乐观锁机制
	for _, job := range jobs {
		job.Version++
		job.UpdatedAt = time.Now()
	}

	// 调用仓库层的BatchUpdateStatus方法批量更新任务状态
	failedJobs, err := m.trainRepo.BatchUpdateStatus(ctx, m.db, jobs)
	if err != nil {
		zap.S().Errorf("failed to batch update train task status: %v", err)
		// 其他数据库错误统一返回内部错误
		return nil, api.ErrInternal
	}

	return failedJobs, nil
}

// BatchDelete 批量删除任务
func (m *TrainTaskManager) BatchDelete(ctx context.Context, jobIDs []types.UUID) ([]types.UUID, error) {
	// 调用仓库层的BatchDelete方法批量删除任务
	failedJobIDs, err := m.trainRepo.BatchDelete(ctx, m.db, jobIDs)
	if err != nil {
		zap.S().Errorf("failed to batch delete train tasks: %v", err)
		// 其他数据库错误统一返回内部错误
		return nil, api.ErrInternal
	}

	return failedJobIDs, nil
}

// CreateMetrics 创建训练指标
func (m *TrainTaskManager) CreateMetrics(ctx context.Context, metrics *[]entity.TrainMetricsDetailEntity) error {
	// 调用仓库层的CreateBatch方法批量创建指标
	if err := m.metricsRepo.CreateBatch(ctx, m.db, metrics); err != nil {
		zap.S().Errorf("failed to create train metrics: %v", err)
		// 其他数据库错误统一返回内部错误
		return api.ErrInternal
	}

	return nil
}

// GetTrainMetrics 获取训练指标
func (m *TrainTaskManager) GetTrainMetrics(
	ctx context.Context,
	trainID types.UUID,
	limit int32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	// 构造查询参数
	params := common.TrainMetricsQueryParams{
		TrainID: trainID,
		Count:   int64(limit),
	}

	// 调用仓库层的ListMetrics方法获取指标数据
	metrics, err := m.metricsRepo.ListMetrics(ctx, m.db, params)
	if err != nil {
		zap.S().Errorf("failed to get train metrics: %v", err)
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		zap.S().Errorf("failed to get train metrics: %v", err)
		// 其他数据库错误统一返回内部错误
		return nil, api.ErrInternal
	}

	// 转换类型
	result := make([]entity.TrainMetricsDetailEntity, len(metrics))
	for i, metric := range metrics {
		result[i] = *metric
	}

	return &result, nil
}

// GetTrainMetricsByStep 根据步数范围获取训练指标
func (m *TrainTaskManager) GetTrainMetricsByStep(
	ctx context.Context,
	trainID types.UUID,
	minStep, maxStep int32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	// 转换参数类型
	minStepFloat := float32(minStep)
	maxStepFloat := float32(maxStep)

	// 构造查询参数
	params := common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStepFloat,
		MaxStep: &maxStepFloat,
	}

	// 调用仓库层的ListMetrics方法获取指标数据
	metrics, err := m.metricsRepo.ListMetrics(ctx, m.db, params)
	if err != nil {
		zap.S().Errorf("failed to get train metrics by step: %v", err)
		// 处理数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}
		zap.S().Errorf("failed to get train metrics by step: %v", err)
		// 其他数据库错误统一返回内部错误
		return nil, api.ErrInternal
	}

	// 转换类型
	result := make([]entity.TrainMetricsDetailEntity, len(metrics))
	for i, metric := range metrics {
		result[i] = *metric
	}

	return &result, nil
}
