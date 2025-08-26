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
	return &RPCError{
		ErrorCode: code,
		Message:   message,
	}
}

// NewRPCErrorf 新建RPCError
func NewRPCErrorf(code codes.ErrorCode, format string, a ...interface{}) error {
	return &RPCError{
		ErrorCode: code,
		Message:   fmt.Sprintf(format, a...),
	}
}

// IsError 错误是否是指定ErrorCode
func IsError(err error, code codes.ErrorCode) bool {
	var rpcErr *RPCError
	if errors.As(err, &rpcErr) && rpcErr != nil {
		return rpcErr.ErrorCode == code
	}
	return false
}

// IsRPCError 判断错误是否为RPCError
func IsRPCError(err error) bool {
	if err == nil {
		return false
	}
	var rpcErr *RPCError
	return errors.As(err, &rpcErr) && rpcErr != nil
}

func AsRPCError(err error) *RPCError {
	var rpcErr *RPCError
	errors.As(err, &rpcErr)
	return rpcErr
}

func ErrorCode(err error) *codes.ErrorCode {
	var rpcErr *RPCError
	errors.As(err, &rpcErr)
	if rpcErr != nil {
		return &rpcErr.ErrorCode
	}
	return nil
}
