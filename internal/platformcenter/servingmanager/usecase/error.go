package usecase

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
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
	return fmt.Errorf("%s with id '%s' %w", resourceType, id, api.ErrNotFound)
}

// NewErrValidation creates an error for a failed parameter validation.
func NewErrValidation(param, reason string) error {
	// Wrap ErrValidation so the caller can check the error's category.
	return fmt.Errorf("invalid parameter '%s': %s: %w", param, reason, api.ErrValidation)
}

// NewErrNotDeletable creates an error for a resource that cannot be deleted due to its state.
func NewErrNotDeletable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot be deleted in state '%s': %w", resourceType, id, state, api.ErrConflict)
}

// NewErrNotUpdatable creates an error for a resource that cannot be updatd due to its state.
func NewErrNotUpdatable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot be updated in state '%s': %w", resourceType, id, state, api.ErrConflict)
}

// NewErrEpochChanged creates an error for a resource that cannot be updatd due to epoch changed.
func NewErrEpochChanged(resourceType string, id string, epoch int32) error {
	// This is a conflict/business rule error.
	return fmt.Errorf(
		"%s with id '%s' cannot be updated as concurrent modification(epoch=%v): %w",
		resourceType,
		id,
		epoch,
		api.ErrConflict,
	)
}

// NewErrInternal wraps an unknown, original error as an internal error.
func NewErrInternal(cause error) error {
	return fmt.Errorf("%w: %w", api.ErrInternal, cause)
}

// NewErrJMRejected wraps an unknown, original error as a JM rejected error.
func NewErrJMRejected(cause error) error {
	return fmt.Errorf("%w: %w", api.ErrJMRejected, cause)
}

// NewErrInternalWithMessage wraps a message as an internal error.
func NewErrInternalWithMessage(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrInternal)
}

// NewErrConflict creates a conflict error with a descriptive message.
func NewErrConflict(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrConflict)
}

// NewErrNotScalable creates an error for a resource that cannot be scaled due to its state.
func NewErrNotScalable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot be scaled in state '%s': %w", resourceType, id, state, api.ErrConflict)
}

// NewErrNotCancelScalable creates an error for a resource that cannot cancel scale due to its state.
func NewErrNotCancelScalable(resourceType string, id string, state string) error {
	// This is a conflict/business rule error.
	return fmt.Errorf("%s with id '%s' cannot cancel scale in state '%s': %w", resourceType, id, state, api.ErrConflict)
}
