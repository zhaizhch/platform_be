package api

import "errors"

// --- 哨兵错误 (Sentinel Errors) ---
// These are the "root" errors, used for checking with errors.Is().
var (
	ErrNotFound         = errors.New("not found")
	ErrPermissionDenied = errors.New("permission denied")
	ErrConflict         = errors.New("conflict or stale data")
	ErrValidation       = errors.New("validation failed")
	ErrInvalidData      = errors.New("invalid data in database field")
	ErrInternal         = errors.New("internal error")
)
