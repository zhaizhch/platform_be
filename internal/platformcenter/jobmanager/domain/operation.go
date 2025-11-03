package domain

import (
	"fmt"
	"slices"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
	"k8s.io/client-go/util/workqueue"
)

type (
	// JobOperation 任务操作
	JobOperation struct {
		types.BaseModel
		// Metadata 元数据
		Metadata OperationMeta `gorm:"embedded"`
		// Spec 规格
		Spec OperationSpec `gorm:"embedded"`
		// Status 状况
		Status OperationStatus `gorm:"embedded"`

		bindingQueue workqueue.TypedRateLimitingInterface[*JobOperation] `gorm:"-"`
	}
	// OperationMeta 操作元数据
	OperationMeta struct {
		// JobID 任务ID
		JobID types.UUID
		// Job 任务
		Job *Job `gorm:"-"`
	}
	// OperationSpec 操作规格
	OperationSpec struct {
		// Type 类型
		Type OperationType
		// Description 描述
		Description string
		// JobSpec 任务规格
		JobSpec `gorm:"embedded"`
	}
	// OperationStatus 操作状况
	OperationStatus struct {
		// Phase 操作的阶段
		Phase OperationPhase
		// PhaseReason 阶段原因
		PhaseReason string
		// PhaseMessage 阶段消息
		PhaseMessage string

		// ScheduledAt 调度时间
		ScheduledAt *time.Time
		// ExecutedAt 执行时间
		ExecutedAt *time.Time

		// 已调度
		// Scheduled qm已分配配额，且落盘
		Scheduled bool
		// Executed 已执行，且落盘
		Executed bool

		// for startJob op
		// Started set by resource controller
		Started bool `gorm:"-"`

		// for stop&complete job op
		// ResourceDeleted set by resource controller
		ResourceDeleted bool `gorm:"-"`

		// set by scheduler
		// qm已分配配额，未落盘
		// PassSched 本状态仅jm controller在内存中使用，不落盘
		PassSched bool `gorm:"-"`
	}

	// OperationType 操作类型 以proto中定义的同名消息为准
	OperationType string
	// OperationPhase 操作阶段 以proto中定义的同名消息为准
	OperationPhase string
)

// 任务操作类型
const (
	OperationTypeStart         OperationType = "START"
	OperationTypeStop          OperationType = "STOP"
	OperationTypeScale         OperationType = "SCALE"
	OperationTypeSucceed       OperationType = "SUCCEED"
	OperationTypeFail          OperationType = "FAIL"
	OperationTypeDelete        OperationType = "DELETE"
	OperationTypeEmpty         OperationType = "EMPTY"
	OperationTypeStopAndDelete OperationType = "STOP_AND_DELETE"
)

// CompleteOperationTypes 是将任务结束的操作类型的集合
var CompleteOperationTypes = []OperationType{
	OperationTypeStop,
	OperationTypeSucceed,
	OperationTypeFail,
	OperationTypeStopAndDelete,
}

// 任务操作阶段
const (
	// 未知
	OperationPhaseUnknwon OperationPhase = "OP_UNKNOWN"
	// 已收到，初始态
	OperationPhaseReceived OperationPhase = "OP_RECEIVED"
	// 已成功
	OperationPhaseSucceeded OperationPhase = "OP_SUCCEEDED"
	// 已失败
	OperationPhaseFailed OperationPhase = "OP_FAILED"
	// 已废弃，任务已收到新的操作
	OperationPhaseObsolete OperationPhase = "OP_OBSOLETE"
)

// StaticOperationPhases 是静止操作阶段的集合
var StaticOperationPhases = []OperationPhase{
	OperationPhaseSucceeded,
	OperationPhaseFailed,
	OperationPhaseObsolete,
}

func (op *JobOperation) String() string {
	return fmt.Sprintf("job<%s>-operation<%s>", op.Metadata.Job.ID.String(), op.ID.String())
}

