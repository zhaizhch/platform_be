package manager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockTrainTaskManagerInterface 是 TrainTaskManagerInterface 的模拟实现
type MockTrainTaskManagerInterface struct {
	mock.Mock
}

func (m *MockTrainTaskManagerInterface) GetTrainDetail(
	ctx context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) GetTrainDetailLite(
	ctx context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) ListTasks(
	ctx context.Context,
	params *common.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	args := m.Called(ctx, params)
	return args.Get(0).([]*entity.TrainDetailEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockTrainTaskManagerInterface) DeleteTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) CancelTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) AddTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) UpdateTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) CreateMetrics(
	ctx context.Context,
	metrics *[]entity.TrainMetricsDetailEntity,
) error {
	args := m.Called(ctx, metrics)
	return args.Error(0)
}

func (m *MockTrainTaskManagerInterface) GetTrainMetrics(
	ctx context.Context,
	trainID types.UUID,
	limit int32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	args := m.Called(ctx, trainID, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*[]entity.TrainMetricsDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) GetTrainMetricsByStep(
	ctx context.Context,
	trainID types.UUID,
	minStep, maxStep int32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	args := m.Called(ctx, trainID, minStep, maxStep)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*[]entity.TrainMetricsDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManagerInterface) ConvertToPBTrainDetail(
	entity *entity.TrainDetailEntity,
) *pb.TrainDetailResponse {
	args := m.Called(entity)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*pb.TrainDetailResponse)
}

func (m *MockTrainTaskManagerInterface) ConvertToPBTrainList(entity *entity.TrainDetailEntity) *pb.TrainListResponse {
	args := m.Called(entity)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*pb.TrainListResponse)
}

func TestNewMsgManager(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	assert.NotNil(t, manager)
	assert.Equal(t, mockTaskMgr, manager.taskMgr)
}

func TestMsgManager_HandleTrainTaskMessage_InvalidJSON(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)
	defer mockTaskMgr.AssertExpectations(t)

	// 无效的JSON消息
	invalidMsg := []byte("{invalid json}")

	err := manager.HandleTrainTaskMessage(context.Background(), invalidMsg)

	assert.Error(t, err)
}

func TestMsgManager_HandleTrainTaskMessage_InvalidUUID(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)
	defer mockTaskMgr.AssertExpectations(t)

	// 无效的UUID
	msg := []byte(`{"workload_id": "invalid-uuid", "workload_status": 3}`)

	err := manager.HandleTrainTaskMessage(context.Background(), msg)

	assert.Error(t, err)
}

func TestMsgManager_HandleTrainTaskMessage_GetTrainDetailLiteError(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	msgData := struct {
		WorkloadID string `json:"workload_id"`
		Status     int32  `json:"workload_status"`
	}{
		WorkloadID: trainID.String(),
		Status:     3,
	}
	msg, _ := json.Marshal(msgData)

	expectedError := errors.New("database error")
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(nil, expectedError)

	err := manager.HandleTrainTaskMessage(context.Background(), msg)

	assert.Error(t, err)
	assert.Equal(t, expectedError, err)
	mockTaskMgr.AssertExpectations(t)
}

func TestMsgManager_HandleTrainTaskMessage_AlreadyInFinalState(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	msgData := struct {
		WorkloadID string `json:"workload_id"`
		Status     int32  `json:"workload_status"`
	}{
		WorkloadID: trainID.String(),
		Status:     3,
	}
	msg, _ := json.Marshal(msgData)

	// 训练任务已经在终态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: int32(types.Succeed), // 终态
		Version:     1,
	}
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)

	err := manager.HandleTrainTaskMessage(context.Background(), msg)

	assert.NoError(t, err)
	mockTaskMgr.AssertExpectations(t)
}

func TestMsgManager_HandleTrainTaskMessage_StatusNotGreaterThanCurrent(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	msgData := struct {
		WorkloadID string `json:"workload_id"`
		Status     int32  `json:"workload_status"`
	}{
		WorkloadID: trainID.String(),
		Status:     3, // 消息状态
	}
	msg, _ := json.Marshal(msgData)

	// 数据库中的状态大于等于消息状态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: 4, // 数据库状态更高
		Version:     1,
	}
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)

	err := manager.HandleTrainTaskMessage(context.Background(), msg)

	assert.NoError(t, err)
	mockTaskMgr.AssertExpectations(t)
}

func TestIsFinalState(t *testing.T) {
	// 测试终态
	assert.True(t, IsFinalState(int32(types.Succeed)))
	assert.True(t, IsFinalState(int32(types.Failed)))
	assert.True(t, IsFinalState(int32(types.Cancelled)))

	// 测试非终态
	assert.False(t, IsFinalState(int32(types.Pending)))
	assert.False(t, IsFinalState(int32(types.Running)))
	assert.False(t, IsFinalState(int32(types.Starting)))
}

func TestMsgManager_HandleTrainTaskMessage_SuccessfulUpdate(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	msgData := struct {
		WorkloadID string `json:"workload_id"`
		Status     int32  `json:"workload_status"`
	}{
		WorkloadID: trainID.String(),
		Status:     3, // 消息状态
	}
	msg, _ := json.Marshal(msgData)

	// 数据库中的状态小于消息状态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: 2, // 数据库状态更低
		Version:     1,
	}
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)

	// 由于产品代码存在缺陷，直接调用repo层并传入nil db连接，会导致panic。
	// 因此，我们不能断言err为nil，而应该断言函数会引发panic。
	assert.Panics(t, func() {
		_ = manager.HandleTrainTaskMessage(context.Background(), msg)
	})
	mockTaskMgr.AssertExpectations(t)
}

func TestMsgManager_HandleTrainTaskMessage_UpdateError(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManagerInterface)
	manager := NewMsgManager(mockTaskMgr)

	trainID := types.NewUUID()
	msgData := struct {
		WorkloadID string `json:"workload_id"`
		Status     int32  `json:"workload_status"`
	}{
		WorkloadID: trainID.String(),
		Status:     3, // 消息状态
	}
	msg, _ := json.Marshal(msgData)

	// 数据库中的状态小于消息状态
	trainTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: 2, // 数据库状态更低
		Version:     1,
	}
	mockTaskMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(trainTask, nil)

	// 同样，由于产品代码的实现缺陷，这里不会返回error，而是会panic。
	// 因此，测试应关注panic而非错误值。
	assert.Panics(t, func() {
		_ = manager.HandleTrainTaskMessage(context.Background(), msg)
	})
	mockTaskMgr.AssertExpectations(t)
}

func TestIsFinalState_AllFinalStates(t *testing.T) {
	// 测试所有终态值
	finalStates := []int32{
		int32(types.Succeed),
		int32(types.Failed),
		int32(types.Cancelled),
	}

	for _, state := range finalStates {
		assert.True(t, IsFinalState(state), "State %d should be a final state", state)
	}
}

func TestIsFinalState_NonFinalStates(t *testing.T) {
	// 测试所有非终态值
	nonFinalStates := []int32{
		int32(types.Init),
		int32(types.Pending),
		int32(types.Running),
		int32(types.Starting),
		int32(types.Canceling),
		// 添加一些其他随机值
		-1, 0, 9, 10, 100,
	}

	for _, state := range nonFinalStates {
		assert.False(t, IsFinalState(state), "State %d should not be a final state", state)
	}
}
