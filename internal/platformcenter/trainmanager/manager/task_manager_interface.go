// Package manager 定义训练任务管理接口
package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
)

// TrainTaskManagerInterface 定义训练任务管理接口
type TrainTaskManagerInterface interface {
	// GetTrainDetail 获取训练任务详情
	GetTrainDetail(ctx context.Context, trainID types.UUID) (*entity.TrainDetailEntity, error)
	// GetTrainDetailLite 根据训练ID获取训练任务的轻量级详情
	GetTrainDetailLite(ctx context.Context, trainID types.UUID) (*entity.TrainDetailEntity, error)
	// BatchGetTrainDetailLite 批量获取训练任务的轻量级详情
	BatchGetTrainDetailLite(
		ctx context.Context,
		trainIDs types.UUIDList,
	) ([]*entity.TrainDetailEntity, error)
	// ListTasks 获取训练任务列表
	ListTasks(ctx context.Context, params *common.TrainServiceQueryParams) ([]*entity.TrainDetailEntity, int64, error)
	// DeleteTrainTask 删除训练任务
	DeleteTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// CancelTrainTask 取消训练任务
	CancelTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// AddTrainTask 添加训练任务
	AddTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// UpdateTrainTask 更新训练任务
	UpdateTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// BatchUpdateStatus 批量更新训练任务状态
	BatchUpdateStatus(ctx context.Context, jobs []*entity.TrainDetailEntity) ([]*entity.TrainDetailEntity, error)
	// BatchDelete 批量删除训练任务
	BatchDelete(ctx context.Context, jobIDs []types.UUID) ([]types.UUID, error)

	// CreateMetrics 创建训练任务指标
	CreateMetrics(ctx context.Context, metrics *[]entity.TrainMetricsDetailEntity) error
	// GetTrainMetrics 获取训练任务指标
	GetTrainMetrics(ctx context.Context, trainID types.UUID, limit int32) (*[]entity.TrainMetricsDetailEntity, error)
	// GetTrainMetricsByStep 获取训练任务指标
	GetTrainMetricsByStep(
		ctx context.Context,
		trainID types.UUID,
		minStep, maxStep int32,
	) (*[]entity.TrainMetricsDetailEntity, error)

	// FilterTasksForCancel 筛选可取消的任务
	FilterTasksForCancel(
		ctx context.Context,
		trainIDs []types.UUID,
		permissions types.UUIDList,
	) (allowedTasks []*entity.TrainDetailEntity, failedJobIDs []string, failedReasons []string, err error)
	// FilterTasksForDelete 筛选可删除的任务
	FilterTasksForDelete(
		ctx context.Context,
		trainIDs []types.UUID,
		permissions types.UUIDList,
	) (allowedJobIDs []types.UUID, failedJobIDs []string, failedReasons []string, err error)
}
