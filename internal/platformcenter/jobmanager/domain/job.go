package domain

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/statemachine"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/pkg/errors"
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
	// 状态机
	stateMachine *statemachine.Machine[JobStateEventType, JobState] `gorm:"-"`
}

func (*Job) TableName() string {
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
		// 展示状态
		DisplayState JobState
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
)

const (
	WorkloadTypeTraining        WorkloadType = "TRAINING"
	WorkloadTypeInfer           WorkloadType = "INFER"
	WorkloadTypeDsPreprocess    WorkloadType = "DS_PREPROCESS"
	WorkloadTypeDistributdInfer WorkloadType = "DISTRIBUTED_INFER"
	WorkloadTypeBatchInfer      WorkloadType = "BATCH_INFER"
)

var ScalableWorkloadTypes = []WorkloadType{
	WorkloadTypeInfer,
	WorkloadTypeDistributdInfer,
}

const (
	JobStateCreated     JobState = "CREATED"
	JobStatePending     JobState = "PENDING"
	JobStateScheduled   JobState = "SCHEDULED"
	JobStateStarting    JobState = "STARTING"
	JobStateRunning     JobState = "RUNNIG"
	JobStateUnavailable JobState = "UNAVAILABLE"
	JobStateStopping    JobState = "STOPPING"
	JobStateStopped     JobState = "STOPPED"
	JobStateSucceeding  JobState = "SUCCEEDING"
	JobStateSucceeded   JobState = "SUCCEEDED"
	JobStateFailing     JobState = "FAILING"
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
	job.Status.DisplayState = job.Status.State
	if job.Status.LatestOp != nil {
		job.Status.LatestOpID = job.Status.LatestOp.ID
		job.Status.LatestOpType = job.Status.LatestOp.Spec.Type
		job.Status.LatestOpPhase = job.Status.LatestOp.Status.Phase
		if job.Status.LatestOpType == OperationTypeStop {
			if job.Status.LatestOpPhase == OperationPhaseReceived ||
				job.Status.LatestOpPhase == OperationPhaseScheduled {
				job.Status.DisplayState = JobStateStopping
			}
		}
	}
	return nil
}

// Gorm hook
func (job *Job) AfterFind(tx *gorm.DB) error {
	job.InitializeStateMachine()
	return nil
}

// 任务状态机相关
type (
	JobStateEventType string
)

var (
	JobStateRules statemachine.Ruleset[JobStateEventType, JobState]
)

// 任务是否可扩缩容
func (job *Job) Scalable() bool {
	for _, workloadType := range ScalableWorkloadTypes {
		if job.Metadata.WorkloadType == workloadType {
			return true
		}
	}
	return false
}

func init() {
	JobStateRules = statemachine.CreateRuleset(
		// start job
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeStart,
			Originals: []JobState{JobStateCreated},
			Exits:     []JobState{JobStatePending}},
		// quota acquired
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeQuotaAcquired,
			Originals: []JobState{JobStatePending},
			Exits:     []JobState{JobStateScheduled}},
		// crd created
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeCrdCreated,
			Originals: []JobState{JobStateScheduled},
			Exits:     []JobState{JobStateStarting}},
		// replica running
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeReplicaRunning,
			Originals: []JobState{JobStateStarting},
			Exits:     []JobState{JobStateRunning}},
		// stop job
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeStop,
			Originals: []JobState{JobStatePending, JobStateScheduled, JobStateStarting, JobStateRunning},
			Exits:     []JobState{JobStateStopping}},
		// scale job
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeScale,
			Originals: []JobState{JobStateRunning},
			Exits:     []JobState{JobStateRunning}},
		// k8s job succeeded
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeSucceed,
			Originals: []JobState{JobStateStarting, JobStateRunning},
			Exits:     []JobState{JobStateSucceeding}},
		// job failed, include createJobOperation failed & k8sJob failed
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeFail,
			Originals: []JobState{JobStateScheduled, JobStateStarting, JobStateRunning},
			Exits:     []JobState{JobStateFailing}},
		// resource cleaned
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeResourceCleaned,
			Originals: []JobState{JobStateStopping, JobStateSucceeding, JobStateFailing},
			Exits:     []JobState{JobStateStopped, JobStateSucceeded, JobStateFailed}},
		// delete job
		&statemachine.Rule[JobStateEventType, JobState]{
			Event:     JobStateEventTypeDelete,
			Originals: []JobState{JobStateStopped, JobStateSucceeded, JobStateFailed},
			Exits:     []JobState{JobStateDeleted}},
	)
}

const (
	JobStateEventTypeStart           JobStateEventType = "START_JOB"
	JobStateEventTypeQuotaAcquired   JobStateEventType = "QUOTA_ACQUIRED"
	JobStateEventTypeCrdCreated      JobStateEventType = "CRD_CREATED"
	JobStateEventTypeReplicaRunning  JobStateEventType = "REPLICA_RUNNING"
	JobStateEventTypeResourceCleaned JobStateEventType = "RESOURCE_CLEANED"
	JobStateEventTypeSucceed         JobStateEventType = "JOB_SUCCEEDED"
	JobStateEventTypeFail            JobStateEventType = "JOB_FAILED"
	JobStateEventTypeStop            JobStateEventType = "STOP_JOB"
	JobStateEventTypeDelete          JobStateEventType = "DELETE_JOB"
	JobStateEventTypeScale           JobStateEventType = "SCALE_JOB"
)

var _ statemachine.Stater[JobStateEventType, JobState] = new(Job)

// 用db乐观锁进行并发控制，不加内存锁
func (job *Job) Acquire() {
}

// 用db乐观锁进行并发控制，不加内存锁
func (job *Job) Release() {
}

// CurrentState implements statemachine.Stater.
func (job *Job) CurrentState() JobState {
	return job.Status.State
}

// GetID implements statemachine.Stater.
func (job *Job) GetID() types.UUID {
	return job.ID
}

// GetStateMachine implements statemachine.Stater.
func (job *Job) GetStateMachine() *statemachine.Machine[JobStateEventType, JobState] {
	return job.stateMachine
}

// InitializeStateMachine implements statemachine.Stater.
func (job *Job) InitializeStateMachine() {
	job.stateMachine = statemachine.New(JobStateRules, job)
}

// SetState implements statemachine.Stater.
func (job *Job) SetState(s JobState) {
	job.Status.State = s
}

type (
	JobOperationOptions struct {
		Job  *Job
		Spec *JobSpec
		Type OperationType
	}
)

func (job *Job) InsertLatestOp(opType OperationType, scaleOpSpec *JobSpec) error {
	op := &JobOperation{
		Metadata: OperationMeta{
			JobID: job.ID,
			Job:   job,
		},
		Spec: OperationSpec{
			Type: opType,
		},
		Status: OperationStatus{
			Phase: OperationPhaseReceived,
		},
	}
	switch opType {
	case OperationTypeStart:
		op.Spec.JobSpec = job.Spec
	case OperationTypeScale:
		op.Spec.JobSpec = *scaleOpSpec
	}

	if op.Receivable() {
		job.Status.LatestOp = op
		return nil
	} else {
		return errors.Errorf("invalid operation <%v> for job state <%v>", opType, job.Status.State)
	}
}
