package util

import "math"

// SafeInt64ToInt32 安全地将int64转换为int32，防止溢出
func SafeInt64ToInt32(value int64) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}

// SafeIntToUint32 安全地将int转换为uint32，避免溢出
func SafeIntToUint32(i int) uint32 {
	if i < 0 {
		return 0
	}
	if i > int(^uint32(0)) {
		return ^uint32(0) // 返回uint32的最大值
	}
	return uint32(i)
}

// SafeInt64ToUint32 安全地将int64转换为uint32，避免溢出
func SafeInt64ToUint32(i int64) uint32 {
	if i < 0 {
		return 0
	}
	if i > int64(^uint32(0)) {
		return ^uint32(0) // 返回uint32的最大值
	}
	return uint32(i)
}

// SafeIntToInt32 安全地将int转换为int32，避免溢出
func SafeIntToInt32(i int) int32 {
	if i < int(^int32(0)>>1) {
		return ^int32(0) >> 1 // 返回int32的最小值
	}
	if i > int(int32(^uint32(0)>>1)) {
		return int32(^uint32(0) >> 1) // 返回int32的最大值
	}
	return int32(i)
}
