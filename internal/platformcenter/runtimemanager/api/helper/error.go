package helper

import (
	"errors"
	"fmt"
)

// ValidationError 表示参数验证错误
type ValidationError struct {
	Field   string
	Message string
}

// Error 返回验证错误的字符串表示
func (e *ValidationError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s: %s", e.Field, e.Message)
	}
	return e.Message
}

// Unwrap 实现 errors.Unwrap 接口
func (e *ValidationError) Unwrap() error {
	return nil
}

// NewValidationError 创建参数验证错误
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{
		Field:   field,
		Message: message,
	}
}

// IsValidationError 检查错误是否为参数验证错误
func IsValidationError(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve)
}

// IsResourceExistsError 检查错误是否为资源已存在错误
func IsResourceExistsError(err error) bool {
	var re *ResourceExistsError
	return errors.As(err, &re)
}

// ResourceExistsError 表示资源已存在错误
type ResourceExistsError struct {
	ResourceType string
	ResourceID   string
}

// Error 返回资源已存在错误的字符串表示
func (e *ResourceExistsError) Error() string {
	return fmt.Sprintf("%s '%s' already exists", e.ResourceType, e.ResourceID)
}

// Unwrap 实现 errors.Unwrap 接口
func (e *ResourceExistsError) Unwrap() error {
	return nil
}

// NewResourceExistsError 创建资源已存在的错误
func NewResourceExistsError(resourceType, resourceID string) *ResourceExistsError {
	return &ResourceExistsError{
		ResourceType: resourceType,
		ResourceID:   resourceID,
	}
}
