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
	ImportMethodUnspecified ImportMethod = "IMPORT_METHOD_UNSPECIFIED"
	ImportMethodDownload    ImportMethod = "DOWNLOAD"
	ImportMethodManualCopy  ImportMethod = "ManualCopy" // 修改为与数据库约束匹配
	ImportMethodSaveAs      ImportMethod = "SaveAs"     // 修改为与数据库约束匹配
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
)

// Ownership 所有权枚举 - 使用统一的 OwnerType
//
// 冗余性分析：
// 这个类型别名存在一定的冗余，但有其存在的合理性：
//
// 保留的理由：
// 1. 领域分离：model.go 专注于模型相关的类型定义，constant.go 定义通用的系统常量
// 2. 语义明确：在模型上下文中，"Ownership" 比 "OwnerType" 更直观地表达所有权概念
// 3. 向后兼容：已有代码可能使用了 Ownership 类型，直接删除会破坏兼容性
// 4. 导入简化：使用 model.Ownership 比 types.OwnerType 在模型相关代码中更简洁
//
// 可以移除的情况：
// 如果项目中所有模块都统一使用 types.OwnerType，则可以移除此别名
// 但需要全局搜索替换所有使用 Ownership 的地方
//
// 建议：保留类型别名，但可以考虑移除常量别名，直接使用 types.OwnerTypeXxx
type Ownership = OwnerType

// 常量别名 - 为模型层提供更语义化的常量名称
const (
	OwnershipPersonal     = OwnerTypeUser         // 个人所有的模型
	OwnershipProject      = OwnerTypeProject      // 项目所有的模型
	OwnershipOrganization = OwnerTypeOrganization // 组织所有的模型
	OwnershipPlatform     = OwnerTypePlatform     // 平台所有的模型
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
)

// ModelSpecs 模型规格信息
type ModelSpecs struct {
	LLMSpecs       *LLMSpecs       `json:"llm_specs,omitempty"`
	EmbeddingSpecs *EmbeddingSpecs `json:"embedding_specs,omitempty"`
}
