package domain

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type (
	JobOperation struct {
		types.BaseModel
		Metadata OperationMeta
		Spec     OperationSpec
		Status   OperationStatus
	}
	OperationMeta struct {
		JobID types.UUID
		JobMeta
	}
	OperationSpec struct {
		Type OperationType
		JobSpec
	}
	OperationStatus struct {
		Phase       OperationPhase
		ScheduledAt time.Time
		ExecutedAt  time.Time
	}

	// 以下枚举类型以proto中定义的同名消息为准
	// 操作类型
	OperationType string
	// 操作阶段
	OperationPhase string
)
