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
	// DatasetVersionStateCompleteFailed 完成操作失败状态
	DatasetVersionStateCompleteFailed DatasetVersionState = "COMPLETE_FAILED"
)
