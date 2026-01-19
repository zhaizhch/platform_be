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
	Path       string `json:"path"        binding:"required"` // 文件路径必填
	Size       int64  `json:"size"        binding:"required"` // 文件大小必填
	MD5        string `json:"hash"        binding:"required"` // MD5哈希必填
	CreatedAt  string `json:"created_at"  binding:"required"` // 创建时间必填
	ModifiedAt string `json:"modified_at" binding:"required"` // 修改时间必填
}

// ValidateRevisionState 验证版本状态是否合法
// 这是一个通用的验证函数，可以在多个地方复用
func ValidateRevisionState(state types.RevisionState) bool {
	switch state {
	case types.RevisionStateCreated,
		types.RevisionStateAllocating,
		types.RevisionStateAllocated,
		types.RevisionStateImporting,
		types.RevisionStateImportCommitting,
		types.RevisionStateImported,
		types.RevisionStateAvailable,
		types.RevisionStateUnavailable,
		types.RevisionStateDeleting:
		return true
	default:
		return false
	}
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

// ValidateFileCount 验证文件数量限制
func ValidateFileCount(count int) error {
	if count > types.MaxModelFileCount {
		return ValidationError{
			Field:   "files",
			Message: fmt.Sprintf("file count cannot exceed %d", types.MaxModelFileCount),
		}
	}
	return nil
}

// ValidateFileSize 验证文件大小
func ValidateFileSize(size int64, fieldName string) error {
	if size < 0 {
		return ValidationError{
			Field:   fieldName,
			Message: "file size cannot be negative",
		}
	}
	if size > types.MaxModelFileSize {
		return ValidationError{
			Field:   fieldName,
			Message: fmt.Sprintf("file size cannot exceed %d bytes (10GB)", types.MaxModelFileSize),
		}
	}
	return nil
}

// ValidateFilePath 验证文件路径
func ValidateFilePath(path string, fieldName string) error {
	if path == "" {
		return ValidationError{
			Field:   fieldName,
			Message: "file path cannot be empty",
		}
	}
	return nil
}

// ValidateMD5Hash 验证MD5哈希格式
func ValidateMD5Hash(hash string, fieldName string) error {
	if hash == "" {
		return ValidationError{
			Field:   fieldName,
			Message: "hash cannot be empty",
		}
	}
	if len(hash) != 32 {
		return ValidationError{
			Field:   fieldName,
			Message: "hash must be a 32-character MD5 string",
		}
	}
	// 简单的十六进制字符验证
	for _, char := range hash {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return ValidationError{
				Field:   fieldName,
				Message: "hash must contain only hexadecimal characters",
			}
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

	// 解析为对象格式
	var filesObj map[string]interface{}
	if err := json.Unmarshal(filesJSON, &filesObj); err != nil {
		return ValidationError{
			Field:   "files",
			Message: fmt.Sprintf("invalid JSON format: %v", err),
		}
	}

	// 如果是空对象，直接返回成功
	if len(filesObj) == 0 {
		return nil
	}

	// 验证对象格式的文件信息
	return ValidateFilesObject(filesObj)
}

// ValidateFilesObject 验证对象格式的文件信息
func ValidateFilesObject(filesObj map[string]interface{}) error {
	// 验证文件数量限制
	if err := ValidateFileCount(len(filesObj)); err != nil {
		return err
	}

	// 验证每个文件信息
	for filePath, fileData := range filesObj {
		if err := ValidateFileInfoFromObject(filePath, fileData); err != nil {
			return err
		}
	}

	return nil
}

// ValidateFileInfoFromObject 从对象中验证单个文件信息
func ValidateFileInfoFromObject(filePath string, fileData interface{}) error {
	// 将 fileData 转换为 map[string]interface{}
	fileMap, ok := fileData.(map[string]interface{})
	if !ok {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s]", filePath),
			Message: "file data must be an object",
		}
	}

	// 验证必填字段
	requiredFields := []string{"path", "size", "hash", "created_at", "modified_at"}
	for _, field := range requiredFields {
		if _, exists := fileMap[field]; !exists {
			return ValidationError{
				Field:   fmt.Sprintf("files[%s].%s", filePath, field),
				Message: fmt.Sprintf("field '%s' is required", field),
			}
		}
	}

	// 验证 path 字段
	path, ok := fileMap["path"].(string)
	if !ok {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s].path", filePath),
			Message: "path must be a string",
		}
	}
	if err := ValidateFilePath(path, fmt.Sprintf("files[%s].path", filePath)); err != nil {
		return err
	}

	// 验证 size 字段
	sizeFloat, ok := fileMap["size"].(float64)
	if !ok {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s].size", filePath),
			Message: "size must be a number",
		}
	}
	size := int64(sizeFloat)
	if err := ValidateFileSize(size, fmt.Sprintf("files[%s].size", filePath)); err != nil {
		return err
	}

	// 验证 hash 字段
	hash, ok := fileMap["hash"].(string)
	if !ok {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s].hash", filePath),
			Message: "hash must be a string",
		}
	}
	if err := ValidateMD5Hash(hash, fmt.Sprintf("files[%s].hash", filePath)); err != nil {
		return err
	}

	// 验证 created_at 字段
	createdAt, ok := fileMap["created_at"].(string)
	if !ok {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s].created_at", filePath),
			Message: "created_at must be a string",
		}
	}
	if createdAt == "" {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s].created_at", filePath),
			Message: "created_at cannot be empty",
		}
	}

	// 验证 modified_at 字段
	modifiedAt, ok := fileMap["modified_at"].(string)
	if !ok {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s].modified_at", filePath),
			Message: "modified_at must be a string",
		}
	}
	if modifiedAt == "" {
		return ValidationError{
			Field:   fmt.Sprintf("files[%s].modified_at", filePath),
			Message: "modified_at cannot be empty",
		}
	}

	return nil
}

