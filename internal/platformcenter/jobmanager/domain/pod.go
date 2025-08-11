package domain

import "gitlab.bjuci.io/platform-be/internal/common/types"

type (
	Pod struct {
		types.BaseModel
		Metadata PodMeta
		Status   PodStatus
	}
	PodMeta struct {
		Name         string
		JobID        string
		WorkloadID   string
		WorkloadType WorkloadType
	}
	PodStatus struct {
		State       PodState
		StateReason string
	}

	// 以下枚举以proto中定义的同名enum为准
	// Pod状态
	PodState string
)
