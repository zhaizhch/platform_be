package handler

import (
	"encoding/base64"
	"fmt"
	"sync"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/finetune"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/mpijob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/pytorchjob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/crd/tfjob"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

var (
	factoryOnce  sync.Once
	trainAdapter *TrainingAdapter
	factoryErr   error
)

// getFactory 获取单例工厂实例
func getFactory(factory *runtime.FactoryWithAdapter) (*TrainingAdapter, error) {
	factoryOnce.Do(func() {
		trainAdapter = NewTrainingAdapter()
		factory.RegisterAdapter(trainAdapter.GetResourceType(), trainAdapter)
	})
	return trainAdapter, factoryErr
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
	factory *runtime.FactoryWithAdapter,
	machineModel *pbquota.PhysicalMachineModel,
) (*kubeflowv1.PyTorchJob, *corev1.Secret, error) {
	// 获取单例工厂实例
	adapter, err := getFactory(factory)
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
		return nil, nil, fmt.Errorf("failed to create factory: %w", err)
	}

	// 训练参数
	trainingParams := map[string]any{
		"train_id":        trainDetail.TrainID.String(),
		"project_id":      req.GetHeader().GetContext().GetProjectId(),
		"user_id":         fmt.Sprintf("%d", req.GetHeader().GetUser().GetId()),
		"train_framework": kubeflowv1.PyTorchJobKind,
		"job_type":        req.JobType,
		"parallelism":     int32(4),
		"username":        req.GetHeader().GetUser().GetUsername(),
		"organization_id": req.GetHeader().GetContext().GetOrganizationId(),
		"runtime_name":    trainDetail.TrainResults.RuntimeInfo.Name, // 根据需要填充实际值
	}

	// 生成Job CR（需要先注册training适配器）
	job, err := factory.GenerateCR("dl-training/finetune_default", adapter.GetResourceType(), trainingParams)
	if err != nil {
		zap.S().Errorf("Failed to generate job CR: %v", err)
		return nil, nil, fmt.Errorf("failed to generate job CR: %w", err)
	}

	pytorchJob, err := finetune.BuildPyTorchJobTemplate(req, trainDetail, job, machineModel)
	if err != nil {
		zap.S().Errorf("Failed to build pytorch job template: %v", err)
		return nil, nil, fmt.Errorf("failed to build pytorch job template: %w", err)
	}
	zap.S().Debugf("Generated job CR: %+v", pytorchJob)

	secret, err := generateSecretCR(
		trainDetail.TrainID.String(),
		req.GetHeader().GetContext().GetProjectId(),
		req.GetHeader().GetUser().GetId(),
		trainDetail.TrainResults.TaskKeyInfo.TaskAPIKey,
		nil,
		adapter,
		factory)
	if err != nil {
		return nil, nil, err
	}

	return pytorchJob, secret, nil
}

// generateSecretCR generates a Kubernetes Secret object from template
func generateSecretCR(
	trainID string,
	projectID string,
	userID int64,
	taskAPIKey string,
	storageInfo *commonapi.TaskKeyInfo,
	adapter *TrainingAdapter,
	factory *runtime.FactoryWithAdapter,
) (*corev1.Secret, error) {
	config := trainutils.GetTrainConfig()
	var storageID, storageKey string
	if storageInfo != nil {
		storageID = storageInfo.ID
		storageKey = storageInfo.TaskAPIKey
	}
	// secret参数
	secretParams := map[string]any{
		"train_id":          trainID,
		"project_id":        projectID,
		"user_id":           fmt.Sprintf("%d", userID),
		"task_api_key":      base64.StdEncoding.EncodeToString([]byte(taskAPIKey)),
		"namespace":         config.Pod.Namespace,
		"access_key_id":     storageID,
		"secret_access_key": storageKey,
	}
	// 生成secret CR
	secretOrigin, err := factory.GenerateCR("dl-training/secret_default",
		adapter.GetResourceType(), secretParams)
	if err != nil {
		zap.S().Errorf("Failed to generate secret CR: %v", err)
		return nil, fmt.Errorf("failed to generate secret CR: %w", err)
	}

	// 将返回的YAML字节数据转换为Kubernetes Secret对象
	var secret *corev1.Secret
	if secretBytes, ok := secretOrigin.([]byte); ok {
		secret = &corev1.Secret{}
		if err := yaml.Unmarshal(secretBytes, secret); err != nil {
			zap.S().Errorf("Failed to unmarshal secret YAML to Secret object: %v", err)
			return nil, fmt.Errorf("failed to unmarshal secret YAML to Secret object: %w", err)
		}
	} else {
		zap.S().Error("Failed to convert secretOrigin to []byte")
		return nil, fmt.Errorf("failed to convert secretOrigin to []byte")
	}

	return secret, nil
}

// BuildTrainJobCR 构建训练任务 使用kubeflow 支持pytorchjob tfjob mpijob
func BuildTrainJobCR(req *pb.CreateTrainingsTaskRequest,
	trainDetail *entity.TrainDetailEntity,
	factory *runtime.FactoryWithAdapter,
	machineModel *pbquota.PhysicalMachineModel,
) (interface{}, *corev1.Secret, error) {
	// 获取单例工厂实例
	adapter, err := getFactory(factory)
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
		return nil, nil, err
	}

	// 训练参数
	trainingParams := map[string]any{
		"train_id":        trainDetail.TrainID.String(),
		"project_id":      req.GetHeader().GetContext().GetProjectId(),
		"user_id":         fmt.Sprintf("%d", req.GetHeader().GetUser().GetId()),
		"train_framework": api.TrainFrameworkMap[req.GetTrainFramework()],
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
		return nil, nil, fmt.Errorf("unsupported train framework: %s", req.GetTrainFramework())
	}

	job, err := factory.GenerateCR(templatePath, adapter.GetResourceType(), trainingParams)
	if err != nil {
		zap.S().Errorf("Failed to generate job CR: %v", err)
		return nil, nil, err
	}

	secret, err := generateSecretCR(
		trainDetail.TrainID.String(),
		req.GetHeader().GetContext().GetProjectId(),
		req.GetHeader().GetUser().GetId(),
		trainDetail.TrainResults.TaskKeyInfo.TaskAPIKey,
		&trainDetail.TrainResults.StorageTokenInfo,
		adapter,
		factory)
	if err != nil {
		return nil, nil, err
	}

	switch req.GetTrainFramework() {
	case kubeflowv1.PyTorchJobKind:
		pytorchJob, err := pytorchjob.BuildTrainPyTorchJobTemplate(req, trainDetail, job, machineModel)
		if err != nil {
			zap.S().Errorf("Failed to build pytorch job template: %v", err)
			return nil, nil, err
		}
		return pytorchJob, secret, nil
	case kubeflowv1.TFJobKind:
		tfJob, err := tfjob.BuildTrainTFJobTemplate(req, trainDetail, job, machineModel)
		if err != nil {
			zap.S().Errorf("Failed to build tf job template: %v", err)
			return nil, nil, err
		}
		return tfJob, secret, nil
	case kubeflowv1.MPIJobKind:
		mpiJob, err := mpijob.BuildTrainMPIJobTemplate(req, trainDetail, job, machineModel)
		if err != nil {
			zap.S().Errorf("Failed to build mpi job template: %v", err)
			return nil, nil, err
		}
		return mpiJob, secret, nil
	}

	return nil, nil, fmt.Errorf("unsupported train framework: %s", req.GetTrainFramework())
}
