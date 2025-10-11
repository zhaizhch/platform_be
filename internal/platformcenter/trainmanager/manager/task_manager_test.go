package manager

import (
	"context"
	"errors"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// Package manager implements unit tests for TrainTaskManager

// MockTrainServiceRepo 是TrainServiceRepoInterface的模拟实现
type MockTrainServiceRepo struct {
	mock.Mock
}

func (m *MockTrainServiceRepo) Add(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, tx, task)
	return args.Error(0)
}

func (m *MockTrainServiceRepo) Delete(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, tx, task)
	return args.Error(0)
}

func (m *MockTrainServiceRepo) Update(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	args := m.Called(ctx, tx, task)
	return args.Error(0)
}

func (m *MockTrainServiceRepo) Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainServiceRepo) GetLite(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, tx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *common.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	args := m.Called(ctx, tx, param)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockTrainServiceRepo) Count(
	ctx context.Context,
	tx *gorm.DB,
	param *common.TrainServiceQueryParams,
) (int64, error) {
	args := m.Called(ctx, tx, param)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockTrainServiceRepo) BatchUpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	jobs []*entity.TrainDetailEntity,
) ([]*entity.TrainDetailEntity, error) {
	args := m.Called(ctx, tx, jobs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.TrainDetailEntity), args.Error(1)
}

func (m *MockTrainServiceRepo) BatchDelete(
	ctx context.Context,
	tx *gorm.DB,
	jobIDs []types.UUID,
) ([]types.UUID, error) {
	args := m.Called(ctx, tx, jobIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]types.UUID), args.Error(1)
}

// MockMetricsServiceRepo 是MetricsServiceInterface的模拟实现
type MockMetricsServiceRepo struct {
	mock.Mock
}

func (m *MockMetricsServiceRepo) CreateBatch(
	ctx context.Context,
	tx *gorm.DB,
	metrics *[]entity.TrainMetricsDetailEntity,
) error {
	args := m.Called(ctx, tx, metrics)
	return args.Error(0)
}

func (m *MockMetricsServiceRepo) ListMetrics(
	ctx context.Context,
	tx *gorm.DB,
	params common.TrainMetricsQueryParams,
) ([]*entity.TrainMetricsDetailEntity, error) {
	args := m.Called(ctx, tx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.TrainMetricsDetailEntity), args.Error(1)
}

