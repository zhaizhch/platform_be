package usecase

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
)

// ServingTaskListItem 在线推理任务的列表对象
type ServingTaskListItem struct {
	api.ServingTaskInfo

	Organization string `json:"organization"` // 组织名
	Project      string `json:"project"`      // 项目名
	QueueName    string `json:"queue_name"`   // 队列名字
	Creator      string `json:"creator"`      // 创建者用户名
}

// ServingTask 在线推理任务的详细信息对象
type ServingTask struct {
	api.ServingTaskPO

	Organization string `json:"organization"` // 组织名
	Project      string `json:"project"`      // 项目名
	QueueName    string `json:"queue_name"`   // 队列名字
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

// AcceleratorCacheSize 加速卡资源元信息缓存大小
const AcceleratorCacheSize int32 = 20
