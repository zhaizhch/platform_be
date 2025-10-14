package service

import (
	"context"
	"testing"
	"time"

	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// MockPreprocessJobManager 是 PreprocessJobManager 的模拟实现
type MockPreprocessJobManager struct {
	mock.Mock
}

func (m *MockPreprocessJobManager) CreatePreprocessJob(
	ctx context.Context,
	req *api.PreprocessJob,
) (*business.JobCreationResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*business.JobCreationResult), args.Error(1)
}

// 添加缺失的方法
func (m *MockPreprocessJobManager) CreatePreprocessJobWithVersion(
	ctx context.Context,
	req *business.PreprocessJobCreationRequest,
) (*business.JobCreationResult, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*business.JobCreationResult), args.Error(1)
}

func (m *MockPreprocessJobManager) GetPreprocessJob(
	ctx context.Context,
	header *commonpb.Header,
	preprocessID types.UUID,
) (*business.PreprocessJobWithNames, error) {
	args := m.Called(mock.Anything, header, preprocessID) // 使用mock.Anything匹配任何context
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	_ = ctx
	return args.Get(0).(*business.PreprocessJobWithNames), args.Error(1)
}

func (m *MockPreprocessJobManager) GetPreprocessJobLite(
	ctx context.Context,
	preprocessID types.UUID,
) (*api.PreprocessJob, error) {
	args := m.Called(ctx, preprocessID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.PreprocessJob), args.Error(1)
}

func (m *MockPreprocessJobManager) UpdatePreprocessJob(
	ctx context.Context,
	job *api.PreprocessJob,
) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *MockPreprocessJobManager) ListPreprocessJobs(
	ctx context.Context,
	req *api.PreprocessJobQueryParams,
) ([]*business.PreprocessJobListItem, int64, error) {
	args := m.Called(ctx, req)
	return args.Get(0).([]*business.PreprocessJobListItem), args.Get(1).(int64), args.Error(2)
}

func (m *MockPreprocessJobManager) BatchCancelPreprocess(
	ctx context.Context,
	header *commonpb.Header,
	ids []types.UUID,
) (*api.BatchOperationResult, error) {
	_ = header
	args := m.Called(ctx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.BatchOperationResult), args.Error(1)
}

func (m *MockPreprocessJobManager) BatchDeletePreprocess(
	ctx context.Context,
	header *commonpb.Header,
	ids []types.UUID,
) (*api.BatchOperationResult, error) {
	_ = header
	args := m.Called(ctx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*api.BatchOperationResult), args.Error(1)
}

func (m *MockPreprocessJobManager) CountPreprocessJobs(
	ctx context.Context,
	params *api.PreprocessCountParams,
) (map[string]int64, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(map[string]int64), args.Error(1)
}

type PreprocessJobHandlerSuite struct {
	suite.Suite
	service *DatasetManagerService
	mockMgr *MockPreprocessJobManager
}

func TestPreprocessJobHandler(t *testing.T) {
	suite.Run(t, new(PreprocessJobHandlerSuite))
}

func (suite *PreprocessJobHandlerSuite) SetupTest() {
	suite.mockMgr = new(MockPreprocessJobManager)
	suite.service = &DatasetManagerService{
		preprocessJobManager: suite.mockMgr,
	}
}

// createTestPreprocessJobWithNames creates a test preprocess job with names for testing
func (suite *PreprocessJobHandlerSuite) createTestPreprocessJobWithNames() *business.PreprocessJobWithNames {
	now := time.Now()
	totalSize := int64(4294967296)

	return &business.PreprocessJobWithNames{
		PreprocessJob: &api.PreprocessJob{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: now,
				UpdatedAt: now,
			},
			Name:            "test-preprocess-job",
			StartedAt:       &now,
			CompletedAt:     &now,
			CreatorID:       1001,
			ClusterID:       types.NewUUID(),
			OrganizationID:  types.NewUUID(),
			ProjectID:       types.NewUUID(),
			DatasetID:       types.NewUUID(),
			VersionID:       types.NewUUID(),
			TargetVersionID: types.NewUUID(),
			Status:          1,
			Category:        api.DatasetCategoryLLMFT,
			Format:          api.DatasetFormatAlpacaFT,
			Purpose:         "TRAINING",
			ComputingQuotaItem: datatypes.JSON(
				`{"computing_resource_spec": {"machine_model": "A100", "accelerator_count": 8}}`,
			),
			QueueID:        types.NewUUID(),
			JobStatus:      "COMPLETED",
			PreprocessMsg:  "Preprocessing completed successfully",
			InputSizeBytes: 2147483648,
			TotalSizeBytes: &totalSize,
		},
		CreatorName:       "test_user",
		OrganizationName:  "test_organization",
		ProjectName:       "test_project",
		DatasetName:       "test_dataset",
		VersionName:       "v1.0",
		TargetVersionName: "v2.0",
	}
}

