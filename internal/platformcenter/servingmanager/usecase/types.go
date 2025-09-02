package usecase

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
)

// ServingTaskListItem 在线推理任务的列表对象
type ServingTaskListItem struct {
	api.ServingTaskInfo

	Organization string `json:"organization"` // 组织名
	Project      string `json:"project"`      // 项目名
	Creator      string `json:"creator"`      // 创建者用户名
}

// ServingTask 在线推理任务的详细信息对象
type ServingTask struct {
	api.ServingTaskPO

	Organization string `json:"organization"` // 组织名
	Project      string `json:"project"`      // 项目名
	Creator      string `json:"creator"`      // 创建者用户名
}

// InferService 发布推理服务的对象
type InferService struct {
	types.BaseModel

	Name           string          `json:"name"`             // 服务名称
	InferServingID types.UUID      `json:"infer_serving_id"` // 关联的推理服务ID
	ScopeType      types.OwnerType `json:"scope_type"`       // 作用域类型
	State          int32           `json:"state"`            // 服务状态
	CreatorID      int64           `json:"creator_id"`       // 创建者用户ID
	Creator        string          `json:"creator"`          // 创建者用户名
	OrganizationID types.UUID      `json:"organization_id"`  // 组织ID
	Organization   string          `json:"organization"`     // 组织名
	ProjectID      types.UUID      `json:"project_id"`       // 项目ID
	Project        string          `json:"project"`          // 项目名
	ModelInfo      *api.ModelInfo  `json:"model"`
}

// InferServiceDetail defines detail information of inference service
type InferServiceDetail struct {
	InferService

	Description *string        `json:"description,omitempty"`
	RuntimeInfo map[string]any `json:"runtime_info,omitempty"` // vLLM启动后通过/v1/model获得的运行信息
}
