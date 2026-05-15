// Package model defines persistence models for fault tolerance.
package model

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ==============================
// 容错处置范围（与 proto FaultRemediationScope 对应，VARCHAR 存库）
// ==============================

const (
	// RemediationScopeGPUOnly 仅驱逐 GPU/accelerator 相关 Pod
	RemediationScopeGPUOnly = "GPU_ONLY"
	// RemediationScopeNodeWide 整机/节点维度容错
	RemediationScopeNodeWide = "NODE_WIDE"
)

// RemediationScopeTargetsGPUOnly 是否按「仅 GPU workload」语义调用 jobmanager 列表（不由 fault_type 推断）。
func RemediationScopeTargetsGPUOnly(scope string) bool {
	return scope == RemediationScopeGPUOnly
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
	// FaultRecordStatusProcessing 已被某实例通过 SKIP LOCKED 认领，异步流水线执行中（多副本互斥）
	FaultRecordStatusProcessing FaultRecordStatus = "PROCESSING"
	// FaultRecordStatusSuccess 处理成功：容错恢复流水线已成功执行完毕
	FaultRecordStatusSuccess FaultRecordStatus = "SUCCESS"
	// FaultRecordStatusFailed 处理失败：容错恢复流水线遭遇不可恢复错误
	FaultRecordStatusFailed FaultRecordStatus = "FAILED"
)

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
	NodeName string `gorm:"not null;index:idx_nf,priority:1"                                    json:"node_name"`
	// FaultType 故障种类（与 gRPC 传入 string 保持一致，VARCHAR 存储）
	FaultType string `gorm:"column:fault_type;type:varchar(64);not null;index:idx_nf,priority:2" json:"fault_type"`
	// FaultLevel 故障严重等级（与 gRPC 传入 string 保持一致，VARCHAR 存储）
	FaultLevel string `gorm:"column:fault_level;type:varchar(64);not null"                        json:"fault_level"`
	// RemediationScope 处置范围 GPU_ONLY / NODE_WIDE（上报方填写，varchar 存库）
	RemediationScope string `gorm:"column:remediation_scope;type:varchar(32);not null"                  json:"remediation_scope"`
	// AlertTimestamp 监控模块上报的原始纳秒级时间戳
	AlertTimestamp int64 `gorm:"column:alert_timestamp;not null"                                     json:"alert_timestamp"`
	// DetailMessage 原始告警日志片段或错误堆栈
	DetailMessage string `gorm:"column:detail_message;type:text"                                     json:"detail_message,omitempty"`
	// Status 异步流水线处理状态（PENDING / PROCESSING / SUCCESS / FAILED）
	Status FaultRecordStatus `gorm:"column:status;not null;default:PENDING"                              json:"status"`
	// ProcessingClaimedAt 认领为 PROCESSING 的时间（审计）；僵死回收依据 updated_at，而非仅依赖本字段
	ProcessingClaimedAt *time.Time `gorm:"column:processing_claimed_at"                                        json:"processing_claimed_at,omitempty"`
	// ErrorMsg 容错恢复流水线某异步环节出现代码异常时的错误痕迹
	ErrorMsg string `gorm:"column:error_msg;type:text"                                          json:"error_msg,omitempty"`
}

// TableName 指定该模型对应的数据库表名
func (NodeFaultRecord) TableName() string {
	return "node_fault_records"
}
