package codes

import (
	"google.golang.org/grpc/codes"
)

// ErrorCode 错误码
type ErrorCode struct {
	RPCCode codes.Code `json:"-"`

	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// NewCode 新建错误码
func NewCode(code, reason string, rpcCode codes.Code) ErrorCode {
	return ErrorCode{
		Code:    code,
		Reason:  reason,
		RPCCode: rpcCode,
	}
}
