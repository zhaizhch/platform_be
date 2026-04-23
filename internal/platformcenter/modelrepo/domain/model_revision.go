// Package domain defines the domain layer entities and business logic for model repository.
package domain

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ModelEntity 模型实体 - Domain层结构体，用于数据库映射
// 对应数据库表: models
//
// 表结构说明:
// - 继承BaseModel，包含ID、CreatedAt、UpdatedAt等基础字段
// - 使用GORM标签定义数据库约束和映射关系
// - 支持JSON字段存储复杂数据结构
//
// 业务约束:
// - Name: 模型名称，必填，最大255字符
// - Type: 模型类型，限定为预定义的枚举值
// - Language: 支持语言，限定为预定义的枚举值
// - State: 模型状态，影响模型的可用性
// - SourceWebsite: 来源网站，限定为支持的平台
//
// 关联关系:
// - 一个模型可以有多个版本（ModelRevisionEntity）
// - 可以归属于集群、组织或项目
// - 有创建者和拥有者的用户关联
type ModelEntity struct {
	types.BaseModel

	// 基本信息字段
	Name     string  `json:"name"     gorm:"not null;size:255"`                                                                                                                                                                                                                                                                                                                               // 模型名称，必填，最大255字符
	Category string  `json:"category" gorm:"not null;size:50;check:category IN ('NLP', 'MULTIMODAL', 'CV', 'AUDIO')"`                                                                                                                                                                                                                                                                         // 模型分类，限定枚举值
	Type     string  `json:"type"     gorm:"not null;size:50;check:type IN ('LLM', 'EMBEDDING', 'RERANK', 'MLLM', 'NLP_OTHER', 'MULTIMODAL_OTHER', 'CV_OTHER', 'AUDIO_OTHER', 'IMAGE_GENERATION', 'IMAGE_DETECTION', 'IMAGE_CLASSIFICATION', 'VIDEO_GENERATION', 'VIDEO_DETECTION', 'VIDEO_CLASSIFICATION', 'TTS', 'TEXT_TO_AUDIO', 'ASR', 'AUDIO_TO_AUDIO', 'AUDIO_CLASSIFICATION', 'VAD')"` // 模型类型，限定枚举值
	Usage    *string `json:"usage"    gorm:"size:50"`                                                                                                                                                                                                                                                                                                                                         // 模型用途，可选，最大50字符
	Language string  `json:"language" gorm:"not null;size:50;check:language IN ('EN', 'CN', 'CN_EN', 'OTHERS')"`                                                                                                                                                                                                                                                                              // 支持语言，限定枚举值

	// 用户关联字段
	CreatorID int64  `json:"creator_id" gorm:"not null"` // 创建者用户ID，必填
	OwnerID   *int64 `json:"owner_id"`                   // 拥有者用户ID，可选
	OwnerType int32  `json:"owner_type" gorm:"not null"` // 拥有者类型，必填

	// 系统属性字段
	Builtin     bool `json:"builtin"     gorm:"default:false"` // 是否内置模型，默认false
	Recommended bool `json:"recommended" gorm:"default:false"` // 是否推荐模型，默认false

	// 归属关系字段
	ClusterID      *types.UUID `json:"cluster_id"      gorm:"type:uuid"` // 所属集群ID，可选
	OrganizationID *types.UUID `json:"organization_id" gorm:"type:uuid"` // 所属组织ID，可选
	ProjectID      *types.UUID `json:"project_id"      gorm:"type:uuid"` // 所属项目ID，可选

	// 技术信息字段
	Frameworks  FrameworksJSONB `json:"frameworks"  gorm:"column:frameworks;type:jsonb"`  // 支持的算法框架，JSON格式，使用Scanner/Valuer自动解析
	Description *string         `json:"description" gorm:"type:text"`                     // 模型描述，可选，文本类型
	Readme      string          `json:"readme"      gorm:"not null;type:text"`            // 模型说明文档，必填，文本类型
	Tags        TagsJSONB       `json:"tags"        gorm:"column:tags;type:jsonb"`        // 模型标签列表，JSON格式存储，使用Scanner/Valuer自动解析
	SystemTags  TagsJSONB       `json:"system_tags" gorm:"column:system_tags;type:jsonb"` // 系统标签列表，JSON格式存储，使用Scanner/Valuer自动解析

	// 状态和来源字段
	State         string  `json:"state"           gorm:"not null;size:50;default:'UNAVAILABLE';check:state IN ('CREATED', 'ALLOCATING', 'ALLOCATED', 'IMPORTING', 'IMPORTED', 'AVAILABLE', 'UNAVAILABLE', 'DELETING')"` // 模型状态，限定枚举值。注意：IMPORT_COMMITTING 是 revision 状态，映射到模型的 IMPORTING 状态
	SourceWebsite *string `json:"source_website"  gorm:"size:50;check:source_website IS NULL OR source_website = '' OR source_website IN ('HUGGINGFACE_MIRROR', 'MODELSCOPE')"`                                         // 来源网站，限定枚举值
	SourceModelID *string `json:"source_model_id" gorm:"size:255"`                                                                                                                                                      // 来源平台的模型ID，可选

	// JSON存储字段
	Specs     SpecsJSONB     `json:"specs"      gorm:"type:jsonb;default:'{}'"` // 模型规格信息，JSONB格式，使用Scanner/Valuer自动解析
	ExtraInfo ExtraInfoJSONB `json:"extra_info" gorm:"type:jsonb;default:'{}'"` // 扩展信息，JSONB格式，使用Scanner/Valuer自动解析
}

