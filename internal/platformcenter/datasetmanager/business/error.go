// Package business provides error definitions for the dataset manager business layer.
package business

import (
	"errors"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
)

// IsConnectionError checks if the error is a connection error
func IsConnectionError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "dial tcp") ||
		strings.Contains(msg, "EOF")
}

var (
	// ErrDatasetInUse 表示数据集正在被使用
	ErrDatasetInUse = errors.New("dataset in use")

	// ErrVersionInUse 表示版本正在被使用
	ErrVersionInUse = errors.New("version in use")
)

// NewErrNotFound creates an error for a resource that was not found.
// The identifier parameter can be an ID, path, or other identifying information.
func NewErrNotFound(resourceType string, identifier string) error {
	return fmt.Errorf("%s not found: %s: %w", resourceType, identifier, api.ErrNotFound)
}

// NewErrBadRequest creates a bad request error with a descriptive message.
func NewErrBadRequest(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrValidation)
}

// NewErrInternal wraps an unknown, original error as an internal error.
func NewErrInternal(cause error) error {
	return fmt.Errorf("%w: %w", api.ErrInternal, cause)
}

// NewErrInternalWithMessage wraps a message as an internal error.
func NewErrInternalWithMessage(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrInternal)
}

// NewErrAlreadyExists creates a alerady exists error with a descriptive message.
func NewErrAlreadyExists(message string) error {
	return fmt.Errorf("%w: %s", api.ErrAlreadyExists, message)
}

// NewErrValidation creates an error for a failed parameter validation.
func NewErrValidation(param, reason string) error {
	// Wrap ErrValidation so the caller can check the error's category.
	return fmt.Errorf("invalid parameter '%s': %s: %w", param, reason, api.ErrValidation)
}

// NewErrPermissionDenied 创建权限拒绝错误 - 用于资产访问权限不足
func NewErrPermissionDenied(resourceType string, id string) error {
	return fmt.Errorf(
		"%w: access to %s with id '%s' is denied due to insufficient permissions",
		api.ErrPermissionDenied,
		resourceType,
		id,
	)
}

// NewErrDatasetInUse creates an error for a dataset that is in use.
func NewErrDatasetInUse(message string) error {
	return fmt.Errorf("%s: %w", message, ErrDatasetInUse)
}

// NewErrVersionInUse creates an error for a version that is in use.
func NewErrVersionInUse(message string) error {
	return fmt.Errorf("%s: %w", message, ErrVersionInUse)
}

// NewErrQuotaNotEnough creates an error for when quota is not enough
func NewErrQuotaNotEnough(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrQuotaNotEnough)
}

// NewErrQuotaCheckFailed creates an error for when quota check failed
func NewErrQuotaCheckFailed(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrQuotaNotEnough)
}
