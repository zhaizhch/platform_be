package domain

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/gorm"

)

// 核心实体任务Job的定义
type Job struct {
	types.BaseModel
	// 元数据
	Metadata JobMeta `gorm:"embedded"`
	// 任务规格
	Spec JobSpec `gorm:"embedded"`
	// 任务状况
	Status JobStatus `gorm:"embedded"`
}

func (Job) TableName() string {
	return "jobs"
}

// 任务相关的其他结构体的定义
type (
	// 任务元数据
	JobMeta struct {
		// 负载ID
		WorkloadID types.UUID
		// 负载类型
		WorkloadType WorkloadType
		// 所有权
		Ownership Ownership `gorm:"embedded"`
		// 配额ID
		QuotaID types.UUID
		// 任务优先级
		Priority JobPriority
		// 引用的资源(模型/数据集)列表
		ResourceRefs []VersionedResource `gorm:"-"`
		// 任务开始时间(进入SCHEDULED状态的时间)，只读
		StartedAt *time.Time
		// 任务结束时间(进入SUCCEEDED或FAILED或STOPPED状态的时间)，只读
		FinishedAt *time.Time
	}

	// 拥有权相关属性
	Ownership struct {
		// 创建者用户ID
		OwnerID int64
		// 所属队列ID
		QueueID types.UUID
		// 所属项目ID
		ProjectID types.UUID
		// 所属组织ID
		OrganizationID types.UUID
	}

	// 任务规格
	JobSpec struct {
		// k8s对象列表
		K8sObjects WrappedK8sObjects `gorm:"type:jsonb"`
		// 任务配额申请详情
		JobQuotaRequestDetail JobQuotaRequest `gorm:"type:jsonb"`
	}

	// 任务状况
	JobStatus struct {
		// 任务状态
		State JobState
		// 最近的操作
		LatestOp *JobOperation `gorm:"-"`
		// 最近的操作的ID
		LatestOpID types.UUID
		// 最近的操作的类型
		LatestOpType OperationType
		// 最近操作的阶段
		LatestOpPhase OperationPhase
	}

	// 以下枚举类型，以同名proto定义为准
	// 负载类型
	WorkloadType string
	// 任务优先级
	JobPriority string

	// 任务状态
	JobState string

	// 以下自定义类型是为了方便与db的jsonb字段序列化/反序列化
	WrappedK8sObjects     []WrappedK8sObject
	JobQuotaRequestDetail any
)

const (
	JobStateCreated     JobState = "CREATED"
	JobStatePending     JobState = "PENDING"
	JobStateScheduled   JobState = "SCHEDULED"
	JobStateStarting    JobState = "STARTING"
	JobStateRunning     JobState = "RUNNIG"
	JobStateUnavailable JobState = "UNAVAILABLE"
	JobStateStopping    JobState = "STOPPING"
	JobStateStopped     JobState = "STOPPED"
	JobStateSucceeded   JobState = "SUCCEEDED"
	JobStateFailed      JobState = "FAILED"
	JobStateDeleted     JobState = "DELETED"
)

var ActiveJobStates = []JobState{
	JobStateStarting,
	JobStateRunning,
	JobStateUnavailable,
	JobStateStopping,
}

// Gorm hook
func (job *Job) BeforeSave(tx *gorm.DB) error {
	if job.Status.LatestOp != nil {
		job.Status.LatestOpID = job.Status.LatestOp.ID
		job.Status.LatestOpType = job.Status.LatestOp.Spec.Type
		job.Status.LatestOpPhase = job.Status.LatestOp.Status.Phase
	}
	return nil
}
