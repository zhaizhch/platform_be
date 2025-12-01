package handler

import (
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/handler/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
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
) (*kubeflowv1.PyTorchJob, error) {
	// 获取单例工厂实例
	adapter, err := getFactory(factory)
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
		return nil, err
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
		return nil, err
	}

	// 填充数据
	pytorchJob, err := crd.BuildOfflineInferPyTorchJobTemplate(req, result, job, machineModel)
	if err != nil {
		zap.S().Errorf("Failed to build pytorch job template: %v", err)
		return nil, err
	}

	return pytorchJob, nil
}
