package helper

import (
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

// Is 实现 errors.Is 接口
func (e *ValidationError) Is(target error) bool {
	_, ok := target.(*ValidationError)
	return ok
}

// NewValidationError 创建参数验证错误
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{
		Field:   field,
		Message: message,
	}
}

// ResourceExistsError 表示资源已存在的错误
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

// Is 实现 errors.Is 接口
func (e *ResourceExistsError) Is(target error) bool {
	_, ok := target.(*ValidationError)
	return ok
}

// NewResourceExistsError 创建资源已存在的错误
func NewResourceExistsError(resourceType, resourceID string) *ResourceExistsError {
	return &ResourceExistsError{
		ResourceType: resourceType,
		ResourceID:   resourceID,
	}
}
