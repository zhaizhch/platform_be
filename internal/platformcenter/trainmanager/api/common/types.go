// Package common defines common data types and structures used across the train manager service.
// This package contains shared types such as query parameters and other common data structures
// that are used by multiple components within the train manager service.
package common

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
)

// JobType 任务类型枚举
type JobType string

const (
	// JobTypeTrainings 训练任务类型
	JobTypeTrainings JobType = "trainings"

	// JobTypeFinetunes 微调任务类型
	JobTypeFinetunes JobType = "finetunes"
)

// JobVolumeNameConst 任务卷名称常量
const (
	// DatasetsVolumeName 任务卷名称
	DatasetsVolumeName = "dataset-volume"

	// ModelVolumeName 模型卷名称
	ModelVolumeName = "model-volume"

	// ModelResultVolumeName 模型结果存储地址
	ModelResultVolumeName = "model-result-volume"

	// SecretVolumeName 密钥卷名称
	SecretVolumeName = "secret-volume"

	// SecretKeyName 密钥卷Key名称
	SecretKeyName = "task_token"

	// DatasetsWorkspacePath 模型结果存储地址挂载路径
	DatasetsWorkspacePath = "/workspace/datasets/"

	// ModelWorkspacePath 模型卷挂载路径
	ModelWorkspacePath = "/workspace/model/"

	// ModelResultWorkspacePath 模型结果存储地址挂载路径
	ModelResultWorkspacePath = "/workspace/model-result/"

	// StorageProtocolPVC 存储协议
	StorageProtocolPVC = "pvc"

	// StorageProtocolHostPath 存储协议
	StorageProtocolHostPath = "hostPath"

	// JobRuntimeType 任务运行时类型
	JobRuntimeType = "dl-training"

	// JobOutputPath 训练任务结果输出路径
	JobOutputPath = "/model_result/"

	// JobWorkSpacePath 训练任务工作空间路径
	JobWorkSpacePath = "/workspace/"
)

// FineTuneTypeList 微调任务类型列表
var FineTuneTypeList = []string{
	"pretrain",
	"sft",
}

// FineTuneParameterStrategyList 微调参数策略列表
var FineTuneParameterStrategyList = []string{
	"full",
	"lora",
}

// FineTuneDistributeList 微调分布式列表
var FineTuneDistributeList = []string{
	"ddp",
	"deepspeed",
	"fsdp",
}

// DeployStrategyList 部署策略列表
var DeployStrategyList = []string{
	"single",
	"multi",
	"hybrid",
	"elastic",
}

// OptimizationMethodList 优化方法列表
var OptimizationMethodList = []string{
	"auto",
	"disabled",
}

// TrainFrameworkList 训练框架列表
var TrainFrameworkList = []string{
	v1.PyTorchJobKind,
	v1.TFJobKind,
	v1.MPIJobKind,
}

// TrainFrameworkMap 训练框架映射
var TrainFrameworkMap = map[string]string{
	v1.PyTorchJobFrameworkName: v1.PyTorchJobKind,
	v1.TFJobFrameworkName:      v1.TFJobKind,
	v1.MPIJobFrameworkName:     v1.MPIJobKind,
}

// BaseQueryParams base parameters for querying items
type BaseQueryParams struct {
	types.Paging

	// Filtering parameters
	Name           string
	OrganizationID types.UUID
	ProjectID      types.UUID
	UserID         int64
	States         []int
}

// TrainServiceQueryParams parameters for querying trainService items
type TrainServiceQueryParams struct {
	BaseQueryParams           BaseQueryParams // BaseQueryParams contains common query parameters
	FineTuneType              string          // 微调类型
	FineTuneParameterStrategy string          // 微调参数策略
	TrainFramework            string          // 训练框架
	QueueID                   types.QueueID   // 队列ID
	Priority                  string          // 训练优先级
	JobType                   JobType         // 任务类型
	ProjectList               []types.UUID    // projectID 的列表
}

// TrainMetricsQueryParams 训练任务指标查询参数
type TrainMetricsQueryParams struct {
	// TrainID 训练任务ID (必需)
	TrainID types.UUID

	// Count 查询数量，用于ListByTrainID (可选)
	Count int64

	// MinStep 最小步骤，用于ListByTrainIDAndStep (可选)
	MinStep *float32

	// MaxStep 最大步骤，用于ListByTrainIDAndStep (可选)
	MaxStep *float32
}
