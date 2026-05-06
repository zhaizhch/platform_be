// Package model defines persistence models for fault tolerance.
package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// FaultTypeToNodeLabel 返回该故障类型对应的节点调度屏蔽标签 key。
//
// 所有故障类型共用同一 label key（types.NodeFaultLabel），
// 具体屏蔽范围由 value 决定（见 FaultTypeToNodeLabelValue）。
// 对于需要打/查标签的调用方，只需要 key 与 value 配对即可完成标签读写。
//
// 未匹配的 FaultType（含 FaultTypeUnspecified）返回空字符串，调用方需据此跳过标签校验。
func FaultTypeToNodeLabel(t FaultType) string {
	switch t {
	case FaultTypeGPUXIDError, FaultTypeGPUECCError, FaultTypeNodeDown:
		return types.NodeFaultLabel
	default:
		return ""
	}
}

// FaultTypeToNodeLabelValue 返回该故障类型在打标签时使用的 value，
// 用于区分屏蔽范围（GPU 类 Pod vs 整机 Pod）。
// 未匹配的 FaultType 返回空字符串。
func FaultTypeToNodeLabelValue(t FaultType) string {
	switch t {
	case FaultTypeGPUXIDError, FaultTypeGPUECCError:
		return types.NodeFaultValueGPU
	case FaultTypeNodeDown:
		return types.NodeFaultValueNode
	default:
		return ""
	}
}

// FaultTypeOnlyGPU returns whether the fault type should only target accelerator (GPU/NPU/...) pods on the node.
//
// For GPU hardware faults, only pods requesting accelerator resources should be force-deleted to avoid impacting CPU workloads.
func FaultTypeOnlyGPU(t FaultType) bool {
	switch t {
	case FaultTypeGPUXIDError, FaultTypeGPUECCError:
		return true
	default:
		return false
	}
}

// ==============================
// 枚举常量定义
// ==============================

// FaultRecordStatus 故障记录的异步处理状态
// 使用 string 类型方便直接存入数据库，无需额外的枚举映射
type FaultRecordStatus string

const (
	// FaultRecordStatusPending 待处理状态：已接收故障事件，异步恢复流水线尚未完成
	FaultRecordStatusPending FaultRecordStatus = "PENDING"
	// FaultRecordStatusSuccess 处理成功：容错恢复流水线已成功执行完毕
	FaultRecordStatusSuccess FaultRecordStatus = "SUCCESS"
	// FaultRecordStatusFailed 处理失败：容错恢复流水线遭遇不可恢复错误
	FaultRecordStatusFailed FaultRecordStatus = "FAILED"
)

// FaultType 故障种类，与 Proto 枚举保持一致
type FaultType int32

const (
	// FaultTypeUnspecified 未指定（零值，保留）
	FaultTypeUnspecified FaultType = 0
	// FaultTypeGPUXIDError GPU XID/XIL 隔离保护错误
	FaultTypeGPUXIDError FaultType = 1
	// FaultTypeGPUECCError GPU ECC 显存严重报错
	FaultTypeGPUECCError FaultType = 2
	// FaultTypeNodeDown 机器网络/系统服务失联
	FaultTypeNodeDown FaultType = 3
)

// FaultLevel 故障严重等级，与 Proto 枚举保持一致
type FaultLevel int32

const (
	// FaultLevelUnspecified 未指定（零值，保留）
	FaultLevelUnspecified FaultLevel = 0
	// FaultLevelWarning 告警级别，暂不需要主动干预
	FaultLevelWarning FaultLevel = 1
	// FaultLevelFatal 致命阻塞级别，必须立即干预
	FaultLevelFatal FaultLevel = 2
)

// ==============================
// 自定义 JSON 类型（用于存储受影响 Pod 清单）
// ==============================

// AffectedTargetItem 单个受影响 AI 负载的基本描述
type AffectedTargetItem struct {
	// Namespace Pod 所在的 K8s 命名空间
	Namespace string `json:"namespace"`
	// PodName Pod 的名称
	PodName string `json:"pod_name"`
	// WorkloadType 负载类型，例如 pytorch / mpi / infer
	WorkloadType string `json:"workload_type"`
	// JobID 关联的平台任务 ID（UUID 字符串）
	JobID string `json:"job_id,omitempty"`
}

// AffectedTargets 受影响 Pod 清单，以 JSON 形式存储于数据库
type AffectedTargets []AffectedTargetItem

// Value 实现 driver.Valuer 接口，将 AffectedTargets 序列化为 JSON 存储至数据库
func (a AffectedTargets) Value() (driver.Value, error) {
	if len(a) == 0 {
		return nil, nil
	}
	return json.Marshal(a)
}

// Scan 实现 sql.Scanner 接口，从数据库读取 JSON 并反序列化为 AffectedTargets
func (a *AffectedTargets) Scan(value interface{}) error {
	if value == nil {
		*a = nil
		return nil
	}
	var b []byte
	switch v := value.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return fmt.Errorf("AffectedTargets.Scan: unsupported type %T", value)
	}
	return json.Unmarshal(b, a)
}

// ==============================
// GORM 数据模型
// ==============================

// NodeFaultRecord 节点故障记录 GORM 模型
// 对应数据库表 node_fault_records。
// 每条记录代表一次从监控系统接收的节点故障事件，
// 并跟踪其对应的异步容错恢复流水线的生命周期状态。
type NodeFaultRecord struct {
	types.BaseModel
	// NodeName 发生故障的底层 K8s Node 名称（业务索引字段）
	// 联合索引 (node_name, fault_type) 供按节点与类型筛选、排序
	NodeName string `gorm:"not null;index:idx_nf,priority:1"       json:"node_name"`
	// FaultType 故障种类，对应 FaultType 枚举（TINYINT 存储）
	FaultType FaultType `gorm:"not null;index:idx_nf,priority:2"       json:"fault_type"`
	// FaultLevel 故障严重等级，对应 FaultLevel 枚举（TINYINT 存储）
	FaultLevel FaultLevel `gorm:"column:fault_level;not null"            json:"fault_level"`
	// AlertTimestamp 监控模块上报的原始纳秒级时间戳
	AlertTimestamp int64 `gorm:"column:alert_timestamp;not null"        json:"alert_timestamp"`
	// DetailMessage 原始告警日志片段或错误堆栈
	DetailMessage string `gorm:"column:detail_message;type:text"        json:"detail_message,omitempty"`
	// Status 异步流水线处理状态（PENDING / SUCCESS / FAILED）
	Status FaultRecordStatus `gorm:"column:status;not null;default:PENDING" json:"status"`
	// AffectedTargets 在处理期间匹配定位到的受影响 AI Pod 清单（JSON 存储）
	AffectedTargets AffectedTargets `gorm:"column:affected_targets;type:json"      json:"affected_targets,omitempty"`
	// ErrorMsg 容错恢复流水线某异步环节出现代码异常时的错误痕迹
	ErrorMsg string `gorm:"column:error_msg;type:text"             json:"error_msg,omitempty"`
}

// TableName 指定该模型对应的数据库表名
func (NodeFaultRecord) TableName() string {
	return "node_fault_records"
}
