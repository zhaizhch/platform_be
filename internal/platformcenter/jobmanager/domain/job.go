// Package domain 定义领域模型
package domain

import (
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/pkg/errors"
	"gorm.io/gorm"
)

// Job 核心实体任务Job的定义
type Job struct {
	types.BaseModel
	// Metadata 元数据
	Metadata JobMeta `gorm:"embedded"`
	// Spec 任务规格
	Spec JobSpec `gorm:"embedded"`
	// Status 任务状况
	Status JobStatus `gorm:"embedded"`
	// Lock 内存锁，更新缓存中的job用
	Lock sync.Mutex `gorm:"-"`
}

// TableName returns table name
func (*Job) TableName() string {
	return "jobs"
}

// 任务相关的其他结构体的定义
type (
	// JobMeta 任务元数据
	JobMeta struct {
		// Name 任务名称
		Name string
		// QueueName 任务所属队列的名称
		QueueName string
		// WorkloadID 负载ID
		WorkloadID types.UUID
		// WorkloadType 负载类型
		WorkloadType WorkloadType
		// Ownership 所有权
		Ownership Ownership `gorm:"embedded"`
		// QuotaID 配额ID
		// QuotaID types.UUID
		// Priority 任务优先级
		Priority JobPriority
		// ResourceRefs 引用的资源(模型/数据集)列表
		ResourceRefs []VersionedResource `gorm:"-"`
	}

	// Ownership 拥有权相关属性
	Ownership struct {
		// OwnerID 创建者用户ID
		OwnerID int64
		// QueueID 所属队列ID
		QueueID types.UUID
		// ProjectID 所属项目ID
		ProjectID types.UUID
		// OrganizationID 所属组织ID
		OrganizationID types.UUID
		// ClusterID 所属平台ID
		ClusterID types.UUID
	}

	// JobSpec 任务规格
	JobSpec struct {
		// K8sObjects k8s对象列表
		K8sObjects types.WrappedK8sObjects `gorm:"type:jsonb"`
		// JobQuotaRequestDetail 任务配额申请详情
		JobQuotaRequestDetail JobQuotaRequest `gorm:"type:jsonb"`
	}

	// JobStatus 任务状况
	JobStatus struct {
		// State 任务状态
		State JobState
		// StateReason 任务状态原因
		StateReason string
		// StateMessage 任务状态消息
		StateMessage string
		// ReadyReplicas 是推理服务中可用副本的数量
		ReadyReplicas int32
		// ReplicaStatus 副本状况
		ReplicaStatus types.ReplicaStatus
		// StartedAt 任务开始时间(进入SCHEDULED状态的时间)，只读
		StartedAt *time.Time
		// FinishedAt 任务结束时间(进入SUCCEEDED或FAILED或STOPPED状态的时间)，只读
		FinishedAt *time.Time
		// PrunedAt 任务失败后资源被(延时)清理的时间
		PrunedAt *time.Time

		// LatestOp 最近的操作
		LatestOp *JobOperation `gorm:"-"`
		// LatestOpID 最近的操作的ID，冗余字段，方便查库
		LatestOpID types.UUID
	}

	// JobStateExt 封装了任务状态、状态原因和状态消息
	JobStateExt struct {
		// State 任务状态
		State JobState
		// StateReason 任务状态原因
		StateReason string
		// StateMessage 任务状态消息
		StateMessage string
	}

	// WorkloadType 负载类型，以同名proto定义为准
	WorkloadType string
	// JobPriority 任务优先级，以同名proto定义为准
	JobPriority string

	// JobState 任务状态
	JobState string
)

// Workloads 负载类型常量
const (
	WorkloadTypeTraining     WorkloadType = "TRAINING"
	WorkloadTypeInfer        WorkloadType = "INFER"
	WorkloadTypeDsPreprocess WorkloadType = "DS_PREPROCESS"
	WorkloadTypeBatchInfer   WorkloadType = "BATCH_INFER"
	WorkloadTypeTrainingFT   WorkloadType = "TRAINING_FT"
	// WorkloadTypeAppGeneral 通用 APP 服务（Serving 3xx）
	WorkloadTypeAppGeneral WorkloadType = "APP_GENERAL"
	// WorkloadTypeAppWorkspace 工作区 / 开发环境类 APP（Serving 210）
	WorkloadTypeAppWorkspace WorkloadType = "APP_WORKSPACE" // #nosec G101 -- workload type enum string, not a credential
	// WorkloadTypeAppLabelStudio 标注工坊类 APP（Serving 200）
	WorkloadTypeAppLabelStudio WorkloadType = "APP_LABELSTUDIO"
	// WorkloadTypeImageSave 镜像保存负载
	WorkloadTypeImageSave WorkloadType = "IMAGE_SAVE"
)

// Columns 定义db中任务各属性对应的列名
const (
	ColumnK8sObjects = "K8sObjects"
)

