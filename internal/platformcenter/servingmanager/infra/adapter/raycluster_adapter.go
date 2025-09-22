package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"

	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
	"go.uber.org/zap"
	"sigs.k8s.io/yaml"
)

// RayClusterAdapter 实现了CRAdapter接口，用于构建RayClusterFleet对象
type RayClusterAdapter struct{}

// NewRayClusterAdapter 创建新的RayClusterAdapter实例
func NewRayClusterAdapter() *RayClusterAdapter {
	return &RayClusterAdapter{}
}

// BuildCR 根据模版渲染结果构建RayClusterFleet对象
func (da *RayClusterAdapter) BuildCR(renderedBytes []byte, params map[string]any) (any, error) {
	_ = params // 没有额外需要处理的参数

	var rayClusterFleet orchestration.RayClusterFleet
	if err := yaml.Unmarshal(renderedBytes, &rayClusterFleet); err != nil {
		zap.S().Errorf("Invalid YAML:\n%s", string(renderedBytes))
		return nil, fmt.Errorf("failed to unmarshal YAML to RayClusterFleet: %w", err)
	}

	return &rayClusterFleet, nil
}

// GetResourceType 返回此适配器处理的资源类型
func (da *RayClusterAdapter) GetResourceType() string {
	// TODO - 需要修改为common里的JobK8sObjectTypeRayClusterFleet
	return "RAY_CLUSTER_FLEET"
}

// ValidateParams 验证参数是否符合要求
func (da *RayClusterAdapter) ValidateParams(params map[string]any) error {
	required := []string{
		"model_id", "serv_id", "project_id", "user_id",
		"workload_name", "runtime_name", "queue_id",
	}

	for _, field := range required {
		if _, exists := params[field]; !exists {
			return fmt.Errorf("missing required parameter: %s", field)
		}
	}

	return nil
}

// 确保RayClusterAdapter实现了CRAdapter接口
var _ runtime.CRAdapter = (*RayClusterAdapter)(nil)
