package api

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// CreateModelRevisionRequest 创建模型版本请求
type CreateModelRevisionRequest struct {
	ModelID  string        `json:"model_id" validate:"required,uuid"`
	Revision *RevisionInfo `json:"revision" validate:"required"`
}

// CreateModelRevisionResponse 创建模型版本响应
// 返回新创建的版本标识符
//
// 用途:
// - 客户端可以使用返回的ID进行后续操作
// - RevisionID用于版本级别的操作（查看版本详情、下载模型文件等）
// - TicketID用于工单操作（可选，仅ManualUpload方式时返回）
type CreateModelRevisionResponse struct {
	RevisionID string  `json:"revision_id"`         // 版本唯一标识符
	TicketID   *string `json:"ticket_id,omitempty"` // 工单ID（可选，仅ManualUpload方式时返回）
}

// ListModelRevisionsRequest 查询模型版本列表请求
type ListModelRevisionsRequest struct {
	// 分页参数
	Paging *pbcommon.PagingRequest `json:"paging"` // 分页请求参数

	// 过滤条件
	ModelID string `json:"model_id" validate:"required,uuid"`
}

// ListModelRevisionsResponse 查询模型版本列表响应
type ListModelRevisionsResponse struct {
	// 分页信息
	Paging *pbcommon.PagingInfo `json:"paging"` // 分页信息，包含总数、当前页等

	Revisions []*ModelRevision `json:"revisions"`
}

// GetModelRevisionRequest 获取模型版本详情请求
type GetModelRevisionRequest struct {
	ModelRevisionIdentifier
}

// GetModelRevisionResponse 获取模型版本详情响应
type GetModelRevisionResponse struct {
	Revision *ModelRevision `json:"revision"`
}

// BatchDeleteModelRevisionsRequest 批量删除模型版本请求
type BatchDeleteModelRevisionsRequest struct {
	ModelID     string   `json:"model_id"     validate:"required,uuid"`
	RevisionIDs []string `json:"revision_ids" validate:"required,min=1,max=50"`
	Force       bool     `json:"force"` // 是否强制删除，默认为 false。当为 true 时，不检查 in-use 直接删除
}

// BatchDeleteModelRevisionsResponse 批量删除模型版本响应
type BatchDeleteModelRevisionsResponse struct {
	BatchOperationResponse
}

// ShareModelRevisionRequest 分享模型版本请求
type ShareModelRevisionRequest struct {
	ModelRevisionIdentifier
	ShareScope          string          `json:"share_scope"          validate:"omitempty,oneof=public organization project"`
	ScopeID             *string         `json:"scope_id"             validate:"omitempty,uuid"`
	Description         *string         `json:"description"`
	ModelInfo           *ShareModelInfo `json:"model_info"           validate:"omitempty"`
	RevisionName        *string         `json:"revision_name"        validate:"omitempty,min=1,max=32"`
	RevisionDescription *string         `json:"revision_description" validate:"omitempty,max=1000"`
}

// ShareModelRevisionResponse 分享模型版本响应
type ShareModelRevisionResponse struct {
	NewModelID    string `json:"new_model_id"`
	NewRevisionID string `json:"new_revision_id"`
}

// UpdateModelRevisionReadmeRequest 更新模型版本README请求
type UpdateModelRevisionReadmeRequest struct {
	ModelRevisionIdentifier
	Readme string `json:"readme" validate:"max=100000"` // README内容，最大100KB
}

// RedownloadRevisionRequest 重新下载版本请求
type RedownloadRevisionRequest struct {
	ModelRevisionIdentifier
}

// GetModelRevisionDownloadProgressRequest 获取模型版本下载进度请求
type GetModelRevisionDownloadProgressRequest struct {
	ModelRevisionIdentifier
}

// GetModelRevisionDownloadProgressResponse 获取模型版本下载进度响应
type GetModelRevisionDownloadProgressResponse struct {
	Progress    float64 `json:"progress"`     // 下载进度，范围 0.0-1.0
	CurrentSize int64   `json:"current_size"` // 当前已下载大小（字节）
	TotalSize   int64   `json:"total_size"`   // 总大小（字节）
}

// RemanualUploadRequest 重新手动上传请求
type RemanualUploadRequest struct {
	ModelRevisionIdentifier
}

// RemanualUploadResponse 重新手动上传响应
type RemanualUploadResponse struct {
	TicketID string `json:"ticket_id"` // 创建的工单ID
}

// CompleteUploadRequest 完成手动上传请求
type CompleteUploadRequest struct {
	ModelRevisionIdentifier
	ReadmeFilename *string `json:"readme_filename,omitempty"` // README文件名（可选，默认为"README.md"）
}

// CompleteUploadResponse 完成手动上传响应
type CompleteUploadResponse struct {
	Message     string `json:"message"`      // 成功消息
	ModelID     string `json:"model_id"`     // 模型ID（UUID）
	RevisionID  string `json:"revision_id"`  // 版本ID（UUID）
	SourceID    string `json:"source_id"`    // 源ID（UUID）
	FileCount   int32  `json:"file_count"`   // 文件数量
	TotalSize   int64  `json:"total_size"`   // 总文件大小（字节）
	StoragePath string `json:"storage_path"` // 存储路径（hostpath 格式）
}

// AcceptRevisionRequest 验收通过版本的请求（配额已在 CompleteUpload 时扣减）
type AcceptRevisionRequest struct {
	RevisionID string `json:"revision_id" validate:"required,uuid"`
}

// AcceptRevisionResponse 验收通过版本的响应（QuotaSize 字段保留用于兼容性）
type AcceptRevisionResponse struct {
	RevisionID string `json:"revision_id"`
	ModelID    string `json:"model_id"`
	OldState   string `json:"old_state"`
	NewState   string `json:"new_state"`
	QuotaSize  int64  `json:"quota_size"`
}

// 使用 domain 层的统一定义，避免重复定义
// ModelRevisionQuotaUsage 现在在 domain 层定义

// BatchGetModelRevisionQuotaUsagesResponse 获取模型版本配额占用情况的响应
// API层定义，用于业务逻辑层的响应
type BatchGetModelRevisionQuotaUsagesResponse struct {
	QuotaUsages []*domain.ModelRevisionQuotaUsage `json:"quota_usages"` // 配额占用情况列表
}

// BatchPreCheckRevisionInfoRequest 批量查询模型版本信息请求
type BatchPreCheckRevisionInfoRequest struct {
	RevisionIDs  []string `json:"revision_ids"  validate:"required,min=1,max=100"`
	IncludeModel bool     `json:"include_model"` // 是否包含模型信息
}

// BatchPreCheckRevisionInfoResponse 批量查询模型版本信息响应
type BatchPreCheckRevisionInfoResponse struct {
	RevisionInfos []*domain.ModelRevisionInfo `json:"revision_infos"` // 版本信息列表
	Success       bool                        `json:"success"`        // 查询是否成功
}
