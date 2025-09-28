package service

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/handler"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
)

// MockTrainTaskManager 是 TrainTaskManagerInterface 的模拟实现
type MockTrainTaskManager struct {
	mock.Mock
}

func (m *MockTrainTaskManager) GetTrainDetail(
	_ context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(mock.Anything, trainID) // 使用mock.Anything匹配任何context
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManager) GetTrainDetailLite(
	_ context.Context,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(mock.Anything, trainID) // 使用mock.Anything匹配任何context
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManager) ListTasks(
	_ context.Context,
	params *common.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	args := m.Called(mock.Anything, params)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockTrainTaskManager) DeleteTrainTask(
	_ context.Context,
	task *entity.TrainDetailEntity,
) error {
	args := m.Called(mock.Anything, task)
	return args.Error(0)
}

func (m *MockTrainTaskManager) CancelTrainTask(
	_ context.Context,
	task *entity.TrainDetailEntity,
) error {
	args := m.Called(mock.Anything, task)
	return args.Error(0)
}

func (m *MockTrainTaskManager) AddTrainTask(
	_ context.Context,
	task *entity.TrainDetailEntity,
) error {
	args := m.Called(mock.Anything, task)
	return args.Error(0)
}

func (m *MockTrainTaskManager) UpdateTrainTask(
	_ context.Context,
	task *entity.TrainDetailEntity,
) error {
	args := m.Called(mock.Anything, task)
	return args.Error(0)
}

func (m *MockTrainTaskManager) CreateMetrics(
	_ context.Context,
	metrics *[]entity.TrainMetricsDetailEntity,
) error {
	args := m.Called(mock.Anything, metrics)
	return args.Error(0)
}

func (m *MockTrainTaskManager) GetTrainMetrics(
	_ context.Context,
	trainID types.UUID,
	limit int32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	args := m.Called(mock.Anything, trainID, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*[]entity.TrainMetricsDetailEntity), args.Error(1)
}

func (m *MockTrainTaskManager) GetTrainMetricsByStep(
	_ context.Context,
	trainID types.UUID,
	minStep, maxStep int32,
) (*[]entity.TrainMetricsDetailEntity, error) {
	args := m.Called(mock.Anything, trainID, minStep, maxStep)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*[]entity.TrainMetricsDetailEntity), args.Error(1)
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

type TrainServiceSuite struct {
	suite.Suite
	service *TrainService
	mockMgr *MockTrainTaskManager
}

func TestTrainService(t *testing.T) {
	suite.Run(t, new(TrainServiceSuite))
}

func (suite *TrainServiceSuite) SetupTest() {
	suite.mockMgr = new(MockTrainTaskManager)
	metricsHandler := handler.NewMetricsHandler(suite.mockMgr)
	checkHandler := handler.NewCheckHandler(suite.mockMgr)
	suite.service = &TrainService{
		taskMgr:                    suite.mockMgr,
		trainHandler:               handler.NewTrainHandler(suite.mockMgr, metricsHandler),
		metricsHandler:             metricsHandler,
		checkHandler:               checkHandler,
		trainPlatformServiceHelper: newTrainPlatformServiceHelper("TrainService"),
	}
}

func (suite *TrainServiceSuite) TestGetFineTuneTask_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:   trainID,
		Name:      "test_task",
		UserID:    1,
		ProjectID: projectID,
	}

	// 准备模拟返回的PB响应
	pbDetail := &pb.TrainDetailResponse{
		TrainId:   trainID.String(),
		Name:      "test_task",
		UserId:    1,
		ProjectId: projectID.String(),
	}

	// 准备模拟返回的指标数据
	metricEntity := &entity.TrainMetricsDetailEntity{
		TrainID: trainID,
		Step:    100,
		MetricsDetail: []byte(`{
			"name": "loss",
			"value": 0.95,
			"step": 100,
			"meta": null,
			"timestamp": "1632123456"
		}`),
	}

	metricsList := &[]entity.TrainMetricsDetailEntity{*metricEntity}

	// 设置模拟期望，使用mock.Anything匹配任何context
	suite.mockMgr.On("GetTrainDetail", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("ConvertToPBTrainDetail", result).Return(pbDetail)
	suite.mockMgr.On("GetTrainMetrics", mock.Anything, trainID, int32(10)).Return(metricsList, nil)

	// 执行测试
	resp, err := suite.service.GetFineTuneTask(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)
	suite.Equal(trainID.String(), resp.TrainId)
	suite.Equal(pbDetail, resp.TrainDetail)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestGetFineTuneTask_InvalidHeader() {
	// 准备测试数据
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header:  nil, // 无效的header
		TrainId: types.NewUUID().String(),
	}

	// 执行测试
	resp, err := suite.service.GetFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	// 注意：这里不直接检查错误码，因为实际的错误会在types.ValidateHeader中处理
}

