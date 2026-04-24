//go:build test

package util

// StringPtr returns a string pointer.
// Intended for tests to build optional string fields.
func StringPtr(s string) *string {
	return &s
}

// Int64Ptr returns an int64 pointer.
// Intended for tests to build optional int64 fields.
func Int64Ptr(i int64) *int64 {
	return &i
}
