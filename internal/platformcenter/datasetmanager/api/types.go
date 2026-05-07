package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"gorm.io/datatypes"
)

// DatasetFilter 数据集过滤条件
type DatasetFilter struct {
	Name       *string           `json:"name"`
	Category   []string          `json:"category"`
	Format     []string          `json:"format"`
	Purpose    []string          `json:"purpose"`
	Tags       []string          `json:"tags"` // 标签值列表，支持模糊匹配（多个值之间是交集/AND关系）
	Available  *bool             `json:"available"`
	Ownerships []types.OwnerType `json:"ownerships"`

	ScopeType      types.OwnerType
	OrganizationID types.UUID
	ProjectID      types.UUID

	VisibilityFilter VisibilityFilter

	OwnerID int64

	Statuses []types.DatasetState // 状态过滤，默认包含Available和Unavailable

	ListTypeFilter ListTypeFilter // 区分工作台还是资产中心
	TabTypeFilter  TabTypeFilter  // 区分查看共享tab还是个人tab
}

// VisibilityOp 可见性操作符类型
type VisibilityOp string

const (
	// VisibilityOpOr 表示组织或项目满足其一即可
	VisibilityOpOr VisibilityOp = "or"
	// VisibilityOpAnd 表示组织和项目需同时满足
	VisibilityOpAnd VisibilityOp = "and"
)

// VisibilityFilter 可见性过滤条件
type VisibilityFilter struct {
	Organizations []types.UUID `json:"organizations,omitempty"`
	Projects      []types.UUID `json:"projects,omitempty"`
	Op            VisibilityOp `json:"op,omitempty"`
}

// DatasetCountResult 数据集统计结果
type DatasetCountResult struct {
	Stats map[string]int64 `json:"stats"`
	Total int64            `json:"total"`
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
	AllSuccess bool              `json:"all_success"` // 是否全部成功
	Failures   map[string]string `json:"failures"`    // 失败的详情映射(ID->错误信息)
}

// DatasetVersionBasic 数据集版本基本信息
type DatasetVersionBasic struct {
	ID          string `json:"id"`           // 版本ID
	DatasetID   string `json:"dataset_id"`   // 数据集ID
	DatasetName string `json:"dataset_name"` // 数据集名称
	VersionName string `json:"version_name"` // 版本名称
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

// DatasetCountParams 数据集统计参数
type DatasetCountParams struct {
	ScopeType      types.OwnerType
	OrganizationID types.UUID
	ProjectID      types.UUID

	VisibleOrgs     []types.UUID
	VisibleProjects []types.UUID

	OwnerID int64

	Statuses []types.DatasetState // 状态过滤，默认包含Available和Unavailable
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

	OrganizationID types.UUID    // 任务所属组织
	ProjectIDs     []types.UUID  // 任务所属项目
	CreatorID      int64         // 创建者ID
	Name           string        `json:"name"`       // 任务名称过滤
	Statuses       []types.State `json:"statuses"`   // 状态过滤
	Priorities     []string      `json:"priorities"` // 优先级过滤
}

// PreprocessCountParams parameters for count preprocess jobs
type PreprocessCountParams struct {
	OrganizationID types.UUID
	ProjectIDs     []types.UUID
	OwnerID        int64
	ScopeType      types.OwnerType
}

// VersionWithDatasetInfo 版本及数据集信息
type VersionWithDatasetInfo struct {
	// Version fields
	VersionID      string                    `json:"version_id"       gorm:"column:id"`
	DatasetID      string                    `json:"dataset_id"       gorm:"column:dataset_id"`
	Name           string                    `json:"name"             gorm:"column:name"`
	TotalSizeBytes *int64                    `json:"total_size_bytes" gorm:"column:total_size_bytes"`
	InputSizeBytes int64                     `json:"input_size_bytes" gorm:"column:input_size_bytes"`
	Status         types.DatasetVersionState `json:"status"           gorm:"column:status"`
	ImportMethod   types.DatasetImportMethod `json:"import_method"    gorm:"column:import_method"`
	ExtraInfo      datatypes.JSON            `json:"extra_info"       gorm:"column:extra_info"`

	// Dataset fields
	OrganizationID string          `json:"organization_id" gorm:"column:organization_id"`
	ProjectID      string          `json:"project_id"      gorm:"column:project_id"`
	OwnerID        int64           `json:"owner_id"        gorm:"column:owner_id"`
	OwnerType      types.OwnerType `json:"owner_type"      gorm:"column:owner_type"`
}

// VersionWithFormat 版本信息包含数据集格式（内部接口用）
type VersionWithFormat struct {
	VersionID    types.UUID                `json:"version_id"    gorm:"column:id"`
	DatasetID    types.UUID                `json:"dataset_id"    gorm:"column:dataset_id"`
	StoragePath  string                    `json:"storage_path"  gorm:"column:storage_path"`
	ImportMethod types.DatasetImportMethod `json:"import_method" gorm:"column:import_method"`
	Format       types.DatasetFormat       `json:"format"        gorm:"column:format"`
	Status       types.DatasetVersionState `json:"status"        gorm:"column:status"`
}

// ParsedRequestData contains the parsed data from the create request
type ParsedRequestData struct {
	UserID            int64
	OrgID             types.UUID
	ProjID            types.UUID
	OriginalDatasetID types.UUID
	OriginalVersionID types.UUID
	QueueID           types.UUID
}
