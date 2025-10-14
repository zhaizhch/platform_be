package api

import (
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// CreateModelRevisionRequest 创建模型版本请求
type CreateModelRevisionRequest struct {
	ModelID  string        `json:"model_id" validate:"required,uuid"`
	Revision *RevisionInfo `json:"revision" validate:"required"`
}

// CreateModelRevisionResponse 创建模型版本响应
type CreateModelRevisionResponse struct {
	RevisionID string `json:"revision_id"`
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

// ModelRevisionQuotaUsage 模型版本配额占用情况
type ModelRevisionQuotaUsage struct {
	RevisionID     string `json:"revision_id"`     // 版本ID
	ModelID        string `json:"model_id"`        // 模型ID
	OrganizationID string `json:"organization_id"` // 组织ID（如果有）
	ProjectID      string `json:"project_id"`      // 项目ID（如果有）
	OwnerID        string `json:"owner_id"`        // 拥有者ID（如果有）
	OwnerType      string `json:"owner_type"`      // 拥有者类型
	TotalSize      int64  `json:"total_size"`      // 总大小（字节）
}

// BatchGetModelRevisionQuotaUsagesResponse 获取模型版本配额占用情况的响应
type BatchGetModelRevisionQuotaUsagesResponse struct {
	QuotaUsages []*ModelRevisionQuotaUsage `json:"quota_usages"` // 配额占用情况列表
}

// BatchGetModelRevisionInfoRequest 批量查询模型版本信息请求
type BatchGetModelRevisionInfoRequest struct {
	RevisionIDs []string `json:"revision_ids" validate:"required,min=1,max=100"`
}

// BatchGetModelRevisionInfoResponse 批量查询模型版本信息响应
type BatchGetModelRevisionInfoResponse struct {
	RevisionInfos []*ModelRevisionInfo `json:"revision_infos"` // 版本信息列表
	NotFoundIDs   []string             `json:"not_found_ids"`  // 未找到的版本ID列表
}

// ModelRevisionInfo 模型版本信息（批量查询返回的详细信息）
type ModelRevisionInfo struct {
	RevisionID    string `json:"revision_id"`     // 版本ID
	ModelID       string `json:"model_id"`        // 模型ID
	FileMountPath string `json:"file_mount_path"` // 文件挂载路径
	State         string `json:"state"`           // 版本状态
	SourceName    string `json:"source_name"`     // 源名称（source_model_id 或 upload_model_id）
}