// TableName 返回表名
// TableName 返回模型实体对应的数据库表名
// 实现gorm的Tabler接口，指定表名为"models"
func (m *ModelEntity) TableName() string {
	return "models"
}

// ModelRevisionEntity 模型版本实体 - Domain层结构体
// 对应数据库表: model_revisions
//
// 表结构说明:
// - 继承BaseModel，包含ID、CreatedAt、UpdatedAt等基础字段
// - 每个版本都关联到一个模型（ModelID）和一个版本源（SourceID）
// - 支持多种导入方式和状态管理
//
// 业务约束:
// - Name: 版本名称，必填，最大255字符
// - ModelID: 所属模型ID，必填，外键约束
// - State: 版本状态，限定为预定义的枚举值
// - ImportMethod: 导入方式，限定为预定义的枚举值
// - SourceID: 版本源ID，可选，外键约束（允许为NULL，因为source可能后于revision创建）
//
// 关联关系:
// - 属于一个模型（Model），级联删除
// - 关联一个版本源（Source），级联删除
// - 版本源记录了下载状态和文件路径信息
type ModelRevisionEntity struct {
	types.BaseModel

	// 基本信息字段
	Name        string     `json:"name"        gorm:"column:name;not null;size:255"`      // 版本名称，必填，最大255字符
	ModelID     types.UUID `json:"model_id"    gorm:"column:model_id;type:uuid;not null"` // 所属模型ID，必填，外键
	Description *string    `json:"description" gorm:"column:description;type:text"`       // 版本描述，可选，文本类型

	// 时间和状态字段
	AvailableAt *time.Time `json:"available_at" gorm:"column:available_at"`                                                                                                                                                       // 版本可用时间，可选
	State       string     `json:"state"        gorm:"column:state;not null;size:50;check:state IN ('CREATED', 'ALLOCATING', 'ALLOCATED', 'IMPORTING', 'IMPORT_COMMITTING', 'IMPORTED', 'AVAILABLE', 'UNAVAILABLE', 'DELETING')"` // 版本状态，限定枚举值

	// 导入相关字段
	ImportMethod string      `json:"import_method" gorm:"column:import_method;not null;size:50;check:import_method IN ('DOWNLOAD', 'MANUAL_UPLOAD', 'SAVE_AS', 'SHARE')"` // 导入方式，限定枚举值
	SourceID     *types.UUID `json:"source_id"     gorm:"column:source_id;type:uuid"`                                                                                     // 版本源ID，可选，外键

	// 路径相关字段
	FileMountPath     *string `json:"file_mount_path"     gorm:"column:file_mount_path;size:255"`     // 文件挂载路径，可选，最大255字符
	SaveAsStoragePath *string `json:"saveas_storage_path" gorm:"column:saveas_storage_path;size:255"` // 另存为源路径，可选，最大255字符

	// 文件和存储字段
	Readme              string  `json:"readme"                gorm:"column:readme;not null;type:text"`         // 版本说明文档，必填，文本类型
	Files               []byte  `json:"files"                 gorm:"column:files;type:jsonb;default:'{}'"`     // 文件列表，JSONB格式，默认空对象
	TotalSize           int64   `json:"total_size"            gorm:"column:total_size;type:bigint"`            // 所有文件总大小（字节）
	UploadEstimatedSize *int64  `json:"upload_estimated_size" gorm:"column:upload_estimated_size;type:bigint"` // 手动上传预估大小（字节），仅Manual Upload时使用
	UploadModelID       *string `json:"upload_model_id"       gorm:"column:upload_model_id;size:255"`          // 手动上传模型ID（格式：xx/xx），仅Manual Upload时使用

	// JSON存储字段
	ExtraInfo []byte `json:"extra_info" gorm:"column:extra_info;type:jsonb;default:'{}'"` // 扩展信息，JSONB格式，默认空对象
	Conf      []byte `json:"conf"       gorm:"column:conf;type:jsonb;default:'{}'"`       // 原生配置，JSONB格式，默认空对象

	// 关联关系
	Model  *ModelEntity               `json:"model"  gorm:"foreignKey:ModelID;references:ID;constraint:OnDelete:CASCADE"`  // 所属模型，级联删除
	Source *ModelRevisionSourceEntity `json:"source" gorm:"foreignKey:SourceID;references:ID;constraint:OnDelete:CASCADE"` // 关联版本源，级联删除
}

