// Package manager 负责处理训练任务的业务逻辑
package manager

import (
	"context"
	"errors"
	"math"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/repo"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/gorm"
)

// TrainTaskManager 实现 TrainTaskManagerInterface 接口
type TrainTaskManager struct {
	trainRepo repo.TrainServiceRepoInterface
	db        *gorm.DB
}

// NewTrainTaskManager 创建 TrainTaskManager 实例
func NewTrainTaskManager(db *gorm.DB) TrainTaskManagerInterface {
	return &TrainTaskManager{
		trainRepo: repo.NewTrainServiceRepo(),
		db:        db,
	}
}

// GetFineTuneTask 根据训练ID获取微调任务详情
func (m *TrainTaskManager) GetFineTuneTask(ctx context.Context, trainID types.UUID) (*entity.TrainDetailEntity, error) {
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
		UserId:            safeConvertInt64ToInt32(entity.UserID),
		ProjectId:         entity.ProjectID.String(),
		ExperimentId:      entity.ExperimentID.String(),
		JobType:           entity.JobType,
		TrainFramework:    entity.TrainFramework,
		Name:              entity.Name,
		TrainId:           entity.TrainID.String(),
		TrainType:         entity.FineTuneType,
		ParameterStrategy: entity.FineTuneParameterStrategy,
		Description:       entity.Description,
		TrainStatus:       strconv.Itoa(int(entity.TrainStatus)),
		TrainMsg:          entity.TrainMsg,
	}

	// 处理时间字段
	m.handleTimeFields(entity, detail)

	// 处理复杂JSON字段
	m.handleJSONFields(entity, detail)

	return detail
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

// safeConvertInt64ToInt32 安全地将int64转换为int32，防止溢出
func safeConvertInt64ToInt32(value int64) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}