// ValidateFileInfo 验证 FileInfo 结构体
func ValidateFileInfo(file FileInfo, index int) error {
	// 验证文件路径
	if err := ValidateFilePath(file.Path, fmt.Sprintf("files[%d].path", index)); err != nil {
		return err
	}

	// 验证文件大小
	if err := ValidateFileSize(file.Size, fmt.Sprintf("files[%d].size", index)); err != nil {
		return err
	}

	// 验证 MD5 哈希
	if err := ValidateMD5Hash(file.MD5, fmt.Sprintf("files[%d].hash", index)); err != nil {
		return err
	}

	// 验证创建时间
	if file.CreatedAt == "" {
		return ValidationError{
			Field:   fmt.Sprintf("files[%d].created_at", index),
			Message: "created_at cannot be empty",
		}
	}

	// 验证修改时间
	if file.ModifiedAt == "" {
		return ValidationError{
			Field:   fmt.Sprintf("files[%d].modified_at", index),
			Message: "modified_at cannot be empty",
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

	// 解析为对象格式
	var filesObj map[string]interface{}
	if err := json.Unmarshal(filesJSON, &filesObj); err != nil {
		// JSON格式错误在ValidateFiles中已经检查过
		return nil
	}

	// 如果是空对象，跳过一致性检查
	if len(filesObj) == 0 {
		return nil
	}

	// 计算对象格式中所有文件的总大小
	return ValidateFilesObjectTotalSizeConsistency(filesObj, totalSize)
}

// ValidateFilesObjectTotalSizeConsistency 验证对象格式文件列表与总大小的一致性
func ValidateFilesObjectTotalSizeConsistency(filesObj map[string]interface{}, totalSize int64) error {
	var calculatedTotalSize int64

	// 遍历对象中的每个文件，计算总大小
	for _, fileData := range filesObj {
		fileMap, ok := fileData.(map[string]interface{})
		if !ok {
			// 如果文件数据不是对象，跳过（这种情况在ValidateFilesObject中已经检查过）
			continue
		}

		// 获取文件大小
		sizeFloat, ok := fileMap["size"].(float64)
		if !ok {
			// 如果size字段不存在或类型错误，跳过（这种情况在ValidateFilesObject中已经检查过）
			continue
		}

		size := int64(sizeFloat)
		calculatedTotalSize += size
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