// TableName 返回表名
// TableName 返回模型版本实体对应的数据库表名
// 实现gorm的Tabler接口，指定表名为"model_revisions"
func (mr *ModelRevisionEntity) TableName() string {
	return "model_revisions"
}

// ModelRevisionSourceEntity 模型版本源实体 - Domain层结构体
// 对应数据库表: model_revision_sources
//
// 表结构说明:
// - 继承BaseModel，包含ID、CreatedAt、UpdatedAt等基础字段
// - 记录模型版本的来源信息和下载状态
// - 支持从多个外部平台下载模型文件
//
// 业务约束:
// - State: 版本源状态，限定为预定义的枚举值
// - FileStoragePath: 文件存储路径，必填，记录本地存储位置
// - SourceWebsite/SourceModelID/SourceVersion: 来源信息，可选
//
// 状态说明:
// - "CREATED": 已创建状态
// - "PENDING": 待处理状态
// - "RUNNING": 运行中状态（正在从外部平台下载模型文件）
// - "COMPLETED": 已完成状态（模型文件已下载完成并可用）
// - "CANCELED": 已取消状态
// - "FAILED": 失败状态
// - "DELETING": 正在删除状态
//
// 用途:
// - 跟踪从外部平台下载的模型文件状态
// - 管理本地文件存储路径和组织结构
// - 支持重新下载和状态恢复
type ModelRevisionSourceEntity struct {
	types.BaseModel

	// 来源信息字段
	SourceWebsite *string `json:"source_website"  gorm:"column:source_website;size:255"`  // 来源网站（如HuggingFace、ModelScope），可选，最大255字符
	SourceModelID *string `json:"source_model_id" gorm:"column:source_model_id;size:255"` // 来源平台的模型ID，可选，最大255字符
	SourceVersion *string `json:"source_version"  gorm:"column:source_version;size:255"`  // 来源平台的版本标识，可选，最大255字符

	// 状态和存储字段
	State           types.RevisionSourceState `json:"state"             gorm:"column:state;not null;type:varchar(255);check:state IN ('CREATED', 'PENDING', 'RUNNING', 'COMPLETED', 'CANCELED', 'FAILED', 'DELETING')"` // 版本源状态，必填，限定枚举值
	FileStoragePath string                    `json:"file_storage_path" gorm:"column:file_storage_path;not null;size:255"`                                                                                              // 本地文件存储路径，必填，最大255字符
	Files           []byte                    `json:"files"             gorm:"column:files;type:jsonb;default:'[]'"`                                                                                                    // 文件列表，JSONB格式，默认空数组
	TotalSize       int64                     `json:"total_size"        gorm:"column:total_size;type:bigint"`                                                                                                           // 所有文件总大小（字节）
}

// TableName 返回表名
// TableName 返回模型版本源实体对应的数据库表名
// 实现gorm的Tabler接口，指定表名为"model_revision_sources"
func (mrs *ModelRevisionSourceEntity) TableName() string {
	return "model_revision_sources"
}

