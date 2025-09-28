package types

// ModelType 模型类型枚举
type ModelType string

const (
	ModelTypeUnspecified ModelType = "MODEL_TYPE_UNSPECIFIED"
	ModelTypeLLM         ModelType = "LLM"
	ModelTypeEmbedding   ModelType = "EMBEDDING"
	ModelTypeRerank      ModelType = "RERANK"
	ModelTypeMLLM        ModelType = "MLLM"
)

// Language 语言枚举
type Language string

const (
	LanguageUnspecified Language = "LANGUAGE_UNSPECIFIED"
	LanguageEN          Language = "EN"
	LanguageCN          Language = "CN"
	LanguageCNEN        Language = "CN_EN"
	LanguageOthers      Language = "OTHERS"
)

// ModelState 模型状态枚举
type ModelState string

const (
	ModelStateUnspecified ModelState = "MODEL_STATE_UNSPECIFIED"
	ModelStateImporting   ModelState = "IMPORTING"
	ModelStateAvailable   ModelState = "AVAILABLE"
	ModelStateUnavailable ModelState = "UNAVAILABLE"
)

// SourceWebsite 来源网站枚举
type SourceWebsite string

const (
	SourceWebsiteUnspecified SourceWebsite = "SOURCE_WEBSITE_UNSPECIFIED"
	SourceWebsiteHuggingface SourceWebsite = "HUGGINGFACE"
	SourceWebsiteModelscope  SourceWebsite = "MODELSCOPE"
)

// ImportMethod 导入方法枚举
type ImportMethod string

const (
	// ImportMethodUnspecified 未指定导入方法
	ImportMethodUnspecified ImportMethod = "IMPORT_METHOD_UNSPECIFIED"
	// ImportMethodDownload 下载导入方式
	ImportMethodDownload ImportMethod = "DOWNLOAD"
	// ImportMethodManualUpload 手动上传导入方式
	ImportMethodManualUpload ImportMethod = "MANUAL_UPLOAD"
	// ImportMethodSaveAs 另存为导入方式
	ImportMethodSaveAs ImportMethod = "SAVE_AS"
)

// RevisionState 版本状态枚举
type RevisionState string

const (
	// RevisionStateUnspecified 未指定状态
	RevisionStateUnspecified RevisionState = "REVISION_STATE_UNSPECIFIED"
	// RevisionStateImporting 导入中状态
	RevisionStateImporting RevisionState = "IMPORTING"
	// RevisionStateAvailable 可用状态
	RevisionStateAvailable RevisionState = "AVAILABLE"
	// RevisionStateUnavailable 不可用状态
	RevisionStateUnavailable RevisionState = "UNAVAILABLE"
	// RevisionStateDeleting 正在删除状态
	RevisionStateDeleting RevisionState = "DELETING"
)

// LLMSpecs 大语言模型规格
type LLMSpecs struct {
	MaxContextLength int32  `json:"max_context_length"` // 上下文窗口大小
	ModelFamily      string `json:"model_family"`       // 模型架构系列
	SupportThinking  bool   `json:"support_thinking"`   // 是否支持思维链推理
}

// EmbeddingSpecs 嵌入模型规格
type EmbeddingSpecs struct {
	EmbeddingDimensions int32 `json:"embedding_dimensions"` // 嵌入向量维度
	EmbeddingTokens     int32 `json:"embedding_tokens"`     // 支持的最大token数量
}

// RevisionSourceStatus 版本源状态枚举
type RevisionSourceStatus string

const (
	// RevisionSourceStatusDownloading 正在下载状态
	RevisionSourceStatusDownloading RevisionSourceStatus = "Downloading"
	// RevisionSourceStatusAvailable 已下载可用状态
	RevisionSourceStatusAvailable RevisionSourceStatus = "Available"
	// RevisionSourceStatusUnavailable 不可用状态
	RevisionSourceStatusUnavailable RevisionSourceStatus = "Unavailable"
	// RevisionSourceStatusDeleting 正在删除状态
	RevisionSourceStatusDeleting RevisionSourceStatus = "Deleting"
)

// ModelSpecs 模型规格信息
type ModelSpecs struct {
	LLMSpecs       *LLMSpecs       `json:"llm_specs,omitempty"`
	EmbeddingSpecs *EmbeddingSpecs `json:"embedding_specs,omitempty"`
}

// ============================================================================
// ModelRepo 相关常量定义
// ============================================================================

