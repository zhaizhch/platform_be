// Package types provides common type definitions and utilities for the platform.
// It includes dataset-related types.
package types

// DatasetState 数据集状态枚举
type DatasetState string

const (
	// DatasetStateUnspecified 未指定状态
	DatasetStateUnspecified DatasetState = "DATASET_STATE_UNSPECIFIED"
	// DatasetStateAvailable 可用状态
	DatasetStateAvailable DatasetState = "AVAILABLE"
	// DatasetStateUnavailable 不可用状态
	DatasetStateUnavailable DatasetState = "UNAVAILABLE"
	// DatasetStateDeleting 删除中状态
	DatasetStateDeleting DatasetState = "DELETING"
)

// DatasetImportMethod 数据集导入方式枚举
type DatasetImportMethod string

const (
	// DatasetImportMethodUnspecified 未指定导入方式
	DatasetImportMethodUnspecified DatasetImportMethod = "IMPORT_METHOD_UNSPECIFIED"
	// DatasetImportMethodUpload 上传导入方式
	DatasetImportMethodUpload DatasetImportMethod = "UPLOAD"
	// DatasetImportMethodManualUpload 手动复制导入方式
	DatasetImportMethodManualUpload DatasetImportMethod = "MANUAL_UPLOAD"
	// DatasetImportMethodPreprocess 预处理导入方式
	DatasetImportMethodPreprocess DatasetImportMethod = "PREPROCESS"
	// DatasetImportMethodSaveAs 另存为导入方式
	DatasetImportMethodSaveAs DatasetImportMethod = "SAVE_AS"
)

// DatasetVersionState 数据集版本状态枚举
type DatasetVersionState string

const (
	// DatasetVersionStateUnspecified 未指定状态
	DatasetVersionStateUnspecified DatasetVersionState = "DATASET_VERSION_STATE_UNSPECIFIED"
	// DatasetVersionStateEmpty 空状态（创建数据集版本时的初始状态）
	DatasetVersionStateEmpty DatasetVersionState = "EMPTY"
	// DatasetVersionStateUploading 上传中状态（通过上传方式创建数据集版本时的状态）
	DatasetVersionStateUploading DatasetVersionState = "UPLOADING"
	// DatasetVersionStateAvailable 可用状态
	DatasetVersionStateAvailable DatasetVersionState = "AVAILABLE"
	// DatasetVersionStateCompleting 完成处理中状态
	DatasetVersionStateCompleting DatasetVersionState = "COMPLETING"
	// DatasetVersionStateCompleteFailed 完成操作失败状态
	DatasetVersionStateCompleteFailed DatasetVersionState = "COMPLETE_FAILED"
	// DatasetVersionStateInputQuotaPending 输入配额处理中状态
	DatasetVersionStateInputQuotaPending DatasetVersionState = "INPUT_QUOTA_PENDING"
	// DatasetVersionStateQuotaPending 配额处理中状态
	DatasetVersionStateQuotaPending DatasetVersionState = "QUOTA_PENDING"
	// DatasetVersionStatePreCalculated 待统计状态
	DatasetVersionStatePreCalculated DatasetVersionState = "PRE_CALCULATED"
	// DatasetVersionStateDeleting 删除中状态
	DatasetVersionStateDeleting DatasetVersionState = "DELETING"
	// DatasetVersionStateFilesDeleted 文件已删除状态
	DatasetVersionStateFilesDeleted DatasetVersionState = "FILES_DELETED"
	// DatasetVersionStatePreprocessFailed 预处理失败状态
	DatasetVersionStatePreprocessFailed DatasetVersionState = "PREPROCESS_FAILED"
	// DatasetVersionStatePreprocessComplete 预处理完成状态
	DatasetVersionStatePreprocessComplete DatasetVersionState = "PREPROCESS_COMPLETE"
	// DatasetVersionStateCalculating 计算中状态
	DatasetVersionStateCalculating DatasetVersionState = "CALCULATING"
	// DatasetVersionStateCalculated 统计完成
	DatasetVersionStateCalculated DatasetVersionState = "CALCULATED"
	// DatasetVersionStateCalculateFailed 统计失败
	DatasetVersionStateCalculateFailed DatasetVersionState = "CALCULATE_FAILED"
)

// DatasetCategory 数据集分类枚举
type DatasetCategory string

const (
	// DatasetCategoryUnspecified 未指定分类
	DatasetCategoryUnspecified DatasetCategory = "CATEGORY_UNSPECIFIED"
	// DatasetCategorySFT 大语言模型微调数据集
	DatasetCategorySFT DatasetCategory = "SFT"
	// DatasetCategoryContinuePreTraining 预训练数据集
	DatasetCategoryContinuePreTraining DatasetCategory = "CONTINUE_PRETRAINING"
	// DatasetCategoryOthers 其他类型数据集
	DatasetCategoryOthers DatasetCategory = "OTHERS"
)

// DatasetFormat 数据集格式枚举
type DatasetFormat string

const (
	// DatasetFormatUnspecified 未指定格式
	DatasetFormatUnspecified DatasetFormat = "FORMAT_UNSPECIFIED"
	// DatasetFormatAlpacaFT Alpaca微调格式
	DatasetFormatAlpacaFT DatasetFormat = "ALPACA_FT"
	// DatasetFormatShareGPTFT ShareGPT微调格式
	DatasetFormatShareGPTFT DatasetFormat = "SHAREGPT_FT"
	// DatasetFormatOpenAIFT OpenAI微调格式
	DatasetFormatOpenAIFT DatasetFormat = "OPENAI_FT"
	// DatasetFormatAlpacaPT 预训练格式
	DatasetFormatAlpacaPT DatasetFormat = "ALPACA_PT"
	// DatasetFormatOthers 其他格式
	DatasetFormatOthers DatasetFormat = "OTHERS"
)

// DatasetPurpose 数据集用途枚举
type DatasetPurpose string

const (
	// DatasetPurposeRaw 原始数据
	DatasetPurposeRaw DatasetPurpose = "RAW"
	// DatasetPurposeCleaned 已清洗数据
	DatasetPurposeCleaned DatasetPurpose = "CLEANED"
	// DatasetPurposeAnnotated 已标注数据
	DatasetPurposeAnnotated DatasetPurpose = "ANNOTATED"
	// DatasetPurposeFeature 特征数据
	DatasetPurposeFeature DatasetPurpose = "FEATURE"
	// DatasetPurposeAugmented 增强数据
	DatasetPurposeAugmented DatasetPurpose = "AUGMENTED"
	// DatasetPurposeInference 推理样本数据
	DatasetPurposeInference DatasetPurpose = "INFERENCE"
)
