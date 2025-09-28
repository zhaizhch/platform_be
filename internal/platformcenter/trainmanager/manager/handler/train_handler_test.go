package handler

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
)

func TestNewTrainHandler(t *testing.T) {
	// 创建一个空的处理器，因为我们无法直接mock接口
	handler := NewTrainHandler(nil, nil)

	assert.NotNil(t, handler)
	assert.Nil(t, handler.taskMgr)
	assert.Nil(t, handler.metricsHandler)
}

func TestTrainHandler_checkCancelPermission(t *testing.T) {
	handler := &TrainHandler{}

	// 测试具有cancel_task权限的情况
	permissions1 := []string{"view", "cancel_task", "edit"}
	result := handler.checkCancelPermission(permissions1)
	assert.True(t, result)

	// 测试具有admin权限的情况
	permissions2 := []string{"view", "admin", "edit"}
	result = handler.checkCancelPermission(permissions2)
	assert.True(t, result)

	// 测试没有相关权限的情况
	permissions3 := []string{"view", "edit"}
	result = handler.checkCancelPermission(permissions3)
	assert.False(t, result)

	// 测试空权限数组的情况
	var permissions4 []string
	result = handler.checkCancelPermission(permissions4)
	assert.False(t, result)
}

func TestTrainHandler_isTaskInFinalState(t *testing.T) {
	handler := &TrainHandler{}

	// 测试成功状态
	result := handler.isTaskInFinalState(int32(types.Succeed))
	assert.True(t, result)

	// 测试失败状态
	result = handler.isTaskInFinalState(int32(types.Failed))
	assert.True(t, result)

	// 测试取消状态
	result = handler.isTaskInFinalState(int32(types.Cancelled))
	assert.True(t, result)

	// 测试运行状态（非终态）
	result = handler.isTaskInFinalState(int32(types.Running))
	assert.False(t, result)

	// 测试待处理状态（非终态）
	result = handler.isTaskInFinalState(int32(types.Pending))
	assert.False(t, result)
}

func TestConvertToJSON(t *testing.T) {
	// 测试nil值
	result, err := convertToJSON(nil)
	assert.NoError(t, err)
	assert.Nil(t, result)

	// 测试简单结构体
	testStruct := struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}{
		Name: "test",
		Age:  25,
	}

	result, err = convertToJSON(testStruct)
	assert.NoError(t, err)
	assert.NotNil(t, result)

	// 测试无法序列化的结构体
	testChan := make(chan int)
	result, err = convertToJSON(testChan)
	assert.Error(t, err)
	assert.Nil(t, result)
}
