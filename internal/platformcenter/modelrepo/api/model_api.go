// Package api defines the API layer data structures and types for model repository.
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
	ModelID    string `json:"model_id"    validate:"required,uuid"`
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

// ModelCategory 模型分类
type ModelCategory = types.ModelCategory

// ModelType 模型类型
type ModelType = types.ModelType

// Language 支持的语言
type Language = types.Language

// Usage 模型用途
type Usage = types.Usage

// ModelState 模型状态
type ModelState = types.ModelState

// SourceWebsite 模型来源网站
type SourceWebsite = types.SourceWebsite

// ImportMethod 版本导入方法
type ImportMethod = types.ImportMethod

// RevisionState 版本状态
type RevisionState = types.RevisionState

// OwnerType 属主类型
type OwnerType = types.OwnerType

// DenialReason 拒绝访问原因
// 对应 proto 中的 DenialReason 枚举
type DenialReason int32

const (
	// DenialReasonUnspecified 未指定（has_permission=true 时使用）
	DenialReasonUnspecified DenialReason = 0
	// DenialReasonNoPermission 无权限（模型权限检查失败）
	DenialReasonNoPermission DenialReason = 1
	// DenialReasonModelNotFound Model 不存在
	DenialReasonModelNotFound DenialReason = 2
	// DenialReasonRevisionNotFound Revision 不存在
	DenialReasonRevisionNotFound DenialReason = 3
	// DenialReasonRevisionMismatch Revision 不属于该 model
	DenialReasonRevisionMismatch DenialReason = 4
	// DenialReasonRevisionDeleting Revision 正在删除中
	DenialReasonRevisionDeleting DenialReason = 5
)

// ModelSpecs 模型规格信息 - API层定义
// 直接包含LLM或Embedding的字段，而不是嵌套对象
type ModelSpecs struct {
	// LLM相关字段
	MaxContextLength int32  `json:"max_context_length,omitempty"` // 上下文窗口大小
	ModelFamily      string `json:"model_family,omitempty"`       // 模型架构系列
	SupportThinking  bool   `json:"support_thinking,omitempty"`   // 是否支持思维链推理

	// Embedding相关字段
	EmbeddingDimensions int32 `json:"embedding_dimensions,omitempty"` // 嵌入向量维度
	EmbeddingTokens     int32 `json:"embedding_tokens,omitempty"`     // 支持的最大token数量

	// CV/Audio specs schema version（CV 默认 1.0）
	SchemaVersion string `json:"schema_version,omitempty"`
}

// Model 模型实体
// 表示平台中的一个完整模型，包含模型的基本信息和所有版本
//
// 用途:
// - 作为API响应返回模型的完整信息
// - 支持模型的查询、更新和管理操作
// - 提供模型的版本历史和关联关系
//
// 关联关系:
// - 一个模型可以有多个版本（Revisions）
// - 模型可以归属于平台、特定的组织、项目或个人
// - 模型可以来源于外部平台（HuggingFace、ModelScope等）
type Model struct {
	ID               string                 `json:"id"`                // 模型唯一标识符
	Name             string                 `json:"name"`              // 模型名称
	Category         types.ModelCategory    `json:"category"`          // 模型分类
	Type             ModelType              `json:"type"`              // 模型类型
	Usages           []Usage                `json:"usages"`            // 模型用途列表（空表示未设置）
	Language         Language               `json:"language"`          // 支持的语言
	CreatorID        int64                  `json:"creator_id"`        // 创建者用户ID
	CreatorName      string                 `json:"creator_name"`      // 创建者用户名称
	Builtin          bool                   `json:"builtin"`           // 是否内置模型
	Recommended      bool                   `json:"recommended"`       // 是否推荐模型
	ClusterID        *string                `json:"cluster_id"`        // 集群ID
	ClusterName      string                 `json:"cluster_name"`      // 集群名称
	OrganizationID   *string                `json:"organization_id"`   // 组织ID
	OrganizationName string                 `json:"organization_name"` // 组织名称
	ProjectID        *string                `json:"project_id"`        // 项目ID
	ProjectName      string                 `json:"project_name"`      // 项目名称
	OwnerID          *int64                 `json:"owner_id"`          // 模型拥有者用户ID
	OwnerName        string                 `json:"owner_name"`        // 模型拥有者用户名称
	OwnerType        OwnerType              `json:"ownertype"`         // 模型共享等级
	Frameworks       []string               `json:"frameworks"`        // 支持的框架列表
	Description      string                 `json:"description"`       // 模型描述
	Readme           string                 `json:"readme"`            // 模型文档
	Tags             []string               `json:"tags"`              // 模型标签列表
	SystemTags       []string               `json:"system_tags"`       // 系统标签列表
	State            ModelState             `json:"state"`             // 模型状态
	CreatedAt        time.Time              `json:"created_at"`        // 创建时间
	UpdatedAt        time.Time              `json:"updated_at"`        // 更新时间
	SourceWebsite    SourceWebsite          `json:"source_website"`    // 下载模型来源
	SourceModelID    string                 `json:"source_model_id"`   // 外部平台模型ID
	Specs            *ModelSpecs            `json:"specs"`             // 模型规格信息
	ExtraInfo        map[string]interface{} `json:"extra_info"`        // 扩展元数据
	Revisions        []*ModelRevision       `json:"revisions"`         // 模型版本列表（可选）
}

