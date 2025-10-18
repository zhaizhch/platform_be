// Package retryhandler provides a retry mechanism for handling failed operations.
package retryhandler

import (
	"errors"
	"time"
)

// Apply creates a new retry configuration with the given function and options.
func Apply(retryableFunc RetryableFunc, opts ...Option) *Config {
	// default
	config := newDefaultRetryConfig()

	// apply opts
	for _, opt := range opts {
		opt(config)
	}
	config.retryableFunc = retryableFunc
	return config
}

func newDefaultRetryConfig() *Config {
	return &Config{
		attempts:     10,
		onRetry:      func(_ int, _ error) {},
		retryIf:      IsRecoverable,
		afterFail:    func() error { return nil },
		key:          time.Now().String(),
		retryType:    Undefined,
		beforeExec:   func() {},
		afterSucceed: func() {},
	}
}

// IsRecoverable checks if error is an instance of `unrecoverableError`
func IsRecoverable(err error) bool {
	var unrecoverableError unrecoverableError
	isUnrecoverable := errors.As(err, &unrecoverableError)
	return !isUnrecoverable
}

type unrecoverableError struct {
	error
}

// Unrecoverable wraps an error in `unrecoverableError` struct
func Unrecoverable(err error) error {
	return unrecoverableError{err}
}
