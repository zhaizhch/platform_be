package business

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// NewErrNotFound creates an error for a resource that was not found.
func NewErrNotFound(resourceType string, id types.UUID) error {
	return fmt.Errorf("%s with id '%s' %w", resourceType, id, api.ErrNotFound)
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

// NewErrPermissionDenied creates a permission denied error with a descriptive message.
func NewErrPermissionDenied(message string) error {
	return fmt.Errorf("%s: %w", message, api.ErrPermissionDenied)
}
