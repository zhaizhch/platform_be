package api

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// 基础结构体定义

// ModelIdentifier 模型标识符基础结构体
type ModelIdentifier struct {
	ModelID string `json:"model_id" validate:"required,uuid"`
}

// ModelRevisionIdentifier 模型版本标识符基础结构体
type ModelRevisionIdentifier struct {
	ModelID    string `json:"model_id" validate:"required,uuid"`
	RevisionID string `json:"revision_id" validate:"required,uuid"`
}

// BatchOperationResponse 批量操作响应基础结构体
type BatchOperationResponse struct {
	AllSuccess bool                 `json:"all_success"`
	Failures   []*DeleteFailureItem `json:"failures"`
}

// CreateResponse 创建操作响应基础结构体
type CreateResponse struct {
	ID string `json:"id"`
}



// ModelType 模型类型
type ModelType = types.ModelType

// Language 支持的语言
type Language = types.Language

// ModelState 模型状态
type ModelState = types.ModelState

// SourceWebsite 模型来源网站
type SourceWebsite = types.SourceWebsite

// ImportMethod 版本导入方法
type ImportMethod = types.ImportMethod

// RevisionState 版本状态
type RevisionState = types.RevisionState

// Ownership 属主类型
type Ownership = types.Ownership

// LLMSpecs LLM模型规格信息
type LLMSpecs = types.LLMSpecs

// EmbeddingSpecs Embedding模型规格信息
type EmbeddingSpecs = types.EmbeddingSpecs

// ModelSpecs 模型规格信息
type ModelSpecs = types.ModelSpecs

// Model 模型基本信息 - API层结构体，用于接口输入输出
type Model struct {
	ID             string                 `json:"id"`              // 模型唯一标识符
	Name           string                 `json:"name"`            // 模型名称
	Type           ModelType              `json:"type"`            // 模型类型
	Usage          string                 `json:"usage"`           // 模型用途
	Language       Language               `json:"language"`        // 支持的语言
	CreatorID      int64                  `json:"creator_id"`      // 创建者用户ID
	Builtin        bool                   `json:"builtin"`         // 是否内置模型
	Recommended    bool                   `json:"recommended"`     // 是否推荐模型
	ClusterID      *string                `json:"cluster_id"`      // 集群ID
	OrganizationID *string                `json:"organization_id"` // 组织ID
	ProjectID      *string                `json:"project_id"`      // 项目ID
	OwnerID        *int64                 `json:"owner_id"`        // 模型拥有者用户ID
	Frameworks     []string               `json:"frameworks"`      // 支持的框架列表
	Description    string                 `json:"description"`     // 模型描述
	Readme         string                 `json:"readme"`          // 模型文档
	State          ModelState             `json:"state"`           // 模型状态
	CreatedAt      time.Time              `json:"created_at"`      // 创建时间
	UpdatedAt      time.Time              `json:"updated_at"`      // 更新时间
	SourceWebsite  SourceWebsite          `json:"source_website"`  // 模型来源
	SourceModelID  string                 `json:"source_model_id"` // 外部平台模型ID
	Specs          *ModelSpecs            `json:"specs"`           // 模型规格信息
	ExtraInfo      map[string]interface{} `json:"extra_info"`      // 扩展元数据
	Revisions      []*ModelRevision       `json:"revisions"`       // 模型版本列表（可选）
}

// ModelRevision 模型版本信息 - API层结构体
type ModelRevision struct {
	ID                string                 `json:"id"`                  // 版本唯一标识符
	Name              string                 `json:"name"`                // 版本名称
	ModelID           string                 `json:"model_id"`            // 关联的模型ID
	Description       *string                `json:"description"`         // 版本描述
	CreatedAt         time.Time              `json:"created_at"`          // 创建时间
	AvailableAt       *time.Time             `json:"available_at"`        // 可用时间
	UpdatedAt         time.Time              `json:"updated_at"`          // 更新时间
	State             RevisionState          `json:"state"`               // 版本状态
	ImportMethod      ImportMethod           `json:"import_method"`       // 导入方法
	SourceID          string                 `json:"source_id"`           // 关联的版本源ID
	FileMountPath     string                 `json:"file_mount_path"`     // 挂载路径
	SaveAsStoragePath string                 `json:"saveas_storage_path"` // 另存为存储路径
	Readme            string                 `json:"readme"`              // 模型文档
	Files             map[string]interface{} `json:"files"`               // 文件列表信息
	ExtraInfo         map[string]interface{} `json:"extra_info"`          // 扩展元数据
}

