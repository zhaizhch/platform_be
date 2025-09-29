package api

import (
	"errors"
)

// --- 哨兵错误 (Sentinel Errors) ---
// These are the "root" errors, used for checking with errors.Is().
var (
	ErrNotFound         = errors.New("not found")
	ErrPermissionDenied = errors.New("permission denied")
	ErrConflict         = errors.New("conflict or stale data")
	ErrValidation       = errors.New("validation failed")
	ErrInvalidData      = errors.New("invalid data in database field")
	ErrInternal         = errors.New("internal error")
	ErrJMRejected       = errors.New("task rejected by JM")
	ErrCommitAfterJM    = errors.New("failed to update task status after JM accepted")
)

// InferServiceState 推理服务状态
// 数值会被保存为 int，与持久化模型中的 state 字段兼容
// 注意：如需变更数值，请同时评估与存量数据、前后端协议的兼容性
// 0: 未指定, 1: 在用, 2: 停用，3: 删除
type InferServiceState int32

const (
	// InferServiceStateUnspecified indicates an unspecified task state.
	InferServiceStateUnspecified ServingTaskState = iota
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

// AcceleratorCacheSize 加速卡资源元信息缓存大小
const AcceleratorCacheSize int32 = 20