// ModelListItem 模型列表项（轻量结构）
// 用于列表接口，避免返回 readme/extra_info/specs 等大字段
type ModelListItem struct {
	ID          string                   `json:"id"`                   // 模型唯一标识符
	Name        string                   `json:"name"`                 // 模型名称
	State       ModelState               `json:"state"`                // 模型状态
	OwnerType   OwnerType                `json:"ownertype"`            // 模型共享等级
	Builtin     bool                     `json:"builtin"`              // 是否内置模型
	CreatorID   int64                    `json:"creator_id"`           // 创建者用户ID
	CreatorName string                   `json:"creator_name"`         // 创建者用户名称
	OwnerID     *int64                   `json:"owner_id,omitempty"`   // 拥有者用户ID（私有模型等）
	OwnerName   string                   `json:"owner_name,omitempty"` // 拥有者名称（OwnerType 为 User 时批量补全）
	Category    types.ModelCategory      `json:"category"`             // 模型分类
	Type        ModelType                `json:"type"`                 // 模型类型
	Usages      []Usage                  `json:"usages"`               // 模型用途列表（空表示未设置）
	Language    Language                 `json:"language"`             // 支持语言
	Recommended bool                     `json:"recommended"`          // 是否推荐模型
	CreatedAt   time.Time                `json:"created_at"`           // 创建时间
	UpdatedAt   time.Time                `json:"updated_at"`           // 更新时间
	Revisions   []*ModelRevisionListItem `json:"revisions"`            // 版本列表（仅 include_revisions=true 时返回）
	SystemTags  []string                 `json:"system_tags"`          // 系统标签列表
	// 列表查询在库中有归属时由服务端填充（ID 来自行数据，名称为批量解析）
	OrganizationID   *string `json:"organization_id,omitempty"`   // 组织ID
	OrganizationName string  `json:"organization_name,omitempty"` // 组织名称
	ProjectID        *string `json:"project_id,omitempty"`        // 项目ID
	ProjectName      string  `json:"project_name,omitempty"`      // 项目名称
}

// ModelRevisionListItem 模型版本列表项（轻量结构）
type ModelRevisionListItem struct {
	ID    string        `json:"id"`    // 版本唯一标识符（UUID）
	Name  string        `json:"name"`  // 版本名称
	State RevisionState `json:"state"` // 版本状态
}

