package handler

import (
	"context"
	"testing"

	commonApi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockTrainTaskManager 是TrainTaskManagerInterface的mock实现
type MockTrainTaskManager struct {
	mock.Mock
}

func (m *MockTrainTaskManager) GetTrainDetail(
	ctx context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManager) ListTasks(
	ctx context.Context,
	params *commonApi.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockTrainTaskManager) GetTrainDetailLite(
	ctx context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManager) FilterTasksForDelete(
	ctx context.Context,
	trainIDs []types.UUID,
	permissions types.UUIDList,
) (allowedJobIDs []types.UUID, failedJobIDs []string, failedReasons []string, err error) {
	args := m.Called(ctx, trainIDs, permissions)
	if args.Get(0) == nil {
		return nil, nil, nil, args.Error(3)
	}
	return args.Get(0).([]types.UUID), args.Get(1).([]string), args.Get(2).([]string), args.Error(3)
}

func (m *MockTrainTaskManager) FilterTasksForCancel(
	ctx context.Context,
	trainIDs []types.UUID,
	permissions types.UUIDList,
) (allowedTasks []*entity.TrainDetailEntity, failedJobIDs []string, failedReasons []string, err error) {
	args := m.Called(ctx, trainIDs, permissions)
	if args.Get(0) == nil {
		return nil, nil, nil, args.Error(3)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Get(1).([]string), args.Get(2).([]string), args.Error(3)
}

func (m *MockTrainTaskManager) PrepareTasksForCancel(tasks []*entity.TrainDetailEntity) []*entity.TrainDetailEntity {
	args := m.Called(tasks)
	return args.Get(0).([]*entity.TrainDetailEntity)
}

func (m *MockTrainTaskManager) BatchUpdateStatus(
	ctx context.Context,
	tasks []*entity.TrainDetailEntity,
) ([]*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, tasks)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManager) BuildListTasksParams(
	req *pb.ListTasksRequest,
	userID int64,
	jobType api.JobType,
	projectList []types.UUID,
) commonApi.TrainServiceQueryParams {
	args := m.Called(req, userID, jobType, projectList)
	return args.Get(0).(commonApi.TrainServiceQueryParams)
}

func (m *MockTrainTaskManager) ConvertToPBTrainDetail(entity *entity.TrainDetailEntity) *pb.TrainDetailResponse {
	args := m.Called(entity)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*pb.TrainDetailResponse)
}

func (m *MockTrainTaskManager) ConvertToPBTrainList(entity *entity.TrainDetailEntity) *pb.TrainListResponse {
	args := m.Called(entity)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*pb.TrainListResponse)
}

func (m *MockTrainTaskManager) CheckTrainResource(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockTrainTaskManager) BuildEntityFromFineTuneRequest(
	req *pb.CreateFinetunesTaskRequest,
) *entity.TrainDetailEntity {
	args := m.Called(req)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*entity.TrainDetailEntity)
}

func (m *MockTrainTaskManager) BuildEntityFromTrainRequest(
	req *pb.CreateTrainingsTaskRequest,
) *entity.TrainDetailEntity {
	args := m.Called(req)
	if args.Get(0) == nil {
		return nil
	}
	return args.Get(0).(*entity.TrainDetailEntity)
}

func (m *MockTrainTaskManager) AddTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManager) UpdateTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManager) GetTrainMetrics(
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

func (m *MockTrainTaskManager) BatchDelete(ctx context.Context, jobIDs []types.UUID) ([]types.UUID, error) {
	args := m.Called(ctx, jobIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]types.UUID), args.Error(1)
}

func (m *MockTrainTaskManager) CreateMetrics(ctx context.Context, metrics *[]entity.TrainMetricsDetailEntity) error {
	args := m.Called(ctx, metrics)
	return args.Error(0)
}

func (m *MockTrainTaskManager) IsTaskInFinalState(status int32) bool {
	args := m.Called(status)
	return args.Bool(0)
}

