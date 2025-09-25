package service

import (
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pytorch "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/service/crd/pytorch"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
)

// buildFineTuneJobCR 构建微调任务 使用llamafactory框架 仅有pytorchjob
func buildFineTuneJobCR(req *pb.CreateFinetunesTaskRequest,
	trainDetail *entity.TrainDetailEntity,
) (*kubeflowv1.PyTorchJob, error) {
	// 创建带适配器的运行时工厂
	factory, err := runtime.NewFactoryWithAdapter("../../template")
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
	}

	// 训练参数
	trainingParams := map[string]any{
		"train_id":        trainDetail.TrainID,
		"project_id":      req.GetHeader().GetContext().GetProjectId(),
		"user_id":         req.GetHeader().GetUser().GetId(),
		"train_framework": common.TrainFrameworkList[0],
		"job_type":        req.JobType,
		"parallelism":     int32(4),
	}

	// 生成Job CR（需要先注册training适配器）
	job, err := factory.GenerateCR("dl-training/finetune_default", "training", trainingParams)
	if err != nil {
		zap.S().Errorf("Failed to generate job CR: %v", err)
	}

	pytorchJob, err := pytorch.BuildPyTorchJobTemplate(req, trainDetail, job)
	if err != nil {
		zap.S().Errorf("Failed to build pytorch job template: %v", err)
		return nil, err
	}

	return pytorchJob, nil
}
