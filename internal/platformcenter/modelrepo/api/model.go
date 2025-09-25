// Package api defines the API layer data structures and types for model repository.
package api

import (
	"fmt"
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

// OwnerType 属主类型
type OwnerType = types.OwnerType

// LLMSpecs LLM模型规格信息
type LLMSpecs = types.LLMSpecs

// EmbeddingSpecs Embedding模型规格信息
type EmbeddingSpecs = types.EmbeddingSpecs

// ModelSpecs 模型规格信息
type ModelSpecs = types.ModelSpecs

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
	Type             ModelType              `json:"type"`              // 模型类型
	Usage            string                 `json:"usage"`             // 模型用途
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
	State            ModelState             `json:"state"`             // 模型状态
	CreatedAt        time.Time              `json:"created_at"`        // 创建时间
	UpdatedAt        time.Time              `json:"updated_at"`        // 更新时间
	SourceWebsite    SourceWebsite          `json:"source_website"`    // 下载模型来源
	SourceModelID    string                 `json:"source_model_id"`   // 外部平台模型ID
	Specs            *ModelSpecs            `json:"specs"`             // 模型规格信息
	ExtraInfo        map[string]interface{} `json:"extra_info"`        // 扩展元数据
	Revisions        []*ModelRevision       `json:"revisions"`         // 模型版本列表（可选）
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
	ID              string                 `json:"id"`                // 版本源唯一标识符
	SourceWebsite   string                 `json:"source_website"`    // 来源网站
	SourceModelID   string                 `json:"source_model_id"`   // 来源模型ID
	SourceVersion   string                 `json:"source_version"`    // 版本标识符
	CreatedAt       time.Time              `json:"created_at"`        // 创建时间
	UpdatedAt       time.Time              `json:"updated_at"`        // 更新时间
	Status          string                 `json:"status"`            // 下载状态
	FileStoragePath string                 `json:"file_storage_path"` // 本地存储路径
	Files           map[string]interface{} `json:"files"`             // 文件列表信息
	TotalSize       int64                  `json:"total_size"`        // 所有文件总大小（字节）
}