// ModelRevision 模型版本实体
// 表示模型的一个特定版本，包含版本的详细信息和文件管理
//
// 用途:
// - 管理模型的不同版本和迭代
// - 跟踪版本的导入方式和文件状态
// - 支持版本的下载、部署和管理操作
//
// 版本管理:
// - 每个版本都有独立的文件存储和元数据
// - 支持多种导入方式（下载、复制、另存为）
// - 版本间可以建立继承和派生关系
type ModelRevision struct {
	ID                  string                 `json:"id"`                    // 版本唯一标识符
	Name                string                 `json:"name"`                  // 版本名称
	ModelID             string                 `json:"model_id"`              // 关联的模型ID
	Description         *string                `json:"description"`           // 版本描述
	CreatedAt           time.Time              `json:"created_at"`            // 创建时间
	AvailableAt         *time.Time             `json:"available_at"`          // 可用时间
	UpdatedAt           time.Time              `json:"updated_at"`            // 更新时间
	State               RevisionState          `json:"state"`                 // 版本状态
	ImportMethod        ImportMethod           `json:"import_method"`         // 导入方法
	SourceID            string                 `json:"source_id"`             // 关联的版本源ID
	FileMountPath       string                 `json:"file_mount_path"`       // 挂载路径
	SaveAsStoragePath   string                 `json:"saveas_storage_path"`   // 另存为存储路径
	Readme              string                 `json:"readme"`                // 模型文档
	Files               map[string]interface{} `json:"files"`                 // 文件列表信息
	TotalSize           int64                  `json:"total_size"`            // 所有文件总大小（字节）
	UploadEstimatedSize *int64                 `json:"upload_estimated_size"` // 手动上传预估大小（字节）
	UploadModelID       *string                `json:"upload_model_id"`       // 手动上传模型ID（格式：xx/xx）
	ExtraInfo           map[string]interface{} `json:"extra_info"`            // 扩展元数据
	Conf                map[string]interface{} `json:"conf"`                  // 原生配置（可选）
}

// ModelRevisionSource 模型版本源信息
// 表示模型版本的来源信息和下载状态管理
//
// 用途:
// - 跟踪模型版本的外部来源信息
// - 管理从外部平台下载的任务状态
// - 提供版本文件的存储路径和状态信息
//
// 下载管理:
// - 支持从多个外部平台下载模型文件
// - 跟踪下载任务的进度和状态
// - 管理本地存储路径和文件组织
type ModelRevisionSource struct {
	ID              string                    `json:"id"`                // 版本源唯一标识符
	SourceWebsite   string                    `json:"source_website"`    // 来源网站
	SourceModelID   string                    `json:"source_model_id"`   // 来源模型ID
	SourceVersion   string                    `json:"source_version"`    // 版本标识符
	CreatedAt       time.Time                 `json:"created_at"`        // 创建时间
	UpdatedAt       time.Time                 `json:"updated_at"`        // 更新时间
	State           types.RevisionSourceState `json:"state"`             // 版本源状态
	FileStoragePath string                    `json:"file_storage_path"` // 本地存储路径
	Files           map[string]interface{}    `json:"files"`             // 文件列表信息
	TotalSize       int64                     `json:"total_size"`        // 所有文件总大小（字节）
}

// ModelInfo 创建模型时的模型信息
// 包含模型的基本属性和元数据，用于创建新模型时的信息定义
//
// 用途:
// - 定义模型的基本属性（名称、类型、用途等）
// - 配置模型的归属关系（集群、组织、项目）
// - 记录模型的来源和技术规格信息
type ModelInfo struct {
	Name     string        `json:"name"            validate:"required,min=2,max=100"` // 模型名称（必填）
	Category ModelCategory `json:"category"        validate:"omitempty"`              // 模型分类（旧 UI 可不传；服务端按 type 推断并补全）
	Type     ModelType     `json:"type"            validate:"required"`               // 模型类型（必填）
	Usages   []Usage       `json:"usages"`                                            // 模型用途列表（空表示未设置）
	Language Language      `json:"language"        validate:"required"`               // 支持的主要语言，必填
	// ClusterID、OrganizationID、ProjectID由服务端从context中获取，不接受客户端输入
	Frameworks    []string               `json:"frameworks"`                                        // 支持的框架列表
	Description   string                 `json:"description"     validate:"max=1000"`               // 模型描述，最大1000字符
	Readme        *string                `json:"readme"          validate:"omitempty,min=1"`        // 模型说明文档，可选
	Tags          []string               `json:"tags"            validate:"omitempty,dive,max=100"` // 模型标签列表，可选，每个最大100字符
	SourceWebsite SourceWebsite          `json:"source_website"`                                    // 模型来源平台
	SourceModelID string                 `json:"source_model_id" validate:"omitempty,max=100"`      // 来源平台的模型ID
	Specs         *ModelSpecs            `json:"specs"`                                             // 模型技术规格信息
	ExtraInfo     map[string]interface{} `json:"extra_info"`                                        // 扩展元数据
}