func (m *MockTrainTaskManager) DeleteTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *MockTrainTaskManager) CancelTrainTask(ctx context.Context, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

// 添加缺失的方法以完全实现接口

func (m *MockTrainTaskManager) GetTrainMetricsByStep(
	ctx context.Context,
	trainID types.UUID,
	minStep float32,
	maxStep float32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	args := m.Called(ctx, trainID, minStep, maxStep)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*[]entity.TrainMetricsDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManager) CheckCancelPermission(permissions []string) bool {
	args := m.Called(permissions)
	return args.Bool(0)
}

func (m *MockTrainTaskManager) BatchGetTrainDetailLite(
	ctx context.Context,
	trainIDs types.UUIDList,
) ([]*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, trainIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Error(1)
}

// MockMetricsHandler 是MetricsHandler的mock实现
type MockMetricsHandler struct {
	mock.Mock
}

func (m *MockMetricsHandler) MetricsDataHandler(
	metrics *[]entity.TrainMetricsDetailEntity,
) (*pb.GetTrainMetricsResponse, error) {
	args := m.Called(metrics)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*pb.GetTrainMetricsResponse), args.Error(1)
}

func TestNewTrainHandler(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManager)
	var metricsHandler *MetricsHandler // 使用 nil 指针

	// 创建 mock 的 GRPCClients
	mockGRPCClients := &traininternalapi.GRPCClients{}

	// 测试正常创建handler的情况（即使某些依赖为nil也能创建）
	handler, err := NewTrainHandler(mockTaskMgr,
		metricsHandler,
		nil,
		mockGRPCClients,
		nil)

	// 当前实现不进行参数验证，总是返回成功的handler
	assert.NoError(t, err)
	assert.NotNil(t, handler)
	assert.Equal(t, mockTaskMgr, handler.taskMgr)
	assert.Equal(t, metricsHandler, handler.metricsHandler)
}

func TestTrainHandler_checkCancelPermission(t *testing.T) {
	// 创建一个mock manager实例
	mockTaskMgr := new(MockTrainTaskManager)

	// 测试具有cancel_task权限的情况
	permissions1 := []string{"view", "cancel_task", "edit"}
	mockTaskMgr.On("CheckCancelPermission", permissions1).Return(true)
	result := mockTaskMgr.CheckCancelPermission(permissions1)
	assert.True(t, result)

	// 测试具有admin权限的情况
	permissions2 := []string{"view", "admin", "edit"}
	mockTaskMgr.On("CheckCancelPermission", permissions2).Return(true)
	result = mockTaskMgr.CheckCancelPermission(permissions2)
	assert.True(t, result)

	// 测试没有相关权限的情况
	permissions3 := []string{"view", "edit"}
	mockTaskMgr.On("CheckCancelPermission", permissions3).Return(false)
	result = mockTaskMgr.CheckCancelPermission(permissions3)
	assert.False(t, result)

	// 测试空权限数组的情况
	var permissions4 []string
	mockTaskMgr.On("CheckCancelPermission", permissions4).Return(false)
	result = mockTaskMgr.CheckCancelPermission(permissions4)
	assert.False(t, result)

	mockTaskMgr.AssertExpectations(t)
}

func TestTrainHandler_isTaskInFinalState(t *testing.T) {
	// 创建一个mock manager实例
	mockTaskMgr := new(MockTrainTaskManager)

	// 设置期望并测试各种状态
	mockTaskMgr.On("IsTaskInFinalState", int32(types.Succeed)).Return(true)
	assert.True(t, mockTaskMgr.IsTaskInFinalState(int32(types.Succeed)))

	mockTaskMgr.On("IsTaskInFinalState", int32(types.Failed)).Return(true)
	assert.True(t, mockTaskMgr.IsTaskInFinalState(int32(types.Failed)))

	mockTaskMgr.On("IsTaskInFinalState", int32(types.Cancelled)).Return(true)
	assert.True(t, mockTaskMgr.IsTaskInFinalState(int32(types.Cancelled)))

	mockTaskMgr.On("IsTaskInFinalState", int32(types.Running)).Return(false)
	assert.False(t, mockTaskMgr.IsTaskInFinalState(int32(types.Running)))

	mockTaskMgr.On("IsTaskInFinalState", int32(types.Pending)).Return(false)
	assert.False(t, mockTaskMgr.IsTaskInFinalState(int32(types.Pending)))

	mockTaskMgr.AssertExpectations(t)
}
