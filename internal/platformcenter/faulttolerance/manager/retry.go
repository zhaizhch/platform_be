package manager

import (
	"errors"
	"fmt"
)

// errFaultProcessRetryable 标记 ProcessFaultRecord 失败后异步引擎是否应限速重试。
var errFaultProcessRetryable = errors.New("fault process retryable")

// WrapRetryable 将错误标记为可由 faulttolerance engine 限速重试（记录保持 PROCESSING，写 error_msg）。
func WrapRetryable(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", errFaultProcessRetryable, err)
}

// ProcessingShouldRetry 供 Engine 判断 ProcessFaultRecord 失败是否应 AddRateLimited。
func ProcessingShouldRetry(err error) bool {
	return err != nil && errors.Is(err, errFaultProcessRetryable)
}
