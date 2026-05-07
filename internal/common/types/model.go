package types

// ModelType 模型类型枚举
type ModelType string

const (
	// ModelTypeUnspecified 表示未指定的模型类型
	ModelTypeUnspecified ModelType = "MODEL_TYPE_UNSPECIFIED"

	// ModelTypeLLM 大语言模型
	ModelTypeLLM ModelType = "LLM"
	// ModelTypeEmbedding 向量/嵌入模型
	ModelTypeEmbedding ModelType = "EMBEDDING"
	// ModelTypeRerank 重排模型
	ModelTypeRerank ModelType = "RERANK"
	// ModelTypeNLPOther NLP 其他类型模型
	ModelTypeNLPOther ModelType = "NLP_OTHER"

	// ModelTypeMLLM 多模态大模型
	ModelTypeMLLM ModelType = "MLLM"
	// ModelTypeMultimodalOther 多模态其他类型模型
	ModelTypeMultimodalOther ModelType = "MULTIMODAL_OTHER"

	// ModelTypeImageGeneration 图像生成模型
	ModelTypeImageGeneration ModelType = "IMAGE_GENERATION"
	// ModelTypeImageDetection 图像检测模型
	ModelTypeImageDetection ModelType = "IMAGE_DETECTION"
	// ModelTypeImageClassification 图像分类模型
	ModelTypeImageClassification ModelType = "IMAGE_CLASSIFICATION"
	// ModelTypeVideoGeneration 视频生成模型
	ModelTypeVideoGeneration ModelType = "VIDEO_GENERATION"
	// ModelTypeVideoDetection 视频检测模型
	ModelTypeVideoDetection ModelType = "VIDEO_DETECTION"
	// ModelTypeVideoClassification 视频分类模型
	ModelTypeVideoClassification ModelType = "VIDEO_CLASSIFICATION"
	// ModelTypeCVOther 视觉其他类型模型
	ModelTypeCVOther ModelType = "CV_OTHER"

	// ModelTypeTTS 文本转语音模型
	ModelTypeTTS ModelType = "TTS"
	// ModelTypeTextToAudio 文本转音频模型
	ModelTypeTextToAudio ModelType = "TEXT_TO_AUDIO"
	// ModelTypeASR 自动语音识别模型
	ModelTypeASR ModelType = "ASR"
	// ModelTypeAudioToAudio 音频转音频模型
	ModelTypeAudioToAudio ModelType = "AUDIO_TO_AUDIO"
	// ModelTypeAudioClassification 音频分类模型
	ModelTypeAudioClassification ModelType = "AUDIO_CLASSIFICATION"
	// ModelTypeVAD 语音活动检测模型
	ModelTypeVAD ModelType = "VAD"
	// ModelTypeAudioOther 音频其他类型模型
	ModelTypeAudioOther ModelType = "AUDIO_OTHER"

	// ModelTypeMachineLearning 传统机器学习模型（非 LLM/Embedding/Rerank 等范式）
	ModelTypeMachineLearning ModelType = "MACHINE_LEARNING"
	// ModelTypeOtherOther 其他分类下的兜底类型（仅在 category=OTHER 下合法）
	ModelTypeOtherOther ModelType = "OTHER_OTHER"
)

// ModelCategory 模型分类枚举
type ModelCategory string

