// Package helper stuffs.
package helper

import (
	"fmt"
	"maps"
	"slices"
)

// M alias for map[string]any.
type M = map[string]any

// Each calls the function once for each index.
func Each[T any](slice []T, fn func(i int)) []T {
	for i := range slice {
		fn(i)
	}
	return slice
}

// Map returns a slice of elements returned by the function.
func Map[T any, U any](slice []T, fn func(i int) U) []U {
	list := make([]U, len(slice))
	for i := range slice {
		list[i] = fn(i)
	}
	return list
}

// Mapify returns a map from a slice of two dimensions.
func Mapify[V any](slice [][]any) map[string]V {
	hash := map[string]V{}
	for i := range slice {
		hash[fmt.Sprintf("%v", slice[i][0])] = slice[i][1].(V)
	}
	return hash
}

// Keys of the map.
func Keys[Map ~map[K]V, K comparable, V any](m Map) []K {
	return slices.Collect(maps.Keys(m))
}

// Values of the map.
func Values[Map ~map[K]V, K comparable, V any](m Map) []V {
	return slices.Collect(maps.Values(m))
}

// Find the first element matched with the function.
func Find[T any](slice []T, fn func(i int) bool) *T {
	for i := range slice {
		if fn(i) {
			return &slice[i]
		}
	}
	return nil
}
