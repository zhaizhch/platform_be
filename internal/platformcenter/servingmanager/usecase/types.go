package usecase

import (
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
	api.InferServicePO

	Creator      string `json:"creator"`      // 创建者用户名
	Organization string `json:"organization"` // 组织名
	Project      string `json:"project"`      // 项目名
	Owner        string `json:"owner"`        // 所属者用户名
}

// InferServiceDetail defines detail information of inference service
type InferServiceDetail struct {
	InferService

	RuntimeInfo map[string]any `json:"runtime_info,omitempty"` // vLLM启动后通过/v1/model获得的运行信息
}

// parallelParams 并行参数结构
type parallelParams struct {
	// 单实例模式参数
	tensorParallelSize   int32
	pipelineParallelSize int32
	// PD分离模式参数
	prefillTensorParallelSize   int32
	prefillPipelineParallelSize int32
	decoderTensorParallelSize   int32
	decoderPipelineParallelSize int32
	// 是否为PD分离模式
	isPDSeparated bool
}