// // ModelRevisionJobEntity 模型版本任务实体 - Domain层结构体
// //
// // ⚠️ DEPRECATED: 此实体已废弃
// // 对应数据库表: model_revision_jobs (已删除)
// //
// // 说明:
// // - model_revision_jobs 表已在数据库 schema 升级中被删除
// // - 任务管理功能已整合到 model_revision_sources 表中
// // - 此结构体保留仅用于向后兼容，不应在新代码中使用
// //
// // 迁移说明:
// // - 原 job 的状态和进程信息已迁移到 model_revision_sources 表
// // - 原 job 的 source_id 关联已整合到 model_revision_sources 表结构
// // - 如需访问任务信息，请使用 ModelRevisionSourceEntity
// //
// // Deprecated: 使用 ModelRevisionSourceEntity 代替
// type ModelRevisionJobEntity struct {
// 	types.BaseModel

// 	// 任务基本信息字段
// 	PID     int    `json:"pid"      gorm:"column:pid;not null"`                                                                                      // 任务进程ID，必填，用于进程管理
// 	Status  string `json:"status"   gorm:"column:status;not null;size:50;check:status IN ('PENDING', 'RUNNING', 'COMPLETED', 'CANCELED', 'FAILED')"` // 任务状态，必填，限定枚举值
// 	JobType string `json:"job_type" gorm:"column:job_type;not null;size:50;check:job_type IN ('COPY', 'DOWNLOAD')"`                                  // 任务类型，必填，限定枚举值

// 	// 关联和路径字段
// 	SourceID          *types.UUID `json:"source_id"           gorm:"column:source_id;type:uuid"`                 // 关联版本源ID，可选，外键
// 	FileStoragePath   string      `json:"file_storage_path"   gorm:"column:file_storage_path;not null;size:255"` // 文件存储路径，必填，最大255字符
// 	SaveAsStoragePath *string     `json:"saveas_storage_path" gorm:"column:saveas_storage_path;size:255"`        // 另存为源路径，可选，最大255字符

// 	// 来源信息字段（用于下载任务）
// 	SourceWebsite *string `json:"source_website"  gorm:"column:source_website;size:255"`  // 来源网站，可选，最大255字符
// 	SourceModelID *string `json:"source_model_id" gorm:"column:source_model_id;size:255"` // 来源模型ID，可选，最大255字符

// 	// 关联关系
// 	Source *ModelRevisionSourceEntity `json:"source" gorm:"foreignKey:SourceID;references:ID;constraint:OnDelete:SET NULL"` // 关联版本源，删除时设置为NULL
// }

// // TableName 返回表名
// // TableName 返回模型版本任务实体对应的数据库表名
// // 实现gorm的Tabler接口，指定表名为"model_revision_jobs"
// //
// // Deprecated: 此方法已废弃，model_revision_jobs 表已不存在
// func (mrj *ModelRevisionJobEntity) TableName() string {
// 	return "model_revision_jobs"
// }

// DeleteFailureItem 删除失败项
type DeleteFailureItem struct {
	ID           string `json:"id"`
	ErrorMessage string `json:"error_message"`
	ErrorCode    string `json:"error_code"` // 错误码（如：MODEL_IN_USE, REVISION_IN_USE, PERMISSION_DENIED等）
}

// PagingRequest 分页请求参数
// 用于repo层的分页查询，避免直接依赖api层结构体
type PagingRequest struct {
	Page     int32 `json:"page"`      // 页码，从1开始
	PageSize int32 `json:"page_size"` // 每页大小
}

// ModelOwnershipInfo 模型所有权信息
// 包含模型的基本信息和所有权相关信息
type ModelOwnershipInfo struct {
	ModelID   types.UUID  `json:"model_id"`   // 模型ID
	OrgID     *types.UUID `json:"org_id"`     // 组织ID（可为空）
	ProjectID *types.UUID `json:"project_id"` // 项目ID（可为空）
	OwnerID   *int64      `json:"owner_id"`   // 所有者ID（可为空）
}

// ModelInfosByOwnerType 按OwnerType分类的模型信息
// 用于权限检查和批量操作，将模型按所有权类型分组
type ModelInfosByOwnerType struct {
	UserModels         []ModelOwnershipInfo `json:"user_models"`         // 用户模型
	ProjectModels      []ModelOwnershipInfo `json:"project_models"`      // 项目模型
	OrganizationModels []ModelOwnershipInfo `json:"organization_models"` // 组织模型
	PlatformModels     []ModelOwnershipInfo `json:"platform_models"`     // 平台模型
}
