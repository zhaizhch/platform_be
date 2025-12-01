package handler

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func init() {
	// 初始化zap日志记录器，防止测试过程中出现nil pointer
	logger, _ := zap.NewDevelopment()
	zap.ReplaceGlobals(logger)
}

// 测试BatchJobAdapter的构造函数
func TestNewBatchJobAdapter(t *testing.T) {
	adapter := NewBatchJobAdapter()
	assert.NotNil(t, adapter)
}

// 测试BatchJobAdapter的GetResourceType方法
func TestBatchJobAdapter_GetResourceType(t *testing.T) {
	adapter := NewBatchJobAdapter()
	resourceType := adapter.GetResourceType()
	assert.Equal(t, "batchJob", resourceType)
}

// 测试BatchJobAdapter的ValidateParams方法
func TestBatchJobAdapter_ValidateParams(t *testing.T) {
	adapter := NewBatchJobAdapter()

	t.Run("valid parameters", func(t *testing.T) {
		params := map[string]any{
			"train_id":   "train-123",
			"project_id": "project-456",
			"user_id":    "user-789",
		}
		err := adapter.ValidateParams(params)
		assert.NoError(t, err)
	})

	t.Run("missing train_id", func(t *testing.T) {
		params := map[string]any{
			"project_id": "project-456",
			"user_id":    "user-789",
		}
		err := adapter.ValidateParams(params)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing required parameter: train_id")
	})

	t.Run("missing project_id", func(t *testing.T) {
		params := map[string]any{
			"train_id": "train-123",
			"user_id":  "user-789",
		}
		err := adapter.ValidateParams(params)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing required parameter: project_id")
	})

	t.Run("missing user_id", func(t *testing.T) {
		params := map[string]any{
			"train_id":   "train-123",
			"project_id": "project-456",
		}
		err := adapter.ValidateParams(params)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing required parameter: user_id")
	})
}

// 测试BatchJobAdapter的BuildCR方法
func TestBatchJobAdapter_BuildCR(t *testing.T) {
	adapter := NewBatchJobAdapter()

	t.Run("build CR with template bytes", func(t *testing.T) {
		templateBytes := []byte("test template content")
		params := map[string]any{
			"job_type": "infer_offline",
		}

		result, err := adapter.BuildCR(templateBytes, params)
		assert.NoError(t, err)
		assert.Equal(t, templateBytes, result)
	})
}

// 测试训练框架映射（附加测试）
func TestTrainFrameworkMap(t *testing.T) {
	// 确保训练框架映射包含PyTorch
	framework, exists := api.TrainFrameworkMap[kubeflowv1.PyTorchJobFrameworkName]
	assert.True(t, exists)
	assert.NotEmpty(t, framework)
}
