package helper

import (
	"encoding/json"
	"reflect"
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

// Ptr returns the pointer of the given value.
func Ptr[T any](t T) *T {
	return &t
}

// Val returns the value of the pointer, or itself, or a zero value if type mismached.
func Val[T any](t any) T {
	if v, ok := t.(*T); ok && v != nil {
		return *v
	}
	if v, ok := t.(T); ok {
		return v
	}
	var v T
	return v
}

// Nil returns true if the argument's value is nil, false otherwise.
func Nil(arg any) bool {
	v := reflect.ValueOf(arg)
	if !v.IsValid() {
		return true
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Func, reflect.Interface, reflect.Chan:
		return v.IsNil()
	}
	return false
}
