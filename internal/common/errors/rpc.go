package errors

import (
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
)

// RPCError RPC错误
type RPCError struct {
	codes.ErrorCode `json:",inline"`
	Message         string `json:"message"`
}

func (e RPCError) Error() string {
	return fmt.Sprintf("%s(%s): %s", e.Reason, e.Code, e.Message)
}

// NewRPCError 新建RPCError
func NewRPCError(code codes.ErrorCode, message string) error {
	return RPCError{
		ErrorCode: code,
		Message:   message,
	}
}

// NewRPCErrorf 新建RPCError
func NewRPCErrorf(code codes.ErrorCode, format string, a ...interface{}) error {
	return RPCError{
		ErrorCode: code,
		Message:   fmt.Sprintf(format, a...),
	}
}

// IsError 错误是否是指定ErrorCode
func IsError(err error, code codes.ErrorCode) bool {
	e := errors.Unwrap(err)
	if e == nil {
		e = err
	}
	if rpcError, ok := e.(RPCError); ok {
		return rpcError.ErrorCode == code
	}
	return false
}

// Is 错误是否是指定错误
func Is(err error, target error) bool {
	return errors.Is(err, target)
}