const (
	// ModelCategoryNLP NLP 分类
	ModelCategoryNLP ModelCategory = "NLP"
	// ModelCategoryMultimodal 多模态分类
	ModelCategoryMultimodal ModelCategory = "MULTIMODAL"
	// ModelCategoryCV 视觉分类
	ModelCategoryCV ModelCategory = "CV"
	// ModelCategoryAudio 音频分类
	ModelCategoryAudio ModelCategory = "AUDIO"
	// ModelCategoryOther 其他分类（用于承载不属于 NLP/MULTIMODAL/CV/AUDIO 的模型）
	ModelCategoryOther ModelCategory = "OTHER"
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
	// UsageTextGeneration 文本生成
	UsageTextGeneration Usage = "text-generation"
	// UsageFeatureExtraction 特征抽取
	UsageFeatureExtraction Usage = "feature-extraction"
	// UsageTextRanking 文本排序
	UsageTextRanking Usage = "text-ranking"
	// UsageImageTextToText 图文到文本
	UsageImageTextToText Usage = "image-text-to-text"
	// UsageTextToImage 文本生成图片
	UsageTextToImage Usage = "text-to-image"
	// UsageImageToImage 图片生成图片
	UsageImageToImage Usage = "image-to-image"
	// UsageObjectDetection 目标检测
	UsageObjectDetection Usage = "object-detection"
	// UsageImageClassification 图片分类
	UsageImageClassification Usage = "image-classification"
	// UsageTextToVideo 文本生成视频
	UsageTextToVideo Usage = "text-to-video"
	// UsageImageToVideo 图片生成视频
	UsageImageToVideo Usage = "image-to-video"
	// UsageVideoClassification 视频分类
	UsageVideoClassification Usage = "video-classification"
	// UsageTextClassification 文本分类
	UsageTextClassification Usage = "text-classification"
	// UsageTokenClassification 词元分类
	UsageTokenClassification Usage = "token-classification"
	// UsageTranslation 翻译
	UsageTranslation Usage = "translation"
	// UsageSummarization 摘要
	UsageSummarization Usage = "summarization"
	// UsageQuestionAnswering 问答
	UsageQuestionAnswering Usage = "question-answering"
	// UsageTableQuestionAnswering 表格问答
	UsageTableQuestionAnswering Usage = "table-question-answering"
	// UsageZeroShotClassification 零样本分类
	UsageZeroShotClassification Usage = "zero-shot-classification"
	// UsageFillMask 填空
	UsageFillMask Usage = "fill-mask"
	// UsageSentenceSimilarity 句子相似度
	UsageSentenceSimilarity Usage = "sentence-similarity"
	// UsageTextToSpeech 文本转语音
	UsageTextToSpeech Usage = "text-to-speech"
	// UsageTextToAudio 文本转音频
	UsageTextToAudio Usage = "text-to-audio"
	// UsageAutomaticSpeechRecognition 自动语音识别
	UsageAutomaticSpeechRecognition Usage = "automatic-speech-recognition"
	// UsageAudioToAudio 音频转音频
	UsageAudioToAudio Usage = "audio-to-audio"
	// UsageAudioClassification 音频分类
	UsageAudioClassification Usage = "audio-classification"
	// UsageVoiceActivityDetection 语音活动检测
	UsageVoiceActivityDetection Usage = "voice-activity-detection"

	// UsageTraditionalClassification 传统分类
	UsageTraditionalClassification Usage = "traditional-classification"
	// UsageTraditionalClustering 传统聚类
	UsageTraditionalClustering Usage = "traditional-clustering"
	// UsageTraditionalRegression 传统回归
	UsageTraditionalRegression Usage = "traditional-regression"
	// UsageOther 其他用途
	UsageOther Usage = "other"
)

// modelCategoryDisplayZH 模型分类中文展示名
var modelCategoryDisplayZH = map[ModelCategory]string{
	ModelCategoryNLP:        "自然语言模型",
	ModelCategoryMultimodal: "多模态模型",
	ModelCategoryCV:         "视觉模型",
	ModelCategoryAudio:      "音频模型",
	ModelCategoryOther:      "其他",
}

// modelTypeDisplayZH 模型类型中文展示名
var modelTypeDisplayZH = map[ModelType]string{
	ModelTypeUnspecified:         "未指定的模型类型",
	ModelTypeLLM:                 "大语言模型",
	ModelTypeEmbedding:           "嵌入模型",
	ModelTypeRerank:              "重排模型",
	ModelTypeNLPOther:            "其他自然语言模型",
	ModelTypeMLLM:                "多模态大模型",
	ModelTypeMultimodalOther:     "多模态其他类型模型",
	ModelTypeImageGeneration:     "图像生成模型",
	ModelTypeImageDetection:      "图像检测模型",
	ModelTypeImageClassification: "图像分类模型",
	ModelTypeVideoGeneration:     "视频生成模型",
	ModelTypeVideoDetection:      "视频检测模型",
	ModelTypeVideoClassification: "视频分类模型",
	ModelTypeCVOther:             "其他视觉模型",
	ModelTypeTTS:                 "文本转语音模型",
	ModelTypeTextToAudio:         "文本转音频模型",
	ModelTypeASR:                 "自动语音识别模型",
	ModelTypeAudioToAudio:        "音频转音频模型",
	ModelTypeAudioClassification: "音频分类模型",
	ModelTypeVAD:                 "语音活动检测模型",
	ModelTypeAudioOther:          "其他音频模型",
	ModelTypeMachineLearning:     "传统机器学习模型",
	ModelTypeOtherOther:          "其他模型",
}

