// Package model defines persistence models for fault tolerance.
package model

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// FaultToleranceActionStatus 动作行状态（两态）：进行中 / 已结束；成败看 error_msg 是否为空。
type FaultToleranceActionStatus string

const (
	// FaultToleranceActionStatusProcessing 强删尚未写入终态。
	FaultToleranceActionStatusProcessing FaultToleranceActionStatus = "PROCESSING"
	// FaultToleranceActionStatusCompleted 本次尝试已结束；ErrorMsg 空为成功，非空为失败。
	FaultToleranceActionStatusCompleted FaultToleranceActionStatus = "COMPLETED"
)

// ActionAttemptSucceeded 是否为「终态且强删成功」。
func ActionAttemptSucceeded(status FaultToleranceActionStatus, errorMsg string) bool {
	return status == FaultToleranceActionStatusCompleted && errorMsg == ""
}

// FaultToleranceAction 记录对单个 Pod 的一次强删尝试（动作类型固定为强删，不再单独建模）。
type FaultToleranceAction struct {
	types.BaseModel

	RecordID types.UUID `gorm:"column:record_id;not null" json:"record_id"`

	JobID        string `gorm:"column:job_id;type:varchar(64);not null;index:idx_ft_actions_job_created_at,priority:1" json:"job_id"`
	WorkloadType string `gorm:"column:workload_type;type:varchar(64);not null"                                         json:"workload_type"`

	NodeName string `gorm:"column:node_name;type:varchar(255);not null;index:idx_ft_actions_job_node,priority:2" json:"node_name"`
	PodName  string `gorm:"column:pod_name;type:varchar(255);not null"                                           json:"pod_name"`

	Status   FaultToleranceActionStatus `gorm:"column:status;type:varchar(16);not null;default:PROCESSING" json:"status"`
	ErrorMsg string                     `gorm:"column:error_msg;type:text"                                 json:"error_msg,omitempty"`

	// RecordFaultType / RecordFaultLevel / RecordDetailMessage / RecordRemediationScope / RecordAlertTimestamp 来自关联 node_fault_records，
	// 仅用于列表等读路径填充，不对应 fault_tolerance_actions 表列。
	RecordFaultType        string `gorm:"-" json:"-"`
	RecordFaultLevel       string `gorm:"-" json:"-"`
	RecordDetailMessage    string `gorm:"-" json:"-"`
	RecordRemediationScope string `gorm:"-" json:"-"`
	RecordAlertTimestamp   int64  `gorm:"-" json:"-"`
}

// TableName returns the GORM table name for FaultToleranceAction.
func (FaultToleranceAction) TableName() string {
	return "fault_tolerance_actions"
}