// ModelRevisionSource 模型版本源信息
type ModelRevisionSource struct {
	ID              string    `json:"id"`                // 版本源唯一标识符
	SourceWebsite   string    `json:"source_website"`    // 来源网站
	SourceModelID   string    `json:"source_model_id"`   // 来源模型ID
	SourceVersion   string    `json:"source_version"`    // 版本标识符
	CreatedAt       time.Time `json:"created_at"`        // 创建时间
	UpdatedAt       time.Time `json:"updated_at"`        // 更新时间
	Status          string    `json:"status"`            // 下载状态
	FileStoragePath string    `json:"file_storage_path"` // 本地存储路径
}

// ModelInfo 创建模型时的模型信息
type ModelInfo struct {
	Name           string                 `json:"name" validate:"required,min=2,max=100"`
	Type           ModelType              `json:"type" validate:"required"`
	Usage          string                 `json:"usage" validate:"required,min=1,max=50"`
	Language       Language               `json:"language" validate:"required"`
	ClusterID      *string                `json:"cluster_id" validate:"omitempty,uuid"`
	OrganizationID *string                `json:"organization_id" validate:"omitempty,uuid"`
	ProjectID      *string                `json:"project_id" validate:"omitempty,uuid"`
	Frameworks     []string               `json:"frameworks"`
	Description    string                 `json:"description" validate:"max=1000"`
	Readme         string                 `json:"readme" validate:"required,min=1"`
	SourceWebsite  SourceWebsite          `json:"source_website"`
	SourceModelID  string                 `json:"source_model_id" validate:"omitempty,max=100"`
	Specs          *ModelSpecs            `json:"specs"`
	ExtraInfo      map[string]interface{} `json:"extra_info"`
}

// CreateModelRequest 创建模型请求
type CreateModelRequest struct {
	ModelInfo    *ModelInfo    `json:"model_info" validate:"required"`
	RevisionInfo *RevisionInfo `json:"revision_info" validate:"required"`
}

// CreateModelResponse 创建模型响应
type CreateModelResponse struct {
	ModelID    string `json:"model_id"`
	RevisionID string `json:"revision_id"`
}

// RevisionInfo 创建版本时的版本信息
type RevisionInfo struct {
	Name              string                 `json:"name" validate:"required,min=1,max=32"`
	Description       *string                `json:"description" validate:"omitempty,max=1000"`
	ImportMethod      ImportMethod           `json:"import_method" validate:"required"`
	FileMountPath     string                 `json:"file_mount_path" validate:"omitempty,max=500"`
	Readme            string                 `json:"readme" validate:"required,min=1"`
	Files             map[string]interface{} `json:"files"`
	ExtraInfo         map[string]interface{} `json:"extra_info"`
	SourceVersion     string                 `json:"source_version" validate:"omitempty,max=100"`
	SaveAsStoragePath string                 `json:"saveas_storage_path" validate:"omitempty,max=500"`
}

// UpdateModelInfo 更新模型信息（所有字段可选）
// Note: Readme is handled by separate UpdateModelReadmeRequest
type UpdateModelInfo struct {
	Name        string                 `json:"name" validate:"omitempty,min=2,max=100"`
	Usage       string                 `json:"usage" validate:"omitempty,min=1,max=50"`
	Language    Language               `json:"language"`
	Frameworks  []string               `json:"frameworks"`
	Description *string                `json:"description" validate:"omitempty,max=1000"`
	Specs       *ModelSpecs            `json:"specs"`
	ExtraInfo   map[string]interface{} `json:"extra_info"`
}

// UpdateModelRequest 更新模型请求
type UpdateModelRequest struct {
	ModelIdentifier
	ModelInfo *UpdateModelInfo `json:"model_info" validate:"required"`
}

