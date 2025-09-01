package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// DatasetFilter 数据集过滤条件
type DatasetFilter struct {
	Name       *string  `json:"name"`
	Category   []string `json:"category"`
	Format     []string `json:"format"`
	Available  *bool    `json:"available"`
	Ownerships []string `json:"ownerships"`
}

// DatasetCountResult 数据集统计结果
type DatasetCountResult struct {
	Stats map[string]int32 `json:"stats"`
	Total int32            `json:"total"`
}

// ScopedDeletionResult 范围删除结果
type ScopedDeletionResult struct {
	AllSuccess bool             `json:"all_success"`
	Failures   []*FailedVersion `json:"failures"`
}

// FailedVersion 失败的版本信息
type FailedVersion struct {
	VersionID string `json:"version_id"`
	DatasetID string `json:"dataset_id"`
	Message   string `json:"message"`
}

// BatchDeletionResult 批量删除结果
type BatchDeletionResult struct {
	AllSuccess bool                 `json:"all_success"`
	Failures   []*DeleteFailureItem `json:"failures"`
}

// DeleteFailureItem 删除失败项
type DeleteFailureItem struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// BatchOperationResult 批量操作结果 - 统一的批量操作返回结构
// 可用于批量删除、批量取消、批量更新等操作
type BatchOperationResult struct {
	AllSuccess bool                `json:"all_success"` // 是否全部成功
	Failures   []*OperationFailure `json:"failures"`    // 失败的详情列表
}

// OperationFailure 操作失败项 - 统一的失败项结构
type OperationFailure struct {
	ID      string `json:"id"`      // 失败的资源ID
	Message string `json:"message"` // 失败原因
}

type DatasetVersionBasic struct {
	ID          string `json:"id"`           // 版本ID
	DatasetID   string `json:"dataset_id"`   // 数据集ID
	Status      string `json:"status"`       // 状态
	StoragePath string `json:"storage_path"` // 存储路径
}

// DatasetVersionListItem 数据集版本摘要
type DatasetVersionListItem struct {
	ID           string     `json:"id"`
	DatasetID    string     `json:"dataset_id"`
	Name         string     `json:"name"`
	TotalSize    int64      `json:"total_size"`
	CreatedAt    time.Time  `json:"created_at"`
	AvailableAt  *time.Time `json:"available_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Status       string     `json:"status"`
	ImportMethod string     `json:"import_method"`
	StoragePath  string     `json:"storage_path"`
}

// FileInfo 文件信息
type FileInfo struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	CreatedAt  time.Time `json:"created_at"`
	ModifiedAt time.Time `json:"modified_at"`
	IsDir      bool      `json:"is_dir"`
}

// PreprocessJobQueryParams 预处理任务查询参数
type PreprocessJobQueryParams struct {
	types.Paging

	OrganizationID types.UUID // 任务所属组织
	ProjectID      types.UUID // 任务所属项目
	CreatorID      int64      // 创建者ID
	Name           string     `json:"name"`     // 任务名称过滤
	Statuses       []string   `json:"statuses"` // 状态过滤

}
