// Package mapper provides utilities for converting between database models and API models.
package mapper

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"

	"gorm.io/datatypes"
)

var (
	// jsonNullBytes 用于高效比较JSON null值，避免重复创建字节切片
	jsonNullBytes = []byte("null")
	// jsonEmptyArrayBytes 用于表示空数组的JSON
	jsonEmptyArrayBytes = []byte("[]")
)

// JSONConversionUtils provides shared utilities for JSON conversion operations
type JSONConversionUtils struct{}

// NewJSONConversionUtils creates a new instance of JSONConversionUtils
func NewJSONConversionUtils() *JSONConversionUtils {
	return &JSONConversionUtils{}
}

// ConvertJSONToMap converts JSON data to map[string]interface{} with fallback support
// It first tries to parse as object format, then falls back to array format if needed
// Parameters:
//   - ctx: context for logging and tracing
//   - jsonData: raw JSON data to convert
//   - entityID: entity ID for logging purposes
//   - fieldName: field name for logging purposes (e.g., "files", "extra_info")
//   - arrayKeyPrefix: prefix for keys when converting array to object (e.g., "file_", "info_")
//
// Returns:
//   - map[string]interface{}: converted data
//   - error: if JSON unmarshaling fails
func (u *JSONConversionUtils) ConvertJSONToMap(
	ctx context.Context,
	jsonData []byte,
	entityID string,
	fieldName string,
	arrayKeyPrefix string,
) (map[string]interface{}, error) {
	logger := trace.GetLogger(ctx)

	if len(jsonData) == 0 {
		logger.Debugf("JSONConversionUtils.ConvertJSONToMap: No %s data found for entity %s", fieldName, entityID)
		return nil, nil
	}

	logger.Debugf("JSONConversionUtils.ConvertJSONToMap: Converting %s from JSON: %s", fieldName, string(jsonData))

	// 首先尝试解析为对象格式（新格式）
	var result map[string]interface{}
	err := json.Unmarshal(jsonData, &result)
	if err == nil {
		logger.Debugf(
			"JSONConversionUtils.ConvertJSONToMap: Successfully converted %s as object with %d entries",
			fieldName,
			len(result),
		)
		return result, nil
	}

	// 如果对象格式解析失败，尝试解析为数组格式（兼容旧格式）
	logger.Debugf(
		"JSONConversionUtils.ConvertJSONToMap: Failed to parse %s as object, trying array format: %v",
		fieldName,
		err,
	)
	var resultArray []interface{}
	if arrayErr := json.Unmarshal(jsonData, &resultArray); arrayErr != nil {
		logger.Errorf(
			"JSONConversionUtils.ConvertJSONToMap: Failed to unmarshal %s for entity %s as both object and array: object_err=%v, array_err=%v",
			fieldName,
			entityID,
			err,
			arrayErr,
		)
		return nil, fmt.Errorf(
			"failed to unmarshal %s as both object and array: object_err=%w, array_err=%w",
			fieldName,
			err,
			arrayErr,
		)
	}

	// 将数组转换为对象格式，使用索引作为键
	result = make(map[string]interface{})
	for i, item := range resultArray {
		result[fmt.Sprintf("%s%d", arrayKeyPrefix, i)] = item
	}
	logger.Debugf(
		"JSONConversionUtils.ConvertJSONToMap: Successfully converted %s from array to object with %d entries",
		fieldName,
		len(result),
	)
	return result, nil
}

// ConvertJSONToMapSimple converts JSON data to map[string]interface{} without array fallback
// This is for cases where only object format is expected
// Parameters:
//   - ctx: context for logging and tracing
//   - jsonData: raw JSON data to convert
//   - entityID: entity ID for logging purposes
//   - fieldName: field name for logging purposes
//
// Returns:
//   - map[string]interface{}: converted data
//   - error: if JSON unmarshaling fails
func (u *JSONConversionUtils) ConvertJSONToMapSimple(
	ctx context.Context,
	jsonData []byte,
	entityID string,
	fieldName string,
) (map[string]interface{}, error) {
	logger := trace.GetLogger(ctx)

	if len(jsonData) == 0 {
		logger.Debugf("JSONConversionUtils.ConvertJSONToMapSimple: No %s data found for entity %s", fieldName, entityID)
		return nil, nil
	}

	logger.Debugf(
		"JSONConversionUtils.ConvertJSONToMapSimple: Converting %s from JSON: %s",
		fieldName,
		string(jsonData),
	)

	var result map[string]interface{}
	if err := json.Unmarshal(jsonData, &result); err != nil {
		logger.Errorf("JSONConversionUtils.ConvertJSONToMapSimple: Failed to unmarshal %s for entity %s: %v",
			fieldName, entityID, err)
		return nil, fmt.Errorf("failed to unmarshal %s: %w", fieldName, err)
	}

	logger.Debugf(
		"JSONConversionUtils.ConvertJSONToMapSimple: Successfully converted %s with %d entries",
		fieldName,
		len(result),
	)
	return result, nil
}

