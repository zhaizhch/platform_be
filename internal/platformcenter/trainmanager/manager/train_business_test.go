package manager

import (
	"context"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestTrainTaskManager_BuildListTasksParams(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 由于pb结构体字段无法正确引用，我们采用最小化测试方式
	req := &pb.ListTasksRequest{}
	req.Header = &pbcommon.Header{}
	req.Header.Context = &pbcommon.Context{}
	req.Header.Context.ProjectId = "550e8400-e29b-41d4-a716-446655440000"
	req.Header.Context.OrganizationId = "660e8400-e29b-41d4-a716-446655440000"
	req.Paging = &pbcommon.PagingRequest{}
	req.Paging.Page = 1
	req.Paging.PageSize = 10
	req.Paging.Sort = "created_at"
	req.Paging.Order = "desc"
	req.Name = "test_task"
	req.FineTuneType = "sft"
	req.FineTuneParameterStrategy = "default"
	req.TrainFramework = "pytorch"
	req.Priority = "high"
	req.QueueId = "770e8400-e29b-41d4-a716-446655440000"
	req.JobStatus = []string{"1", "2", "3"}

	userID := int64(100)
	jobType := common.JobTypeFinetunes
	projectList := []types.UUID{types.NewUUID()}

	params := BuildListTasksParams(req, userID, jobType, projectList)

	// 验证基础参数
	assert.Equal(t, req.Paging.Page, params.BaseQueryParams.Paging.Page)
	assert.Equal(t, req.Paging.PageSize, params.BaseQueryParams.Paging.PageSize)
	assert.Equal(t, req.Paging.Sort, params.BaseQueryParams.Paging.Sort)
	assert.Equal(t, req.Paging.Order, params.BaseQueryParams.Paging.Order)
	assert.Equal(t, req.Name, params.BaseQueryParams.Name)
	assert.Equal(t, userID, params.BaseQueryParams.UserID)

	// 验证项目ID和组织ID
	assert.Equal(t, req.Header.Context.ProjectId, params.BaseQueryParams.ProjectID.String())
	assert.Equal(t, req.Header.Context.OrganizationId, params.BaseQueryParams.OrganizationID.String())

	// 验证其他参数
	assert.Equal(t, req.FineTuneType, params.FineTuneType)
	assert.Equal(t, req.FineTuneParameterStrategy, params.FineTuneParameterStrategy)
	assert.Equal(t, req.TrainFramework, params.TrainFramework)
	assert.Equal(t, req.Priority, params.Priority)
	assert.Equal(t, jobType, params.JobType)
	assert.Equal(t, req.QueueId, params.QueueID.String())

	// 验证状态列表
	expectedStates := []int{1, 2, 3}
	assert.Equal(t, expectedStates, params.BaseQueryParams.States)

	// 验证项目列表
	assert.Equal(t, projectList, params.ProjectList)
}

func TestTrainTaskManager_BuildListTasksParams_EmptyProjectList(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 由于pb结构体字段无法正确引用，我们采用最小化测试方式
	req := &pb.ListTasksRequest{}
	req.Header = &pbcommon.Header{}
	req.Header.Context = &pbcommon.Context{}
	req.Header.Context.ProjectId = "550e8400-e29b-41d4-a716-446655440000"

	userID := int64(100)
	jobType := common.JobTypeFinetunes
	var projectList []types.UUID // 空项目列表

	params := BuildListTasksParams(req, userID, jobType, projectList)

	// 验证项目列表使用了BaseQueryParams中的ProjectID
	expectedProjectList := []types.UUID{params.BaseQueryParams.ProjectID}
	assert.Equal(t, expectedProjectList, params.ProjectList)
}

func TestTrainTaskManager_CheckCancelPermission(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 测试具有取消权限的情况
	permissionsWithCancel := []string{"view", "cancel_task", "edit"}
	assert.True(t, CheckCancelPermission(permissionsWithCancel))

	// 测试具有管理员权限的情况
	permissionsWithAdmin := []string{"view", "admin", "edit"}
	assert.True(t, CheckCancelPermission(permissionsWithAdmin))

	// 测试没有相关权限的情况
	permissionsWithoutCancel := []string{"view", "edit"}
	assert.False(t, CheckCancelPermission(permissionsWithoutCancel))

	// 测试空权限列表
	emptyPermissions := make([]string, 0)
	assert.False(t, CheckCancelPermission(emptyPermissions))
}

func TestTrainTaskManager_IsTaskInFinalState(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 测试终态
	assert.True(t, IsTaskInFinalState(int32(types.Succeed)))
	assert.True(t, IsTaskInFinalState(int32(types.Failed)))
	assert.True(t, IsTaskInFinalState(int32(types.Cancelled)))

	// 测试非终态
	assert.False(t, IsTaskInFinalState(int32(types.Init)))
	assert.False(t, IsTaskInFinalState(int32(types.Pending)))
	assert.False(t, IsTaskInFinalState(int32(types.Running)))
	assert.False(t, IsTaskInFinalState(int32(types.Starting)))
	assert.False(t, IsTaskInFinalState(int32(types.Canceling)))
}

func TestTrainTaskManager_PrepareTasksForCancel(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 创建测试任务
	now := time.Now()
	task1 := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        1,
			CreatedAt: now,
			UpdatedAt: now,
		},
		TrainID:     types.NewUUID(),
		Name:        "test_task_1",
		TrainStatus: int32(types.Running),
		Version:     1,
	}

	task2 := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        2,
			CreatedAt: now,
			UpdatedAt: now,
		},
		TrainID:     types.NewUUID(),
		Name:        "test_task_2",
		TrainStatus: int32(types.Pending),
		Version:     2,
	}

	tasks := []*entity.TrainDetailEntity{task1, task2}

	// 准备取消任务
	preparedTasks := PrepareTasksForCancel(tasks)

	// 验证任务数量
	assert.Equal(t, 2, len(preparedTasks))

	// 验证第一个任务
	assert.Equal(t, task1.Version, preparedTasks[0].Version)
	assert.Equal(t, int32(types.Canceling), preparedTasks[0].TrainStatus)

	// 验证第二个任务
	assert.Equal(t, task2.Version, preparedTasks[1].Version)
	assert.Equal(t, int32(types.Canceling), preparedTasks[1].TrainStatus)
}

