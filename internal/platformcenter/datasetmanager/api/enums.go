package api

import (
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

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

// ListTypeFilter 列表类型筛选
type ListTypeFilter int32

const (
	// ListTypeFilterUnspecified 未指定
	ListTypeFilterUnspecified ListTypeFilter = iota
	// ListTypeFilterWork 工作台
	ListTypeFilterWork
	// ListTypeFilterAsset 资产中心
	ListTypeFilterAsset
)

// TabTypeFilter tab类型筛选
type TabTypeFilter int32

const (
	// TabTypeFilterUnspecified 未指定
	TabTypeFilterUnspecified TabTypeFilter = iota
	// TabTypeFilterShare 共享资产tab查看
	TabTypeFilterShare
	// TabTypeFilterPersonal 私有资产tab查看
	TabTypeFilterPersonal
)

// String method for ListTypeFilter to provide string representation
func (l ListTypeFilter) String() string {
	switch l {
	case ListTypeFilterUnspecified:
		return "UNSPECIFIED"
	case ListTypeFilterWork:
		return "WORK"
	case ListTypeFilterAsset:
		return "ASSET"
	default:
		return "WORK"
	}
}

// String method for TabTypeFilter to provide string representation
func (t TabTypeFilter) String() string {
	switch t {
	case TabTypeFilterUnspecified:
		return "UNSPECIFIED"
	case TabTypeFilterShare:
		return "SHARE"
	case TabTypeFilterPersonal:
		return "PERSONAL"
	default:
		return "SHARE"
	}
}
