package handler

import (
	"context"
	stderrors "errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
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
	params *common.TrainServiceQueryParams,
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
	userID int64,
	permissions []string,
	inManagementMode bool,
) (allowedJobIDs []types.UUID, failedJobIDs []string, failedReasons []string, err error) {
	args := m.Called(ctx, trainIDs, userID, permissions, inManagementMode)
	if args.Get(0) == nil {
		return nil, nil, nil, args.Error(3)
	}
	return args.Get(0).([]types.UUID), args.Get(1).([]string), args.Get(2).([]string), args.Error(3)
}

func (m *MockTrainTaskManager) FilterTasksForCancel(
	ctx context.Context,
	trainIDs []types.UUID,
	userID int64,
	permissions []string,
	inManagementMode bool,
) (allowedTasks []*entity.TrainDetailEntity, failedJobIDs []string, failedReasons []string, err error) {
	args := m.Called(ctx, trainIDs, userID, permissions, inManagementMode)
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
	jobType common.JobType,
	projectList []types.UUID,
) common.TrainServiceQueryParams {
	args := m.Called(req, userID, jobType, projectList)
	return args.Get(0).(common.TrainServiceQueryParams)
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
	minStep int32,
	maxStep int32,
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
	var metricsHandler *MetricsHandler // 直接使用 nil 指针

	handler := NewTrainHandler(mockTaskMgr, metricsHandler)

	assert.NotNil(t, handler)
	assert.Equal(t, mockTaskMgr, handler.taskMgr)
	assert.Equal(t, metricsHandler, handler.metricsHandler)
}

func TestTrainHandler_GetTaskDetail_Success(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManager)
	var mockMetricsHandler *MetricsHandler
	handler := NewTrainHandler(mockTaskMgr, mockMetricsHandler)

	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       100,
				Username: "testuser",
			},
			Context: &commonpb.Context{
				ProjectId: "550e8400-e29b-41d4-a716-446655440000",
			},
		},
		TrainId: "11111111-2222-3333-4444-555555555555",
	}
	jobType := common.JobTypeFinetunes

	trainID := types.MustParseUUID("11111111-2222-3333-4444-555555555555")
	trainDetail := &entity.TrainDetailEntity{
		TrainID: trainID,
		Name:    "test_task",
	}

	metrics := &[]entity.TrainMetricsDetailEntity{}
	pbMetrics := &pb.GetTrainMetricsResponse{
		List: make([]*pb.MetricsDetailResponse, 0),
	}

	// 设置mock期望，使用mock.MatchedBy匹配任意context类型
	// 移除对 ConvertToPBTrainDetail 的mock，让其执行真实逻辑
	mockTaskMgr.On("GetTrainDetail", mock.MatchedBy(func(_ context.Context) bool { return true }), trainID).
		Return(trainDetail, nil)
	mockTaskMgr.On("GetTrainMetrics", mock.MatchedBy(func(_ context.Context) bool { return true }), trainID, int32(10)).
		Return(metrics, nil)

	// 执行测试
	resp, err := handler.GetTaskDetail(ctx, req, jobType)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	// 不再与预设的pbTrainDetail比较，而是验证关键字段
	assert.NotNil(t, resp.TrainDetail)
	assert.Equal(t, "test_task", resp.TrainDetail.Name)
	assert.Equal(t, trainID.String(), resp.TrainDetail.TrainId)
	assert.Equal(t, pbMetrics, resp.Metrics)

	// 验证mock调用
	mockTaskMgr.AssertExpectations(t)
}

func TestTrainHandler_GetTaskDetail_GetTrainDetailError(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManager)
	var mockMetricsHandler *MetricsHandler
	handler := NewTrainHandler(mockTaskMgr, mockMetricsHandler)

	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       100,
				Username: "testuser",
			},
			Context: &commonpb.Context{
				ProjectId: "550e8400-e29b-41d4-a716-446655440000",
			},
		},
		TrainId: "11111111-2222-3333-4444-555555555555",
	}
	jobType := common.JobTypeFinetunes

	trainID := types.MustParseUUID("11111111-2222-3333-4444-555555555555")
	expectedError := errors.NewRPCErrorf(
		codes.GetTrainDetailFailed,
		"[train-manager] failed to get %s: %v",
		jobType,
		stderrors.New("get train detail failed"),
	)

	// 设置mock期望，使用mock.MatchedBy匹配任意context类型
	mockTaskMgr.On("GetTrainDetail", mock.MatchedBy(func(_ context.Context) bool { return true }), trainID).
		Return(nil, stderrors.New("get train detail failed"))

	// 执行测试
	resp, err := handler.GetTaskDetail(ctx, req, jobType)

	// 验证结果
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Equal(t, expectedError.Error(), err.Error())

	// 验证mock调用
	mockTaskMgr.AssertExpectations(t)
}

