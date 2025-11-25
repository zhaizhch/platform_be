package helper

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCollection(t *testing.T) {
	ast := assert.New(t)

	slice := []int{1, 2}
	newSlice := Map(slice, func(i int) int {
		return slice[i] * 2
	})
	Each(newSlice, func(i int) {
		ast.Equal(slice[i]*2, newSlice[i])
	})

	m := Mapify[int]([][]any{{"a", 1}})
	ast.Equal(1, m["a"])

	ast.Equal("a", Keys(m)[0])

	ast.Equal(1, Values(m)[0])

	ast.Equal(slice[0], *Find(slice, func(i int) bool { return slice[i] == 1 }))
	ast.Nil(Find(slice, func(i int) bool { return slice[i] == 0 }))
}

func BenchmarkCollection(b *testing.B) {
	slice := make([]int, 1000)
	for i := range slice {
		slice[i] = i
	}
	benchmark(b, "Map", func() {
		Map(slice, func(i int) int { return slice[i] + 1 })
	}, func() {
		list := make([]int, len(slice))
		for i := range slice {
			list[i] = slice[i] + 1
		}
	})
	type T struct {
		at time.Time
	}
	benchmark(b, "Map-struct", func() {
		Map(slice, func(_ int) T { return T{at: time.Now()} })
	}, func() {
		list := make([]T, len(slice))
		for i := range slice {
			list[i] = T{at: time.Now()}
		}
	})
}

func benchmark(b *testing.B, name string, fn1 func(), fn2 func()) {
	b.Run(name+"-new", func(b *testing.B) {
		for b.Loop() {
			fn1()
		}
	})
	b.Run(name+"-old", func(b *testing.B) {
		for b.Loop() {
			fn2()
		}
	})
}
