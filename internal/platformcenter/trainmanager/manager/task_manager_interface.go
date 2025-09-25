// Package manager 定义训练任务管理接口
package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"
)

// TrainTaskManagerInterface 定义训练任务管理接口
type TrainTaskManagerInterface interface {
	// GetTrainDetail 根据训练ID获取训练任务详情
	GetTrainDetail(ctx context.Context, trainID types.UUID) (*entity.TrainDetailEntity, error)
	// GetTrainDetailLite 根据训练ID获取训练任务的轻量级详情，只包含状态和版本信息
	GetTrainDetailLite(ctx context.Context, trainID types.UUID) (*entity.TrainDetailEntity, error)
	// ListTasks 根据条件获取任务列表
	ListTasks(
		ctx context.Context,
		params *common.TrainServiceQueryParams,
	) ([]*entity.TrainDetailEntity, int64, error)
	// DeleteTrainTask 根据训练ID删除训练任务
	DeleteTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// CancelTrainTask 根据训练ID取消训练任务
	CancelTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// AddTrainTask 添加训练任务
	AddTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// UpdateTrainTask 更新训练任务
	UpdateTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error
	// CreateMetrics 创建训练指标
	CreateMetrics(ctx context.Context, metrics *[]entity.TrainMetricsDetailEntity) error
	// GetTrainMetrics 获取训练指标
	GetTrainMetrics(ctx context.Context, trainID types.UUID, limit int32) (*[]entity.TrainMetricsDetailEntity, error)
	// GetTrainMetricsByStep 根据步数范围获取训练指标
	GetTrainMetricsByStep(
		ctx context.Context,
		trainID types.UUID,
		minStep, maxStep int32) (*[]entity.TrainMetricsDetailEntity, error)
	// ConvertToPBTrainDetail 将TrainDetailEntity转换为PB格式的TrainDetailResponse
	ConvertToPBTrainDetail(entity *entity.TrainDetailEntity) *pb.TrainDetailResponse
	// ConvertToPBTrainList 将TrainDetailEntity转换为PB格式的TrainListResponse
	ConvertToPBTrainList(entity *entity.TrainDetailEntity) *pb.TrainListResponse
}
