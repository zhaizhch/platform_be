package manager

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

// MockBatchJobsRepo 是 BatchJobsRepo 接口的模拟实现
type MockBatchJobsRepo struct {
	mock.Mock
}

func (m *MockBatchJobsRepo) Create(ctx context.Context, job *entity.BatchJobsEntity) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *MockBatchJobsRepo) GetByID(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
	args := m.Called(ctx, jobID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.BatchJobsEntity), args.Error(1)
}

func (m *MockBatchJobsRepo) GetByIDLite(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
	args := m.Called(ctx, jobID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.BatchJobsEntity), args.Error(1)
}

// 添加缺失的BatchGetJobsLite方法
func (m *MockBatchJobsRepo) BatchGetJobsLite(ctx context.Context, jobIDs []types.UUID) ([]*entity.BatchJobsEntity, error) {
	args := m.Called(ctx, jobIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.BatchJobsEntity), args.Error(1)
}

func (m *MockBatchJobsRepo) Update(ctx context.Context, job *entity.BatchJobsEntity) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *MockBatchJobsRepo) Delete(ctx context.Context, jobID types.UUID) error {
	args := m.Called(ctx, jobID)
	return args.Error(0)
}

func (m *MockBatchJobsRepo) BatchUpdateStatus(
	ctx context.Context,
	jobs []*entity.BatchJobsEntity,
) ([]*entity.BatchJobsEntity, error) {
	args := m.Called(ctx, jobs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.BatchJobsEntity), args.Error(1)
}

func (m *MockBatchJobsRepo) BatchDelete(ctx context.Context, jobIDs []types.UUID) ([]types.UUID, error) {
	args := m.Called(ctx, jobIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]types.UUID), args.Error(1)
}

func (m *MockBatchJobsRepo) List(
	ctx context.Context,
	param *data.BatchJobListQueryParams,
) ([]*entity.BatchJobsEntity, int64, error) {
	args := m.Called(ctx, param)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.BatchJobsEntity), args.Get(1).(int64), args.Error(2)
}

type BatchJobsManagerSuite struct {
	suite.Suite
	manager  BatchJobsManagerInterface
	mockRepo *MockBatchJobsRepo
}

func TestBatchJobsManager(t *testing.T) {
	suite.Run(t, new(BatchJobsManagerSuite))
}

func (suite *BatchJobsManagerSuite) SetupTest() {
	suite.mockRepo = new(MockBatchJobsRepo)

	// 创建一个使用mock repo的manager实例
	suite.manager = &BatchJobsManager{
		batchRepo: suite.mockRepo,
	}
}

