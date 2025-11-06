package helper

import (
	"encoding/json"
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
