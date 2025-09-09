package service

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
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
	suite.service = &TrainService{
		taskMgr:                    suite.mockMgr,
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

	// 设置模拟期望，使用mock.Anything匹配任何context
	suite.mockMgr.On("GetTrainDetail", mock.Anything, trainID).Return(result, nil)
	suite.mockMgr.On("ConvertToPBTrainDetail", result).Return(pbDetail)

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
