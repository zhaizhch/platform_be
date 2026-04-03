package cmap

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

const testString = "hello"

// return input's string length if input's string's length <= testString's length
func compute1(input string) (res int, err error) {
	if len(input) <= len(testString) {
		return len(input), nil
	}
	return 0, fmt.Errorf("compute1 failed %s", input)
}

func compute2(input string) (res int, err error) {
	res, _ = compute1(input)
	return res + 10, nil
}

func TestComputeIfAbsent(t *testing.T) {
	cache := New[int]()
	res1, err := cache.ComputeIfAbsent(testString, compute1)
	assert.Nil(t, err)
	assert.Equal(t, 5, res1)

	res2, err := cache.ComputeIfAbsent(testString, compute1)
	assert.Nil(t, err)
	assert.Equal(t, 5, res2)

	res3, err := cache.ComputeIfAbsent(fmt.Sprintf("%s%s", testString, testString), compute1)
	assert.Error(t, err)
	assert.Equal(t, 0, res3)

	res4, err := cache.ComputeIfAbsent(fmt.Sprintf("%s%s", testString, testString), compute1)
	assert.Error(t, err)
	assert.Equal(t, 0, res4)

	res5, err := cache.ComputeIfAbsent(testString, compute2)
	assert.Nil(t, err)
	assert.Equal(t, 5, res5)
}
