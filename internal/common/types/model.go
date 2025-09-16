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