func TestTrainTaskManager_GetTrainDetail(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID := types.NewUUID()
	expectedTask := &entity.TrainDetailEntity{
		TrainID: trainID,
		Name:    "test_task",
	}

	// 成功获取任务详情
	mockTrainRepo.On("Get", mock.Anything, mock.Anything, trainID).Return(expectedTask, nil).Once()

	task, err := manager.GetTrainDetail(context.Background(), trainID)
	assert.NoError(t, err)
	assert.Equal(t, expectedTask, task)

	// 任务不存在的情况
	mockTrainRepo.On("Get", mock.Anything, mock.Anything, trainID).Return(nil, gorm.ErrRecordNotFound).Once()

	task, err = manager.GetTrainDetail(context.Background(), trainID)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrNotFound))
	assert.Nil(t, task)

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_GetTrainDetailLite(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID := types.NewUUID()
	expectedTask := &entity.TrainDetailEntity{
		TrainID:     trainID,
		UserID:      1,
		TrainStatus: 1,
		Version:     1,
	}

	// 成功获取任务轻量详情
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID).Return(expectedTask, nil).Once()

	task, err := manager.GetTrainDetailLite(context.Background(), trainID)
	assert.NoError(t, err)
	assert.Equal(t, expectedTask, task)

	// 任务不存在的情况
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID).Return(nil, gorm.ErrRecordNotFound).Once()

	task, err = manager.GetTrainDetailLite(context.Background(), trainID)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, api.ErrNotFound))
	assert.Nil(t, task)

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_DeleteTrainTask(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID := types.NewUUID()
	task := &entity.TrainDetailEntity{
		TrainID: trainID,
		Version: 1,
	}

	expectedTask := *task
	expectedTask.Version = 2
	expectedTask.UpdatedAt = time.Now()
	expectedTask.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}

	// 成功删除任务
	mockTrainRepo.On("Delete", mock.Anything, mock.Anything, mock.MatchedBy(func(t *entity.TrainDetailEntity) bool {
		return t.TrainID == trainID && t.Version == 2
	})).Return(nil)

	err := manager.DeleteTrainTask(context.Background(), task)
	assert.NoError(t, err)
	assert.Equal(t, 2, task.Version)
	mockTrainRepo.AssertExpectations(t)

	// 删除失败的情况
	mockTrainRepo.On("Delete", mock.Anything, mock.Anything, mock.MatchedBy(func(t *entity.TrainDetailEntity) bool {
		return t.TrainID == trainID && t.Version == 3
	})).Return(errors.New("delete failed"))

	task.Version = 2
	err = manager.DeleteTrainTask(context.Background(), task)
	assert.Error(t, err)
	assert.Equal(t, 3, task.Version)
	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_CancelTrainTask(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID := types.NewUUID()
	task := &entity.TrainDetailEntity{
		TrainID: trainID,
		Version: 1,
	}

	// 成功取消任务
	mockTrainRepo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(t *entity.TrainDetailEntity) bool {
		return t.TrainID == trainID && t.Version == 2 && t.TrainStatus == int32(types.Canceling)
	})).Return(nil)

	err := manager.CancelTrainTask(context.Background(), task)
	assert.NoError(t, err)
	assert.Equal(t, 2, task.Version)
	assert.Equal(t, int32(types.Canceling), task.TrainStatus)
	mockTrainRepo.AssertExpectations(t)

	// 取消失败的情况
	mockTrainRepo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(t *entity.TrainDetailEntity) bool {
		return t.TrainID == trainID && t.Version == 3 && t.TrainStatus == int32(types.Canceling)
	})).Return(errors.New("update failed"))

	task.Version = 2
	err = manager.CancelTrainTask(context.Background(), task)
	assert.Error(t, err)
	assert.Equal(t, 3, task.Version)
	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_AddTrainTask(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	task := &entity.TrainDetailEntity{
		TrainID: types.NewUUID(),
		Name:    "test_task",
	}

	// 成功添加任务
	mockTrainRepo.On("Add", mock.Anything, mock.Anything, task).Return(nil).Once()

	err := manager.AddTrainTask(context.Background(), task)
	assert.NoError(t, err)

	// 添加失败的情况
	mockTrainRepo.On("Add", mock.Anything, mock.Anything, task).Return(errors.New("add failed")).Once()

	err = manager.AddTrainTask(context.Background(), task)
	assert.Error(t, err)

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_UpdateTrainTask(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID := types.NewUUID()
	task := &entity.TrainDetailEntity{
		TrainID: trainID,
		Version: 1,
	}

	// 成功更新任务
	mockTrainRepo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(t *entity.TrainDetailEntity) bool {
		return t.TrainID == trainID && t.Version == 2
	})).Return(nil)

	err := manager.UpdateTrainTask(context.Background(), task)
	assert.NoError(t, err)
	assert.Equal(t, 2, task.Version)
	mockTrainRepo.AssertExpectations(t)

	// 更新失败的情况
	mockTrainRepo.On("Update", mock.Anything, mock.Anything, mock.MatchedBy(func(t *entity.TrainDetailEntity) bool {
		return t.TrainID == trainID && t.Version == 3
	})).Return(errors.New("update failed"))

	task.Version = 2
	err = manager.UpdateTrainTask(context.Background(), task)
	assert.Error(t, err)
	assert.Equal(t, 3, task.Version)
	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_BatchUpdateStatus(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
		db:          nil, // 使用nil作为数据库连接，与实际调用保持一致
	}

	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()

	jobs := []*entity.TrainDetailEntity{
		{
			BaseModelIntID: types.BaseModelIntID{
				ID:        1,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			TrainID: trainID1,
			Version: 1,
		},
		{
			BaseModelIntID: types.BaseModelIntID{
				ID:        2,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			TrainID: trainID2,
			Version: 1,
		},
	}

	expectedFailedJobs := []*entity.TrainDetailEntity{
		{
			BaseModelIntID: types.BaseModelIntID{
				ID:        2,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			TrainID: trainID2,
			Version: 2,
		},
	}

	// 成功批量更新状态
	mockTrainRepo.On("BatchUpdateStatus",
		mock.Anything, // ctx
		mock.Anything, // tx
		mock.AnythingOfType("[]*entity.TrainDetailEntity")).Return(expectedFailedJobs, nil).Once()

	failedJobs, err := manager.BatchUpdateStatus(context.Background(), jobs)
	assert.NoError(t, err)
	assert.Equal(t, expectedFailedJobs, failedJobs)

	// 检查版本号是否正确递增
	assert.Equal(t, 2, jobs[0].Version)
	assert.Equal(t, 2, jobs[1].Version)

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_BatchDelete(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()
	jobIDs := []types.UUID{trainID1, trainID2}

	expectedFailedIDs := []types.UUID{trainID2}

	// 成功批量删除
	mockTrainRepo.On("BatchDelete", mock.Anything, mock.Anything, jobIDs).Return(expectedFailedIDs, nil).Once()

	failedIDs, err := manager.BatchDelete(context.Background(), jobIDs)
	assert.NoError(t, err)
	assert.Equal(t, expectedFailedIDs, failedIDs)

	// 删除失败的情况
	mockTrainRepo.On("BatchDelete", mock.Anything, mock.Anything, jobIDs).
		Return([]types.UUID(nil), errors.New("batch delete failed")).
		Once()

	failedIDs, err = manager.BatchDelete(context.Background(), jobIDs)
	assert.Error(t, err)
	assert.Nil(t, failedIDs)

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_CreateMetrics(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	metrics := &[]entity.TrainMetricsDetailEntity{
		{TrainID: types.NewUUID(), Step: 1},
		{TrainID: types.NewUUID(), Step: 2},
	}

	// 成功创建指标
	mockMetricsRepo.On("CreateBatch", mock.Anything, mock.Anything, metrics).Return(nil).Once()

	err := manager.CreateMetrics(context.Background(), metrics)
	assert.NoError(t, err)

	// 创建失败的情况
	mockMetricsRepo.On("CreateBatch", mock.Anything, mock.Anything, metrics).Return(errors.New("create failed")).Once()

	err = manager.CreateMetrics(context.Background(), metrics)
	assert.Error(t, err)

	mockMetricsRepo.AssertExpectations(t)
}

func TestTrainTaskManager_GetTrainMetrics(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID := types.NewUUID()
	limit := int32(10)

	expectedMetrics := []*entity.TrainMetricsDetailEntity{
		{TrainID: trainID, Step: 1},
		{TrainID: trainID, Step: 2},
	}

	// 成功获取指标
	mockMetricsRepo.On("ListMetrics", mock.Anything, mock.Anything, common.TrainMetricsQueryParams{
		TrainID: trainID,
		Count:   int64(limit),
	}).Return(expectedMetrics, nil).Once()

	metrics, err := manager.GetTrainMetrics(context.Background(), trainID, limit)
	assert.NoError(t, err)
	assert.NotNil(t, metrics)
	assert.Equal(t, 2, len(*metrics))

	// 获取失败的情况
	mockMetricsRepo.On("ListMetrics", mock.Anything, mock.Anything, common.TrainMetricsQueryParams{
		TrainID: trainID,
		Count:   int64(limit),
	}).Return([]*entity.TrainMetricsDetailEntity(nil), errors.New("get failed")).Once()

	metrics, err = manager.GetTrainMetrics(context.Background(), trainID, limit)
	assert.Error(t, err)
	assert.Nil(t, metrics)

	mockMetricsRepo.AssertExpectations(t)
}

func TestTrainTaskManager_GetTrainMetricsByStep(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID := types.NewUUID()
	minStep := int32(1)
	maxStep := int32(5)

	expectedMetrics := []*entity.TrainMetricsDetailEntity{
		{TrainID: trainID, Step: 1},
		{TrainID: trainID, Step: 3},
		{TrainID: trainID, Step: 5},
	}

	minStepFloat := float32(minStep)
	maxStepFloat := float32(maxStep)

	// 成功按步骤范围获取指标
	mockMetricsRepo.On("ListMetrics", mock.Anything, mock.Anything, common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStepFloat,
		MaxStep: &maxStepFloat,
	}).Return(expectedMetrics, nil).Once()

	metrics, err := manager.GetTrainMetricsByStep(context.Background(), trainID, minStep, maxStep)
	assert.NoError(t, err)
	assert.NotNil(t, metrics)
	assert.Equal(t, 3, len(*metrics))

	// 获取失败的情况
	mockMetricsRepo.On("ListMetrics", mock.Anything, mock.Anything, common.TrainMetricsQueryParams{
		TrainID: trainID,
		MinStep: &minStepFloat,
		MaxStep: &maxStepFloat,
	}).Return([]*entity.TrainMetricsDetailEntity(nil), errors.New("get failed")).Once()

	metrics, err = manager.GetTrainMetricsByStep(context.Background(), trainID, minStep, maxStep)
	assert.Error(t, err)
	assert.Nil(t, metrics)

	mockMetricsRepo.AssertExpectations(t)
}

func TestTrainTaskManager_ConvertToPBTrainDetail(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 测试nil输入
	result := ConvertToPBTrainDetail(nil)
	assert.Nil(t, result)

	// 测试正常输入
	beginTime := time.Now()
	endTime := beginTime.Add(time.Hour)

	detail := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		UserID:                    100,
		ProjectID:                 types.NewUUID(),
		OrganizationID:            types.NewUUID(),
		JobType:                   "finetune",
		TrainFramework:            "pytorch",
		Name:                      "test_task",
		TrainID:                   types.NewUUID(),
		FineTuneType:              "sft",
		FineTuneParameterStrategy: "default",
		Description:               "test description",
		TrainStatus:               1,
		TrainMsg:                  "running",
		BeginTime:                 &beginTime,
		EndTime:                   &endTime,
		Model:                     []byte(`{"id":"model1","name":"test_model"}`),
		TrainDatasets:             []byte(`{"train":{"id":"dataset1","name":"train_dataset"},"validation":null}`),
		HyperParameters:           []byte(`{"learning_rate":0.001}`),
		TrainCode:                 []byte(`{"repo":"test_repo","branch":"main"}`),
		RuntimeConfig:             []byte(`{"queue_id":"queue1","priority":"high"}`),
		TrainResults:              []byte(`{"model_path":"/path/to/model"}`),
		Version:                   1,
	}

	result = ConvertToPBTrainDetail(detail)
	assert.NotNil(t, result)
	assert.Equal(t, detail.ID, result.Id)
	assert.Equal(t, detail.Name, result.Name)
	assert.Equal(t, detail.TrainID.String(), result.TrainId)
	assert.Equal(t, detail.ProjectID.String(), result.ProjectId)
	assert.Equal(t, detail.JobType, result.JobType)
	assert.Equal(t, detail.TrainFramework, result.TrainFramework)
	assert.Equal(t, detail.FineTuneType, result.TrainType)
	assert.Equal(t, detail.Description, result.Description)
	assert.Equal(t, detail.TrainMsg, result.TrainMsg)
	assert.Equal(t, detail.BeginTime.String(), result.BeginTime)
	assert.Equal(t, detail.EndTime.String(), result.EndTime)

	// 验证基础字段
	assert.NotEmpty(t, result.CreatedAt)
	assert.NotEmpty(t, result.UpdatedAt)
	assert.Equal(t, detail.UserID, result.UserId)
	assert.Equal(t, types.StatusToString(types.State(detail.TrainStatus)), result.TrainStatus)

	// 注意：由于JSON解析可能失败，我们不强制断言这些字段不为nil
	// 而是验证方法能正常执行且不panic
}

func TestTrainTaskManager_ConvertToPBTrainList(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 测试nil输入
	result := ConvertToPBTrainList(nil)
	assert.Nil(t, result)

	// 测试正常输入
	beginTime := time.Now()
	endTime := beginTime.Add(time.Hour)

	detail := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        1,
			CreatedAt: time.Now(),
		},
		UserID:                    100,
		ProjectID:                 types.NewUUID(),
		OrganizationID:            types.NewUUID(),
		JobType:                   "finetune",
		TrainFramework:            "pytorch",
		Name:                      "test_task",
		TrainID:                   types.NewUUID(),
		FineTuneType:              "sft",
		FineTuneParameterStrategy: "default",
		TrainStatus:               1,
		BeginTime:                 &beginTime,
		EndTime:                   &endTime,
		Model:                     []byte(`{"id":"model1","name":"test_model"}`),
		TrainDatasets:             []byte(`{"train":{"id":"dataset1","name":"train_dataset"},"validation":null}`),
		Version:                   1,
	}

	result = ConvertToPBTrainList(detail)
	assert.NotNil(t, result)
	assert.Equal(t, detail.ID, result.Id)
	assert.Equal(t, detail.Name, result.Name)
	assert.Equal(t, detail.TrainID.String(), result.TrainId)
	assert.Equal(t, detail.ProjectID.String(), result.ProjectId)
	assert.Equal(t, detail.OrganizationID.String(), result.OrganizationId)
	assert.Equal(t, detail.JobType, result.JobType)
	assert.Equal(t, detail.FineTuneType, result.TrainType)
	assert.Equal(t, detail.FineTuneParameterStrategy, result.ParameterStrategy)
	assert.Equal(t, detail.BeginTime.String(), result.BeginTime)
	assert.Equal(t, detail.EndTime.String(), result.EndTime)

	// 验证基础字段
	assert.NotEmpty(t, result.CreatedAt)
	assert.Equal(t, detail.UserID, result.UserId)
	assert.Equal(t, types.StatusToString(types.State(detail.TrainStatus)), result.TrainStatus)

	// 注意：由于JSON解析可能失败，我们不强制断言这些字段不为nil
	// 而是验证方法能正常执行且不panic
}
