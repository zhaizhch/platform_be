package usecase

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
)

// ServingTaskListItem 在线推理任务的列表对象
type ServingTaskListItem struct {
	api.ServingTaskInfo

	Organization string `json:"organization"` // 组织名
	Project      string `json:"project"`      // 项目名
	Creator      string `json:"creator"`      // 创建者用户名}
}

// ServingTask 在线推理任务的详细信息对象
type ServingTask struct {
	api.ServingTaskPO

	Organization string `json:"organization"` // 组织名
	Project      string `json:"project"`      // 项目名
	Creator      string `json:"creator"`      // 创建者用户名}
}