func TestTrainTaskManager_FilterTasksForDelete(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()
	trainID3 := types.NewUUID()
	trainIDs := []types.UUID{trainID1, trainID2, trainID3}
	userID := int64(100)
	permissions := types.UUIDList{trainID1, trainID2, trainID3} // 添加权限以允许删除

	// 模拟GetTrainDetailLite的返回值
	task1 := &entity.TrainDetailEntity{
		TrainID:     trainID1,
		UserID:      userID,
		TrainStatus: int32(types.Succeed), // 终态，可以删除
		Version:     1,
	}

	task2 := &entity.TrainDetailEntity{
		TrainID:     trainID2,
		UserID:      userID,
		TrainStatus: int32(types.Running), // 非终态，不能删除
		Version:     1,
	}

	task3 := &entity.TrainDetailEntity{
		TrainID:     trainID3,
		UserID:      userID + 1,           // 不同用户
		TrainStatus: int32(types.Succeed), // 终态，可以删除（因为有权限）
		Version:     1,
	}

	// 设置mock期望
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID1).Return(task1, nil).Once()
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID2).Return(task2, nil).Once()
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID3).Return(task3, nil).Once()

	// 执行测试
	jobIDs, failedJobIDs, _, err := manager.FilterTasksForDelete(
		context.Background(),
		trainIDs,
		permissions,
	)

	// 验证结果
	assert.NoError(t, err)
	assert.Len(t, jobIDs, 2) // 两个任务符合删除条件 (trainID1 和 trainID3)
	assert.Contains(t, jobIDs, trainID1)
	assert.Contains(t, jobIDs, trainID3)
	assert.Len(t, failedJobIDs, 1)
	// 验证失败的任务ID包含task2的ID
	assert.Contains(t, failedJobIDs, trainID2.String()) // task2因为不是终态而失败

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_FilterTasksForDelete_AdminMode(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()
	trainIDs := []types.UUID{trainID1, trainID2}
	userID := int64(100)
	permissions := types.UUIDList{trainID1, trainID2} // 管理员模式，有权限删除

	// 模拟GetTrainDetailLite的返回值
	task1 := &entity.TrainDetailEntity{
		TrainID:     trainID1,
		UserID:      userID + 1,           // 不同用户
		TrainStatus: int32(types.Succeed), // 终态，可以删除
		Version:     1,
	}

	task2 := &entity.TrainDetailEntity{
		TrainID:     trainID2,
		UserID:      userID + 1,           // 不同用户
		TrainStatus: int32(types.Running), // 非终态，不能删除
		Version:     1,
	}

	// 设置mock期望
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID1).Return(task1, nil).Once()
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID2).Return(task2, nil).Once()

	// 执行测试
	jobIDs, failedJobIDs, _, err := manager.FilterTasksForDelete(
		context.Background(),
		trainIDs,
		permissions,
	)

	// 验证结果
	assert.NoError(t, err)
	assert.Len(t, jobIDs, 1)                            // 只有一个任务符合删除条件
	assert.Equal(t, trainID1, jobIDs[0])                // 符合条件的是task1的TrainID
	assert.Len(t, failedJobIDs, 1)                      // 一个任务不符合删除条件
	assert.Contains(t, failedJobIDs, trainID2.String()) // task2因为不是终态而失败

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_FilterTasksForCancel(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()
	trainID3 := types.NewUUID()
	trainIDs := []types.UUID{trainID1, trainID2, trainID3}

	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()
	projectID3 := types.NewUUID()

	userID := int64(100)
	// 这里应该传递允许的项目ID列表，而不是任务ID列表
	allowedProjects := types.UUIDList{projectID1, projectID2, projectID3}

	// 模拟GetTrainDetailLite的返回值
	task1 := &entity.TrainDetailEntity{
		TrainID:     trainID1,
		UserID:      userID,
		TrainStatus: int32(types.Running), // 非终态，可以取消
		Version:     1,
		ProjectID:   projectID1, // 设置正确的项目ID
	}

	task2 := &entity.TrainDetailEntity{
		TrainID:     trainID2,
		UserID:      userID,
		TrainStatus: int32(types.Succeed), // 终态，不能取消
		Version:     1,
		ProjectID:   projectID2, // 设置正确的项目ID
	}

	task3 := &entity.TrainDetailEntity{
		TrainID:     trainID3,
		UserID:      userID + 1,           // 不同用户
		TrainStatus: int32(types.Running), // 非终态，可以取消（因为有权限）
		Version:     1,
		ProjectID:   projectID3, // 设置正确的项目ID
	}

	// 设置mock期望
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID1).Return(task1, nil).Once()
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID2).Return(task2, nil).Once()
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID3).Return(task3, nil).Once()

	// 执行测试
	tasks, failedJobIDs, _, err := manager.FilterTasksForCancel(
		context.Background(),
		trainIDs,
		allowedProjects, // 传递正确的项目ID列表
	)

	// 验证结果
	assert.NoError(t, err)
	assert.Len(t, tasks, 2)                             // 有两个任务符合取消条件
	assert.Contains(t, tasks, task1)                    // task1符合条件
	assert.Contains(t, tasks, task3)                    // task3符合条件
	assert.Len(t, failedJobIDs, 1)                      // 一个任务不符合取消条件
	assert.Contains(t, failedJobIDs, trainID2.String()) // task2因为是终态而失败

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_FilterTasksForCancel_WithPermission(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()
	trainIDs := []types.UUID{trainID1, trainID2}

	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()

	userID := int64(100)
	// 传递允许的项目ID列表
	allowedProjects := types.UUIDList{projectID1, projectID2}

	// 模拟GetTrainDetailLite的返回值
	task1 := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		TrainID:     trainID1,
		UserID:      userID + 1,           // 不同用户，但有权限
		TrainStatus: int32(types.Running), // 非终态，可以取消
		Version:     1,
		ProjectID:   projectID1, // 设置正确的项目ID
	}

	task2 := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        2,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		TrainID:     trainID2,
		UserID:      userID + 1,           // 不同用户，但有权限
		TrainStatus: int32(types.Succeed), // 终态，不能取消
		Version:     1,
		ProjectID:   projectID2, // 设置正确的项目ID
	}

	// 设置mock期望
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID1).Return(task1, nil).Once()
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID2).Return(task2, nil).Once()

	// 执行测试
	tasks, failedJobIDs, _, err := manager.FilterTasksForCancel(
		context.Background(),
		trainIDs,
		allowedProjects, // 传递正确的项目ID列表
	)

	// 验证结果
	assert.NoError(t, err)
	assert.Len(t, tasks, 1)                             // 有一个任务符合取消条件
	assert.Contains(t, tasks, task1)                    // task1符合条件（非终态且有权限）
	assert.Len(t, failedJobIDs, 1)                      // 一个任务不符合取消条件
	assert.Contains(t, failedJobIDs, trainID2.String()) // task2因为是终态而失败

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_FilterTasksForCancel_AdminMode(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}

	trainID1 := types.NewUUID()
	trainID2 := types.NewUUID()
	trainIDs := []types.UUID{trainID1, trainID2}

	projectID1 := types.NewUUID()
	projectID2 := types.NewUUID()

	userID := int64(100)
	// 管理员模式，传递允许的项目ID列表
	allowedProjects := types.UUIDList{projectID1, projectID2}

	// 模拟GetTrainDetailLite的返回值
	task1 := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        1,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		TrainID:     trainID1,
		UserID:      userID + 1,           // 不同用户
		TrainStatus: int32(types.Running), // 非终态，可以取消
		Version:     1,
		ProjectID:   projectID1, // 设置正确的项目ID
	}

	task2 := &entity.TrainDetailEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        2,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		TrainID:     trainID2,
		UserID:      userID + 1,           // 不同用户
		TrainStatus: int32(types.Succeed), // 终态，不能取消
		Version:     1,
		ProjectID:   projectID2, // 设置正确的项目ID
	}

	// 设置mock期望
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID1).Return(task1, nil).Once()
	mockTrainRepo.On("GetLite", mock.Anything, mock.Anything, trainID2).Return(task2, nil).Once()

	// 执行测试
	tasks, failedJobIDs, _, err := manager.FilterTasksForCancel(
		context.Background(),
		trainIDs,
		allowedProjects, // 传递正确的项目ID列表
	)

	// 验证结果
	assert.NoError(t, err)
	assert.Len(t, tasks, 1)                             // 只有一个任务符合取消条件
	assert.Contains(t, tasks, task1)                    // task1符合条件（非终态且有权限）
	assert.Len(t, failedJobIDs, 1)                      // 一个任务不符合取消条件
	assert.Contains(t, failedJobIDs, trainID2.String()) // task2因为是终态而失败

	mockTrainRepo.AssertExpectations(t)
}

