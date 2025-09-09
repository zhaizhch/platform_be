// Package maths 提供数学相关的实用函数
package maths

import "math"

// SafeConvertInt64ToInt32 安全地将int64转换为int32，防止溢出
func SafeConvertInt64ToInt32(value int64) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}
