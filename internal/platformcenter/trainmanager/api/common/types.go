// Package common defines common data types and structures used across the train manager service.
// This package contains shared types such as query parameters and other common data structures
// that are used by multiple components within the train manager service.
package common

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// JobType 任务类型枚举
type JobType string

const (
	// JobTypeTrainings 训练任务类型
	JobTypeTrainings JobType = "trainings"

	// JobTypeFinetunes 微调任务类型
	JobTypeFinetunes JobType = "finetunes"
)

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