// ModelInfo 创建模型时的模型信息
// 包含模型的基本属性和元数据，用于创建新模型时的信息定义
//
// 用途:
// - 定义模型的基本属性（名称、类型、用途等）
// - 配置模型的归属关系（集群、组织、项目）
// - 记录模型的来源和技术规格信息
type ModelInfo struct {
	Name     string    `json:"name"            validate:"required,min=2,max=100"` // 模型名称，必填，2-100字符
	Type     ModelType `json:"type"            validate:"required"`               // 模型类型，必填
	Usage    string    `json:"usage"           validate:"required,min=1,max=50"`  // 模型用途，必填，1-50字符
	Language Language  `json:"language"        validate:"required"`               // 支持的主要语言，必填
	// ClusterID、OrganizationID、ProjectID由服务端从context中获取，不接受客户端输入
	Frameworks    []string               `json:"frameworks"`                                   // 支持的框架列表
	Description   string                 `json:"description"     validate:"max=1000"`          // 模型描述，最大1000字符
	Readme        *string                `json:"readme"          validate:"omitempty,min=1"`   // 模型说明文档，可选
	SourceWebsite SourceWebsite          `json:"source_website"`                               // 模型来源平台
	SourceModelID string                 `json:"source_model_id" validate:"omitempty,max=100"` // 来源平台的模型ID
	Specs         *ModelSpecs            `json:"specs"`                                        // 模型技术规格信息
	ExtraInfo     map[string]interface{} `json:"extra_info"`                                   // 扩展元数据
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
// - ManualUpload: 手动复制本地文件，使用FileMountPath指定路径
// - SaveAs: 基于现有版本另存，使用SaveAsStoragePath指定源路径
type RevisionInfo struct {
	Name          string       `json:"name"                  validate:"required,min=1,max=32"` // 版本名称，必填，1-32字符
	Description   *string      `json:"description"           validate:"omitempty,max=1000"`    // 版本描述，可选，最大1000字符
	ImportMethod  ImportMethod `json:"import_method"         validate:"required"`              // 导入方式，必填
	FileMountPath string       `json:"file_mount_path"       validate:"omitempty,max=500"`     // 文件挂载路径，最大500字符
	Readme        *string      `json:"readme"                validate:"omitempty,min=1"`       // 版本说明文档，可选
	// Files字段由服务端管理，不接受客户端输入
	// TotalSize字段由服务端计算，不接受客户端输入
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
type CreateModelResponse struct {
	ModelID    string `json:"model_id"`    // 模型唯一标识符
	RevisionID string `json:"revision_id"` // 版本唯一标识符
}

// UpdateModelInfo 更新模型信息（所有字段可选）
// Note: Readme is handled by separate UpdateModelRevisionReadme
type UpdateModelInfo struct {
	Name        string                 `json:"name"        validate:"omitempty,min=2,max=100"`
	Usage       string                 `json:"usage"       validate:"omitempty,min=1,max=50"`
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

// SetModelRecommendRequest 设置模型推荐状态请求
type SetModelRecommendRequest struct {
	ModelIdentifier
	Recommend bool `json:"recommend"`
}

// ListModelsRequest 查询模型列表请求
type ListModelsRequest struct {
	// 分页参数
	Paging *pbcommon.PagingRequest `json:"paging,omitempty"` // 分页请求参数

	IncludeRevisions bool `json:"include_revisions,omitempty"`
	// 移除单值查询字段，统一使用多值查询
	Names            []string    `json:"names,omitempty"`             // 模型名称列表（支持模糊匹配）
	Types            []ModelType `json:"types,omitempty"`             // 模型类型列表
	States           []string    `json:"states,omitempty"`            // 模型状态列表
	Builtin          *bool       `json:"builtin,omitempty"`           // 是否内置模型
	Recommended      *bool       `json:"recommended,omitempty"`       // 是否推荐模型
	ClusterName      *string     `json:"cluster_name,omitempty"`      // 集群名称
	OrganizationName *string     `json:"organization_name,omitempty"` // 组织名称
	ProjectName      *string     `json:"project_name,omitempty"`      // 项目名称
	OwnerName        *string     `json:"owner_name,omitempty"`        // 拥有者名称
	Frameworks       []string    `json:"frameworks,omitempty"`        // 框架列表
	OwnerTypes       []OwnerType `json:"ownertypes,omitempty"`        // 属主类型列表
	Languages        []Language  `json:"languages,omitempty"`         // 语言列表
	Usages           []string    `json:"usages,omitempty"`            // 用途列表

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
// TODO use ModelUnit as parameter
type GetModelStatisticsRequest struct {
	Scope   string  `json:"scope"    validate:"required,oneof=platform organization project user"`
	ScopeID *string `json:"scope_id" validate:"omitempty,uuid"`
}

// GetModelStatisticsResponse 模型统计响应
type GetModelStatisticsResponse struct {
	Counts map[string]int32 `json:"counts"`
	Total  int32            `json:"total"`
}

// JobFile 作业文件信息
type JobFile struct {
	Name       string    `json:"name"        validate:"required,min=1,max=1000"`
	Path       string    `json:"path"        validate:"required,min=1,max=1000"`
	Size       int64     `json:"size"        validate:"gte=0"`
	Checksum   string    `json:"checksum"    validate:"max=128"`
	ModifiedAt time.Time `json:"modified_at"`
}

// JobStatus 作业状态信息
type JobStatus struct {
	SourceID     string     `json:"source_id"     validate:"required,uuid"`
	Status       string     `json:"status"        validate:"required,oneof=SUCCESS FAILED"`
	ErrorMessage *string    `json:"error_message"`
	StoragePath  *string    `json:"storage_path"`
	Files        []*JobFile `json:"files"`
	TotalSize    int64      `json:"total_size"` // 所有文件总大小（字节）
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

// DeleteUserModelsInProjectsRequest 删除用户在项目列表中的所有模型请求
type DeleteUserModelsInProjectsRequest struct {
	ProjectIDs []string `json:"project_ids" validate:"required,min=1,max=100"` // 项目ID列表，必填，最多100个
	UserID     int64    `json:"user_id"     validate:"required,gt=0"`          // 用户ID，必填
	Force      bool     `json:"force"`                                         // 是否强制删除
}

// DeleteUserModelsInProjectsResponse 删除用户在项目列表中的所有模型响应
type DeleteUserModelsInProjectsResponse struct {
	BatchOperationResponse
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

// GetModelUnitWithIDsRequest 根据ID列表获取模型和版本信息的请求
type GetModelUnitWithIDsRequest struct {
	ModelUnits []*ModelUnit `json:"model_units" validate:"required,min=1,max=100"` // 模型单元列表，必填，最多100个
}

// GetModelUnitWithIDsResponse 根据ID列表获取模型和版本信息的响应
type GetModelUnitWithIDsResponse struct {
	ModelUnits map[string]*ModelUnitInfo `json:"model_units"` // 成功查询到的模型单元信息映射，key为ID字符串
	BadIDs     []types.UUID              `json:"bad_ids"`     // 查询失败的ID列表
}

// ValidateRevisionInfoByImportMethod 根据导入方式验证版本信息
// 这是API层的验证，用于在请求到达业务层之前进行完整的参数检查
func ValidateRevisionInfoByImportMethod(revision *RevisionInfo) error {
	if revision == nil {
		return fmt.Errorf("revision info is required")
	}

	switch revision.ImportMethod {
	case types.ImportMethodDownload:
		// 下载方式：SaveAsStoragePath 应为空
		if revision.SaveAsStoragePath != "" {
			return fmt.Errorf("saveas_storage_path should be empty for download import method")
		}

	case types.ImportMethodSaveAs:
		// 另存为方式：SaveAsStoragePath 必填
		if revision.SaveAsStoragePath == "" {
			return fmt.Errorf("saveas_storage_path is required for save-as import method")
		}

	case types.ImportMethodManualUpload:
		// 手动复制方式：SaveAsStoragePath 应为空
		if revision.SaveAsStoragePath != "" {
			return fmt.Errorf("saveas_storage_path should be empty for manual upload import method")
		}

	default:
		return fmt.Errorf("unsupported import method: %v", revision.ImportMethod)
	}

	return nil
}
