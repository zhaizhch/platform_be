package api

// subtractMap 泛型函数：对两个map执行逐元素减法
func subtractMap[K comparable, V any](minuend, subtrahend map[K]V, subFunc func(V, V) V) map[K]V {
	res := make(map[K]V, len(minuend))
	for key, val1 := range minuend {
		if val2, exists := subtrahend[key]; exists {
			res[key] = subFunc(val1, val2) // 存在则执行减法
		} else {
			res[key] = val1 // 不存在则直接复制
		}
	}
	return res
}