// Priorities 任务优先级常量
const (
	PriorityHigh   JobPriority = "high"
	PriorityMedium JobPriority = "medium"
	PriorityLow    JobPriority = "low"
)

// ScalableWorkloadTypes 可扩缩容的负载类型
var ScalableWorkloadTypes = []WorkloadType{
	WorkloadTypeInfer,
	WorkloadTypeAppGeneral,
	WorkloadTypeAppWorkspace,
	WorkloadTypeAppLabelStudio,
}

// JobState 集合
const (
	JobStateUnknown JobState = "UNKNOWN"
	// JobStateCreated   JobState = "CREATED"
	JobStatePending   JobState = "PENDING"
	JobStateScheduled JobState = "SCHEDULED"
	JobStateStarting  JobState = "STARTING"
	JobStateRunning   JobState = "RUNNING"
	JobStateStopping  JobState = "STOPPING"
	JobStateStopped   JobState = "STOPPED"
	// JobStateSucceeding JobState = "SUCCEEDING"
	JobStateSucceeded JobState = "SUCCEEDED"
	// JobStateFailing    JobState = "FAILING"
	JobStateFailed  JobState = "FAILED"
	JobStateDeleted JobState = "DELETED"
)

// ActiveJobStates 活跃任务状态指占用配额的任务状态
var ActiveJobStates = []JobState{
	JobStateScheduled,
	JobStateStarting,
	JobStateRunning,
	JobStateStopping,
}

// NonTerminatedJobStates 非终止态任务指未进入终止态的任务状态
var NonTerminatedJobStates = []JobState{
	JobStatePending,
	JobStateScheduled,
	JobStateStarting,
	JobStateRunning,
	JobStateStopping,
}

// NonStaticJobStates 非静止态任务指可接受操作的任务状态(须加载到controller缓存)
var NonStaticJobStates = []JobState{
	// JobStateCreated,
	JobStatePending,
	JobStateScheduled,
	JobStateStarting,
	JobStateRunning,
	// JobStateStopping,
}

// StaticJobStates 静止态任务
// 静止态任务可以被删除
var StaticJobStates = []JobState{
	JobStateStopped,
	JobStateFailed,
	JobStateSucceeded,
}

// NewStateExt 创建新的StateExt
func NewStateExt(status *JobStatus) JobStateExt {
	return JobStateExt{
		State:        status.State,
		StateReason:  status.StateReason,
		StateMessage: status.StateMessage,
	}
}

// BeforeSave Gorm hook
func (job *Job) BeforeSave(_ *gorm.DB) error {
	if job.Status.LatestOp != nil {
		job.Status.LatestOpID = job.Status.LatestOp.ID
	}
	return nil
}

func (job *Job) String() string {
	return fmt.Sprintf("job<%s>", job.ID.String())
}

// Scalable 任务是否可扩缩容
func (job *Job) Scalable() bool {
	for _, workloadType := range ScalableWorkloadTypes {
		if job.Metadata.WorkloadType == workloadType {
			return true
		}
	}
	return false
}

// CanComplete 任务是否可以完成
func (job *Job) CanComplete() bool {
	return job.Metadata.WorkloadType == WorkloadTypeTraining ||
		job.Metadata.WorkloadType == WorkloadTypeTrainingFT ||
		job.Metadata.WorkloadType == WorkloadTypeDsPreprocess ||
		job.Metadata.WorkloadType == WorkloadTypeBatchInfer
}

func (job *Job) latestOp() *JobOperation {
	if job.Status.LatestOp == nil {
		return &JobOperation{Spec: OperationSpec{Type: OperationTypeEmpty}}
	}
	return job.Status.LatestOp
}

// ErrInvalidJobTransition 非法任务状态转移错误
var ErrInvalidJobTransition = errors.New("invalid job transition")

// Transitable 返回任务在新操作下是否可以合法迁移到新状态
// 对任务的latestOperation的合法迁移：
// 空操作 -> start操作
// start操作 -> scale, stop, succeed, fail操作
// scale操作 -> scale, stop, succeed, fail操作
// stop, succeed, fail操作
func (job *Job) Transitable(newOp *JobOperation) bool {
	op := job.latestOp()

	switch newOp.Spec.Type {
	case OperationTypeStart:
		return op.TransitableToStart()
	case OperationTypeScale:
		return op.TransitableToScale()
	case OperationTypeStop:
		return op.TransitableToStop()
	case OperationTypeSucceed:
		return op.TransitableToSucceed()
	case OperationTypeFail:
		return op.TransitableToFail()
	case OperationTypeDelete:
		return op.TransitableToDelete()
	case OperationTypeStopAndDelete:
		return op.TransitableToStopAndDelete()
	default:
		panic("invalid new latestOp type")
	}
}

// CrucialObject 返回任务规格中的核心资源对象
func (spec *JobSpec) CrucialObject() *types.WrappedK8sObject {
	for i := range spec.K8sObjects {
		if spec.K8sObjects[i].IsCrucial {
			return &spec.K8sObjects[i]
		}
	}
	return nil
}
