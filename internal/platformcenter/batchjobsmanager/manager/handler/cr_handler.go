package handler

import (
	"fmt"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager/crd"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
)

var (
	factoryOnce sync.Once
	factory     *runtime.FactoryWithAdapter
	factoryErr  error
)

// getFactory 获取单例工厂实例
func getFactory() (*runtime.FactoryWithAdapter, error) {
	factoryOnce.Do(func() {
		factory, factoryErr = runtime.NewFactoryWithAdapter("../../template")
	})
	return factory, factoryErr
}

// BuildBatchJobCR 构建BatchJob的CR
func BuildBatchJobCR(req *pb.CreateBatchJobRequest,
	result *entity.BatchJobsEntity,
) (*kubeflowv1.PyTorchJob, error) {
	// 获取单例工厂实例
	factory, err := getFactory()
	if err != nil {
		zap.S().Errorf("Failed to create factory: %v", err)
		return nil, err
	}

	// 训练参数
	batchJobParams := map[string]any{
		"train_id":        result.JobID.String(),
		"project_id":      req.GetHeader().GetContext().GetProjectId(),
		"user_id":         fmt.Sprintf("%d", req.GetHeader().GetUser().GetId()),
		"train_framework": common.TrainFrameworkMap[kubeflowv1.PyTorchJobFrameworkName],
		"job_type":        req.JobType,
		"parallelism":     int32(4),
		"runtime_name":    "", // 根据需要填充实际值
	}

	// 构建模版
	job, err := factory.GenerateCR("batch-job/batch_job_default", req.JobType, batchJobParams)
	if err != nil {
		zap.S().Errorf("Failed to generate job CR: %v", err)
		return nil, err
	}

	// 填充数据
	pytorchJob, err := crd.BuildTrainPyTorchJobTemplate(req, result, job)
	if err != nil {
		zap.S().Errorf("Failed to build pytorch job template: %v", err)
		return nil, err
	}

	return pytorchJob, nil
}
