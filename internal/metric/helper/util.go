package helper

import (
	"encoding/json"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// Ternary returns the first argument if ok, second othewise.
func Ternary[T any](ok bool, a T, b any) T {
	if ok {
		return a
	}
	if fn, ok := b.(func() T); ok {
		return fn()
	}
	return b.(T)
}

// ParseJSON parses json in the given type.
func ParseJSON[T any](s any, fallback *T) *T {
	var bytes []byte
	t := new(T)
	switch value := s.(type) {
	case []byte:
		bytes = value
	case string:
		bytes = []byte(value)
	default:
		return fallback
	}
	if err := json.Unmarshal(bytes, &t); err != nil {
		return fallback
	}
	return t
}

// WithGracefulShutdown runs the function periodically in a go routine accepting SIGINT/SIGTEM signals for graceful shutdown.
func WithGracefulShutdown(period time.Duration, fn func()) {
	shutdown := make(chan int)
	var group sync.WaitGroup
	group.Go(func() {
		ticker := time.NewTicker(period)
		fn()
		for {
			select {
			case <-ticker.C:
				fn()
			case <-shutdown:
				ticker.Stop()
				return
			}
		}
	})
	signaler := make(chan os.Signal, 1)
	signal.Notify(signaler, syscall.SIGINT, syscall.SIGTERM)
	<-signaler
	close(shutdown)
	group.Wait()
}
