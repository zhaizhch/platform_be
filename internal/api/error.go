package api

import (
	"errors"
)

// ErrorCode
var (
	ErrNotFound         = errors.New("not found")
	ErrPermissionDenied = errors.New("permission denied")
)