func (suite *TrainServiceSuite) TestGetFineTuneTask_TaskNotFound() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 设置模拟期望，使用mock.Anything匹配任何context
	suite.mockMgr.On("GetTrainDetail", mock.Anything, trainID).
		Return((*entity.TrainDetailEntity)(nil), errors.NewRPCError(codes.UnknownInternalError, "task not found"))

	// 执行测试
	resp, err := suite.service.GetFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.GetTrainDetailFailed.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestDeleteFineTuneTask_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1,
		ProjectID:   projectID,
		TrainStatus: int32(types.Succeed),
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("DeleteTrainTask", mock.Anything, result).Return(nil)

	// 执行测试
	resp, err := suite.service.DeleteFineTuneTask(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestDeleteFineTuneTask_InvalidHeader() {
	// 准备测试数据
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header:  nil, // 无效的header
		TrainId: types.NewUUID().String(),
	}

	// 执行测试
	resp, err := suite.service.DeleteFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	// 注意：这里不直接检查错误码，因为实际的错误会在types.ValidateHeader中处理
}

func (suite *TrainServiceSuite) TestDeleteFineTuneTask_TaskNotFound() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).
		Return((*entity.TrainDetailEntity)(nil), errors.NewRPCError(codes.UnknownInternalError, "task not found"))

	// 执行测试
	resp, err := suite.service.DeleteFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.GetTrainDetailFailed.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestDeleteFineTuneTask_NotInFinalState() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体（处于非终态）
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1,
		ProjectID:   projectID,
		TrainStatus: int32(types.Running), // 非终态
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)

	// 执行测试
	resp, err := suite.service.DeleteFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.TrainTaskNotDeletable.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestDeleteFineTuneTask_DeleteFailed() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1,
		ProjectID:   projectID,
		TrainStatus: int32(types.Succeed),
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("DeleteTrainTask", mock.Anything, result).
		Return(errors.NewRPCError(codes.UnknownInternalError, "delete failed"))

	// 执行测试
	resp, err := suite.service.DeleteFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.TrainTaskNotDeletable.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

// 测试ServiceName方法
func (suite *TrainServiceSuite) TestServiceName() {
	name := suite.service.ServiceName()
	suite.Equal("TrainService", name)
}

// 测试CollectMetrics方法
func (suite *TrainServiceSuite) TestCollectMetrics() {
	metrics := suite.service.CollectMetrics()
	suite.NotNil(metrics)
	suite.Empty(metrics)
}

func (suite *TrainServiceSuite) TestCancelFineTuneTask_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1, // 与请求中的用户ID匹配
		ProjectID:   projectID,
		TrainStatus: int32(types.Pending), // 非终态
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("CancelTrainTask", mock.Anything, result).Return(nil)

	// 执行测试
	resp, err := suite.service.CancelFineTuneTask(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestCancelFineTuneTask_InvalidHeader() {
	// 准备测试数据
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header:  nil, // 无效的header
		TrainId: types.NewUUID().String(),
	}

	// 执行测试
	resp, err := suite.service.CancelFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	// 注意：这里不直接检查错误码，因为实际的错误会在types.ValidateHeader中处理
}

