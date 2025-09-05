package api

import (
	"errors"

	"gitlab.bjuci.io/platform-be/internal/common/types"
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
	// ServingDeployModeMulti indicates multi nodes with GPU
	ServingDeployModeMulti
	// ServingDeployModeXpYd indicates xPyD mode
	ServingDeployModeXpYd
	// ServingDeployModeXpYdPool indicates xPyD pool mode (only 1 instance)
	ServingDeployModeXpYdPool
)

// BaseQueryParams base parameters for querying items
type BaseQueryParams struct {
	types.Paging

	// Common Filtering parameters
	Name           string
	OrganizationID types.UUID
	ProjectID      types.UUID
	CreatorID      int64
	States         []int32
}

// ServingTaskQueryParams parameters for querying servingtask items
type ServingTaskQueryParams struct {
	BaseQueryParams
	QueueID      types.UUID
	DeployMode   string
	MachineModel string
	// TODO add more filter
}

// ServingTaskPublishParams parameters for publishing servingtask
type ServingTaskPublishParams struct {
	Name           string
	Description    string
	ScopeType      types.OwnerType
	OrganizationID types.UUID
	ProjectID      types.UUID
	// OwnerID        int64 // not supported now
}

// InferServiceQueryParams parameters for querying inferservice items
type InferServiceQueryParams struct {
	BaseQueryParams

	ModelID             string // 不是UUID，而是served name
	ScopeType           int32
	ScopeID             string
	IncludeSubordinates bool
	// TODO add more filter
}

// InferServiceUpdateParams parameters for updating inferservice
type InferServiceUpdateParams struct {
	Name        string
	Description *string // 如果是nil, 说明不去更新描述
}

// InferServiceReportParams parameters for reporting inferservice items
type InferServiceReportParams struct {
	ScopeType types.OwnerType
	OrgIDs    []types.UUID
	OrgAll    bool
	ProjIDs   []types.UUID
	ProjAll   bool
	OwnerID   int64
}