func TestTrainTaskManager_BuildEntityFromFineTuneRequest(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 构造请求
	req := &pb.CreateFinetunesTaskRequest{}
	req.Header = &pbcommon.Header{}
	req.Header.User = &pbcommon.User{}
	req.Header.User.Id = 100
	req.Header.Context = &pbcommon.Context{}
	req.Header.Context.ProjectId = "550e8400-e29b-41d4-a716-446655440000"
	req.Header.Context.OrganizationId = "660e8400-e29b-41d4-a716-446655440000"
	req.Name = "test_fine_tune_task"
	req.Description = "test fine_tune task description"
	req.FineTuneType = "sft"
	req.FineTuneParameterStrategy = "default"

	// 执行测试
	detailEntity := BuildEntityFromFineTuneRequest(req)

	// 验证结果
	assert.NotNil(t, detailEntity)
	assert.Equal(t, req.Name, detailEntity.Name)
	assert.Equal(t, req.Description, detailEntity.Description)
	assert.Equal(t, req.Header.User.Id, detailEntity.UserID)
	assert.Equal(t, req.Header.Context.ProjectId, detailEntity.ProjectID.String())
	assert.Equal(t, req.Header.Context.OrganizationId, detailEntity.OrganizationID.String())
	assert.Equal(t, "finetunes", detailEntity.JobType)
	assert.Equal(t, "PyTorchJob", detailEntity.TrainFramework) // v1.PyTorchJobKind
	assert.Equal(t, req.FineTuneType, detailEntity.FineTuneType)
	assert.Equal(t, req.FineTuneParameterStrategy, detailEntity.FineTuneParameterStrategy)
	assert.Equal(t, int32(0), detailEntity.TrainStatus) // types.Init
	assert.Equal(t, 1, detailEntity.Version)
	assert.Equal(t, 0, detailEntity.RetryCount)
}

