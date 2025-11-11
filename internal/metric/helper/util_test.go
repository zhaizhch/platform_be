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

	i := 1
	ast.Equal(&i, Ptr(i))

	var s string
	ast.Equal("", Val[string](&s))
	ast.Equal("", Val[string](0))
	ast.Equal("", Val[string](nil))
	s = "a"
	ast.Equal(s, Val[string](&s))
	ast.Equal(s, Val[string](s))

	ast.Equal(false, Nil(1))
	ast.Equal(true, Nil(nil))
	var intp *int
	ast.Equal(true, Nil(intp))
	var slice []int
	ast.Equal(true, Nil(slice))
	var m map[string]int
	ast.Equal(true, Nil(m))
	var fn func()
	ast.Equal(true, Nil(fn))
	var a any
	ast.Equal(true, Nil(a))
}
