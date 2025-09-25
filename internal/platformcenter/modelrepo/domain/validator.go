// Package domain defines the domain layer entities and business logic for model repository.
package domain

import (
	"encoding/json"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ValidationError 验证错误类型
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error 实现error接口
func (ve ValidationError) Error() string {
	return fmt.Sprintf("validation error on field '%s': %s", ve.Field, ve.Message)
}

// FileInfo 文件信息结构体
type FileInfo struct {
	Name string `json:"name"` // 文件名
	Size int64  `json:"size"` // 文件大小（字节）
	Path string `json:"path"` // 文件路径
}

// ValidateModelRevisionEntity 验证模型版本实体
func ValidateModelRevisionEntity(entity *ModelRevisionEntity) error {
	if entity == nil {
		return ValidationError{Field: "entity", Message: "entity cannot be nil"}
	}

	// 验证TotalSize字段
	if err := ValidateTotalSize(entity.TotalSize); err != nil {
		return err
	}

	// 验证Files字段
	if err := ValidateFiles(entity.Files); err != nil {
		return err
	}

	// 验证TotalSize与Files的一致性
	if err := ValidateFilesTotalSizeConsistency(entity.Files, entity.TotalSize); err != nil {
		return err
	}

	return nil
}

// ValidateModelRevisionSourceEntity 验证模型版本源实体
func ValidateModelRevisionSourceEntity(entity *ModelRevisionSourceEntity) error {
	if entity == nil {
		return ValidationError{Field: "entity", Message: "entity cannot be nil"}
	}

	// 验证TotalSize字段
	if err := ValidateTotalSize(entity.TotalSize); err != nil {
		return err
	}

	// 验证Files字段
	if err := ValidateFiles(entity.Files); err != nil {
		return err
	}

	// 验证TotalSize与Files的一致性
	if err := ValidateFilesTotalSizeConsistency(entity.Files, entity.TotalSize); err != nil {
		return err
	}

	return nil
}

// ValidateTotalSize 验证总大小字段
func ValidateTotalSize(totalSize int64) error {
	// TotalSize不能为负数
	if totalSize < 0 {
		return ValidationError{
			Field:   "total_size",
			Message: "total size cannot be negative",
		}
	}

	// 设置合理的最大值限制（例如500GB）
	if totalSize > types.MaxModelTotalSize {
		return ValidationError{
			Field:   "total_size",
			Message: fmt.Sprintf("total size cannot exceed %d bytes (500GB)", types.MaxModelTotalSize),
		}
	}

	return nil
}

// ValidateFiles 验证文件列表字段
func ValidateFiles(filesJSON []byte) error {
	// 如果为空，使用默认值
	if len(filesJSON) == 0 {
		return nil
	}

	// 首先尝试解析为对象格式（新的格式）
	var filesObj map[string]interface{}
	if err := json.Unmarshal(filesJSON, &filesObj); err == nil {
		// 如果是空对象，直接返回成功
		if len(filesObj) == 0 {
			return nil
		}
		// 对象格式暂时只验证JSON格式，不进行详细验证
		// TODO: 根据实际的对象结构添加验证逻辑
		return nil
	}

	// 如果对象格式解析失败，尝试解析为数组格式（兼容旧格式）
	var files []FileInfo
	if err := json.Unmarshal(filesJSON, &files); err != nil {
		return ValidationError{
			Field:   "files",
			Message: fmt.Sprintf("invalid JSON format: %v", err),
		}
	}

	// 验证文件数量限制
	if len(files) > types.MaxModelFileCount {
		return ValidationError{
			Field:   "files",
			Message: fmt.Sprintf("file count cannot exceed %d", types.MaxModelFileCount),
		}
	}

	// 验证每个文件信息
	for i, file := range files {
		if err := ValidateFileInfo(file, i); err != nil {
			return err
		}
	}

	return nil
}

// ValidateFileInfo 验证单个文件信息
func ValidateFileInfo(file FileInfo, index int) error {
	// 验证文件名
	if file.Name == "" {
		return ValidationError{
			Field:   fmt.Sprintf("files[%d].name", index),
			Message: "file name cannot be empty",
		}
	}

	// 验证文件名长度
	if len(file.Name) > 255 {
		return ValidationError{
			Field:   fmt.Sprintf("files[%d].name", index),
			Message: "file name cannot exceed 255 characters",
		}
	}

	// 验证文件大小
	if file.Size < 0 {
		return ValidationError{
			Field:   fmt.Sprintf("files[%d].size", index),
			Message: "file size cannot be negative",
		}
	}

	// 设置单个文件大小限制（例如10GB）
	if file.Size > types.MaxModelFileSize {
		return ValidationError{
			Field:   fmt.Sprintf("files[%d].size", index),
			Message: fmt.Sprintf("file size cannot exceed %d bytes (10GB)", types.MaxModelFileSize),
		}
	}

	// 验证文件路径
	if file.Path == "" {
		return ValidationError{
			Field:   fmt.Sprintf("files[%d].path", index),
			Message: "file path cannot be empty",
		}
	}

	return nil
}

// ValidateFilesTotalSizeConsistency 验证文件列表与总大小的一致性
func ValidateFilesTotalSizeConsistency(filesJSON []byte, totalSize int64) error {
	// 如果没有文件数据，跳过一致性检查
	if len(filesJSON) == 0 {
		return nil
	}

	// 首先尝试解析为对象格式（新的格式）
	var filesObj map[string]interface{}
	if err := json.Unmarshal(filesJSON, &filesObj); err == nil {
		// 如果是空对象，跳过一致性检查
		if len(filesObj) == 0 {
			return nil
		}
		// 对象格式暂时跳过一致性检查
		// TODO: 根据实际的对象结构添加一致性检查逻辑
		return nil
	}

	// 如果对象格式解析失败，尝试解析为数组格式（兼容旧格式）
	var files []FileInfo
	if err := json.Unmarshal(filesJSON, &files); err != nil {
		// JSON格式错误在ValidateFiles中已经检查过
		return nil
	}

	// 计算文件列表中所有文件的总大小
	var calculatedTotalSize int64
	for _, file := range files {
		calculatedTotalSize += file.Size
	}

	// 检查一致性（允许小幅度差异，考虑到文件系统的差异）
	diff := calculatedTotalSize - totalSize
	if diff < 0 {
		diff = -diff
	}

	if diff > types.FileSizeTolerance {
		return ValidationError{
			Field: "total_size",
			Message: fmt.Sprintf(
				"total size (%d) does not match sum of file sizes (%d)",
				totalSize,
				calculatedTotalSize,
			),
		}
	}

	return nil
}

// IsValidationError 检查错误是否为验证错误
func IsValidationError(err error) bool {
	if err == nil {
		return false
	}
	var validationErr ValidationError
	return errors.As(err, &validationErr)
}
