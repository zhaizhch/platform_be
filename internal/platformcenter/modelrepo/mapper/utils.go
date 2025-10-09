// Package mapper provides utilities for converting between database models and API models.
package mapper

import (
	"context"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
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