// UpdateModelReadmeRequest 更新模型README请求
type UpdateModelReadmeRequest struct {
	ModelIdentifier
	Readme string `json:"readme" validate:"required,min=1"`
}

// SetModelRecommendRequest 设置模型推荐状态请求
type SetModelRecommendRequest struct {
	ModelIdentifier
	Recommend bool `json:"recommend"`
}

// ListModelsRequest 查询模型列表请求
type ListModelsRequest struct {
	// 分页参数
	Paging *pbcommon.PagingRequest `json:"paging"` // 分页请求参数

	IncludeRevisions bool        `json:"include_revisions"`
	Name             *string     `json:"name"`
	Types            []ModelType `json:"types"`
	States           []string    `json:"states"`
	Builtin          bool        `json:"builtin"`
	Recommended      bool        `json:"recommended"`
	ClusterID        *string     `json:"cluster_id" validate:"omitempty,uuid"`
	OrganizationID   *string     `json:"organization_id" validate:"omitempty,uuid"`
	ProjectID        *string     `json:"project_id" validate:"omitempty,uuid"`
	OwnerID          int64       `json:"owner_id" validate:"gt=0"`
	Frameworks       []string    `json:"frameworks"`
	Ownerships       []Ownership `json:"ownerships"`
}

// ListModelsResponse 查询模型列表响应
type ListModelsResponse struct {
	// 分页信息
	Paging *pbcommon.PagingInfo `json:"paging"` // 分页信息，包含总数、当前页等

	Models []*Model `json:"models"`
}

// BatchDeleteModelsRequest 批量删除模型请求
type BatchDeleteModelsRequest struct {
	ModelIDs []string `json:"model_ids" validate:"required,min=1,max=50"`
}

// DeleteFailureItem 删除失败项
type DeleteFailureItem struct {
	ID           string `json:"id"`
	ErrorMessage string `json:"error_message"`
}

// BatchDeleteModelsResponse 批量删除模型响应
type BatchDeleteModelsResponse struct {
	BatchOperationResponse
}

// GetModelRequest 获取模型详情请求
type GetModelRequest struct {
	ModelIdentifier
	IncludeRevisions bool `json:"include_revisions"`
}

// GetModelResponse 获取模型详情响应
type GetModelResponse struct {
	Model *Model `json:"model"`
}

// GetModelStatisticsRequest 模型统计请求
type GetModelStatisticsRequest struct {
	Scope   string  `json:"scope" validate:"required,oneof=platform organization project user"`
	ScopeID *string `json:"scope_id" validate:"omitempty,uuid"`
}

// GetModelStatisticsResponse 模型统计响应
type GetModelStatisticsResponse struct {
	Counts map[string]int32 `json:"counts"`
	Total  int32            `json:"total"`
}

// JobFile 作业文件信息
type JobFile struct {
	Name       string    `json:"name" validate:"required,min=1,max=1000"`
	Path       string    `json:"path" validate:"required,min=1,max=1000"`
	Size       int64     `json:"size" validate:"gte=0"`
	Checksum   string    `json:"checksum" validate:"max=128"`
	ModifiedAt time.Time `json:"modified_at"`
}

// JobStatus 作业状态信息
type JobStatus struct {
	SourceID     string     `json:"source_id" validate:"required,uuid"`
	Status       string     `json:"status" validate:"required,oneof=SUCCESS FAILED"`
	ErrorMessage *string    `json:"error_message"`
	StoragePath  *string    `json:"storage_path"`
	Files        []*JobFile `json:"files"`
}

// UpdateJobStatusRequest 更新作业状态请求
type UpdateJobStatusRequest struct {
	Jobs []*JobStatus `json:"jobs" validate:"required,min=1"`
}

// DeleteProjectModelsRequest 删除项目下的模型请求
type DeleteProjectModelsRequest struct {
	ProjectID string `json:"project_id" validate:"required,uuid"`
	Force     bool   `json:"force"`
}

// DeleteProjectModelsResponse 删除项目下的模型响应
type DeleteProjectModelsResponse struct {
	BatchOperationResponse
}