func TestTrainTaskManager_BuildEntityFromTrainRequest(t *testing.T) {
	mockTrainRepo := new(MockTrainServiceRepo)
	mockMetricsRepo := new(MockMetricsServiceRepo)

	manager := &TrainTaskManager{
		trainRepo:   mockTrainRepo,
		metricsRepo: mockMetricsRepo,
	}
	_ = manager // Suppress unused variable warning

	// 构造请求
	req := &pb.CreateTrainingsTaskRequest{}
	req.Header = &pbcommon.Header{}
	req.Header.User = &pbcommon.User{}
	req.Header.User.Id = 100
	req.Header.Context = &pbcommon.Context{}
	req.Header.Context.ProjectId = "550e8400-e29b-41d4-a716-446655440000"
	req.Header.Context.OrganizationId = "660e8400-e29b-41d4-a716-446655440000"
	req.Name = "test_training_task"
	req.Description = "test training task description"
	req.TrainFramework = "pytorch"

	// 执行测试
	detailEntity := BuildEntityFromTrainRequest(req)

	// 验证结果
	assert.NotNil(t, detailEntity)
	assert.Equal(t, req.Name, detailEntity.Name)
	assert.Equal(t, req.Description, detailEntity.Description)
	assert.Equal(t, req.Header.User.Id, detailEntity.UserID)
	assert.Equal(t, req.Header.Context.ProjectId, detailEntity.ProjectID.String())
	assert.Equal(t, req.Header.Context.OrganizationId, detailEntity.OrganizationID.String())
	assert.Equal(t, "trainings", detailEntity.JobType)
	assert.Equal(t, req.TrainFramework, detailEntity.TrainFramework)
	assert.Equal(t, int32(0), detailEntity.TrainStatus) // types.Init
	assert.Equal(t, 1, detailEntity.Version)
	assert.Equal(t, 0, detailEntity.RetryCount)
}
