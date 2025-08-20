package domain

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type (
	JobOperation struct {
		types.BaseModel
		Metadata OperationMeta   `gorm:"embedded"`
		Spec     OperationSpec   `gorm:"embedded"`
		Status   OperationStatus `gorm:"embedded"`
	}
	OperationMeta struct {
		JobID types.UUID
		// JobMeta `gorm:"embedded"`
		ScheduledAt *time.Time
		ExecutedAt  *time.Time
		FailedAt    *time.Time
	}
	OperationSpec struct {
		Type    OperationType
		JobSpec `gorm:"embedded"`
	}
	OperationStatus struct {
		Phase OperationPhase
	}

	// 以下枚举类型以proto中定义的同名消息为准
	// 操作类型
	OperationType string
	// 操作阶段
	OperationPhase string
)

// 任务操作类型
const (
	OperationTypeStart OperationType = "START"
	OperationTypeStop  OperationType = "STOP"
	OperationTypeScale OperationType = "SCALE"
)

// 任务操作阶段
const (
	// 已收到，初始态
	OperationPhaseReceived OperationPhase = "OP_RECEIVED"
	// qm已分配配额，未落盘
	// 本状态仅jm controller在内存中使用，不落盘
	OperationPhasePassSched OperationPhase = "OP_PASS_SCHED"
	// 已调度
	// qm已分配配额，且落盘
	OperationPhaseScheduled OperationPhase = "OP_SCHEDULED"
	// 已执行
	// 任务所关联的k8s对象的操作已在k8s上执行
	OperationPhaseExecuted OperationPhase = "OP_EXECUTED"
	// 失败
	// 任务的执行失败
	OperationPhaseFailed OperationPhase = "OP_FAILED"
)
