package api

import (
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// // PreprocessStatus 预处理任务状态枚举
// type PreprocessStatus string

// const (
// 	// PreprocessStatusUnspecified represents an unspecified preprocessing status.
// 	PreprocessStatusUnspecified PreprocessStatus = "PREPROCESS_STATUS_UNSPECIFIED"
// 	// PreprocessStatusInit represents an initialized preprocessing status.
// 	PreprocessStatusInit PreprocessStatus = "INIT"
// 	// PreprocessStatusPending represents a pending preprocessing status.
// 	PreprocessStatusPending PreprocessStatus = "PENDING"
// 	// PreprocessStatusRunning represents a running preprocessing status.
// 	PreprocessStatusRunning PreprocessStatus = "RUNNING"
// 	// PreprocessStatusSuccess represents a successful preprocessing status.
// 	PreprocessStatusSuccess PreprocessStatus = "SUCCESS"
// 	// PreprocessStatusFailed represents a failed preprocessing status.
// 	PreprocessStatusFailed PreprocessStatus = "FAILED"
// 	// PreprocessStatusCanceling represents a canceling preprocessing status.
// 	PreprocessStatusCanceling PreprocessStatus = "CANCELING"
// 	// PreprocessStatusCanceled represents a canceled preprocessing status.
// 	PreprocessStatusCanceled PreprocessStatus = "CANCELED"
// )

// // String returns the string representation of PreprocessStatus
// func (s PreprocessStatus) String() string {
// 	return string(s)
// }

// // IsValid checks if the status is valid
// func (s PreprocessStatus) IsValid() bool {
// 	switch s {
// 	case PreprocessStatusInit, PreprocessStatusPending, PreprocessStatusRunning,
// 		PreprocessStatusSuccess, PreprocessStatusFailed, PreprocessStatusCanceling,
// 		PreprocessStatusCanceled:
// 		return true
// 	default:
// 		return false
// 	}
// }

// // IsFinal returns true if the status represents a final state
// func (s PreprocessStatus) IsFinal() bool {
// 	switch s {
// 	case PreprocessStatusSuccess, PreprocessStatusFailed, PreprocessStatusCanceled:
// 		return true
// 	default:
// 		return false
// 	}
// }

// // ToProtobuf converts Go enum to protobuf enum
// func (s PreprocessStatus) ToProtobuf() pb.PreprocessStatus {
// 	switch s {
// 	case PreprocessStatusInit:
// 		return pb.PreprocessStatus_INIT
// 	case PreprocessStatusPending:
// 		return pb.PreprocessStatus_PENDING
// 	case PreprocessStatusRunning:
// 		return pb.PreprocessStatus_RUNNING
// 	case PreprocessStatusSuccess:
// 		return pb.PreprocessStatus_SUCCESS
// 	case PreprocessStatusFailed:
// 		return pb.PreprocessStatus_FAILED
// 	case PreprocessStatusCanceling:
// 		return pb.PreprocessStatus_CANCELING
// 	case PreprocessStatusCanceled:
// 		return pb.PreprocessStatus_CANCELED
// 	default:
// 		return pb.PreprocessStatus_PREPROCESS_STATUS_UNSPECIFIED
// 	}
// }

// // PreprocessStatusFromProtobuf converts protobuf enum to Go enum.
// func PreprocessStatusFromProtobuf(pbStatus pb.PreprocessStatus) PreprocessStatus {
// 	switch pbStatus {
// 	case pb.PreprocessStatus_INIT:
// 		return PreprocessStatusInit
// 	case pb.PreprocessStatus_PENDING:
// 		return PreprocessStatusPending
// 	case pb.PreprocessStatus_RUNNING:
// 		return PreprocessStatusRunning
// 	case pb.PreprocessStatus_SUCCESS:
// 		return PreprocessStatusSuccess
// 	case pb.PreprocessStatus_FAILED:
// 		return PreprocessStatusFailed
// 	case pb.PreprocessStatus_CANCELING:
// 		return PreprocessStatusCanceling
// 	case pb.PreprocessStatus_CANCELED:
// 		return PreprocessStatusCanceled
// 	default:
// 		return PreprocessStatusUnspecified
// 	}
// }

// // PreprocessStatusFromString converts string to PreprocessStatus
// func PreprocessStatusFromString(s string) PreprocessStatus {
// 	status := PreprocessStatus(s)
// 	if status.IsValid() {
// 		return status
// 	}
// 	return PreprocessStatusUnspecified
// }

// DatasetCategory 数据集类别枚举
type DatasetCategory string

const (
	// DatasetCategoryUnspecified represents an unspecified dataset category.
	DatasetCategoryUnspecified DatasetCategory = "DATASET_CATEGORY_UNSPECIFIED"

	// DatasetCategoryLLMFT represents a dataset category for LLM fine-tuning.
	DatasetCategoryLLMFT DatasetCategory = "LLM_FT"

	// DatasetCategoryCatOthers represents other dataset categories.
	DatasetCategoryCatOthers DatasetCategory = "CAT_OTHERS"
)

// String returns the string representation of DatasetCategory
func (c DatasetCategory) String() string {
	return string(c)
}

// IsValid checks if the category is valid
func (c DatasetCategory) IsValid() bool {
	switch c {
	case DatasetCategoryLLMFT, DatasetCategoryCatOthers:
		return true
	default:
		return false
	}
}

// ToProtobuf converts Go enum to protobuf enum
func (c DatasetCategory) ToProtobuf() pb.DatasetCategory {
	switch c {
	case DatasetCategoryLLMFT:
		return pb.DatasetCategory_LLM_FT
	case DatasetCategoryCatOthers:
		return pb.DatasetCategory_CAT_OTHERS
	default:
		return pb.DatasetCategory_DATASET_CATEGORY_UNSPECIFIED
	}
}

// DatasetCategoryFromProtobuf converts protobuf enum to Go enum
func DatasetCategoryFromProtobuf(pbCategory pb.DatasetCategory) DatasetCategory {
	switch pbCategory {
	case pb.DatasetCategory_LLM_FT:
		return DatasetCategoryLLMFT
	case pb.DatasetCategory_CAT_OTHERS:
		return DatasetCategoryCatOthers
	default:
		return DatasetCategoryUnspecified
	}
}

// DatasetCategoryFromString converts string to DatasetCategory
func DatasetCategoryFromString(s string) DatasetCategory {
	category := DatasetCategory(s)
	if category.IsValid() {
		return category
	}
	return DatasetCategoryUnspecified
}

// DatasetFormat 数据集格式枚举
type DatasetFormat string

const (
	// DatasetFormatUnspecified represents an unspecified dataset format.
	DatasetFormatUnspecified DatasetFormat = "DATASET_FORMAT_UNSPECIFIED"
	// DatasetFormatAlpacaFT represents the Alpaca fine-tuning dataset format.
	DatasetFormatAlpacaFT DatasetFormat = "ALPACA_FT"
	// DatasetFormatSharegptFT represents the ShareGPT fine-tuning dataset format.
	DatasetFormatSharegptFT DatasetFormat = "SHAREGPT_FT"
	// DatasetFormatOpenAIFT represents the OpenAI fine-tuning dataset format.
	DatasetFormatOpenAIFT DatasetFormat = "OPENAI_FT"
	// DatasetFormatFmtOthers represents other dataset formats.
	DatasetFormatFmtOthers DatasetFormat = "FMT_OTHERS"
)

// String returns the string representation of DatasetFormat
func (f DatasetFormat) String() string {
	return string(f)
}

// IsValid checks if the format is valid
func (f DatasetFormat) IsValid() bool {
	switch f {
	case DatasetFormatAlpacaFT, DatasetFormatSharegptFT, DatasetFormatOpenAIFT, DatasetFormatFmtOthers:
		return true
	default:
		return false
	}
}

// ToProtobuf converts Go enum to protobuf enum
func (f DatasetFormat) ToProtobuf() pb.DatasetFormat {
	switch f {
	case DatasetFormatAlpacaFT:
		return pb.DatasetFormat_ALPACA_FT
	case DatasetFormatSharegptFT:
		return pb.DatasetFormat_SHAREGPT_FT
	case DatasetFormatOpenAIFT:
		return pb.DatasetFormat_OPENAI_FT
	case DatasetFormatFmtOthers:
		return pb.DatasetFormat_FMT_OTHERS
	default:
		return pb.DatasetFormat_DATASET_FORMAT_UNSPECIFIED
	}
}

// DatasetFormatFromProtobuf converts protobuf enum to Go enum
func DatasetFormatFromProtobuf(pbFormat pb.DatasetFormat) DatasetFormat {
	switch pbFormat {
	case pb.DatasetFormat_ALPACA_FT:
		return DatasetFormatAlpacaFT
	case pb.DatasetFormat_SHAREGPT_FT:
		return DatasetFormatSharegptFT
	case pb.DatasetFormat_OPENAI_FT:
		return DatasetFormatOpenAIFT
	case pb.DatasetFormat_FMT_OTHERS:
		return DatasetFormatFmtOthers
	default:
		return DatasetFormatUnspecified
	}
}

// DatasetFormatFromString converts string to DatasetFormat
func DatasetFormatFromString(s string) DatasetFormat {
	format := DatasetFormat(s)
	if format.IsValid() {
		return format
	}
	return DatasetFormatUnspecified
}
