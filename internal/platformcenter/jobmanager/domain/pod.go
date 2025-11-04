package domain

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type (
	// Pod k8s的Pod
	Pod struct {
		types.BaseModel
		// Metadata 元数据
		Metadata PodMeta `gorm:"embedded"`
		// Status 状况
		Status PodStatus `gorm:"embedded"`
	}

	// PodMeta Pod元数据
	PodMeta struct {
		// Name 名称
		Name string
		// JobID 任务ID
		JobID types.UUID
		// WorkloadID 负载ID
		WorkloadID types.UUID
		// WorkloadType 负载类型
		WorkloadType WorkloadType
	}
	// PodStatus Pod状况
	PodStatus struct {
		// State Pod状态
		State PodState
		// StateReason 状态原因
		StateReason string
	}

	// PodState Pod状态
	PodState string
)

// TableName returns table name
func (*Pod) TableName() string {
	return "job_pods"
}

// String 返回Pod的名称
func (pod *Pod) String() string {
	return fmt.Sprintf("job<%s>-pod<%s>", pod.Metadata.JobID, pod.Metadata.Name)
}

func (podStatus *PodStatus) String() string {
	return fmt.Sprintf("podStatus<%s>", podStatus.State)
}

// PodStates 是Pod状态常量
const (
	// PodStateUnknown 未知
	PodStateUnknown PodState = "UNKNOWN"
	// PodStateTerminating 终止中
	PodStateTerminating PodState = "TERMINATING"
	// PodStateSuccess 已成功
	PodStateSuccess PodState = "SUCCESS"
	// PodStateFailed 已失败
	PodStateFailed PodState = "FAILED"
	// PodStateContainerCreating 容器创建中
	PodStateContainerCreating PodState = "CONTAINER_CREATING"
	// PodStateImagePullBackOff 镜像拉取中
	PodStateImagePullBackOff PodState = "IMAGE_PULL_BACK_OFF"
	// PodStatePending 等待中
	PodStatePending PodState = "PENDING"
	// PodStateStarting 启动中
	PodStateStarting PodState = "STARTING"
	// PodStateAvailable 可用
	PodStateAvailable PodState = "AVAILABLE"
)