func (suite *PreprocessJobHandlerSuite) TestGetPreprocessJob_Success() {
	// 准备测试数据
	preprocessID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.GetPreprocessJobRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1001,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		PreprocessId: preprocessID.String(),
	}

	// 准备模拟返回的实体
	result := suite.createTestPreprocessJobWithNames()
	result.PreprocessJob.ID = preprocessID
	result.PreprocessJob.CreatorID = 1001
	result.PreprocessJob.ProjectID = projectID

	// 设置模拟期望，使用mock.Anything匹配任何context
	suite.mockMgr.On("GetPreprocessJob", mock.Anything, req.Header, preprocessID).Return(result, nil)

	// 执行测试
	resp, err := suite.service.GetPreprocessJob(ctx, req)

	// 断言结果
	suite.NoError(err)
	suite.NotNil(resp)
	suite.Equal(preprocessID.String(), resp.PreprocessJobListItem.PreprocessId)
	suite.Equal("test-preprocess-job", resp.PreprocessJobListItem.Name)
	suite.Equal(int64(1001), resp.PreprocessJobListItem.CreatorId)
	suite.Equal(projectID.String(), resp.PreprocessJobListItem.ProjectId)
	suite.Equal("test_user", resp.PreprocessJobListItem.CreatorName)
	suite.Equal("test_organization", resp.PreprocessJobListItem.OrganizationName)
	suite.Equal("test_project", resp.PreprocessJobListItem.ProjectName)
	suite.Equal("test_dataset", resp.PreprocessJobListItem.DatasetName)
	suite.Equal("v1.0", resp.PreprocessJobListItem.VersionName)
	suite.Equal("v2.0", resp.PreprocessJobListItem.TargetVersionName)
	suite.Equal("Pending", resp.PreprocessJobListItem.Status)
	suite.Equal(pb.DatasetCategory_LLM_FT, resp.Category)
	suite.Equal(pb.DatasetFormat_ALPACA_FT, resp.Format)
	suite.Equal("COMPLETED", resp.JobStatus)
	suite.Equal("Preprocessing completed successfully", resp.PreprocessMsg)
	suite.Equal(int64(2147483648), resp.PreprocessJobListItem.EstimatedSizeBytes)
	suite.Equal(int64(4294967296), resp.PreprocessJobListItem.ActualSizeBytes)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *PreprocessJobHandlerSuite) TestGetPreprocessJob_InvalidHeader() {
	// 准备测试数据
	ctx := context.Background()
	req := &pb.GetPreprocessJobRequest{
		Header:       nil, // 无效的header
		PreprocessId: types.NewUUID().String(),
	}

	// 执行测试
	resp, err := suite.service.GetPreprocessJob(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	// 验证错误是由于header验证失败
}

func (suite *PreprocessJobHandlerSuite) TestGetPreprocessJob_InvalidPreprocessID() {
	// 准备测试数据
	ctx := context.Background()
	req := &pb.GetPreprocessJobRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1001,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: types.NewUUID().String(),
			},
		},
		PreprocessId: "invalid-uuid",
	}

	// 执行测试 - 期望在UUID解析时panic（被MustParseUUID捕获）
	suite.Panics(func() {
		suite.service.GetPreprocessJob(ctx, req)
	})
}

func (suite *PreprocessJobHandlerSuite) TestGetPreprocessJob_JobNotFound() {
	// 准备测试数据
	preprocessID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.GetPreprocessJobRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1001,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		PreprocessId: preprocessID.String(),
	}

	// 设置模拟期望，返回gorm.ErrRecordNotFound错误
	suite.mockMgr.On("GetPreprocessJob", mock.Anything, req.Header, preprocessID).
		Return((*business.PreprocessJobWithNames)(nil), gorm.ErrRecordNotFound)

	// 执行测试
	resp, err := suite.service.GetPreprocessJob(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.PreprocessJobNotFound.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}

func (suite *PreprocessJobHandlerSuite) TestGetPreprocessJob_PermissionDenied() {
	// 准备测试数据
	preprocessID := types.NewUUID()
	projectID := types.NewUUID()
	ctx := context.Background()
	req := &pb.GetPreprocessJobRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{
				Id:       1001,
				Username: "test_user",
			},
			Context: &commonpb.Context{
				ProjectId: projectID.String(),
			},
		},
		PreprocessId: preprocessID.String(),
	}

	// 设置模拟期望，返回权限拒绝错误
	suite.mockMgr.On("GetPreprocessJob", mock.Anything, req.Header, preprocessID).
		Return((*business.PreprocessJobWithNames)(nil), api2.ErrPermissionDenied)

	// 执行测试
	resp, err := suite.service.GetPreprocessJob(ctx, req)

	// 断言结果
	suite.Error(err)
	suite.Nil(resp)
	suite.Equal(codes.PermissionDenied.Code, errors.ErrorCode(err).Code)

	// 验证模拟调用
	suite.mockMgr.AssertExpectations(suite.T())
}
