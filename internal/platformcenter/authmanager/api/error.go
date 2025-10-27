// Package api defines the structures for authentication errors.
package api

import "gitlab.bjuci.io/platform-be/internal/common/codes"

// AuthErr struct for authentication error
type AuthErr struct {
	ErrorCode   codes.ErrorCode
	ErrorDetail string
}