// ShareModelInfo 分享模型时的简化模型信息
// 用于分享模型时，大部分字段从源模型自动复制，用户只需要提供需要自定义的字段
//
// 设计原则:
// - 默认从源模型复制所有信息
// - 只允许用户覆盖少数关键字段
// - 简化用户输入，提高易用性
type ShareModelInfo struct {
	Name        string  `json:"name"        validate:"omitempty,min=2,max=100"` // 模型名称，可选覆盖
	Description string  `json:"description" validate:"omitempty,max=1000"`      // 模型描述，可选覆盖
	Readme      *string `json:"readme"      validate:"omitempty,min=1"`         // 模型说明文档，可选覆盖
}

// RevisionInfo 创建版本时的版本信息
// 包含模型特定版本的详细信息和导入配置
//
// 用途:
// - 定义模型的具体版本标识和描述
// - 配置模型文件的导入方式和来源路径
// - 支持多种导入方式（下载、本地复制、另存为等）
//
// 导入方式说明:
// - Download: 从外部平台下载，使用SourceVersion指定版本
// - ManualUpload: 手动复制本地文件，FileMountPath由服务端自动生成
// - SaveAs: 基于现有版本另存，使用SaveAsStoragePath指定源路径
type RevisionInfo struct {
	Name         string                 `json:"name"                  validate:"required,min=1,max=32"` // 版本名称，必填，1-32字符
	Description  *string                `json:"description"           validate:"omitempty,max=1000"`    // 版本描述，可选，最大1000字符
	ImportMethod ImportMethod           `json:"import_method"         validate:"required"`              // 导入方式，必填
	Readme       *string                `json:"readme"                validate:"omitempty,min=1"`       // 版本说明文档，可选
	Conf         map[string]interface{} `json:"conf,omitempty"`                                         // 原生配置（可选，分享/复制场景可直接从DB继承）
	// Files字段由服务端管理，不接受客户端输入
	// TotalSize字段由服务端计算，不接受客户端输入
	// FileMountPath字段由服务端自动生成，不接受客户端输入
	ExtraInfo           map[string]interface{} `json:"extra_info"`                                                                                  // 扩展元数据
	SourceVersion       *string                `json:"source_version"        validate:"omitempty,max=100"`                                          // 来源版本标识，可选，最大100字符
	SaveAsStoragePath   string                 `json:"saveas_storage_path"   validate:"omitempty,max=500"`                                          // 另存为源路径，最大500字符
	UploadEstimatedSize *int64                 `json:"upload_estimated_size" validate:"omitempty,gt=0"`                                             // 手动上传预估大小（字节），仅Manual Copy时使用
	UploadModelID       *string                `json:"upload_model_id"       validate:"omitempty,max=100,pattern=^[a-zA-Z0-9_-]+/[a-zA-Z0-9._-]+$"` // 手动上传模型ID（格式：xx/xx），仅Manual Upload时使用
}

// CreateModelRequest 创建模型请求
// 用于创建新模型并同时创建其第一个版本的请求结构
//
// 业务场景:
// - 用户首次导入模型时使用
// - 支持从外部平台下载、本地复制、另存为等多种导入方式
// - 一次请求同时创建模型基本信息和首个版本信息
type CreateModelRequest struct {
	ModelInfo    *ModelInfo    `json:"model_info"    validate:"required"` // 模型基本信息，必填
	RevisionInfo *RevisionInfo `json:"revision_info" validate:"required"` // 版本信息，必填
}

// CreateModelResponse 创建模型响应
// 返回新创建的模型和版本的标识符
//
// 用途:
// - 客户端可以使用返回的ID进行后续操作
// - ModelID用于模型级别的操作（更新模型信息、删除模型等）
// - RevisionID用于版本级别的操作（查看版本详情、下载模型文件等）
// - TicketID用于工单操作（可选，仅ManualUpload方式时返回）
type CreateModelResponse struct {
	ModelID    string  `json:"model_id"`            // 模型唯一标识符
	RevisionID string  `json:"revision_id"`         // 版本唯一标识符
	TicketID   *string `json:"ticket_id,omitempty"` // 工单ID（可选，仅ManualUpload方式时返回）
}

