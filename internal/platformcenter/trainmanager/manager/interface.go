// Package manager 定义训练任务管理接口
package manager

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"
)

// TrainTaskManagerInterface 定义训练任务管理接口
type TrainTaskManagerInterface interface {
	// GetFineTuneTask 根据训练ID获取微调任务详情
	GetFineTuneTask(ctx context.Context, trainID types.UUID) (*entity.TrainDetailEntity, error)
	// ConvertToPBTrainDetail 将TrainDetailEntity转换为PB格式的TrainDetailResponse
	ConvertToPBTrainDetail(entity *entity.TrainDetailEntity) *pb.TrainDetailResponse
}
