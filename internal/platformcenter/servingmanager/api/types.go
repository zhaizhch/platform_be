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
)

// InferServiceState 推理服务状态
// 数值会被保存为 int，与持久化模型中的 state 字段兼容
// 注意：如需变更数值，请同时评估与存量数据、前后端协议的兼容性
// 0: 未指定, 1: 在用, 2: 停用，3: 删除

type InferServiceState int32

const (
	InferServiceStateUnspecified ServingTaskState = iota // 未指定
	InferServiceStateOn                                  // 在用
	InferServiceStateOff                                 // 停用
	InferServiceStateStale                               // 删除
)

// 定义枚举来表示在线推理任务的状态: 未部署/部署中/已部署/部署失败/停止中/scaling

// ServingTaskState 在线推理任务状态
// 数值会被保存为 int，与持久化模型中的 state 字段兼容
// 注意：如需变更数值，请同时评估与存量数据、前后端协议的兼容性
// 0: 未指定, 1: 未部署, 2: 部署失败，3: 部署中, 4: 已部署, 5: 扩缩容中， 6: 停止中
// 若有需要，可在后续扩展更多状态
type ServingTaskState int32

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

type ServingDeployMode int

const (
	ServingDeployModeUnspecified ServingDeployMode = iota // 未指定
	ServingDeployModeSingleCpu                            // 单CPU节点
	ServingDeployModeSingle                               // 单节点
	ServingDeployModeMulti                                // 多节点
	ServingDeployModeXpYd                                 // PD分离
	ServingDeployModeXpYdPool                             // PD分离池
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
	//TODO add more filter
}

// InferServiceQueryParams parameters for querying inferservice items
type InferServiceQueryParams struct {
	BaseQueryParams
	ServingID types.UUID
	ScopeType int32
	ScopeID   string
	//TODO add more filter
}

// ServingTaskCreateParams parameters for creating servingtask
type ServingTaskCreateParams struct{}
