package handler

import (
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/handler/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/trainutils"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

var (
	factoryOnce  sync.Once
	batchAdapter *BatchJobAdapter
	factoryErr   error
)

// getFactory 获取单例工厂实例
func getFactory(factory *runtime.FactoryWithAdapter) (*BatchJobAdapter, error) {
	factoryOnce.Do(func() {
		batchAdapter = NewBatchJobAdapter()
		factory.RegisterAdapter(batchAdapter.GetResourceType(), batchAdapter)
	})
	return batchAdapter, factoryErr
}

// BatchJobAdapter 实现了CRAdapter接口，用于构建训练任务对象
type BatchJobAdapter struct{}

// NewBatchJobAdapter 创建新的TrainingAdapter实例
func NewBatchJobAdapter() *BatchJobAdapter {
	return &BatchJobAdapter{}
}

// BuildCR 根据模版渲染结果构建训练对象
func (ta *BatchJobAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
	// 根据job_type参数确定要构建的对象类型
	jobType, _ := params["job_type"].(string)
	zap.S().Debugf("Building %s job CR with params: %+v", jobType, params)

	return templateBytes, nil
}

// GetResourceType 返回此适配器处理的资源类型
func (ta *BatchJobAdapter) GetResourceType() string {
	return "batchJob"
}

// ValidateParams 验证参数是否符合要求
func (ta *BatchJobAdapter) ValidateParams(params map[string]any) error {
	required := []string{"train_id", "project_id", "user_id"}

	for _, field := range required {
		if _, exists := params[field]; !exists {
			return fmt.Errorf("missing required parameter: %s", field)
		}
	}

	return nil
}

// BuildBatchJobCR 构建BatchJob的CR
func BuildBatchJobCR(req *pb.CreateBatchJobRequest,
	result *entity.BatchJobsEntity,
	factory *runtime.FactoryWithAdapter,
	machineModel *pbquota.PhysicalMachineModel,
) (*kubeflowv1.PyTorchJob, *corev1.Secret, error) {
	// 获取单例工厂实例
	var secret *corev1.Secret
	adapter, err := getFactory(factory)
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
		return nil, nil, err
	}

	// 训练参数
	batchJobParams := map[string]any{
		"train_id":        result.JobID.String(),
		"project_id":      req.GetHeader().GetContext().GetProjectId(),
		"user_id":         fmt.Sprintf("%d", req.GetHeader().GetUser().GetId()),
		"train_framework": api.TrainFrameworkMap[kubeflowv1.PyTorchJobFrameworkName],
		"job_type":        req.JobType,
		"parallelism":     int32(4),
		"runtime_name":    result.RunResult.RuntimeInfo.Name, // 根据需要填充实际值
	}

	// 构建模版
	job, err := factory.GenerateCR("dl-training/train_pytorch_default", adapter.GetResourceType(), batchJobParams)
	if err != nil {
		zap.S().Errorf("Failed to generate job CR: %v", err)
		return nil, nil, err
	}

	// 填充数据
	pytorchJob, err := crd.BuildOfflineInferPyTorchJobTemplate(req, result, job, machineModel)
	if err != nil {
		zap.S().Errorf("Failed to build pytorch job template: %v", err)
		return nil, nil, err
	}

	// 挂载网盘
	secret, err = handlePersonalStorageCodeSource(req, result, factory, adapter)
	if err != nil {
		return nil, nil, err
	}

	return pytorchJob, secret, nil
}

// handlePersonalStorageCodeSource 处理个人存储代码源的情况
func handlePersonalStorageCodeSource(req *pb.CreateBatchJobRequest,
	result *entity.BatchJobsEntity,
	factory *runtime.FactoryWithAdapter,
	adapter *BatchJobAdapter,
) (*corev1.Secret, error) {
	var secret *corev1.Secret

	// 只有当代码源是个人存储时才处理
	if req.GetTrainCodeConfig().GetCodeSource() != types.CodeSourceList[1] {
		return nil, nil
	}

	config := trainutils.GetTrainConfig()
	storageID := result.RunResult.StorageTokenInfo.ID
	storageKey := result.RunResult.StorageTokenInfo.TaskAPIKey
	// secret参数
	secretParams := map[string]any{
		"train_id":          result.JobID.String(),
		"project_id":        result.ProjectID.String(),
		"user_id":           fmt.Sprintf("%d", req.GetHeader().GetUser().GetId()),
		"namespace":         config.Pod.Namespace,
		"task_api_key":      storageKey,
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
	secretBytes, ok := secretOrigin.([]byte)
	if !ok {
		zap.S().Error("Failed to convert secretOrigin to []byte")
		return nil, fmt.Errorf("failed to convert secretOrigin to []byte")
	}

	secret = &corev1.Secret{}
	if err := yaml.Unmarshal(secretBytes, secret); err != nil {
		zap.S().Errorf("Failed to unmarshal secret YAML to Secret object: %v", err)
		return nil, fmt.Errorf("failed to unmarshal secret YAML to Secret object: %w", err)
	}

	return secret, nil
}