func (suite *TrainServiceSuite) TestCancelFineTuneTask_TaskNotFound() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).
		Return((*entity.TrainDetailEntity)(nil), errors.NewRPCError(codes.InvalidArguments, "task not found"))

	// 执行测试
	resp, err := suite.service.CancelFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.GetTrainDetailFailed.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestCancelFineTuneTask_InFinalState() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体（处于终态）
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1,
		ProjectID:   projectID,
		TrainStatus: int32(types.Succeed), // 终态
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)

	// 执行测试
	resp, err := suite.service.CancelFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.TrainTaskNotCancellable.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestCancelFineTuneTask_CancelFailed() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1,
		ProjectID:   projectID,
		TrainStatus: int32(types.Pending),
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("CancelTrainTask", mock.Anything, result).
		Return(errors.NewRPCError(codes.TrainTaskNotCancellable, "cancel failed"))

	// 执行测试
	resp, err := suite.service.CancelFineTuneTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.TrainTaskNotCancellable.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestCancelTrainTask_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1, // 与请求中的用户ID匹配
		ProjectID:   projectID,
		TrainStatus: int32(types.Pending), // 非终态
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("CancelTrainTask", mock.Anything, result).Return(nil)

	// 执行测试
	resp, err := suite.service.CancelTrainTask(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestCreateMetrics_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()

	req := &pb.CreateMetricsRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		Metrics: []*pb.MetricData{
			{
				TrainId:   trainID.String(),
				Name:      "loss",
				Value:     float32(0.95),
				Step:      100,
				Timestamp: "1632123456",
			},
		},
	}

	// 设置模拟期望，使用mock.Anything匹配任何参数
	suite.mockMgr.On("CreateMetrics", mock.Anything, mock.Anything).Return(nil)

	// 执行测试
	resp, err := suite.service.CreateMetrics(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestCreateMetrics_InvalidHeader() {
	// 准备测试数据
	ctx := context.Background()
	req := &pb.CreateMetricsRequest{
		Header: nil, // 无效的header
	}

	// 执行测试
	resp, err := suite.service.CreateMetrics(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	// 注意：这里不直接检查错误码，因为实际的错误会在types.ValidateHeader中处理
}

func (suite *TrainServiceSuite) TestCreateMetrics_CreateFailed() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()

	req := &pb.CreateMetricsRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		Metrics: []*pb.MetricData{
			{
				TrainId:   trainID.String(),
				Name:      "accuracy",
				Value:     float32(0.92),
				Step:      200,
				Timestamp: "1632123789",
			},
		},
	}

	// 准备模拟返回的实体列表
	// 设置模拟期望，使用mock.Anything匹配任何参数
	suite.mockMgr.On("CreateMetrics", mock.Anything, mock.Anything).
		Return(errors.NewRPCError(codes.CreateMetricsFailed, "create metrics failed"))

	// 执行测试
	resp, err := suite.service.CreateMetrics(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.CreateMetricsFailed.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

// 新增测试用例

func (suite *TrainServiceSuite) TestListFineTuneTasks_Success() {
	// 准备测试数据
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.ListTasksRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		Name:      "test_task",
		JobStatus: []string{"running"},
		Paging: &commonpb.PagingRequest{
			Page:     1,
			PageSize: 10,
		},
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:   types.NewUUID(),
		Name:      "test_task",
		UserID:    1,
		ProjectID: projectID,
	}

	results := []*entity.TrainDetailEntity{result}
	var total int64 = 1

	// 准备模拟返回的PB响应
	pbList := &pb.TrainListResponse{
		TrainId:   result.TrainID.String(),
		Name:      "test_task",
		UserId:    1,
		ProjectId: projectID.String(),
	}

	// 设置模拟期望
	suite.mockMgr.On("ListTasks", mock.Anything, mock.AnythingOfType("*common.TrainServiceQueryParams")).
		Return(results, total, nil)
	suite.mockMgr.On("ConvertToPBTrainList", result).Return(pbList)

	// 执行测试
	resp, err := suite.service.ListFineTuneTasks(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)
	suite.Equal(total, resp.Paging.Total)
	suite.Len(resp.List, 1)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestListTrainTasks_Success() {
	// 准备测试数据
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.ListTasksRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		Name:      "test_task",
		JobStatus: []string{"running"},
		Paging: &commonpb.PagingRequest{
			Page:     1,
			PageSize: 10,
		},
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:   types.NewUUID(),
		Name:      "test_task",
		UserID:    1,
		ProjectID: projectID,
	}

	results := []*entity.TrainDetailEntity{result}
	var total int64 = 1

	// 准备模拟返回的PB响应
	pbList := &pb.TrainListResponse{
		TrainId:   result.TrainID.String(),
		Name:      "test_task",
		UserId:    1,
		ProjectId: projectID.String(),
	}

	// 设置模拟期望
	suite.mockMgr.On("ListTasks", mock.Anything, mock.AnythingOfType("*common.TrainServiceQueryParams")).
		Return(results, total, nil)
	suite.mockMgr.On("ConvertToPBTrainList", result).Return(pbList)

	// 执行测试
	resp, err := suite.service.ListTrainTasks(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)
	suite.Equal(total, resp.Paging.Total)
	suite.Len(resp.List, 1)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestDeleteTrainTask_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:     trainID,
		Name:        "test_task",
		UserID:      1,
		ProjectID:   projectID,
		TrainStatus: int32(types.Succeed),
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("DeleteTrainTask", mock.Anything, result).Return(nil)

	// 执行测试
	resp, err := suite.service.DeleteTrainTask(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestDeleteTrainTask_TaskNotFound() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 设置模拟期望
	suite.mockMgr.On("GetTrainDetailLite", mock.Anything, trainID).
		Return((*entity.TrainDetailEntity)(nil), errors.NewRPCError(codes.UnknownInternalError, "task not found"))

	// 执行测试
	resp, err := suite.service.DeleteTrainTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.GetTrainDetailFailed.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestGetTrainTask_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 准备模拟返回的实体
	result := &entity.TrainDetailEntity{
		TrainID:   trainID,
		Name:      "test_task",
		UserID:    1,
		ProjectID: projectID,
	}

	// 准备模拟返回的PB响应
	pbDetail := &pb.TrainDetailResponse{
		TrainId:   trainID.String(),
		Name:      "test_task",
		UserId:    1,
		ProjectId: projectID.String(),
	}

	// 准备模拟返回的指标数据
	metricEntity := &entity.TrainMetricsDetailEntity{
		TrainID: trainID,
		Step:    100,
		MetricsDetail: []byte(`{
			"name": "loss",
			"value": 0.95,
			"step": 100,
			"meta": null,
			"timestamp": "1632123456"
		}`),
	}

	metricsList := &[]entity.TrainMetricsDetailEntity{*metricEntity}

	// 设置模拟期望，使用mock.Anything匹配任何context
	suite.mockMgr.On("GetTrainDetail", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("ConvertToPBTrainDetail", result).Return(pbDetail)
	suite.mockMgr.On("GetTrainMetrics", mock.Anything, trainID, int32(10)).Return(metricsList, nil)

	// 执行测试
	resp, err := suite.service.GetTrainTask(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)
	suite.Equal(trainID.String(), resp.TrainId)
	suite.Equal(pbDetail, resp.TrainDetail)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestGetTrainTask_TaskNotFound() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.QueryTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
	}

	// 设置模拟期望，使用mock.Anything匹配任何context
	suite.mockMgr.On("GetTrainDetail", mock.Anything, trainID).
		Return((*entity.TrainDetailEntity)(nil), errors.NewRPCError(codes.UnknownInternalError, "task not found"))

	// 执行测试
	resp, err := suite.service.GetTrainTask(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.GetTrainDetailFailed.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestGetTrainMetrics_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()

	req := &pb.GetTrainMetricsRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
		Limit:   10,
	}

	// 准备模拟返回的实体列表
	metricEntity := &entity.TrainMetricsDetailEntity{
		TrainID: trainID,
		Step:    100,
		MetricsDetail: []byte(`{
			"name": "loss",
			"value": 0.95,
			"step": 100,
			"meta": null,
			"timestamp": "1632123456"
		}`),
	}

	metricsList := &[]entity.TrainMetricsDetailEntity{*metricEntity}

	// 设置模拟期望，使用mock.Anything匹配任何参数
	suite.mockMgr.On("GetTrainMetrics", mock.Anything, trainID, int32(10)).Return(metricsList, nil)

	// 执行测试
	resp, err := suite.service.GetTrainMetrics(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)
	suite.Len(resp.List, 1)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *TrainServiceSuite) TestGetTrainMetricsByStep_Success() {
	// 准备测试数据
	trainID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()

	req := &pb.GetTrainMetricsByStepRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		TrainId: trainID.String(),
		MinStep: 100,
		MaxStep: 200,
	}

	// 准备模拟返回的实体列表
	metricEntity := &entity.TrainMetricsDetailEntity{
		TrainID: trainID,
		Step:    150,
		MetricsDetail: []byte(`{
			"name": "loss",
			"value": 0.95,
			"step": 150,
			"meta": null,
			"timestamp": "1632123456"
		}`),
	}

	metricsList := &[]entity.TrainMetricsDetailEntity{*metricEntity}

	// 设置模拟期望，使用mock.Anything匹配任何参数
	suite.mockMgr.On("GetTrainMetricsByStep", mock.Anything, trainID, int32(100), int32(200)).Return(metricsList, nil)

	// 执行测试
	resp, err := suite.service.GetTrainMetricsByStep(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)
	suite.Len(resp.List, 1)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}
