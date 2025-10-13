// Package data contains the data layer for the batch jobs service
package data

// BatchJobsType 批处理任务类型
type BatchJobsType string

// 批处理任务类型枚举
const (
	// BatchJobsTypeInferOffline 离线推理
	BatchJobsTypeInferOffline BatchJobsType = "infer_offline"

	// BatchJobRuntimeType 任务运行时类型
	BatchJobRuntimeType = "batch-job"
)
