package retryhandler

// RetryIfFunc Function signature of retry if function
type RetryIfFunc func(error) bool

// OnRetryFunc Function signature of OnRetry function
// n = count of attempts
type OnRetryFunc func(n int, err error)

// RetryableFunc Function signature of retryable function
type RetryableFunc func() error

// AfterFailFunc Function signature of after fail function
type AfterFailFunc func() error

// BeforeExecFunc func()error
type BeforeExecFunc func()

// AfterSucceedFunc func()error
type AfterSucceedFunc func()

// Config represents the configuration for a retry operation.
type Config struct {
	attempts      int
	onRetry       OnRetryFunc
	retryIf       RetryIfFunc
	retryableFunc RetryableFunc
	afterFail     AfterFailFunc
	key           string
	retryType     RetryType
	beforeExec    BeforeExecFunc
	afterSucceed  AfterSucceedFunc
}

// Option represents an option for retry.
type Option func(*Config)

func emptyOption(_ *Config) {}

// Attempts set count of retry. Setting to 0 will retry until the retried function succeeds.
// default is 10
func Attempts(attempts int) Option {
	return func(c *Config) {
		c.attempts = attempts
	}
}

// OnRetry function callback are called each retry
//
// log each retry example:
//
//	retry.Do(
//		func() error {
//			return errors.New("some error")
//		},
//		retry.OnRetry(func(n uint, err error) {
//			log.Printf("#%d: %s\n", n, err)
//		}),
//	)
func OnRetry(onRetry OnRetryFunc) Option {
	if onRetry == nil {
		return emptyOption
	}
	return func(c *Config) {
		c.onRetry = onRetry
	}
}

// RetryIf controls whether a retry should be attempted after an error
// (assuming there are any retry attempts remaining)
//
// skip retry if special error example:
//
//	retry.Do(
//		func() error {
//			return errors.New("special error")
//		},
//		retry.RetryIf(func(err error) bool {
//			if err.Error() == "special error" {
//				return false
//			}
//			return true
//		})
//	)
//
// By default RetryIf stops execution if the error is wrapped using `retry.Unrecoverable`,
// so above example may also be shortened to:
//
//	retry.Do(
//		func() error {
//			return retry.Unrecoverable(errors.New("special error"))
//		}
//	)
func RetryIf(retryIf RetryIfFunc) Option {
	if retryIf == nil {
		return emptyOption
	}
	return func(c *Config) {
		c.retryIf = retryIf
	}
}

// AfterFail sets the callback function to be called after a retry operation fails.
func AfterFail(afterFail AfterFailFunc) Option {
	if afterFail == nil {
		return emptyOption
	}
	return func(c *Config) {
		c.afterFail = afterFail
	}
}

// AfterSucceed sets the callback function to be called after a retry operation succeeds.
func AfterSucceed(afterSucceed AfterSucceedFunc) Option {
	if afterSucceed == nil {
		return emptyOption
	}
	return func(c *Config) {
		c.afterSucceed = afterSucceed
	}
}

// BeforeExec sets the callback function to be called before executing a retry operation.
func BeforeExec(beforeExec BeforeExecFunc) Option {
	if beforeExec == nil {
		return emptyOption
	}
	return func(c *Config) {
		c.beforeExec = beforeExec
	}
}

// Key sets the unique key for the retry operation.
func Key(key string) Option {
	return func(c *Config) {
		c.key = key
	}
}

// Type sets the retry type for the operation.
func Type(t RetryType) Option {
	return func(c *Config) {
		c.retryType = t
	}
}