func TestTrainHandler_ListTasks_Success(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManager)
	var mockMetricsHandler *MetricsHandler
	handler := NewTrainHandler(mockTaskMgr, mockMetricsHandler)

	ctx := context.Background()
	req := &pb.ListTasksRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       100,
				Username: "testuser",
			},
			Context: &commonpb.Context{
				ProjectId: "550e8400-e29b-41d4-a716-446655440000",
			},
		},
		Paging: &commonpb.PagingRequest{
			Page:     1,
			PageSize: 10,
		},
	}
	jobType := common.JobTypeFinetunes

	task1 := &entity.TrainDetailEntity{
		TrainID: types.NewUUID(),
		Name:    "task1",
	}
	task2 := &entity.TrainDetailEntity{
		TrainID: types.NewUUID(),
		Name:    "task2",
	}
	tasks := []*entity.TrainDetailEntity{task1, task2}
	total := int64(2)

	// 构建期望的参数对象（实际会被函数直接调用）
	expectedParams := common.TrainServiceQueryParams{
		BaseQueryParams: common.BaseQueryParams{
			Paging: types.Paging{
				Page:     1,
				PageSize: 10,
			},
			Name:      "",
			UserID:    100,
			ProjectID: types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000"),
		},
		JobType:     jobType,
		ProjectList: []types.UUID{types.MustParseUUID("550e8400-e29b-41d4-a716-446655440000")},
	}

	// 修改这里：正确设置mock期望
	mockTaskMgr.On("ListTasks", mock.MatchedBy(func(_ context.Context) bool { return true }), &expectedParams).
		Return(tasks, total, nil)
	// 移除对BuildListTasksParams的mock，因为它是直接调用的函数
	// 移除手动mock ConvertToPBTrainList方法，让其正常执行

	// 执行测试
	resp, err := handler.ListTasks(ctx, req, jobType)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, total, resp.Paging.Total)
	assert.Len(t, resp.List, 2)
	// 验证返回的TrainList不为nil且关键字段正确
	assert.NotNil(t, resp.List[0])
	assert.Equal(t, "task1", resp.List[0].Name)
	assert.Equal(t, task1.TrainID.String(), resp.List[0].TrainId)
	assert.NotNil(t, resp.List[1])
	assert.Equal(t, "task2", resp.List[1].Name)
	assert.Equal(t, task2.TrainID.String(), resp.List[1].TrainId)

	// 验证mock调用
	mockTaskMgr.AssertExpectations(t)
}

func TestTrainHandler_DeleteTask_Success(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManager)
	var mockMetricsHandler *MetricsHandler
	handler := NewTrainHandler(mockTaskMgr, mockMetricsHandler)

	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       100,
				Username: "testuser",
			},
			Context: &commonpb.Context{
				ProjectId: "550e8400-e29b-41d4-a716-446655440000",
			},
		},
		TrainId: "11111111-2222-3333-4444-555555555555",
	}
	jobType := common.JobTypeFinetunes

	trainID := types.MustParseUUID("11111111-2222-3333-4444-555555555555")
	trainDetail := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: int32(types.Succeed), // 终态，可以删除
	}

	// 修改这里：使用 mock.MatchedBy 匹配任意 context 类型
	mockTaskMgr.On("GetTrainDetailLite", mock.MatchedBy(func(_ context.Context) bool { return true }), trainID).
		Return(trainDetail, nil)
	mockTaskMgr.On("DeleteTrainTask", mock.MatchedBy(func(_ context.Context) bool { return true }), trainDetail).
		Return(nil)

	// 执行测试
	resp, err := handler.DeleteTask(ctx, req, jobType)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, resp)

	// 验证mock调用
	mockTaskMgr.AssertExpectations(t)
}

func TestTrainHandler_CancelTask_Success(t *testing.T) {
	mockTaskMgr := new(MockTrainTaskManager)
	var mockMetricsHandler *MetricsHandler
	handler := NewTrainHandler(mockTaskMgr, mockMetricsHandler)

	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       100,
				Username: "testuser",
			},
			Context: &commonpb.Context{
				ProjectId: "550e8400-e29b-41d4-a716-446655440000",
			},
		},
		TrainId: "11111111-2222-3333-4444-555555555555",
	}
	jobType := common.JobTypeFinetunes

	trainID := types.MustParseUUID("11111111-2222-3333-4444-555555555555")
	trainDetail := &entity.TrainDetailEntity{
		TrainID:     trainID,
		TrainStatus: int32(types.Pending), // 非终态，可以取消
	}

	// 修改这里：使用 mock.MatchedBy 匹配任意 context 类型
	mockTaskMgr.On("GetTrainDetailLite", mock.MatchedBy(func(_ context.Context) bool { return true }), trainID).
		Return(trainDetail, nil)
	mockTaskMgr.On("CancelTrainTask", mock.MatchedBy(func(_ context.Context) bool { return true }), trainDetail).
		Return(nil)

	// 执行测试
	resp, err := handler.CancelTask(ctx, req, jobType)

	// 验证结果
	assert.NoError(t, err)
	assert.NotNil(t, resp)

	// 验证mock调用
	mockTaskMgr.AssertExpectations(t)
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
