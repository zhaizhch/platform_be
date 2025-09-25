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
