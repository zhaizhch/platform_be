package types

// ModelType 模型类型枚举
type ModelType string

const (
	// ModelTypeUnspecified 表示未指定的模型类型
	ModelTypeUnspecified ModelType = "MODEL_TYPE_UNSPECIFIED"
	// ModelTypeLLM 大语言模型类型
	ModelTypeLLM ModelType = "LLM"
	// ModelTypeEmbedding 嵌入模型类型
	ModelTypeEmbedding ModelType = "EMBEDDING"
	// ModelTypeRerank 重排序模型类型
	ModelTypeRerank ModelType = "RERANK"
	// ModelTypeMLLM 多模态大语言模型类型
	ModelTypeMLLM ModelType = "MLLM"
)

// Language 语言枚举
type Language string

const (
	// LanguageUnspecified 表示未指定的语言
	LanguageUnspecified Language = "LANGUAGE_UNSPECIFIED"
	// LanguageEN 英语
	LanguageEN Language = "EN"
	// LanguageCN 中文
	LanguageCN Language = "CN"
	// LanguageCNEN 中英文混合
	LanguageCNEN Language = "CN_EN"
	// LanguageOthers 其他语言
	LanguageOthers Language = "OTHERS"
)

// Usage 模型用途枚举
type Usage string

const (
	// UsageUnspecified 表示未指定的模型用途
	UsageUnspecified Usage = "USAGE_UNSPECIFIED"
	// UsageTextGeneration 文本生成用途
	UsageTextGeneration Usage = "TEXT_GENERATION"
	// UsageCodeGeneration 代码生成用途
	UsageCodeGeneration Usage = "CODE_GENERATION"
	// UsageChat 聊天对话用途
	UsageChat Usage = "CHAT"
	// UsageEmbedding 嵌入向量用途
	UsageEmbedding Usage = "EMBEDDING"
	// UsageRerank 重排序用途
	UsageRerank Usage = "RERANK"
)

// ModelState 模型状态枚举
type ModelState string

const (
	// ModelStateUnspecified 表示未指定的模型状态
	ModelStateUnspecified ModelState = "MODEL_STATE_UNSPECIFIED"
	// ModelStateImporting 模型正在导入中
	ModelStateImporting ModelState = "IMPORTING"
	// ModelStateAvailable 模型可用状态
	ModelStateAvailable ModelState = "AVAILABLE"
	// ModelStateUnavailable 模型不可用状态
	ModelStateUnavailable ModelState = "UNAVAILABLE"
	// ModelStateDeleting 模型正在删除状态
	ModelStateDeleting ModelState = "DELETING"
)

// SourceWebsite 来源网站枚举
type SourceWebsite string

const (
	// SourceWebsiteUnspecified 表示未指定的来源网站
	SourceWebsiteUnspecified SourceWebsite = "SOURCE_WEBSITE_UNSPECIFIED"
	// SourceWebsiteHuggingface Hugging Face模型仓库
	SourceWebsiteHuggingface SourceWebsite = "HUGGINGFACE"
	// SourceWebsiteModelscope ModelScope模型仓库
	SourceWebsiteModelscope SourceWebsite = "MODELSCOPE"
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
	// RevisionStateAllocated 已分配状态（存储配额扣减后）
	RevisionStateAllocated RevisionState = "ALLOCATED"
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
	// 其他类型的模型规格，使用通用map存储
	OtherSpecs map[string]interface{} `json:"other_specs,omitempty"`
}

// Location 表示请求的定位级别
type Location string

const (
	// LocationPlatform 平台级别
	LocationPlatform Location = "platform"
	// LocationOrganization 组织级别
	LocationOrganization Location = "organization"
	// LocationProject 项目级别
	LocationProject Location = "project"
)

// ScopeConditions 统一的权限范围条件结构体
// 用于表示用户可见的数据范围，包含平台、组织、项目和所有者信息
type ScopeConditions struct {
	IncludePlatform   bool     // 是否包含平台级模型
	VisibleOrgIDs     []string // 可见的组织ID列表
	VisibleProjectIDs []string // 可见的项目ID列表
	OwnerID           *int64   // 所有者ID（非管理模式时使用，管理模式时为nil）
}

// ============================================================================
// ModelRepo 相关常量定义
// ============================================================================

// 文件存储路径相关常量
const (
	// ModelStorageMountPoint 模型存储挂载点
	ModelStorageMountPoint = "data"
	// ModelTargetsDir 模型目标目录（用于模型挂载）
	ModelTargetsDir = "models"
	// ModelSourcesDir 模型源目录（用于模型存储）
	ModelSourcesDir = "model_storage"
	// DefaultClusterID 默认集群ID占位符
	DefaultClusterID = "1"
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
	// ShareScopeUser 用户分享
	ShareScopeUser = "user"
	// ShareScopeUnknown 未知分享
	ShareScopeUnknown = "unknown"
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
