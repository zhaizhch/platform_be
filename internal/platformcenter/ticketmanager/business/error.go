package business

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
)

// NewErrNotFound 创建资源未找到错误
func NewErrNotFound(resourceType string, id string) error {
	return fmt.Errorf("%s with id '%s' %w", resourceType, id, api.ErrNotFound)
}

// NewErrValidation 创建参数验证失败错误
func NewErrValidation(param, reason string) error {
	return fmt.Errorf("invalid parameter '%s': %s: %w", param, reason, api.ErrValidation)
}

// NewErrNotDeletable 创建资源因状态无法删除错误
func NewErrNotDeletable(resourceType string, id string, state string) error {
	return fmt.Errorf("%s with id '%s' cannot be deleted in state '%s'", resourceType, id, state)
}

// NewErrInternal 包装未知的原始错误作为内部错误
func NewErrInternal(cause error) error {
	return fmt.Errorf("%w: %w", api.ErrInternal, cause)
}

// NewErrInternalWithMessage 包装消息作为内部错误
func NewErrInternalWithMessage(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrInternal)
}

// NewErrAlreadyExists 创建资源已存在错误
func NewErrAlreadyExists(resourceType string) error {
	return fmt.Errorf("%w: %s already exists", api.ErrAlreadyExists, resourceType)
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

// NewErrActionNotAllowed 创建操作不允许错误 - 用于行为权限不足
func NewErrActionNotAllowed(action string, role string) error {
	return fmt.Errorf(
		"%w: action '%s' is not allowed for %s role",
		api.ErrPermissionDenied,
		action,
		role,
	)
}