func (suite *BatchJobsManagerSuite) TestGetBatchJobDetail_Success() {
	jobID := types.NewUUID()
	job := &entity.BatchJobsEntity{
		JobID:   jobID,
		JobName: "test_job",
		Status:  1,
		Version: 1,
	}

	suite.mockRepo.On("GetByID", mock.Anything, jobID).Return(job, nil)

	result, err := suite.manager.GetBatchJobDetail(context.Background(), jobID)

	suite.NoError(err)
	suite.NotNil(result)
	suite.Equal(jobID, result.JobID)
	suite.Equal("test_job", result.JobName)

	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestGetBatchJobDetail_NotFound() {
	jobID := types.NewUUID()
	expectedError := gorm.ErrRecordNotFound

	suite.mockRepo.On("GetByID", mock.Anything, jobID).Return(nil, expectedError)

	result, err := suite.manager.GetBatchJobDetail(context.Background(), jobID)

	suite.Error(err)
	suite.True(errors.Is(err, api.ErrNotFound))
	suite.Nil(result)

	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestGetBatchJobDetailLite_Success() {
	jobID := types.NewUUID()
	job := &entity.BatchJobsEntity{
		JobID:   jobID,
		Status:  1,
		Version: 1,
	}

	suite.mockRepo.On("GetByIDLite", mock.Anything, jobID).Return(job, nil)

	result, err := suite.manager.GetBatchJobDetailLite(context.Background(), jobID)

	suite.NoError(err)
	suite.NotNil(result)
	suite.Equal(jobID, result.JobID)
	suite.Equal(int32(1), result.Status)
	suite.Equal(int32(1), result.Version)

	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestListBatchJobs_Success() {
	jobID := types.NewUUID()
	jobs := []*entity.BatchJobsEntity{
		{
			JobID:   jobID,
			JobName: "test_job",
			Status:  1,
			Version: 1,
		},
	}
	total := int64(1)
	params := &data.BatchJobListQueryParams{}

	suite.mockRepo.On("List", mock.Anything, params).Return(jobs, total, nil)

	resultJobs, resultTotal, err := suite.manager.ListBatchJobs(context.Background(), params)

	suite.NoError(err)
	suite.Equal(total, resultTotal)
	suite.Equal(len(jobs), len(resultJobs))
	suite.Equal(jobID, resultJobs[0].JobID)

	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestDeleteBatchJob_Success() {
	jobID := types.NewUUID()
	job := &entity.BatchJobsEntity{
		JobID:   jobID,
		Status:  1,
		Version: 1,
	}

	suite.mockRepo.On("Delete", mock.Anything, jobID).Return(nil)

	err := suite.manager.DeleteBatchJob(context.Background(), job)

	suite.NoError(err)
	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestBatchDeleteBatchJobs_Success() {
	jobID1 := types.NewUUID()
	jobID2 := types.NewUUID()
	jobs := []*entity.BatchJobsEntity{
		{JobID: jobID1},
		{JobID: jobID2},
	}

	suite.mockRepo.On("BatchDelete", mock.Anything, []types.UUID{jobID1, jobID2}).Return([]types.UUID{}, nil)

	failedIDs, err := suite.manager.BatchDeleteBatchJobs(context.Background(), jobs)

	suite.NoError(err)
	suite.Empty(failedIDs)
	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestBatchDeleteBatchJobs_PartialFailure() {
	jobID1 := types.NewUUID()
	jobID2 := types.NewUUID()
	jobs := []*entity.BatchJobsEntity{
		{JobID: jobID1},
		{JobID: jobID2},
	}
	failedJobIDs := []types.UUID{jobID2}

	suite.mockRepo.On("BatchDelete", mock.Anything, []types.UUID{jobID1, jobID2}).Return(failedJobIDs, nil)

	failedIDs, err := suite.manager.BatchDeleteBatchJobs(context.Background(), jobs)

	suite.NoError(err)
	suite.Equal([]string{jobID2.String()}, failedIDs)
	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestAddBatchJob_Success() {
	job := &entity.BatchJobsEntity{
		JobName: "test_job",
	}

	suite.mockRepo.On("Create", mock.Anything, job).Return(nil)

	err := suite.manager.AddBatchJob(context.Background(), job)

	suite.NoError(err)
	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestUpdateBatchJob_Success() {
	job := &entity.BatchJobsEntity{
		JobName: "test_job",
		Version: 1,
	}

	originalVersion := job.Version
	suite.mockRepo.On("Update", mock.Anything, job).Return(nil)

	err := suite.manager.UpdateBatchJob(context.Background(), job)

	suite.NoError(err)
	suite.Equal(originalVersion+1, job.Version) // 验证版本号已递增
	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestBatchUpdateBatchJobs_Success() {
	jobID1 := types.NewUUID()
	jobID2 := types.NewUUID()
	jobs := []*entity.BatchJobsEntity{
		{JobID: jobID1, Version: 1},
		{JobID: jobID2, Version: 1},
	}
	status := int32(2)

	// 保存原始版本号
	originalVersions := make([]int32, len(jobs))
	for i, job := range jobs {
		originalVersions[i] = job.Version
	}

	suite.mockRepo.On("BatchUpdateStatus", mock.Anything, jobs).Return([]*entity.BatchJobsEntity{}, nil)

	failedIDs, err := suite.manager.BatchUpdateBatchJobs(context.Background(), jobs, status)

	suite.NoError(err)
	suite.Empty(failedIDs)

	// 验证版本号已递增且状态已更新
	for i, job := range jobs {
		suite.Equal(originalVersions[i]+1, job.Version)
		suite.Equal(status, job.Status)
	}

	suite.mockRepo.AssertExpectations(suite.T())
}

func (suite *BatchJobsManagerSuite) TestBatchUpdateBatchJobs_PartialFailure() {
	jobID1 := types.NewUUID()
	jobID2 := types.NewUUID()
	jobs := []*entity.BatchJobsEntity{
		{JobID: jobID1, Version: 1},
		{JobID: jobID2, Version: 1},
	}
	status := int32(2)
	failedJobs := []*entity.BatchJobsEntity{{JobID: jobID2}}

	suite.mockRepo.On("BatchUpdateStatus", mock.Anything, jobs).Return(failedJobs, nil)

	failedIDs, err := suite.manager.BatchUpdateBatchJobs(context.Background(), jobs, status)

	suite.NoError(err)
	suite.Equal([]string{jobID2.String()}, failedIDs)
	suite.mockRepo.AssertExpectations(suite.T())
}
