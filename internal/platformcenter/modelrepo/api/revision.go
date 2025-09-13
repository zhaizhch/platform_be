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
	State   string `json:"state"` // 状态（逗号分隔的多个状态）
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
	TargetProjectID string `json:"target_project_id" validate:"required,uuid"`
	NewModelName    string `json:"new_model_name"    validate:"required,min=1,max=100"`
	NewRevisionName string `json:"new_revision_name" validate:"required,min=1,max=100"`
}

// ShareModelRevisionResponse 分享模型版本响应
type ShareModelRevisionResponse struct {
	NewModelID    string `json:"new_model_id"`
	NewRevisionID string `json:"new_revision_id"`
}

// RedownloadRevisionRequest 重新下载版本请求
type RedownloadRevisionRequest struct {
	ModelRevisionIdentifier
}
