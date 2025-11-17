//go:build test

package util

// StringPtr 返回字符串指针的辅助函数
// 用于测试中创建可选字符串字段值
func StringPtr(s string) *string {
	return &s
}

// Int64Ptr 返回int64指针的辅助函数
// 用于测试中创建可选int64字段值
func Int64Ptr(i int64) *int64 {
	return &i
}