// usageDisplayZH 模型用途中文展示名
var usageDisplayZH = map[Usage]string{
	UsageUnspecified:                "未指定的模型用途",
	UsageTextGeneration:             "文本生成",
	UsageFeatureExtraction:          "特征抽取",
	UsageTextRanking:                "文本排序",
	UsageImageTextToText:            "图文到文本",
	UsageTextToImage:                "文本生成图片",
	UsageImageToImage:               "图片生成图片",
	UsageObjectDetection:            "目标检测",
	UsageImageClassification:        "图片分类",
	UsageTextToVideo:                "文本生成视频",
	UsageImageToVideo:               "图片生成视频",
	UsageVideoClassification:        "视频分类",
	UsageTextClassification:         "文本分类",
	UsageTokenClassification:        "词元分类",
	UsageTranslation:                "翻译",
	UsageSummarization:              "摘要",
	UsageQuestionAnswering:          "问答",
	UsageTableQuestionAnswering:     "表格问答",
	UsageZeroShotClassification:     "零样本分类",
	UsageFillMask:                   "填空",
	UsageSentenceSimilarity:         "句子相似度",
	UsageTextToSpeech:               "文本转语音",
	UsageTextToAudio:                "文本转音频",
	UsageAutomaticSpeechRecognition: "自动语音识别",
	UsageAudioToAudio:               "音频转音频",
	UsageAudioClassification:        "音频分类",
	UsageVoiceActivityDetection:     "语音活动检测",
	UsageTraditionalClassification:  "传统分类",
	UsageTraditionalClustering:      "传统聚类",
	UsageTraditionalRegression:      "传统回归",
	UsageOther:                      "其他用途",
}

// ModelCategoryDisplayZH 返回模型分类的中文展示名；未知枚举返回空字符串。
func ModelCategoryDisplayZH(c ModelCategory) string {
	if s, ok := modelCategoryDisplayZH[c]; ok {
		return s
	}
	return ""
}

// ModelTypeDisplayZH 返回模型类型的中文展示名；未知枚举返回空字符串。
func ModelTypeDisplayZH(t ModelType) string {
	if s, ok := modelTypeDisplayZH[t]; ok {
		return s
	}
	return ""
}

// UsageDisplayZH 返回模型用途的中文展示名；未知枚举返回空字符串。
func UsageDisplayZH(u Usage) string {
	if s, ok := usageDisplayZH[u]; ok {
		return s
	}
	return ""
}

// ModelState 模型状态枚举
type ModelState string

const (
	// ModelStateUnspecified 表示未指定的模型状态
	ModelStateUnspecified ModelState = "MODEL_STATE_UNSPECIFIED"
	// ModelStateCreated 模型已创建状态
	ModelStateCreated ModelState = "CREATED"
	// ModelStateAllocating 模型配额分配中状态
	ModelStateAllocating ModelState = "ALLOCATING"
	// ModelStateImporting 模型正在导入中
	ModelStateImporting ModelState = "IMPORTING"
	// ModelStateImported 模型已导入状态（上传完成，介于导入中和可用之间）
	ModelStateImported ModelState = "IMPORTED"
	// ModelStateAvailable 模型可用状态
	ModelStateAvailable ModelState = "AVAILABLE"
	// ModelStateAllocated 模型已分配状态（存储配额扣减后）
	ModelStateAllocated ModelState = "ALLOCATED"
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
	// SourceWebsiteHuggingface Hugging Face镜像模型仓库
	SourceWebsiteHuggingface SourceWebsite = "HUGGINGFACE_MIRROR"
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
	// ImportMethodShare 分享导入方式
	ImportMethodShare ImportMethod = "SHARE"
)

// RevisionState 版本状态枚举
type RevisionState string

