// Package manager 负责处理训练任务的业务逻辑
package manager

import (
	"context"
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
	"google.golang.org/protobuf/encoding/protojson"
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
			return nil, err
		}
		return nil, err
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
			return nil, err
		}
		return nil, err
	}

	return task, nil
}

// ListTasks 根据条件获取任务列表的通用方法
func (m *TrainTaskManager) ListTasks(
	ctx context.Context,
	params *common.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	return m.trainRepo.List(ctx, m.db, params)
}

// DeleteTrainTask 根据训练ID删除训练任务
func (m *TrainTaskManager) DeleteTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	// 更新任务的删除时间，实现软删除
	// 删除任务，使用实体中的版本号进行乐观锁控制
	task.Version++
	task.UpdatedAt = time.Now()
	task.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}
	// 调用仓库层的Delete方法删除任务
	if err := m.trainRepo.Delete(ctx, m.db, task); err != nil {
		return err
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
		return err
	}

	return nil
}

// AddTrainTask 添加训练任务
func (m *TrainTaskManager) AddTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	// 调用仓库层的Add方法添加任务
	if err := m.trainRepo.Add(ctx, m.db, task); err != nil {
		zap.S().Errorf("failed to add train task: %v", err)
		return err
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
		return err
	}

	return nil
}

// CreateMetrics 创建训练指标
func (m *TrainTaskManager) CreateMetrics(ctx context.Context, metrics *[]entity.TrainMetricsDetailEntity) error {
	// 调用仓库层的CreateBatch方法批量创建指标
	return m.metricsRepo.CreateBatch(ctx, m.db, metrics)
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
		return nil, err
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
		return nil, err
	}

	// 转换类型
	result := make([]entity.TrainMetricsDetailEntity, len(metrics))
	for i, metric := range metrics {
		result[i] = *metric
	}

	return &result, nil
}

// ConvertToPBTrainDetail 将TrainDetailEntity转换为PB格式的TrainDetailResponse
func (m *TrainTaskManager) ConvertToPBTrainDetail(entity *entity.TrainDetailEntity) *pb.TrainDetailResponse {
	if entity == nil {
		return nil
	}

	// 简单字段映射
	detail := &pb.TrainDetailResponse{
		Id:                entity.ID,
		CreatedAt:         entity.CreatedAt.String(),
		UpdatedAt:         entity.UpdatedAt.String(),
		UserId:            entity.UserID,
		ProjectId:         entity.ProjectID.String(),
		JobType:           entity.JobType,
		TrainFramework:    entity.TrainFramework,
		Name:              entity.Name,
		TrainId:           entity.TrainID.String(),
		TrainType:         entity.FineTuneType,
		ParameterStrategy: entity.FineTuneParameterStrategy,
		Description:       entity.Description,
		TrainStatus:       types.StatusToString(types.State(entity.TrainStatus)),
		TrainMsg:          entity.TrainMsg,
	}

	// 处理时间字段
	m.handleTimeFields(entity, detail)

	// 处理复杂JSON字段
	m.handleJSONFields(entity, detail)

	return detail
}

// ConvertToPBTrainList 将TrainDetailEntity转换为PB格式的TrainListResponse
func (m *TrainTaskManager) ConvertToPBTrainList(entity *entity.TrainDetailEntity) *pb.TrainListResponse {
	if entity == nil {
		return nil
	}

	// 简单字段映射
	list := &pb.TrainListResponse{
		Id:                entity.ID,
		CreatedAt:         entity.CreatedAt.String(),
		UserId:            entity.UserID,
		ProjectId:         entity.ProjectID.String(),
		OrganizationId:    entity.OrganizationID.String(),
		JobType:           entity.JobType,
		Name:              entity.Name,
		TrainId:           entity.TrainID.String(),
		TrainType:         entity.FineTuneType,
		ParameterStrategy: entity.FineTuneParameterStrategy,
		TrainStatus:       types.StatusToString(types.State(entity.TrainStatus)),
	}

	// 处理时间字段
	if entity.BeginTime != nil {
		list.BeginTime = entity.BeginTime.String()
	}
	if entity.EndTime != nil {
		list.EndTime = entity.EndTime.String()
	}

	// 处理复杂字段: Model
	if len(entity.Model) > 0 {
		model := &pb.ResourceIdentifier{}
		if err := protojson.Unmarshal(entity.Model, model); err == nil {
			list.Model = model
		}
	}

	// 处理复杂字段: TrainDatasets
	if len(entity.TrainDatasets) > 0 {
		trainDataset := &pb.TrainDataset{}
		if err := protojson.Unmarshal(entity.TrainDatasets, trainDataset); err == nil {
			list.TrainDatasets = trainDataset
		}
	}

	return list
}

// handleTimeFields 处理时间字段
func (m *TrainTaskManager) handleTimeFields(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	if entity.BeginTime != nil {
		detail.BeginTime = entity.BeginTime.String()
	}
	if entity.EndTime != nil {
		detail.EndTime = entity.EndTime.String()
	}
}

// handleJSONFields 处理JSON格式的复杂字段
func (m *TrainTaskManager) handleJSONFields(entity *entity.TrainDetailEntity, detail *pb.TrainDetailResponse) {
	// 处理复杂字段: TrainDatasets
	if len(entity.TrainDatasets) > 0 {
		trainDataset := &pb.TrainDataset{}
		if err := protojson.Unmarshal(entity.TrainDatasets, trainDataset); err == nil {
			detail.TrainDatasets = trainDataset
		}
	}

	// 处理复杂字段: HyperParameters
	if len(entity.HyperParameters) > 0 {
		hyperParams := &pb.HyperParameters{}
		if err := protojson.Unmarshal(entity.HyperParameters, hyperParams); err == nil {
			detail.HyperParameters = hyperParams
		}
	}

	// 处理复杂字段: TrainCode
	if len(entity.TrainCode) > 0 {
		trainCode := &pb.TrainCodeConfig{}
		if err := protojson.Unmarshal(entity.TrainCode, trainCode); err == nil {
			detail.TrainCode = trainCode
		}
	}

	// 处理复杂字段: RuntimeConfig
	if len(entity.RuntimeConfig) > 0 {
		runtimeConfig := &pb.RuntimeConfig{}
		if err := protojson.Unmarshal(entity.RuntimeConfig, runtimeConfig); err == nil {
			detail.RuntimeConfig = runtimeConfig
		}
	}

	// 处理复杂字段: TrainResults
	if len(entity.TrainResults) > 0 {
		trainResults := &pb.TrainResults{}
		if err := protojson.Unmarshal(entity.TrainResults, trainResults); err == nil {
			detail.TrainResults = trainResults
		}
	}
}