// UpdateModelInfo 更新模型信息（所有字段可选）
// Note: Readme is handled by separate UpdateModelRevisionReadme
type UpdateModelInfo struct {
	Name        string                 `json:"name"        validate:"omitempty,min=2,max=100"`
	Usages      []Usage                `json:"usages"`
	Language    Language               `json:"language"`
	Frameworks  []string               `json:"frameworks"`
	Description *string                `json:"description" validate:"omitempty,max=1000"`
	Tags        []string               `json:"tags"        validate:"omitempty,dive,max=100"`
	Specs       *ModelSpecs            `json:"specs"`
	ExtraInfo   map[string]interface{} `json:"extra_info"`
}

// UpdateModelRequest 更新模型请求
type UpdateModelRequest struct {
	ModelIdentifier
	ModelInfo *UpdateModelInfo `json:"model_info" validate:"required"`
}

// SetModelRecommendRequest 设置模型推荐状态请求
type SetModelRecommendRequest struct {
	ModelIdentifier
	RecommendScore int32   `json:"recommend_score"`    // 0=取消推荐；非 0=设置得分
	Slogan         *string `json:"slogan,omitempty"`   // 可选，最长 60 字符
	ImageID        *string `json:"image_id,omitempty"` // 可选，素材 UUID
}

// ListRecommendedModelsRequest 推荐列表请求
type ListRecommendedModelsRequest struct {
	Mode   string                  `json:"mode"`             // constants.RecommendModeTop | constants.RecommendModeGeneral | constants.RecommendModeAll
	Paging *pbcommon.PagingRequest `json:"paging,omitempty"` // 仅 constants.RecommendModeAll
	// 以下筛选字段，仅 constants.RecommendModeGeneral/constants.RecommendModeAll 生效；constants.RecommendModeTop 忽略筛选
	Names       []string              `json:"names,omitempty"`
	Types       []ModelType           `json:"types,omitempty"`
	States      []string              `json:"states,omitempty"`
	Builtin     *bool                 `json:"builtin,omitempty"`
	Recommended *bool                 `json:"recommended,omitempty"`
	ClusterID   *string               `json:"cluster_id,omitempty"`
	OwnerID     *int64                `json:"owner_id,omitempty"`
	CreatorID   *int64                `json:"creator_id,omitempty"`
	Frameworks  []string              `json:"frameworks,omitempty"`
	OwnerTypes  []OwnerType           `json:"ownertypes,omitempty"`
	Languages   []Language            `json:"languages,omitempty"`
	Usages      []Usage               `json:"usages,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	Categories  []types.ModelCategory `json:"categories,omitempty"`
	SystemTags  []string              `json:"system_tags,omitempty"`
}

// ListRecommendedModelsResponse 推荐列表响应
type ListRecommendedModelsResponse struct {
	Paging *pbcommon.PagingInfo        `json:"paging,omitempty"`
	Items  []*RecommendedModelListItem `json:"items"`
}

// RecommendedModelListItem 推荐列表单项
type RecommendedModelListItem struct {
	Model          *Model     `json:"model"`
	Slogan         *string    `json:"slogan,omitempty"`
	ImageID        *string    `json:"image_id,omitempty"`
	RecommendedAt  *time.Time `json:"recommended_at,omitempty"`
	Operator       *int64     `json:"operator,omitempty"`
	RecommendScore *int32     `json:"recommend_score,omitempty"` // 仅 constants.RecommendModeAll 返回
}

// BatchGetModelRecommendFlagsRequest 批量查询推荐角标
type BatchGetModelRecommendFlagsRequest struct {
	Type string   `json:"type"` // model
	IDs  []string `json:"ids"`
}

// BatchGetModelRecommendFlagsResponse 批量查询推荐角标响应
type BatchGetModelRecommendFlagsResponse struct {
	Type  string                    `json:"type"`
	Items []*ModelRecommendFlagItem `json:"items"`
}

// ModelRecommendFlagItem 单个模型的角标
type ModelRecommendFlagItem struct {
	ID        string `json:"id"`
	IsTop     bool   `json:"is_top"`
	IsGeneral bool   `json:"is_general"`
}

// ListModelsRequest 查询模型列表请求
type ListModelsRequest struct {
	// 分页参数
	Paging *pbcommon.PagingRequest `json:"paging,omitempty"` // 分页请求参数

	IncludeRevisions bool `json:"include_revisions,omitempty"`
	// 移除单值查询字段，统一使用多值查询
	Names          []string              `json:"names,omitempty"`           // 模型名称列表（支持模糊匹配）
	Types          []ModelType           `json:"types,omitempty"`           // 模型类型列表
	States         []string              `json:"states,omitempty"`          // 模型状态列表
	Builtin        *bool                 `json:"builtin,omitempty"`         // 是否内置模型
	Recommended    *bool                 `json:"recommended,omitempty"`     // 是否推荐模型
	ClusterID      *string               `json:"cluster_id,omitempty"`      // 集群ID
	OrganizationID *string               `json:"organization_id,omitempty"` // 组织ID
	ProjectID      *string               `json:"project_id,omitempty"`      // 项目ID
	OwnerID        *int64                `json:"owner_id,omitempty"`        // 拥有者ID
	CreatorID      *int64                `json:"creator_id,omitempty"`      // 创建者ID
	Frameworks     []string              `json:"frameworks,omitempty"`      // 框架列表
	OwnerTypes     []OwnerType           `json:"ownertypes,omitempty"`      // 属主类型列表
	Languages      []Language            `json:"languages,omitempty"`       // 语言列表
	Usages         []Usage               `json:"usages,omitempty"`          // 用途列表
	Tags           []string              `json:"tags,omitempty"`            // 模型标签列表（多值过滤），可选
	Categories     []types.ModelCategory `json:"categories,omitempty"`      // 模型分类过滤
	SystemTags     []string              `json:"system_tags,omitempty"`     // 系统标签过滤

	// 用户信息和权限相关字段
	UserInfo          map[string]string `json:"user_info,omitempty"`           // 用户信息
	CurrentOrgID      string            `json:"current_org_id,omitempty"`      // 当前组织ID
	CurrentProjectID  string            `json:"current_project_id,omitempty"`  // 当前项目ID
	VisibleOrgIDs     []string          `json:"visible_org_ids,omitempty"`     // 用户可见的组织ID列表
	VisibleProjectIDs []string          `json:"visible_project_ids,omitempty"` // 用户可见的项目ID列表
}

// ListModelsResponse 查询模型列表响应
type ListModelsResponse struct {
	// 分页信息
	Paging *pbcommon.PagingInfo `json:"paging"` // 分页信息，包含总数、当前页等

	Models []*ModelListItem `json:"models"`
}

// BatchDeleteModelsRequest 批量删除模型请求
type BatchDeleteModelsRequest struct {
	ModelIDs []string `json:"model_ids" validate:"required,min=1,max=50"`
	Force    bool     `json:"force"` // 是否强制删除，默认为 false。当为 true 时，不检查 in-use 直接删除
}

// DeleteFailureItem 删除失败项
type DeleteFailureItem struct {
	ID           string `json:"id"`
	ErrorMessage string `json:"error_message"`
	ErrorCode    string `json:"error_code"` // 错误码（如：MODEL_IN_USE, REVISION_IN_USE, PERMISSION_DENIED等）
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

// CheckModelAccessPermissionRequest 检查模型访问权限请求
type CheckModelAccessPermissionRequest struct {
	ModelIdentifier
	RevisionID string `json:"revision_id,omitempty" validate:"omitempty,uuid"` // 版本ID（可选），如果提供，会检查该版本是否已删除
}

// CheckModelAccessPermissionResponse 检查模型访问权限响应
type CheckModelAccessPermissionResponse struct {
	HasPermission  bool          `json:"has_permission"`          // 是否有权限
	OwnerType      OwnerType     `json:"owner_type"`              // 模型的 owner type
	OrganizationID *string       `json:"organization_id"`         // 组织ID（如果有）
	ProjectID      *string       `json:"project_id"`              // 项目ID（如果有）
	UserID         *int64        `json:"user_id"`                 // 用户ID（如果有）
	DenialReason   *DenialReason `json:"denial_reason,omitempty"` // 拒绝原因（仅在 has_permission=false 时返回）
}

// GetModelResponse 获取模型详情响应
type GetModelResponse struct {
	Model *Model `json:"model"`
}

// GetModelStatisticsResponse 模型统计响应（纯统计数据）
type GetModelStatisticsResponse struct {
	Total              int64 `json:"total"`                // 所有类型模型的总数
	PrivateModelsCount int64 `json:"private_models_count"` // 用户私人模型数量
	SharedModelsCount  int64 `json:"shared_models_count"`  // 用户可见的共享模型数量
}

// ListModelsInStatisticsResponse 统计模式下的模型列表响应
type ListModelsInStatisticsResponse struct {
	// 分页信息
	Paging *pbcommon.PagingInfo `json:"paging"` // 分页信息，包含总数、当前页等

	Models []*ModelListItem `json:"models"`
}

// AvailableRevisionItem 可用版本列表项（更简洁）
type AvailableRevisionItem struct {
	ID   string `json:"id"`   // 版本UUID
	Name string `json:"name"` // 版本名称
}

// AvailableModelItem 可用模型列表项（更简洁）
// 仅返回模型与版本都为 AVAILABLE 的记录
type AvailableModelItem struct {
	ID             string                   `json:"id"` // 模型UUID
	Name           string                   `json:"name"`
	OwnerType      OwnerType                `json:"ownertype"`
	OrganizationID *string                  `json:"organization_id,omitempty"`
	ProjectID      *string                  `json:"project_id,omitempty"`
	OwnerID        *int64                   `json:"owner_id,omitempty"`
	Builtin        bool                     `json:"builtin"`
	Revisions      []*AvailableRevisionItem `json:"revisions"`
	Category       types.ModelCategory      `json:"category"` // 模型分类
	Type           ModelType                `json:"type"`     // 模型类型
	Usages         []Usage                  `json:"usages"`   // 模型用途（空表示未设置）
}

// ListAvailableModelsResponse 查询可用模型列表响应
type ListAvailableModelsResponse struct {
	Paging *pbcommon.PagingInfo  `json:"paging"`
	Models []*AvailableModelItem `json:"models"`
}

// DeleteWithScopeRequest 根据作用域删除模型请求
type DeleteWithScopeRequest struct {
	ScopeType      string `json:"scope_type"       validate:"required,oneof=platform organization project"` // 作用域类型
	ScopeID        string `json:"scope_id"         validate:"required,uuid"`                                // 作用域ID
	IsRemoveMember bool   `json:"is_remove_member"`                                                         // 是否删除成员
	UserID         *int64 `json:"user_id"          validate:"omitempty,gt=0"`                               // 用户ID（当is_remove_member为true时必填）
}

// DeleteWithScopeResponse 根据作用域删除模型响应
type DeleteWithScopeResponse struct {
	Success bool `json:"success"` // 删除是否成功
}

// ModelUnit 模型单元结构体，用于表示模型或版本的基本信息
type ModelUnit struct {
	Type string     `json:"type"` // "model" 或 "revision"
	ID   types.UUID `json:"id"`   // 模型或版本的UUID
}

// ModelUnitInfo 模型单元详细信息，类似于SimplifiedOrgUnitInfo
type ModelUnitInfo struct {
	Type string     `json:"type"` // "model" 或 "revision"
	ID   types.UUID `json:"id"`   // 模型或版本的UUID
	Name string     `json:"name"` // 模型或版本的名称
}

// BatchGetModelUnitWithIDsRequest 根据ID列表获取模型和版本信息的请求
type BatchGetModelUnitWithIDsRequest struct {
	ModelUnits []*ModelUnit `json:"model_units" validate:"required,min=1,max=100"` // 模型单元列表，必填，最多100个
}

// BatchGetModelUnitWithIDsResponse 根据ID列表获取模型和版本信息的响应
type BatchGetModelUnitWithIDsResponse struct {
	ModelUnits map[string]*ModelUnitInfo `json:"model_units"` // 成功查询到的模型单元信息映射，key为ID字符串
	BadIDs     []types.UUID              `json:"bad_ids"`     // 查询失败的ID列表
}
