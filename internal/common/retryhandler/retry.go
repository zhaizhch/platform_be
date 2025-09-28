package retryhandler

import (
	"errors"
	"time"
)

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
		onRetry:      func(n int, err error) {},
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
