// Package errorutil 错误处理工具包
package errorutil

import (
	stderrors "errors"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"

	"go.uber.org/zap"
)

// HandleDBError 处理获取任务详情时的错误
func HandleDBError(err error, taskTypeName string) error {
	zap.S().Errorf("get train detail failed: %v", err)
	errorCode := codes.GetTrainDetailFailed
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		errorCode = codes.GetTrainDetailFailed
	case stderrors.Is(err, api.ErrInternal):
		errorCode = codes.DBConnectionFailed
	case stderrors.Is(err, api.ErrAlreadyExists):
		errorCode = codes.TrainResourceAlreadyExists
	}

	return errors.NewRPCErrorf(errorCode, "[train-manager] failed to create/get %s: %v", taskTypeName, err)
}

// HandleGeneralError 处理一般性错误的通用函数
func HandleGeneralError(err error, defaultErrorCode codes.ErrorCode, taskTypeName string) error {
	zap.S().Errorf("operation failed: %v", err)
	errorCode := defaultErrorCode
	switch {
	case stderrors.Is(err, api.ErrPermissionDenied):
		errorCode = codes.PermissionDenied
	case stderrors.Is(err, api.ErrInternal):
		errorCode = codes.DBConnectionFailed
	case stderrors.Is(err, api.ErrValidation):
		errorCode = codes.InvalidArguments
	}

	return errors.NewRPCErrorf(errorCode, "failed to process %s: %v", taskTypeName, err)
}
