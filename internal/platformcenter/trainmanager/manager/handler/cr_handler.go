package handler

import (
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/finetune"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/mpijob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/pytorchjob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/tfjob"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
)

var (
	factoryOnce  sync.Once
	factory      *runtime.FactoryWithAdapter
	trainAdapter *TrainingAdapter
	factoryErr   error
)

// getFactory 获取单例工厂实例
func getFactory() (*runtime.FactoryWithAdapter, *TrainingAdapter, error) {
	factoryOnce.Do(func() {
		trainAdapter = NewTrainingAdapter()
		factory, factoryErr = runtime.NewFactoryWithAdapter("../../../../../template")
		factory.RegisterAdapter(trainAdapter.GetResourceType(), trainAdapter)
	})
	return factory, trainAdapter, factoryErr
}

// TrainingAdapter 实现了CRAdapter接口，用于构建训练任务对象
type TrainingAdapter struct{}

// NewTrainingAdapter 创建新的TrainingAdapter实例
func NewTrainingAdapter() *TrainingAdapter {
	return &TrainingAdapter{}
}

// BuildCR 根据模版渲染结果构建训练对象
func (ta *TrainingAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
	// 根据job_type参数确定要构建的对象类型
	jobType, _ := params["job_type"].(string)
	zap.S().Debugf("Building %s job CR with params: %+v", jobType, params)

	return templateBytes, nil
}

// GetResourceType 返回此适配器处理的资源类型
func (ta *TrainingAdapter) GetResourceType() string {
	return "training"
}

// ValidateParams 验证参数是否符合要求
func (ta *TrainingAdapter) ValidateParams(params map[string]any) error {
	required := []string{"train_id", "project_id", "user_id"}

	for _, field := range required {
		if _, exists := params[field]; !exists {
			return fmt.Errorf("missing required parameter: %s", field)
		}
	}

	return nil
}

// buildFineTuneJobCR 构建微调任务 使用llama factory框架 仅有PyTorchJob
func buildFineTuneJobCR(req *pb.CreateFinetunesTaskRequest,
	trainDetail *entity.TrainDetailEntity,
) (*kubeflowv1.PyTorchJob, error) {
	// 获取单例工厂实例
	factory, adapter, err := getFactory()
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
		return nil, fmt.Errorf("failed to create factory: %w", err)
	}

	// 训练参数
	trainingParams := map[string]any{
		"train_id":        trainDetail.TrainID.String(),
		"project_id":      req.GetHeader().GetContext().GetProjectId(),
		"user_id":         fmt.Sprintf("%d", req.GetHeader().GetUser().GetId()),
		"train_framework": kubeflowv1.PyTorchJobKind,
		"job_type":        req.JobType,
		"parallelism":     int32(4),
		"runtime_name":    "", // 根据需要填充实际值
	}

	// 生成Job CR（需要先注册training适配器）
	job, err := factory.GenerateCR("dl-training/finetune_default", adapter.GetResourceType(), trainingParams)
	if err != nil {
		zap.S().Errorf("Failed to generate job CR: %v", err)
		return nil, fmt.Errorf("failed to generate job CR: %w", err)
	}

	zap.S().Debugf("Generated job CR: %+v", job)
	pytorchJob, err := finetune.BuildPyTorchJobTemplate(req, trainDetail, job)
	if err != nil {
		zap.S().Errorf("Failed to build pytorch job template: %v", err)
		return nil, fmt.Errorf("failed to build pytorch job template: %w", err)
	}

	return pytorchJob, nil
}

// BuildTrainJobCR 构建训练任务 使用kubeflow 支持pytorchjob tfjob mpijob
func BuildTrainJobCR(req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity,
) (interface{}, error) {
	// 获取单例工厂实例
	factory, adapter, err := getFactory()
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
		return nil, err
	}

	// 训练参数
	trainingParams := map[string]any{
		"train_id":        trainDetail.TrainID.String(),
		"project_id":      req.GetHeader().GetContext().GetProjectId(),
		"user_id":         fmt.Sprintf("%d", req.GetHeader().GetUser().GetId()),
		"train_framework": common.TrainFrameworkMap[req.GetTrainFramework()],
		"job_type":        req.JobType,
		"parallelism":     int32(4),
		"runtime_name":    "", // 根据需要填充实际值
	}

	var templatePath string
	switch req.GetTrainFramework() {
	case kubeflowv1.PyTorchJobKind:
		templatePath = "dl-training/train_pytorch_default"
	case kubeflowv1.TFJobKind:
		templatePath = "dl-training/train_tf_default"
	case kubeflowv1.MPIJobKind:
		templatePath = "dl-training/train_mpi_default"
	default:
		return nil, fmt.Errorf("unsupported train framework: %s", req.GetTrainFramework())
	}

	job, err := factory.GenerateCR(templatePath, adapter.GetResourceType(), trainingParams)
	if err != nil {
		zap.S().Errorf("Failed to generate job CR: %v", err)
		return nil, err
	}

	switch req.GetTrainFramework() {
	case kubeflowv1.PyTorchJobKind:
		pytorchJob, err := pytorchjob.BuildTrainPyTorchJobTemplate(req, trainDetail, job)
		if err != nil {
			zap.S().Errorf("Failed to build pytorch job template: %v", err)
			return nil, err
		}
		return pytorchJob, nil
	case kubeflowv1.TFJobKind:
		tfJob, err := tfjob.BuildTrainTFJobTemplate(req, trainDetail, job)
		if err != nil {
			zap.S().Errorf("Failed to build tf job template: %v", err)
			return nil, err
		}
		return tfJob, nil
	case kubeflowv1.MPIJobKind:
		mpiJob, err := mpijob.BuildTrainMPIJobTemplate(req, trainDetail, job)
		if err != nil {
			zap.S().Errorf("Failed to build mpi job template: %v", err)
			return nil, err
		}
		return mpiJob, nil
	}

	return nil, fmt.Errorf("unsupported train framework: %s", req.GetTrainFramework())
}
