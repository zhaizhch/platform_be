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

	// JobWorkSpacePath 训练任务工作空间路径
	JobWorkSpacePath = "/workspace/"
)

// BatchJobTypeList 批处理作业类型列表
var BatchJobTypeList = []string{
	// 离线推理
	"infer_offline",
}

// InferOfflineTypeList 离线推理类型列表
var InferOfflineTypeList = []string{
	"text",
	"audio",
	"video",
	"image",
}
