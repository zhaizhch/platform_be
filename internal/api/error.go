package api

import (
	"errors"
)

// ErrorCode
var (
	// ErrNotFound 表示资源未找到
	ErrNotFound = errors.New("not found")

	// ErrPermissionDenied 表示权限被拒绝（已认证但无权限访问）
	ErrPermissionDenied = errors.New("permission denied")

	// ErrUnauthenticated 表示用户未认证
	ErrUnauthenticated = errors.New("unauthenticated")

	// ErrValidation 表示参数验证失败
	ErrValidation = errors.New("validation failed")

	// ErrInternal 表示内部错误
	ErrInternal = errors.New("internal error")

	// ErrAlreadyExists 表示资源已存在
	ErrAlreadyExists = errors.New("already exists")

	// ErrQuotaNotEnough 表示配额不足
	ErrQuotaNotEnough = errors.New("quota not enough")
)