// ConvertStringArrayToJSON 将字符串数组转换为datatypes.JSON格式
// 这是一个通用的转换函数，用于处理frameworks、tags等字符串数组字段
// Parameters:
//   - ctx: context for logging and tracing
//   - strings: 字符串数组，可以为nil
//   - fieldName: 字段名称，用于日志记录（如"frameworks"、"tags"）
//
// Returns:
//   - datatypes.JSON: 转换后的JSON数据，如果输入为nil，返回空数组[]
//   - error: 如果JSON序列化失败，返回错误
func (u *JSONConversionUtils) ConvertStringArrayToJSON(
	ctx context.Context,
	strings []string,
	fieldName string,
) (datatypes.JSON, error) {
	// 防御性检查：确保ctx不为nil
	if ctx == nil {
		ctx = context.Background()
	}
	logger := trace.GetLogger(ctx)

	// 如果输入为nil，返回空数组（这是合理的默认值）
	if strings == nil {
		logger.Debugf("JSONConversionUtils.ConvertStringArrayToJSON: %s is nil, using empty array", fieldName)
		return datatypes.JSON(jsonEmptyArrayBytes), nil
	}

	// 序列化字符串数组
	bytes, err := json.Marshal(strings)
	if err != nil {
		logger.Errorw(
			"JSONConversionUtils.ConvertStringArrayToJSON: Failed to marshal JSON",
			"field", fieldName,
			"error", err,
			"count", len(strings),
		)
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToEntityFailed,
			"failed to marshal %s: %v",
			fieldName,
			err,
		)
	}

	logger.Debugw("JSONConversionUtils.ConvertStringArrayToJSON: Successfully marshaled",
		"field", fieldName, "count", len(strings))
	return datatypes.JSON(bytes), nil
}

// ConvertJSONToStringArray 将datatypes.JSON格式转换为字符串数组
// 这是一个通用的转换函数，用于处理frameworks、tags等字符串数组字段
// Parameters:
//   - ctx: context for logging and tracing
//   - jsonData: JSON格式的数据
//   - fieldName: 字段名称，用于日志记录（如"frameworks"、"tags"）
//
// Returns:
//   - []string: 转换后的字符串数组，如果JSON为空或null，返回空数组
//   - error: 如果JSON反序列化失败，返回错误
func (u *JSONConversionUtils) ConvertJSONToStringArray(
	ctx context.Context,
	jsonData datatypes.JSON,
	fieldName string,
) ([]string, error) {
	// 防御性检查：确保ctx不为nil
	if ctx == nil {
		ctx = context.Background()
	}
	logger := trace.GetLogger(ctx)

	// 如果JSON为空，直接返回空数组
	if len(jsonData) == 0 {
		logger.Debugf(
			"JSONConversionUtils.ConvertJSONToStringArray: No %s data found (empty), using empty array",
			fieldName,
		)
		return []string{}, nil
	}

	// 使用字节比较检查是否为"null"字符串，避免不必要的字符串转换
	// 只在长度匹配时才进行比较，提高性能
	if len(jsonData) == len(jsonNullBytes) && bytes.Equal(jsonData, jsonNullBytes) {
		logger.Debugf("JSONConversionUtils.ConvertJSONToStringArray: %s JSON is null, using empty array", fieldName)
		return []string{}, nil
	}

	// 直接尝试unmarshal，json.Unmarshal可以正确处理各种情况：
	// - null -> 返回nil slice（我们会在后面处理）
	// - [] -> 返回空slice
	// - ["value1", "value2"] -> 返回包含元素的slice
	var result []string
	logger.Debugw("JSONConversionUtils.ConvertJSONToStringArray: Unmarshaling JSON",
		"field", fieldName, "data", string(jsonData))
	if err := json.Unmarshal(jsonData, &result); err != nil {
		logger.Errorw(
			"JSONConversionUtils.ConvertJSONToStringArray: Failed to unmarshal JSON",
			"field", fieldName,
			"error", err,
			"data", string(jsonData),
		)
		return nil, errors.NewRPCErrorf(
			codes.ModelRepoMapperToAPIFailed,
			"failed to unmarshal %s: %v",
			fieldName,
			err,
		)
	}

	// 如果unmarshal返回nil（处理null的情况），转换为空数组
	// 这确保了即使json.Unmarshal成功解析了null，我们也返回空数组而不是nil
	if result == nil {
		result = []string{}
		logger.Debugf(
			"JSONConversionUtils.ConvertJSONToStringArray: %s unmarshaled as nil, converted to empty array",
			fieldName,
		)
	} else {
		logger.Debugw("JSONConversionUtils.ConvertJSONToStringArray: Successfully unmarshaled",
			"field", fieldName, "count", len(result))
	}

	return result, nil
}
