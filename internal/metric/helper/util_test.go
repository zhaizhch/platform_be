package helper

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUtil(t *testing.T) {
	ast := assert.New(t)

	ast.Equal(1, Ternary(true, 1, 0))
	ast.Equal(0, Ternary(false, 1, 0))
	ast.Equal(0, Ternary(false, 1, func() int { return 0 }))

	ast.Equal(float64(1), (*ParseJSON[M](`{"a":1,"b":2}`, &M{}))["a"])
	ast.Equal(2, (*ParseJSON[M]([]byte(`{"a":1"b":2}`), &M{"a": 2}))["a"])
	ast.Equal(2, (*ParseJSON[M](nil, &M{"a": 2}))["a"])
}
