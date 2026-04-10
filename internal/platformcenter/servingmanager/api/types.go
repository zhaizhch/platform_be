package api

// InferServiceState 推理服务状态
// 数值会被保存为 int，与持久化模型中的 state 字段兼容
// 注意：如需变更数值，请同时评估与存量数据、前后端协议的兼容性
// 0: 未指定, 1: 在用, 2: 停用，3: 删除
type InferServiceState int32

const (
	// InferServiceStateUnspecified indicates an unspecified task state.
	InferServiceStateUnspecified InferServiceState = iota
	// InferServiceStateOn indicates the task is active.
	InferServiceStateOn
	// InferServiceStateOff indicates the task is disabled.
	InferServiceStateOff
	// InferServiceStateStale indicates the task is marked for deletion.
	InferServiceStateStale
)

// 定义枚举来表示在线推理任务的状态: 未部署/部署中/已部署/部署失败/停止中/scaling

// ServingTaskState 在线推理任务状态
// 数值会被保存为 int，与持久化模型中的 state 字段兼容
// 注意：如需变更数值，请同时评估与存量数据、前后端协议的兼容性
// 0: 未指定, 1: 未部署, 2: 部署失败，3: 部署中, 4: 已部署, 5: 扩缩容中， 6: 停止中
// 若有需要，可在后续扩展更多状态
type ServingTaskState int32