// Finished 返回op阶段是否是已完成
func (op *JobOperation) Finished() bool {
	return slices.Contains(StaticOperationPhases, op.Status.Phase)
}

// Obsoleted 返回op类型是否是废弃
func (op *JobOperation) Obsoleted() bool {
	return op.Status.Phase == OperationPhaseObsolete
}

// IsCompleteOp 返回op类型是否是3种complete操作之一
func (op *JobOperation) IsCompleteOp() bool {
	return slices.Contains(CompleteOperationTypes, op.Spec.Type)
}

// BindingQueue 在本次运行中绑定一个worker queue
func (op *JobOperation) BindingQueue(queue workqueue.TypedRateLimitingInterface[*JobOperation]) {
	if op.bindingQueue == nil {
		op.bindingQueue = queue
	}
}

// Requeue 重新将操作放入绑定的队列中
func (op *JobOperation) Requeue() {
	if op.bindingQueue == nil {
		zap.S().Errorf("requeue an unbounded op<%s>", op)
		panic("requeue an unbounded op")
	}
	op.bindingQueue.Add(op)
}

// TransitableToStart 可转移到Start操作
// 当前操作作为任务的latestOp时，下一个操作是否可以为Start操作
func (op *JobOperation) TransitableToStart() bool {
	return op.Spec.Type == OperationTypeEmpty
}

// TransitableToScale 可转移到Scale操作
// 当前操作作为任务的latestOp时，下一个操作是否可以为Scale操作
func (op *JobOperation) TransitableToScale() bool {
	// start完成 或 scale
	return (op.Spec.Type == OperationTypeStart &&
		op.Status.Phase == OperationPhaseSucceeded) ||
		op.Spec.Type == OperationTypeScale
}

// TransitableToStop 可转移到Stop操作
// 当前操作作为任务的latestOp时，下一个操作是否可以为Stop操作
func (op *JobOperation) TransitableToStop() bool {
	// start 或 scale
	return op.Spec.Type == OperationTypeStart ||
		op.Spec.Type == OperationTypeScale
}

// TransitableToSucceed 可转移到Succeed操作
// 当前操作作为任务的latestOp时，下一个操作是否可以为Succeed操作
func (op *JobOperation) TransitableToSucceed() bool {
	// start 或 scale
	return op.Spec.Type == OperationTypeStart ||
		op.Spec.Type == OperationTypeScale
}

// TransitableToFail 可转移到Fail操作
// 当前操作作为任务的latestOp时，下一个操作是否可以为Fail操作
func (op *JobOperation) TransitableToFail() bool {
	// start 或 scale
	return op.Spec.Type == OperationTypeStart ||
		op.Spec.Type == OperationTypeScale
}

// TransitableToDelete 可转移到Delete操作
// 当前操作作为任务的latestOp时，下一个操作是否可以为Delete操作
func (op *JobOperation) TransitableToDelete() bool {
	// stop/succeed/fail完成
	return (op.Spec.Type == OperationTypeStop ||
		op.Spec.Type == OperationTypeSucceed ||
		op.Spec.Type == OperationTypeFail) &&
		op.Status.Phase == OperationPhaseSucceeded
}

// TransitableToStopAndDelete 可转移到StopAndDelete操作
// 当前操作作为任务的latestOp时，下一个操作是否可以为StopAndDelete操作
func (op *JobOperation) TransitableToStopAndDelete() bool {
	// StopAndDelete是个强制删除的操作，所有其他类型的操作都可以转移到此，不重复操作即可
	return op.Spec.Type != OperationTypeStopAndDelete
}

// NewOperation create op
func NewOperation(spec *OperationSpec, job *Job) *JobOperation {
	op := &JobOperation{
		Metadata: OperationMeta{
			JobID: job.ID,
			Job:   job,
		},
		Spec: *spec,
		Status: OperationStatus{
			Phase: OperationPhaseReceived,
		},
	}
	return op
}
