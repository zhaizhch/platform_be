package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// 测试SQL NULL到JSON null的转换 - 这是修复nilnil lint警告的核心测试
func TestValue_ReturnsJSONNull(t *testing.T) {
	// 测试所有具有Value方法的结构体都返回JSON null而不是SQL NULL
	t.Run("ModelInfo零值", func(t *testing.T) {
		var m ModelInfo
		value, err := m.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("ServingScaleInfo零值", func(t *testing.T) {
		var s ServingScaleInfo
		value, err := s.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("ServingResourceDemand零值", func(t *testing.T) {
		var s ServingResourceDemand
		value, err := s.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("ServingConfig零值", func(t *testing.T) {
		var s ServingConfig
		value, err := s.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("RuntimeParams空映射", func(t *testing.T) {
		var r RuntimeParams = RuntimeParams{}
		value, err := r.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte("null"), value, "空映射应该返回JSON null字符串")
	})

	t.Run("PerformanceMetrics零值", func(t *testing.T) {
		var p PerformanceMetrics
		value, err := p.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("InternalEndpoints零值", func(t *testing.T) {
		var i InternalEndpoints
		value, err := i.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})
}

// 测试非零值返回有效JSON
func TestValue_ReturnsValidJSON(t *testing.T) {
	t.Run("ModelInfo非零值", func(t *testing.T) {
		m := ModelInfo{
			ID:       types.NewUUID(),
			Revision: types.NewUUID(),
			Type:     "test",
		}
		value, err := m.Value()
		require.NoError(t, err)
		assert.NotEqual(t, []byte(JSONNull), value, "非零值不应该返回null")
		jsonBytes, ok := value.([]byte)
		assert.True(t, ok, "值应该是[]byte类型")
		assert.Greater(t, len(jsonBytes), 0, "JSON字节数组不应该为空")
	})

	t.Run("RuntimeParams非空映射", func(t *testing.T) {
		r := RuntimeParams{"test": "value"}
		value, err := r.Value()
		require.NoError(t, err)
		assert.NotEqual(t, []byte(JSONNull), value, "非空映射不应该返回null")
	})
}
