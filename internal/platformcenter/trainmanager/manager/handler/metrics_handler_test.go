package handler

import (
	"encoding/json"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"github.com/stretchr/testify/assert"
	"gorm.io/datatypes"
)

func TestNewMetricsHandler(t *testing.T) {
	// 创建一个空的处理器，因为我们无法直接mock接口
	handler := NewMetricsHandler(nil, nil)

	assert.NotNil(t, handler)
	assert.Nil(t, handler.taskMgr)
}

func TestMetricsHandler_MetricsDataHandler(t *testing.T) {
	handler := &MetricsHandler{}

	// 创建测试用的UUID
	trainID := types.MustParseUUID("123e4567-e89b-12d3-a456-426614174000")

	// 准备测试数据
	metricDetail := map[string]interface{}{
		"name":  "accuracy",
		"value": 0.95,
		"step":  100,
		"meta":  map[string]interface{}{"type": "test"},
	}

	metricJSON, _ := json.Marshal(metricDetail)
	metrics := &[]entity.TrainMetricsDetailEntity{
		{
			TrainID:       trainID,
			Step:          100,
			MetricsDetail: datatypes.JSON(metricJSON),
		},
	}
	// 手动设置ID，因为BaseModelIntID中的ID字段是int64类型且自增
	(*metrics)[0].BaseModelIntID.ID = 1

	// 测试成功情况
	resp, err := handler.MetricsDataHandler(metrics)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.List, 1)
	assert.Equal(t, int64(1), resp.TotalCount)
	assert.Equal(t, int32(100), resp.CurrentMaxStep)
	assert.Equal(t, int64(1), resp.List[0].Id)
	assert.Equal(t, trainID.String(), resp.List[0].TrainId)
	assert.Equal(t, "accuracy", resp.List[0].Name)
	assert.Equal(t, float32(0.95), resp.List[0].Value)
	assert.Equal(t, int32(100), resp.List[0].Step)
	assert.NotNil(t, resp.List[0].Meta)

	// 测试无效JSON的情况
	invalidMetrics := &[]entity.TrainMetricsDetailEntity{
		{
			TrainID:       trainID,
			Step:          100,
			MetricsDetail: datatypes.JSON("{invalid json}"),
		},
	}
	// 手动设置ID
	(*invalidMetrics)[0].BaseModelIntID.ID = 1

	resp, err = handler.MetricsDataHandler(invalidMetrics)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "failed to unmarshal metric detail")
}

func TestMetricsHandler_getStringFromMap(t *testing.T) {
	handler := &MetricsHandler{}

	// 测试正常情况
	m := map[string]interface{}{
		"key": "value",
	}
	result := handler.getStringFromMap(m, "key")
	assert.Equal(t, "value", result)

	// 测试键不存在的情况
	result = handler.getStringFromMap(m, "nonexistent")
	assert.Equal(t, "", result)

	// 测试值不是字符串的情况
	m2 := map[string]interface{}{
		"key": 123,
	}
	result = handler.getStringFromMap(m2, "key")
	assert.Equal(t, "", result)
}

func TestMetricsHandler_getFloat32FromMap(t *testing.T) {
	handler := &MetricsHandler{}

	// 测试正常情况
	m := map[string]interface{}{
		"key": 1.23,
	}
	result := handler.getFloat32FromMap(m, "key")
	assert.Equal(t, float32(1.23), result)

	// 测试键不存在的情况
	result = handler.getFloat32FromMap(m, "nonexistent")
	assert.Equal(t, float32(0), result)

	// 测试值不是float64的情况
	m2 := map[string]interface{}{
		"key": "string",
	}
	result = handler.getFloat32FromMap(m2, "key")
	assert.Equal(t, float32(0), result)
}

func TestMetricsHandler_getStructFromMap(t *testing.T) {
	handler := &MetricsHandler{}

	// 测试正常情况
	m := map[string]interface{}{
		"key": map[string]interface{}{
			"subkey": "value",
		},
	}
	result := handler.getStructFromMap(m, "key")
	assert.NotNil(t, result)
	// 由于我们无法直接访问struct pb.Struct的字段，我们只检查它不为nil

	// 测试键不存在的情况
	result = handler.getStructFromMap(m, "nonexistent")
	assert.Nil(t, result)

	// 测试值不是map[string]interface{}的情况
	m2 := map[string]interface{}{
		"key": "string",
	}
	result = handler.getStructFromMap(m2, "key")
	assert.Nil(t, result)
}