const (
	// RevisionStateUnspecified 未指定状态
	RevisionStateUnspecified RevisionState = "REVISION_STATE_UNSPECIFIED"
	// RevisionStateCreated 版本已创建状态
	RevisionStateCreated RevisionState = "CREATED"
	// RevisionStateAllocating 版本配额分配中状态
	RevisionStateAllocating RevisionState = "ALLOCATING"
	// RevisionStateImporting 导入中状态
	RevisionStateImporting RevisionState = "IMPORTING"
	// RevisionStateImportCommitting 导入提交中状态（介于 IMPORTING 和 IMPORTED 之间）
	// 表示文件已上传完成，大小已计算，配额扣减中
	RevisionStateImportCommitting RevisionState = "IMPORT_COMMITTING"
	// RevisionStateImported 已导入状态（上传完成，介于导入中和可用之间）
	RevisionStateImported RevisionState = "IMPORTED"
	// RevisionStateAvailable 可用状态
	RevisionStateAvailable RevisionState = "AVAILABLE"
	// RevisionStateUnavailable 不可用状态
	RevisionStateUnavailable RevisionState = "UNAVAILABLE"
	// RevisionStateAllocated 已分配状态（存储配额扣减后）
	RevisionStateAllocated RevisionState = "ALLOCATED"
	// RevisionStateDeleting 正在删除状态
	RevisionStateDeleting RevisionState = "DELETING"
)

// RevisionSourceState 版本源状态枚举
type RevisionSourceState string

const (
	// RevisionSourceStateUnspecified 表示未指定的版本源状态
	RevisionSourceStateUnspecified RevisionSourceState = "REVISION_SOURCE_STATE_UNSPECIFIED"
	// RevisionSourceStateCreated 已创建状态
	RevisionSourceStateCreated RevisionSourceState = "CREATED"
	// RevisionSourceStatePending 待处理状态
	RevisionSourceStatePending RevisionSourceState = "PENDING"
	// RevisionSourceStateRunning 运行中状态
	RevisionSourceStateRunning RevisionSourceState = "RUNNING"
	// RevisionSourceStateCompleted 已完成状态
	RevisionSourceStateCompleted RevisionSourceState = "COMPLETED"
	// RevisionSourceStateCanceled 已取消状态
	RevisionSourceStateCanceled RevisionSourceState = "CANCELED"
	// RevisionSourceStateFailed 失败状态
	RevisionSourceStateFailed RevisionSourceState = "FAILED"
	// RevisionSourceStateDeleting 正在删除状态
	RevisionSourceStateDeleting RevisionSourceState = "DELETING"
)

// ScopeConditions 统一的权限范围条件结构体
// 用于表示用户可见的数据范围，包含平台、组织、项目和所有者信息
type ScopeConditions struct {
	IncludePlatform   bool     // 是否包含平台级模型
	VisibleOrgIDs     []string // 可见的(管理模式为可管理的)组织ID列表
	VisibleProjectIDs []string // 可见的(管理模式为可管理的)项目ID列表
	// VisibleOrgIDsForShared 终版非管理列表/统计：组织级共享模型仅匹配此处，由 enrichScope 写为 VisibleOrgIDs（*Meta）与用户具备 ViewSharedModel 的组织之交集；为空则不命中任何组织级共享模型。管理模式忽略，共享仍走 VisibleOrgIDs。
	VisibleOrgIDsForShared []string
	// VisibleProjectIDsForShared 终版非管理列表/统计：项目级共享模型仅匹配此处，为 VisibleProjectIDs（*Meta）与 ViewSharedModel 之交集；私人模型仅用 VisibleProjectIDs。管理模式忽略。
	VisibleProjectIDsForShared []string
	OwnerID                    *int64 // 所有者ID（非管理模式时使用，管理模式时为nil）
	InManagementMode           bool   // 是否为管理模式（用于区分管理模式和非管理模式的查询逻辑）
}

// ============================================================================
// ModelRepo 相关常量定义
// ============================================================================

// 模型权限常量已迁移到 internal/api/iam_vars.go
// 请使用 iam_vars.go 中的权限常量：
// - PermissionViewSharedModel: 查看共享模型
// - PermissionCreateSharedModel: 创建共享模型
// - PermissionModifySharedModelMeta: 修改共享模型元数据
// - PermissionDeleteSharedModel: 删除共享模型
// - PermissionViewUserModel: 查看其他用户模型
// - PermissionDeleteUserModel: 删除其他用户模型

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
	// MaxFilePathLength 文件系统路径最大长度
	MaxFilePathLength = 4096
	// MaxFileSubPathLength 文件子路径最大长度
	MaxFileSubPathLength = 1024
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
