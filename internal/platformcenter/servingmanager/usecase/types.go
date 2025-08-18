package usecase

import (
	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
)

// 定义枚举来表示在线推理任务的状态: 未部署/部署中/已部署/部署失败/停止中/scaling

// ServingTaskState 在线推理任务状态
// 数值会被保存为 int，与持久化模型中的 state 字段兼容
// 注意：如需变更数值，请同时评估与存量数据、前后端协议的兼容性
// 0: 未指定, 1: 未部署, 2: 部署失败，3: 部署中, 4: 已部署, 5: 扩缩容中， 6: 停止中
// 若有需要，可在后续扩展更多状态
type ServingTaskState int

const (
	ServingTaskStateUnspecified  ServingTaskState = iota // 未指定
	ServingTaskStateNotDeployed                          // 未部署
	ServingTaskStateDeployFailed                         // 部署失败
	ServingTaskStateDeploying                            // 部署中
	ServingTaskStateDeployed                             // 已部署
	ServingTaskStateScaling                              // 扩缩容中 (scaling)
	ServingTaskStateStopping                             // 停止中
)

// String 返回该状态的英文标识
func (s ServingTaskState) String() string {
	switch s {
	case ServingTaskStateUnspecified:
		return "unspecified"
	case ServingTaskStateNotDeployed:
		return "undeployed"
	case ServingTaskStateDeploying:
		return "deploying"
	case ServingTaskStateDeployed:
		return "deployed"
	case ServingTaskStateDeployFailed:
		return "deploy_failed"
	case ServingTaskStateStopping:
		return "stopping"
	case ServingTaskStateScaling:
		return "scaling"
	default:
		return "unspecified"
	}
}

// ServingTask 在线推理任务的对象
type ServingTask struct {
	api.ServingTaskPO

	ModelInfo     *ModelInfo
	Resources     *ServingResourceDemand
	ServiceConfig *ServingConfig
	DataPlaneInfo *DataplaneInfo
	LastReplicas  *ServingScaleInfo
}

// ModelInfo 模型信息定义
type ModelInfo struct {
	ID         string            `json:"id"`
	Revision   string            `json:"revision"`
	Type       string            `json:"type"`
	ServedName string            `json:"served_name"`
	Attributes map[string]string `json:"attributes"`
}

// ServingScaleInfo 服务扩缩容信息
type ServingScaleInfo struct {
	Replicas     int32 `json:"replicas"`
	PReplicas    int32 `json:"p_replicas"`
	DReplicas    int32 `json:"d_replicas"`
	MinReplicas  int32 `json:"min_replicas"`
	MinPReplicas int32 `json:"min_p_replicas"`
	MinDReplicas int32 `json:"min_d_replicas"`
}

// InstanceResourceDemand 单实例资源需求
type InstanceResourceDemand struct {
	Nodes           int32                            `json:"nodes"`
	ResourcePerNode *commonapi.ComputingResourceSpec `json:"resource_per_node"`
}

// PDInstanceResourceDemand P/D分离模式的资源需求
type PDInstanceResourceDemand struct {
	PReplicas int32                   `json:"p_replicas"`
	Prefill   *InstanceResourceDemand `json:"prefill"`
	DReplicas int32                   `json:"d_replicas"`
	Decoder   *InstanceResourceDemand `json:"decoder"`
}

// ServingResourceDemand 服务资源需求定义
type ServingResourceDemand struct {
	QueueID  string `json:"queue_id"`
	Priority string `json:"priority"`
	// 只会有一个不为 nil
	Resource *InstanceResourceDemand   `json:"resource,omitempty"`
	Roleset  *PDInstanceResourceDemand `json:"roleset,omitempty"`
}

// ServingConfig 服务配置参数
type ServingConfig struct {
	RuntimeName  string            `json:"runtime_name"`
	RuntimeImage string            `json:"runtime_image"`
	UserLauncher string            `json:"user_launcher"`
	UserArgs     []string          `json:"user_args"`
	UserEnvs     map[string]string `json:"user_envs"`
	VllmParams   map[string]any    `json:"vllm_params"`
}

// DataplaneInfo 数据平面运行信息
type DataplaneInfo struct {
	Endpoint string `json:"endpoint"`
	Status   int32  `json:"status"`
}

// InferService 发布推理服务的对象
type InferService struct {
	api.InferServicePO

	ModelInfo *ModelInfo
}
