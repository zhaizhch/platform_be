package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"

	"go.uber.org/zap"
	k8sapps "k8s.io/api/apps/v1"
	"sigs.k8s.io/yaml"
)

// DeploymentAdapter 实现了CRAdapter接口，用于构建Deployment对象
type DeploymentAdapter struct{}

// NewDeploymentAdapter 创建新的DeploymentAdapter实例
func NewDeploymentAdapter() *DeploymentAdapter {
	return &DeploymentAdapter{}
}

// BuildCR 根据模版渲染结果构建Deployment对象
func (da *DeploymentAdapter) BuildCR(renderedBytes []byte, params map[string]any) (any, error) {
	_ = params // 没有额外需要处理的参数

	var deployment k8sapps.Deployment
	if err := yaml.Unmarshal(renderedBytes, &deployment); err != nil {
		zap.S().Errorf("Invalid YAML:\n%s", string(renderedBytes))
		return nil, fmt.Errorf("failed to unmarshal YAML to Deployment: %w", err)
	}

	return &deployment, nil
}

// GetResourceType 返回此适配器处理的资源类型
func (da *DeploymentAdapter) GetResourceType() string {
	return "DEPLOYMENT"
}

// ValidateParams 验证参数是否符合要求
func (da *DeploymentAdapter) ValidateParams(params map[string]any) error {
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

// 确保DeploymentAdapter实现了CRAdapter接口
var _ runtime.CRAdapter = (*DeploymentAdapter)(nil)
