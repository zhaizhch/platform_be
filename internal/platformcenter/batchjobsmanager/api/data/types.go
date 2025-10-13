// Package data contains the data layer for the batch jobs service
package data

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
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

// BatchJobListQueryParams parameters for querying trainService items
type BatchJobListQueryParams struct {
	BaseQueryParams BaseQueryParams // BaseQueryParams contains common query parameters
	Priority        string          // 训练优先级
	JobType         BatchJobsType   // 任务类型
	ProjectList     []types.UUID    // projectID 的列表
	StartTime       *time.Time      // 训练记录时间
	BeginTime       *time.Time      // 训练开始时间
}

// BatchJobTypeList 批处理作业类型列表
var BatchJobTypeList = []string{
	// 离线推理
	"infer-offline",
}
