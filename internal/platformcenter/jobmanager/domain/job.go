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
	}

	// JobSpec 任务规格
	JobSpec struct {
		// K8sObjects k8s对象列表
		K8sObjects WrappedK8sObjects `gorm:"type:jsonb"`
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
		// DisplayState 展示状态
		DisplayState JobState
		// StartedAt 任务开始时间(进入SCHEDULED状态的时间)，只读
		StartedAt *time.Time
		// FinishedAt 任务结束时间(进入SUCCEEDED或FAILED或STOPPED状态的时间)，只读
		FinishedAt *time.Time

		// LatestOp 最近的操作
		LatestOp *JobOperation `gorm:"-"`
		// LatestOpID 最近的操作的ID，冗余字段，方便查库
		LatestOpID types.UUID
		// LatestOpType 最近的操作的类型，冗余字段，方便查库
		LatestOpType OperationType
		// LatestOpPhase 最近操作的阶段，冗余字段，方便查库
		LatestOpPhase OperationPhase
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
	WorkloadTypeTraining         WorkloadType = "TRAINING"
	WorkloadTypeInfer            WorkloadType = "INFER"
	WorkloadTypeDsPreprocess     WorkloadType = "DS_PREPROCESS"
	WorkloadTypeDistributedInfer WorkloadType = "DISTRIBUTED_INFER"
	WorkloadTypeBatchInfer       WorkloadType = "BATCH_INFER"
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
	WorkloadTypeDistributedInfer,
}

// JobState 集合
const (
	JobStateUnknown    JobState = "UNKNOWN"
	JobStateCreated    JobState = "CREATED"
	JobStatePending    JobState = "PENDING"
	JobStateScheduled  JobState = "SCHEDULED"
	JobStateStarting   JobState = "STARTING"
	JobStateRunning    JobState = "RUNNIG"
	JobStateStopping   JobState = "STOPPING"
	JobStateStopped    JobState = "STOPPED"
	JobStateSucceeding JobState = "SUCCEEDING"
	JobStateSucceeded  JobState = "SUCCEEDED"
	JobStateFailing    JobState = "FAILING"
	JobStateFailed     JobState = "FAILED"
	JobStateDeleted    JobState = "DELETED"
)

// ActiveJobStates 活跃任务状态指占用配额的任务状态
var ActiveJobStates = []JobState{
	JobStateScheduled,
	JobStateStarting,
	JobStateRunning,
	// JobStateUnavailable,
	JobStateStopping,
}

// NonStaticJobStates 非静止态任务指可接受操作的任务状态(须加载到controller缓存)
var NonStaticJobStates = []JobState{
	JobStateCreated,
	JobStatePending,
	JobStateScheduled,
	JobStateStarting,
	JobStateRunning,
	JobStateStopping,
}

// StaticJobStates 静止态任务
// 静止态任务可以被删除
var StaticJobStates = []JobState{
	JobStateStopped,
	JobStateFailed,
	JobStateSucceeded,
}

// BeforeSave Gorm hook
func (job *Job) BeforeSave(_ *gorm.DB) error {
	job.Status.DisplayState = job.Status.State
	if job.Status.LatestOp != nil {
		job.Status.LatestOpID = job.Status.LatestOp.ID
		job.Status.LatestOpType = job.Status.LatestOp.Spec.Type
		job.Status.LatestOpPhase = job.Status.LatestOp.Status.Phase
		if job.Status.LatestOpType == OperationTypeStop {
			if job.Status.LatestOpPhase == OperationPhaseReceived {
				job.Status.DisplayState = JobStateStopping
			}
		}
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

func (job *Job) latestOpType() OperationType {
	if job.Status.LatestOp == nil {
		return OperationTypeEmpty
	}
	return job.Status.LatestOp.Spec.Type
}

func (job *Job) latestOpPhase() OperationPhase {
	if job.Status.LatestOp == nil {
		return OperationPhaseUnknwon
	}
	return job.Status.LatestOp.Status.Phase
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
	oldOpType := job.latestOpType()
	oldOpPhase := job.latestOpPhase()
	newOpType := newOp.Spec.Type

	switch newOpType {
	case OperationTypeStart:
		return oldOpType == OperationTypeEmpty
	case OperationTypeScale:
		return oldOpType == OperationTypeStart ||
			oldOpType == OperationTypeScale
	case OperationTypeStop:
		return oldOpType == OperationTypeStart ||
			oldOpType == OperationTypeScale
	case OperationTypeSucceed:
		return oldOpType == OperationTypeStart ||
			oldOpType == OperationTypeScale
	case OperationTypeFail:
		return oldOpType == OperationTypeStart ||
			oldOpType == OperationTypeScale
	case OperationTypeDelete:
		return oldOpType == OperationTypeStop ||
			oldOpType == OperationTypeSucceed ||
			oldOpType == OperationTypeFail ||
			oldOpPhase == OperationPhaseSucceeded
	case OperationTypeStopAndDelete:
		return oldOpType != OperationTypeStopAndDelete
	default:
		panic("invalid new latestOp type")
	}
}

// CrucialObject 返回任务规格中的核心资源对象
func (spec *JobSpec) CrucialObject() *WrappedK8sObject {
	for i := range spec.K8sObjects {
		if spec.K8sObjects[i].IsCrucial {
			return &spec.K8sObjects[i]
		}
	}
	return nil
}
