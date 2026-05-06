package domain

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

type (
	// ContainerStatuses 容器状态列表
	ContainerStatuses []ContainerStatus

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
		// Containers 容器列表
		Containers ContainerStatuses `gorm:"type:jsonb"`
	}
	// ContainerStatus 容器状态
	ContainerStatus struct {
		// Name 容器名称
		Name string
		// ID 唯一标识
		ID string
	}

	// PodState Pod状态
	PodState string
)

var (
	_ sql.Scanner  = new(ContainerStatuses)
	_ driver.Value = new(ContainerStatuses)
)

// Scan scan value into jsonb, implements sql.Scanner interface
func (statuses *ContainerStatuses) Scan(value interface{}) error {
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("failed to cast ContainerStatuses value: %v", value)
	}
	if len(bytes) == 0 {
		return nil
	}

	result := make([]ContainerStatus, 0)
	if err := json.Unmarshal(bytes, &result); err != nil {
		return fmt.Errorf("failed to unmarshal ContainerStatuses value: %v", value)
	}
	*statuses = ContainerStatuses(result)
	return nil
}

// Value return json value, implement driver.Valuer interface
func (statuses ContainerStatuses) Value() (driver.Value, error) {
	if len(statuses) == 0 {
		return nil, nil
	}
	return json.Marshal([]ContainerStatus(statuses))
}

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
	PodStateUnknown PodState = "POD_UNKNOWN"
	// PodStateTerminating 终止中
	PodStateTerminating PodState = "POD_TERMINATING"
	// PodStateSuccess 已成功
	PodStateSuccess PodState = "POD_SUCCESS"
	// PodStateFailed 已失败
	PodStateFailed PodState = "POD_FAILED"
	// PodStateContainerCreating 容器创建中
	PodStateContainerCreating PodState = "POD_CONTAINER_CREATING"
	// PodStateImagePullBackOff 镜像拉取中
	PodStateImagePullBackOff PodState = "POD_IMAGE_PULL_BACK_OFF"
	// PodStatePending 等待中
	PodStatePending PodState = "POD_PENDING"
	// PodStateStarting 启动中
	PodStateStarting PodState = "POD_STARTING"
	// PodStateAvailable 可用
	PodStateAvailable PodState = "POD_AVAILABLE"
)
