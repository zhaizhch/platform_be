// Package constants holds shared, user-facing error code constants for modelrepo.
package constants

const (
	// ErrorCodeModelInUse 表示模型处于被引用状态，无法删除。
	ErrorCodeModelInUse = "MODEL_IN_USE"

	// ErrorCodeRevisionInUse 表示模型版本处于被引用状态，无法删除。
	ErrorCodeRevisionInUse = "REVISION_IN_USE"

	// ErrorCodePermissionDenied 表示当前用户对目标资源无删除等操作权限。
	ErrorCodePermissionDenied = "PERMISSION_DENIED"

	// ErrorCodeInvalidArgument 表示输入参数不合法（如 ID 格式错误等）。
	ErrorCodeInvalidArgument = "INVALID_ARGUMENT"

	// ErrorCodeNotFound 表示资源不存在。
	ErrorCodeNotFound = "NOT_FOUND"

	// ErrorCodeFailedPrecondition 表示不满足前置条件（如内置模型不允许删除）。
	ErrorCodeFailedPrecondition = "FAILED_PRECONDITION"

	// ErrorCodeInternal 表示内部错误或未知错误。
	ErrorCodeInternal = "INTERNAL_ERROR"
)
