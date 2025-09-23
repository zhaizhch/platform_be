package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"

	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
	"go.uber.org/zap"
	"sigs.k8s.io/yaml"
)

// StormServiceAdapter 实现了CRAdapter接口，用于构建PD分离需要的StormService对象
type StormServiceAdapter struct{}

// NewStormServiceAdapter 创建新的StormServiceAdapter实例
func NewStormServiceAdapter() *StormServiceAdapter {
	return &StormServiceAdapter{}
}

// BuildCR 根据模版渲染结果构建StormService对象
func (da *StormServiceAdapter) BuildCR(renderedBytes []byte, params map[string]any) (any, error) {
	_ = params // 没有额外需要处理的参数

	var StormService orchestration.StormService
	if err := yaml.Unmarshal(renderedBytes, &StormService); err != nil {
		zap.S().Errorf("Invalid YAML:\n%s", string(renderedBytes))
		return nil, fmt.Errorf("failed to unmarshal YAML to StormService: %w", err)
	}

	return &StormService, nil
}

// GetResourceType 返回此适配器处理的资源类型
func (da *StormServiceAdapter) GetResourceType() string {
	// TODO - 需要修改为common里的JobK8sObjectTypeStormService
	return "STORM_SERVICE"
}

// ValidateParams 验证参数是否符合要求
func (da *StormServiceAdapter) ValidateParams(params map[string]any) error {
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

// 确保StormServiceAdapter实现了CRAdapter接口
var _ runtime.CRAdapter = (*StormServiceAdapter)(nil)