const (
	// ServingTaskStateUnspecified indicates an unspecified task state.
	ServingTaskStateUnspecified ServingTaskState = iota
	// ServingTaskStateNotDeployed indicates the task has not been deployed yet.
	ServingTaskStateNotDeployed
	// ServingTaskStateDeployFailed indicates the task deployment failed.
	ServingTaskStateDeployFailed
	// ServingTaskStateDeploying indicates the task is being deployed.
	ServingTaskStateDeploying
	// ServingTaskStateDeployed indicates the task has been successfully deployed.
	ServingTaskStateDeployed
	// ServingTaskStateScaling indicates the task is currently scaling.
	ServingTaskStateScaling
	// ServingTaskStateStopping indicates the task is in the process of stopping.
	ServingTaskStateStopping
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

// ServingDeployMode 部署模式
type ServingDeployMode int32

const (
	// ServingDeployModeUnspecified indicates an unspecified mode.
	ServingDeployModeUnspecified ServingDeployMode = iota
	// ServingDeployModeSingleCPU indicates single node with CPU
	ServingDeployModeSingleCPU
	// ServingDeployModeSingle indicates single node with GPU
	ServingDeployModeSingle
	// ServingDeployModeMulti indicates multi-node with GPU
	ServingDeployModeMulti
	// ServingDeployModeXpYdPool indicates xPyD pool mode (only 1 instance)
	ServingDeployModeXpYdPool
	// ServingDeployModeXpYdMulti indicates multi-node xPyD pool mode
	ServingDeployModeXpYdMulti
)

// ServingHealthStatus 健康状态：0=未知，1=健康，2=不健康，3=降级
type ServingHealthStatus int32

const (
	// ServingHealthStatusUnknown indicates unknown health status
	ServingHealthStatusUnknown ServingHealthStatus = iota
	// ServingHealthStatusHealthy indicates healthy status
	ServingHealthStatusHealthy
	// ServingHealthStatusUnhealthy indicates unhealthy status
	ServingHealthStatusUnhealthy
	// ServingHealthStatusDegraded indicates degraded status
	ServingHealthStatusDegraded
)

// ServingOngoingStatus 操作状态：0=未知，1=进行中，2=成功，3=失败
type ServingOngoingStatus int32

const (
	// ServingOngoingStatusUnknown indicates unknown health status
	ServingOngoingStatusUnknown ServingOngoingStatus = iota
	// ServingOngoingStatusSending indicates sending status
	ServingOngoingStatusSending
	// ServingOngoingStatusPending indicates waiting status
	ServingOngoingStatusPending
	// ServingOngoingStatusInProgress indicates executing status
	ServingOngoingStatusInProgress
)

// ServingTaskType 任务顶层类型 + 子类型（范围编码）
// 通过数值段同时表达主类型和子类型，支持直接 SQL 过滤和排序，无需独立 sub_type 列。
// 0:   向后兼容（等同 100）
// 1xx: INFERENCE 大类（必须绑定 model_id）
// 2xx: 内部 APP（与 3xx 同属 APP 语义；控制面可限制 endpoint_url 等，数据面仍走 Gateway HTTPRoute）
// 3xx: 通用 APP（禁止 model_id / dataset_refs，必须 custom_backend）
type ServingTaskType int32

const (
	// ServingTaskTypeUnspecified keeps backward compatibility and is treated as inference.
	ServingTaskTypeUnspecified ServingTaskType = 0 // 向后兼容，等同 Inference
	// ServingTaskTypeInference is the default LLM inference task type.
	ServingTaskTypeInference ServingTaskType = 100 // LLM 模型推理（默认）
	// ServingTaskTypeInferenceFunction reserves a model-backed function inference type.
	ServingTaskTypeInferenceFunction ServingTaskType = 101 // 带模型的函数推理（预留，暂不实现）

	// ServingTaskTypeAppInternalDataLabel is an internal data-labeling application (control-plane restrictions apply).
	ServingTaskTypeAppInternalDataLabel ServingTaskType = 200
	// ServingTaskTypeAppInternalJupyter is an internal Jupyter dev environment (control-plane restrictions apply).
	ServingTaskTypeAppInternalJupyter ServingTaskType = 210

	// ServingTaskTypeAppGeneral is the generic application task type.
	ServingTaskTypeAppGeneral ServingTaskType = 300 // 通用自定义应用
	// ServingTaskTypeAppAgent reserves the AI agent application type.
	ServingTaskTypeAppAgent ServingTaskType = 301 // AI Agent
	// ServingTaskTypeAppMCPServer reserves the MCP server application type.
	ServingTaskTypeAppMCPServer ServingTaskType = 302 // MCP 协议服务器
)

// InferenceServingTaskTypeCodes 推理大类 task_type 数值（与 IsInference 一致），供配置排除 STATE MQ 等场景枚举
func InferenceServingTaskTypeCodes() []int32 {
	return []int32{
		int32(ServingTaskTypeUnspecified),
		int32(ServingTaskTypeInference),
		int32(ServingTaskTypeInferenceFunction),
	}
}

// IsInference 是否属于 INFERENCE 大类（1xx 或历史兼容 0）
func (t ServingTaskType) IsInference() bool {
	return t == ServingTaskTypeUnspecified || (t >= 100 && t < 200)
}

// IsApp 是否属于 APP 大类（3xx 或内部 200/210）
func (t ServingTaskType) IsApp() bool {
	return (t >= 300 && t < 400) || t == ServingTaskTypeAppInternalDataLabel || t == ServingTaskTypeAppInternalJupyter
}

// UsesInternalAppControlPlaneRestrictions 内部 APP（200/210）：预留用于控制面策略（如经 Infercenter 的 REST 代理开关等）；数据面仍生成 HTTPRoute。
func (t ServingTaskType) UsesInternalAppControlPlaneRestrictions() bool {
	return t == ServingTaskTypeAppInternalDataLabel || t == ServingTaskTypeAppInternalJupyter
}

// IsGeneralApp 是否通用 APP（3xx 段，与 list 过滤 task_type >= 300 && < 400 一致）
func (t ServingTaskType) IsGeneralApp() bool {
	return t >= 300 && t < 400
}

// AppGatewayKindSegment 数据面网关下 /apps 后的固定二级路径段（其后再接 task_id）。
// 空表示通用形态 /apps/<task_id>/...；非空为 /apps/<segment>/<task_id>/...（与 InferProxy 解析一致）。
func (t ServingTaskType) AppGatewayKindSegment() string {
	switch t {
	case ServingTaskTypeAppInternalDataLabel:
		return "labelstudio"
	case ServingTaskTypeAppInternalJupyter:
		return "jupyter"
	case ServingTaskTypeAppAgent:
		return "agent"
	default:
		return ""
	}
}

// RequiresModel model_id 是否为必填（INFERENCE 大类）
func (t ServingTaskType) RequiresModel() bool { return t.IsInference() }

// ForbidsModel model_id 是否被禁止（仅通用 3xx；内部 200/210 可选绑定模型）
func (t ServingTaskType) ForbidsModel() bool { return t.IsGeneralApp() }

// RequiresCustomBackend custom_backend 是否为必须（APP 大类）
func (t ServingTaskType) RequiresCustomBackend() bool { return t.IsApp() }

// NeedsModelStorage 是否需要挂载模型存储卷
func (t ServingTaskType) NeedsModelStorage() bool { return t.IsInference() }

// ShouldExposeMetrics 是否默认暴露 Prometheus /metrics（INFERENCE 默认开，APP 默认关）
func (t ServingTaskType) ShouldExposeMetrics() bool { return t.IsInference() }

// AcceleratorCacheSize 加速卡资源元信息缓存大小
const AcceleratorCacheSize int32 = 20

// ContainerHealthInfo 容器级别的健康状态信息
type ContainerHealthInfo struct {
	ContainerName  string
	HealthyCount   int
	UnhealthyCount int
}

// WorkloadHealthInfo 工作负载的健康状态信息
type WorkloadHealthInfo struct {
	WorkloadID     string
	JobID          string
	HealthyCount   int
	UnhealthyCount int
	// ContainerHealth 按容器名统计的健康状态
	ContainerHealth map[string]*ContainerHealthInfo
}

const (
	// HeaderRoutingStrategy Request & Target Headers
	HeaderRoutingStrategy = "routing-strategy"

	// RoutingStrategyPD pd Routing Strategy Name
	RoutingStrategyPD = "pd"
)