// 文件存储路径相关常量
const (
	// ModelStorageMountPoint 模型存储挂载点
	ModelStorageMountPoint = "data"
	// ModelTargetsDir 模型目标目录（用于模型挂载）
	ModelTargetsDir = "model_targets"
	// ModelSourcesDir 模型源目录（用于模型存储）
	ModelSourcesDir = "models"
	// DefaultClusterID 默认集群ID占位符
	DefaultClusterID = "0"
)

// 组织单元类型常量
const (
	// OrgUnitTypePlatform 平台级
	OrgUnitTypePlatform = "platform"
	// OrgUnitTypeOrganization 组织级
	OrgUnitTypeOrganization = "organization"
	// OrgUnitTypeProject 项目级
	OrgUnitTypeProject = "project"
)

// 模型权限常量
const (
	// ModelPermissionView 查看模型权限
	ModelPermissionView = "viewModel"
	// ModelPermissionCreate 创建模型权限
	ModelPermissionCreate = "createModel"
	// ModelPermissionModify 修改模型权限
	ModelPermissionModify = "modifyModel"
	// ModelPermissionDelete 删除模型权限
	ModelPermissionDelete = "deleteModel"
	// ModelPermissionShare 分享模型权限
	ModelPermissionShare = "shareModel"
	// ModelPermissionUse 使用模型权限
	ModelPermissionUse = "useModel"
)

// 模型分享范围常量
const (
	// ShareScopePublic 公开分享
	ShareScopePublic = "public"
	// ShareScopeOrganization 组织分享
	ShareScopeOrganization = "organization"
	// ShareScopeProject 项目分享
	ShareScopeProject = "project"
)

// 文件和存储限制常量
const (
	// MaxModelTotalSize 模型总大小限制 (500GB)
	MaxModelTotalSize = 5 * 100 * 1024 * 1024 * 1024
	// MaxModelFileCount 模型文件数量限制
	MaxModelFileCount = 10000
	// MaxModelFileSize 单个模型文件大小限制 (500GB)
	MaxModelFileSize = 5 * 100 * 1024 * 1024 * 1024
	// FileSizeTolerance 文件大小总和与total_size的容差 (1KB)
	FileSizeTolerance = 1024
)

// 数据库字段大小限制常量
const (
	// MaxModelNameLength 模型名称最大长度
	MaxModelNameLength = 255
	// MaxModelTypeLength 模型类型最大长度
	MaxModelTypeLength = 50
	// MaxModelUsageLength 模型用途最大长度
	MaxModelUsageLength = 50
	// MaxModelLanguageLength 模型语言最大长度
	MaxModelLanguageLength = 50
	// MaxModelStateLength 模型状态最大长度
	MaxModelStateLength = 50
	// MaxSourceWebsiteLength 来源网站最大长度
	MaxSourceWebsiteLength = 50
	// MaxSourceModelIDLength 来源模型ID最大长度
	MaxSourceModelIDLength = 255
	// MaxRevisionNameLength 版本名称最大长度
	MaxRevisionNameLength = 255
	// MaxImportMethodLength 导入方法最大长度
	MaxImportMethodLength = 50
	// MaxFileMountPathLength 文件挂载路径最大长度
	MaxFileMountPathLength = 255
	// MaxSaveAsStoragePathLength 另存为存储路径最大长度
	MaxSaveAsStoragePathLength = 255
	// MaxFileStoragePathLength 文件存储路径最大长度
	MaxFileStoragePathLength = 255
	// MaxJobStatusLength 任务状态最大长度
	MaxJobStatusLength = 50
	// MaxJobTypeLength 任务类型最大长度
	MaxJobTypeLength = 50
)

// 任务状态常量
const (
	// JobStatusPending 任务待处理状态
	JobStatusPending = "PENDING"
	// JobStatusRunning 任务运行中状态
	JobStatusRunning = "RUNNING"
	// JobStatusCompleted 任务完成状态
	JobStatusCompleted = "COMPLETED"
	// JobStatusCanceled 任务取消状态
	JobStatusCanceled = "CANCELED"
	// JobStatusFailed 任务失败状态
	JobStatusFailed = "FAILED"
)

// 任务类型常量
const (
	// JobTypeCopy 复制任务类型
	JobTypeCopy = "COPY"
	// JobTypeDownload 下载任务类型
	JobTypeDownload = "DOWNLOAD"
)
