package api

import (
	"errors"
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// --- 哨兵错误 (Sentinel Errors) ---
// These are the "root" errors, used for checking with errors.Is().
var (
	ErrNotFound         = commonapi.ErrNotFound
	ErrPermissionDenied = commonapi.ErrPermissionDenied
	ErrInternal         = commonapi.ErrInternal
	ErrValidation       = commonapi.ErrValidation

	ErrConflict      = errors.New("conflict or stale data")
	ErrInvalidData   = errors.New("invalid data in database field")
	ErrJMRejected    = errors.New("task rejected by JM")
	ErrCommitAfterJM = errors.New("failed to update task status after JM accepted")
)

// --- 自定义错误类型 (Custom Error Type) ---

// ErrInvalidTransition describes an invalid state transition.
type ErrInvalidTransition struct {
	From string
	To   string
}

func (e *ErrInvalidTransition) Error() string {
	return fmt.Sprintf("invalid state transition from %q to %q", e.From, e.To)
}

// --- 错误创建辅助函数 (Error Creation Helpers) ---
// 这些函数帮助在业务逻辑中方便地创建带有上下文的错误。

// NewErrNotFound creates an error for a resource that was not found.
func NewErrNotFound(resourceType string, id string) error {
	return fmt.Errorf("%s with id '%s' %w", resourceType, id, ErrNotFound)
}

// NewErrBatchNotFound creates an error for a batch of resources that were not found.
func NewErrBatchNotFound(ids []types.UUID, orgID, projID types.UUID) error {
	idsStr := make([]string, len(ids))
	for i, id := range ids {
		idsStr[i] = id.String()
	}

	var scopeMsg string
	if !projID.IsEmpty() {
		// 项目级别
		scopeMsg = fmt.Sprintf("in project %s", projID.String())
	} else if !orgID.IsEmpty() {
		// 组织级别
		scopeMsg = fmt.Sprintf("in organization %s", orgID.String())
	} else {
		// 平台级别
		scopeMsg = "in platform scope"
	}

	return fmt.Errorf("%w ids %v %s", ErrNotFound, idsStr, scopeMsg)
}

// NewErrValidation creates an error for a failed parameter validation.
func NewErrValidation(param, reason string) error {
	// Wrap ErrValidation so the caller can check the error's category.
	return fmt.Errorf("invalid parameter '%s': %s: %w", param, reason, ErrValidation)
}

// NewErrNotDeletable creates an error for a resource that cannot be deleted due to its state.
func NewErrNotDeletable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot be deleted in state '%s': %w", resourceType, id, state, ErrConflict)
}

// NewErrNotUpdatable creates an error for a resource that cannot be updatd due to its state.
func NewErrNotUpdatable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot be updated in state '%s': %w", resourceType, id, state, ErrConflict)
}

// NewErrEpochChanged creates an error for a resource that cannot be updatd due to epoch changed.
func NewErrEpochChanged(resourceType string, id string, epoch int32) error {
	// This is a conflict/business rule error.
	return fmt.Errorf(
		"%s with id '%s' cannot be updated as concurrent modification(epoch=%v): %w",
		resourceType,
		id,
		epoch,
		ErrConflict,
	)
}

// NewErrInternal wraps an unknown, original error as an internal error.
func NewErrInternal(cause error) error {
	return fmt.Errorf("%w: %w", ErrInternal, cause)
}

// NewErrJMRejected wraps an unknown, original error as a JM rejected error.
func NewErrJMRejected(cause error) error {
	return fmt.Errorf("%w: %w", ErrJMRejected, cause)
}

// NewErrInternalWithMessage wraps a message as an internal error.
func NewErrInternalWithMessage(message string) error {
	return fmt.Errorf("%s: %w", message, ErrInternal)
}

// NewErrConflict creates a conflict error with a descriptive message.
func NewErrConflict(message string) error {
	return fmt.Errorf("%s: %w", message, ErrConflict)
}

// NewErrNotScalable creates an error for a resource that cannot be scaled due to its state.
func NewErrNotScalable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot be scaled in state '%s': %w", resourceType, id, state, ErrConflict)
}

// NewErrNotCancelScalable creates an error for a resource that cannot cancel scale due to its state.
func NewErrNotCancelScalable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot cancel scale in state '%s': %w", resourceType, id, state, ErrConflict)
}

// DeleteFailureItem 删除失败项详情
type DeleteFailureItem struct {
	ID           string // 失败的服务ID
	ErrorMessage string // 错误信息
	ErrorCode    string // 错误码（如：NOT_FOUND, PERMISSION_DENIED, CONFLICT等）
}
