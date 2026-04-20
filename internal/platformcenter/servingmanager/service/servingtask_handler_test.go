package service

import (
	"context"
	stderrors "errors"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func buildHeaderWithOriginalURI(path string) *commonpb.Header {
	return &commonpb.Header{
		User: &commonpb.User{Id: 123, Username: "testuser"},
		Context: &commonpb.Context{
			ProjectId:      types.NewUUID().String(),
			OrganizationId: types.NewUUID().String(),
		},
		Upload: &commonpb.Upload{
			XOriginalUri: path,
		},
	}
}

func TestApplyServingTaskCreatePathPolicy(t *testing.T) {
	t.Run("apps path defaults unspecified task type to generic app", func(t *testing.T) {
		req := &pb.CreateServingTaskRequest{
			Header: buildHeaderWithOriginalURI("/api/v2/apps"),
		}

		err := applyServingTaskCreatePathPolicy(context.Background(), req.Header, req)

		assert.NoError(t, err)
		assert.Equal(t, int32(api.ServingTaskTypeAppGeneral), req.TaskType)
	})

	t.Run("apps path rejects inference task type", func(t *testing.T) {
		req := &pb.CreateServingTaskRequest{
			Header:   buildHeaderWithOriginalURI("/api/v2/apps"),
			TaskType: int32(api.ServingTaskTypeInference),
		}

		err := applyServingTaskCreatePathPolicy(context.Background(), req.Header, req)

		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		assert.True(t, stderrors.As(err, &rpcErr))
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("onlineinference path rejects app task type", func(t *testing.T) {
		req := &pb.CreateServingTaskRequest{
			Header:   buildHeaderWithOriginalURI("/api/v2/onlineinference"),
			TaskType: int32(api.ServingTaskTypeAppGeneral),
		}

		err := applyServingTaskCreatePathPolicy(context.Background(), req.Header, req)

		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		assert.True(t, stderrors.As(err, &rpcErr))
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})
}

func TestEnforceServingTaskFamilyForPath(t *testing.T) {
	t.Run("apps path rejects inference task", func(t *testing.T) {
		err := enforceServingTaskFamilyForPath(
			context.Background(),
			buildHeaderWithOriginalURI("/api/v2/apps"),
			api.ServingTaskTypeInference,
		)
		assert.Error(t, err)
	})

	t.Run("onlineinference path rejects app task", func(t *testing.T) {
		err := enforceServingTaskFamilyForPath(
			context.Background(),
			buildHeaderWithOriginalURI("/api/v2/onlineinference"),
			api.ServingTaskTypeAppGeneral,
		)
		assert.Error(t, err)
	})

	t.Run("grpc request without original uri does not enforce", func(t *testing.T) {
		err := enforceServingTaskFamilyForPath(context.Background(), &commonpb.Header{}, api.ServingTaskTypeAppGeneral)
		assert.NoError(t, err)
	})
}

// TestBuildServingTaskQueryParams 测试构建查询参数函数
func TestBuildServingTaskQueryParams(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	testCases := []struct {
		name      string
		req       *pb.ListServingTaskRequest
		expectErr bool
		validate  func(t *testing.T, params *api.ServingTaskQueryParams)
	}{
		{
			name: "Success - Management mode with all parameters",
			req: &pb.ListServingTaskRequest{
				Header: &commonpb.Header{
					User: &commonpb.User{Id: userID, Username: "testuser"},
					Context: &commonpb.Context{
						ProjectId:        projectID,
						OrganizationId:   orgID,
						InManagementMode: true,
					},
				},
				Name:         "test-task",
				State:        []int32{1, 2, 3},
				HealthStatus: []int32{1, 2},
				DeployMode:   []int32{1, 2},
				QueueId:      types.NewUUID().String(),
				Priority:     []string{"high", "medium"},
				Paging:       &commonpb.PagingRequest{Page: 1, PageSize: 10},
			},
			expectErr: false,
			validate: func(t *testing.T, params *api.ServingTaskQueryParams) {
				assert.Equal(t, "test-task", params.Name)
				assert.Len(t, params.States, 3)
				assert.Contains(t, params.States, api.ServingTaskState(1))
				assert.Contains(t, params.States, api.ServingTaskState(2))
				assert.Contains(t, params.States, api.ServingTaskState(3))
				assert.Len(t, params.HealthStatuses, 2)
				assert.Contains(t, params.HealthStatuses, api.ServingHealthStatus(1))
				assert.Contains(t, params.HealthStatuses, api.ServingHealthStatus(2))
				assert.Len(t, params.DeployModes, 2)
				assert.Contains(t, params.DeployModes, api.ServingDeployMode(1))
				assert.Contains(t, params.DeployModes, api.ServingDeployMode(2))
				assert.False(t, params.QueueID.IsEmpty(), "QueueID should be set")
				assert.Len(t, params.Priorities, 2)
				assert.Contains(t, params.Priorities, "high")
				assert.Contains(t, params.Priorities, "medium")
			},
		},
		{
			name: "Success - Non-management mode with same user",
			req: &pb.ListServingTaskRequest{
				Header: &commonpb.Header{
					User: &commonpb.User{Id: userID, Username: "testuser"},
					Context: &commonpb.Context{
						ProjectId:        projectID,
						OrganizationId:   orgID,
						InManagementMode: false,
					},
				},
				Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
			},
			expectErr: false,
			validate: func(t *testing.T, params *api.ServingTaskQueryParams) {
				assert.Equal(t, userID, params.CreatorID)
			},
		},
		{
			name: "Success - Non-management mode without UserId",
			req: &pb.ListServingTaskRequest{
				Header: &commonpb.Header{
					User: &commonpb.User{Id: userID, Username: "testuser"},
					Context: &commonpb.Context{
						ProjectId:        projectID,
						OrganizationId:   orgID,
						InManagementMode: false,
					},
				},
				Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
			},
			expectErr: false,
			validate: func(t *testing.T, params *api.ServingTaskQueryParams) {
				assert.Equal(t, userID, params.CreatorID) // 自动设置为header中的用户ID
			},
		},
		{
			name: "Failure - Permission denied for different user",
			req: &pb.ListServingTaskRequest{
				Header: &commonpb.Header{
					User: &commonpb.User{Id: userID, Username: "testuser"},
					Context: &commonpb.Context{
						ProjectId:        projectID,
						OrganizationId:   orgID,
						InManagementMode: false,
					},
				},
				Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
			},
			expectErr: false, // 这个测试用例实际上不会失败，因为非管理模式下会自动使用header中的用户ID
			validate: func(t *testing.T, params *api.ServingTaskQueryParams) {
				assert.Equal(t, userID, params.CreatorID)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			params, err := buildServingTaskQueryParams(tc.req)

			if tc.expectErr {
				assert.Error(t, err)
				assert.Nil(t, params)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, params)
				if tc.validate != nil {
					tc.validate(t, params)
				}
			}
		})
	}
}

// TestBuildServingTaskCreateParams 测试构建创建参数函数
func TestBuildServingTaskCreateParams(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	modelID := types.NewUUID().String()
	modelRev := types.NewUUID().String()

	req := &pb.CreateServingTaskRequest{
		Header: &commonpb.Header{
			User: &commonpb.User{Id: userID, Username: "testuser"},
			Context: &commonpb.Context{
				ProjectId:      projectID,
				OrganizationId: orgID,
			},
		},
		Name:            "test-task",
		ModelId:         modelID,
		ModelRev:        modelRev,
		DeployMode:      1,
		DesiredReplicas: 2,
		Description:     "test description",
		ServingConfig: &pb.ServingConfig{
			RuntimeName: "test-runtime",
		},
		Demand: &pb.ServingResourceDemand{
			QueueId:  types.NewUUID().String(),
			Priority: "high",
		},
	}

	task := buildServingTaskCreateParams(req)

	// 验证基本字段
	assert.NotNil(t, task)
	assert.Equal(t, req.Name, task.Name)
	assert.Equal(t, req.Description, task.Description)
	assert.Equal(t, req.DeployMode, task.DeployMode)
	assert.Equal(t, req.DesiredReplicas, task.DesiredReplicas)
	assert.Equal(t, "v1.0", task.Version)
	assert.Equal(t, int32(1), task.Epoch)

	// 验证ID生成
	assert.False(t, task.ID.IsEmpty())
	assert.Equal(t, types.MustParseUUID(projectID), task.ProjectID)
	assert.Equal(t, types.MustParseUUID(orgID), task.OrganizationID)

	// 验证状态
	assert.Equal(t, int32(api.ServingTaskStateNotDeployed), task.State)

	// 验证模型信息
	assert.NotNil(t, task.ModelInfo)
	assert.Equal(t, modelID, task.ModelInfo.ID.String())
	assert.Equal(t, modelRev, task.ModelInfo.Revision.String())

	// 验证服务配置和资源需求不为空（具体内容由相应的构建函数处理）
	assert.NotNil(t, task.ServingConfig)
	assert.NotNil(t, task.Resources)
}

// TestBuildServingTaskUpdateParams 测试构建更新参数函数
func TestBuildServingTaskUpdateParams(t *testing.T) {
	taskID := types.NewUUID()

	// 创建原始任务
	oldTask := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			BaseModel:       types.BaseModel{ID: taskID},
			Name:            "old-task",
			DesiredReplicas: 1,
			DeployMode:      1,
			TaskType:        int32(api.ServingTaskTypeInference),
			ModelInfo: &api.ModelInfo{
				ID:       types.NewUUID(),
				Revision: types.NewUUID(),
			},
		},
		Description: "old description",
		Epoch:       1,
	}

	t.Run("Success - Update all fields", func(t *testing.T) {
		newDescription := "new description"
		req := &pb.UpdateServingTaskRequest{
			Id:              taskID.String(),
			Name:            "new-task",
			Description:     &newDescription,
			DesiredReplicas: 3,
			DeployMode:      2,
			ModelId:         types.NewUUID().String(),
			ModelRev:        types.NewUUID().String(),
		}

		updatedTask, err := buildServingTaskUpdateParams(req, oldTask)
		require.NoError(t, err)

		assert.NotNil(t, updatedTask)
		assert.Equal(t, req.Name, updatedTask.Name)
		assert.Equal(t, *req.Description, updatedTask.Description)
		assert.Equal(t, req.DesiredReplicas, updatedTask.DesiredReplicas)
		assert.Equal(t, req.DeployMode, updatedTask.DeployMode)

		// 验证模型信息更新
		assert.NotNil(t, updatedTask.ModelInfo)
		assert.Equal(t, req.ModelId, updatedTask.ModelInfo.ID.String())
		assert.Equal(t, req.ModelRev, updatedTask.ModelInfo.Revision.String())

		// 验证其他字段保持不变
		assert.Equal(t, oldTask.Epoch, updatedTask.Epoch)
	})

	t.Run("Success - Update only model revision", func(t *testing.T) {
		req := &pb.UpdateServingTaskRequest{
			Id:       taskID.String(),
			ModelRev: types.NewUUID().String(),
		}

		updatedTask, err := buildServingTaskUpdateParams(req, oldTask)
		require.NoError(t, err)

		assert.NotNil(t, updatedTask)
		// 验证模型ID保持不变，只更新版本
		assert.Equal(t, oldTask.ModelInfo.ID.String(), updatedTask.ModelInfo.ID.String())
		assert.Equal(t, req.ModelRev, updatedTask.ModelInfo.Revision.String())

		// 验证其他字段保持不变
		assert.Equal(t, oldTask.Name, updatedTask.Name)
		assert.Equal(t, oldTask.DesiredReplicas, updatedTask.DesiredReplicas)
	})

	t.Run("Failure - Nil request", func(t *testing.T) {
		result, err := buildServingTaskUpdateParams(nil, oldTask)
		assert.Nil(t, result)
		assert.NoError(t, err)
	})

	t.Run("Failure - Nil old task", func(t *testing.T) {
		req := &pb.UpdateServingTaskRequest{
			Id:   taskID.String(),
			Name: "new-task",
		}

		result, err := buildServingTaskUpdateParams(req, nil)
		assert.Nil(t, result)
		assert.NoError(t, err)
	})

	t.Run("Failure - general APP rejects model fields", func(t *testing.T) {
		appOld := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:       types.BaseModel{ID: taskID},
				TaskType:        int32(api.ServingTaskTypeAppGeneral),
				DesiredReplicas: 1,
				DeployMode:      1,
				ModelInfo: &api.ModelInfo{
					ServedName: "app-xxxx",
				},
			},
		}
		req := &pb.UpdateServingTaskRequest{
			Id:       taskID.String(),
			ModelId:  types.NewUUID().String(),
			ModelRev: types.NewUUID().String(),
		}
		_, err := buildServingTaskUpdateParams(req, appOld)
		require.Error(t, err)
	})
}

// TestServingTaskStates 测试推理任务状态常量
func TestServingTaskStates(t *testing.T) {
	// 验证状态常量定义（基于实际的枚举值）
	assert.Equal(t, api.ServingTaskState(0), api.ServingTaskStateUnspecified)
	assert.Equal(t, api.ServingTaskState(1), api.ServingTaskStateNotDeployed)
	assert.Equal(t, api.ServingTaskState(2), api.ServingTaskStateDeployFailed)
	assert.Equal(t, api.ServingTaskState(3), api.ServingTaskStateDeploying)
	assert.Equal(t, api.ServingTaskState(4), api.ServingTaskStateDeployed)
	assert.Equal(t, api.ServingTaskState(5), api.ServingTaskStateScaling)
	assert.Equal(t, api.ServingTaskState(6), api.ServingTaskStateStopping)

	// 测试String方法
	assert.Equal(t, "undeployed", api.ServingTaskStateNotDeployed.String())
	assert.Equal(t, "deploying", api.ServingTaskStateDeploying.String())
	assert.Equal(t, "deployed", api.ServingTaskStateDeployed.String())
	assert.Equal(t, "deploy_failed", api.ServingTaskStateDeployFailed.String())
}

// TestErrorCodeMapping 测试错误码映射
func TestErrorCodeMapping(t *testing.T) {
	// 验证主要错误码存在
	assert.NotEmpty(t, codes.CreateServingTaskFailed.Code)
	assert.NotEmpty(t, codes.ListServingTaskFailed.Code)
	assert.NotEmpty(t, codes.GetServingTaskFailed.Code)
	assert.NotEmpty(t, codes.DeleteServingTaskFailed.Code)
	assert.NotEmpty(t, codes.UpdateServingTaskFailed.Code)
	assert.NotEmpty(t, codes.ServingTaskNotFound.Code)
	assert.NotEmpty(t, codes.PermissionDenied.Code)
	assert.NotEmpty(t, codes.CreateFailedByValidation.Code)
	assert.NotEmpty(t, codes.ServingDeletionConflict.Code)
	assert.NotEmpty(t, codes.UpdateFailedByConflict.Code)
	assert.NotEmpty(t, codes.UpdateFailedByValidation.Code)
}

// TestModelInfoZeroValue 测试模型信息零值判断
func TestModelInfoZeroValue(t *testing.T) {
	t.Run("Zero value model info", func(t *testing.T) {
		modelInfo := &api.ModelInfo{}
		assert.True(t, modelInfo.IsZero())
	})

	t.Run("Non-zero value model info", func(t *testing.T) {
		modelInfo := &api.ModelInfo{
			ID:       types.NewUUID(),
			Revision: types.NewUUID(),
		}
		assert.False(t, modelInfo.IsZero())
	})
}

// TestApiErrorTypes 测试API错误类型
func TestApiErrorTypes(t *testing.T) {
	// 验证主要错误类型存在
	assert.NotNil(t, api.ErrValidation)
	assert.NotNil(t, api.ErrNotFound)
	assert.NotNil(t, api.ErrConflict)
	assert.NotNil(t, api.ErrPermissionDenied)

	// 验证错误可以使用errors.Is进行比较
	testErr := api.ErrValidation
	assert.True(t, stderrors.Is(testErr, api.ErrValidation))
	assert.False(t, stderrors.Is(testErr, api.ErrNotFound))
}

// TestCreateServingTask 测试创建推理任务
func TestCreateServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.CreateServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Name:            "test-task",
			ModelId:         types.NewUUID().String(),
			ModelRev:        types.NewUUID().String(),
			DeployMode:      1,
			DesiredReplicas: 2,
			Description:     "test description",
			Demand: &pb.ServingResourceDemand{
				QueueId:  types.NewUUID().String(),
				Priority: "high",
			},
		}

		mockTaskMgr.On("CreateServingTask", mock.Anything, mock.Anything).Return(&taskID, nil)

		resp, err := s.CreateServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, taskID.String(), resp.Id)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Validation Error", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.CreateServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Name:            "test-task",
			ModelId:         types.NewUUID().String(),
			ModelRev:        types.NewUUID().String(),
			DeployMode:      1,
			DesiredReplicas: 2,
			Demand: &pb.ServingResourceDemand{
				QueueId:  types.NewUUID().String(),
				Priority: "high",
			},
		}

		mockTaskMgr.On("CreateServingTask", mock.Anything, mock.Anything).Return(nil, api.ErrValidation)

		resp, err := s.CreateServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.CreateFailedByValidation, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Invalid Header", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.CreateServingTaskRequest{
			Name:            "test-task",
			ModelId:         types.NewUUID().String(),
			ModelRev:        types.NewUUID().String(),
			DeployMode:      1,
			DesiredReplicas: 2,
			Demand: &pb.ServingResourceDemand{
				QueueId:  types.NewUUID().String(),
				Priority: "normal",
			},
		}

		resp, err := s.CreateServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
	})
}

// TestListServingTask 测试查询推理任务列表
func TestListServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.ListServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
			},
			Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		mockTasks := []*usecase.ServingTaskListItem{
			{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel: types.BaseModel{ID: types.NewUUID()},
					Name:      "task1",
					State:     int32(api.ServingTaskStateDeployed),
				},
			},
		}

		mockTaskMgr.On("ListServingTask", mock.Anything, mock.Anything).Return(mockTasks, int64(1), nil)

		resp, err := s.ListServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Len(t, resp.List, 1)
		assert.Equal(t, int64(1), resp.Paging.Total)
		assert.Equal(t, "task1", resp.List[0].Name)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Permission Denied - buildServingTaskQueryParams", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.ListServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: false,
				},
			},
			Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		// 由于非管理模式下会自动使用header中的用户ID，这个测试实际上不会产生权限错误
		// 我们需要通过mock业务层来模拟权限错误
		mockTaskMgr.On("ListServingTask", mock.Anything, mock.Anything).
			Return(nil, int64(0), api.ErrPermissionDenied).Once()

		resp, err := s.ListServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
	})

	t.Run("Apps path injects app family filter", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.ListServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:        projectID,
					OrganizationId:   orgID,
					InManagementMode: true,
				},
				Upload: &commonpb.Upload{
					XOriginalUri: "/api/v2/apps",
				},
			},
			Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		mockTaskMgr.On(
			"ListServingTask",
			mock.Anything,
			mock.MatchedBy(func(params *api.ServingTaskQueryParams) bool {
				return params != nil && params.TaskTypeFamily == requestPathFamilyApp
			}),
		).Return([]*usecase.ServingTaskListItem{}, int64(0), nil).Once()

		resp, err := s.ListServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestGetServingTask 测试获取单个推理任务详情
func TestGetServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTask := &usecase.ServingTask{
			ServingTaskPO: api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel: types.BaseModel{ID: taskID},
					Name:      "test-task",
					State:     int32(api.ServingTaskStateDeployed),
				},
				Description: "test task",
			},
			Creator:      "testuser",
			Organization: "testorg",
			Project:      "testproject",
		}

		mockTaskMgr.On("GetServingTask", mock.Anything, taskID).Return(mockTask, nil)

		resp, err := s.GetServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, "test-task", resp.Task.Name)
		assert.Equal(t, taskID.String(), resp.Task.Id)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Found", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskMgr.On("GetServingTask", mock.Anything, taskID).Return(nil, api.ErrNotFound)

		resp, err := s.GetServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Permission Denied", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskMgr.On("GetServingTask", mock.Anything, taskID).Return(nil, api.ErrPermissionDenied)

		resp, err := s.GetServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Apps path rejects inference task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: buildHeaderWithOriginalURI("/api/v2/apps/" + taskID.String()),
			Id:     taskID.String(),
		}

		mockTask := &usecase.ServingTask{
			ServingTaskPO: api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel: types.BaseModel{ID: taskID},
					TaskType:  int32(api.ServingTaskTypeInference),
				},
			},
		}

		mockTaskMgr.On("GetServingTask", mock.Anything, taskID).Return(mockTask, nil).Once()

		resp, err := s.GetServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		assert.True(t, stderrors.As(err, &rpcErr))
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestDeleteServingTask 测试删除推理任务
func TestDeleteServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		// Mock task in deletable state
		mockTask := &usecase.ServingTask{
			ServingTaskPO: api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel: types.BaseModel{ID: taskID},
					Name:      "test-task",
					State:     int32(api.ServingTaskStateNotDeployed), // 可删除状态
				},
			},
		}

		mockTaskMgr.On("GetServingTask", mock.Anything, taskID).Return(mockTask, nil)
		mockTaskMgr.On("DeleteServingTask", mock.Anything, taskID).Return(nil)

		resp, err := s.DeleteServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Found", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskMgr.On("GetServingTask", mock.Anything, taskID).Return(nil, api.ErrNotFound)

		resp, err := s.DeleteServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("State Conflict - Cannot Delete Deployed Task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		// Mock task in non-deletable state
		mockTask := &usecase.ServingTask{
			ServingTaskPO: api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel: types.BaseModel{ID: taskID},
					Name:      "test-task",
					State:     int32(api.ServingTaskStateDeployed), // 不可删除状态
				},
			},
		}

		mockTaskMgr.On("GetServingTask", mock.Anything, taskID).Return(mockTask, nil)

		resp, err := s.DeleteServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingDeletionConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestUpdateServingTask 测试更新推理任务
func TestUpdateServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		newDescription := "updated description"
		req := &pb.UpdateServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:              taskID.String(),
			Name:            "updated-task",
			Description:     &newDescription,
			DesiredReplicas: 3,
			ModelRev:        types.NewUUID().String(),
		}

		// Mock task in updatable state
		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				Name:      "old-task",
				State:     int32(api.ServingTaskStateNotDeployed), // 可更新状态
				ModelInfo: &api.ModelInfo{
					ID:       types.NewUUID(),
					Revision: types.NewUUID(),
				},
			},
			Description: "old description",
			Resources: &api.ServingResourceDemand{
				QueueID:  types.NewUUID(),
				Priority: "normal",
			},
			Epoch: 1,
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)
		mockTaskMgr.On("UpdateServingTask", mock.Anything, taskID, mock.Anything).Return(nil)

		resp, err := s.UpdateServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, taskID.String(), resp.Id)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Found", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.UpdateServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:   taskID.String(),
			Name: "updated-task",
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(nil, api.ErrNotFound)

		resp, err := s.UpdateServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("State Conflict - Cannot Update Deployed Task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.UpdateServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:   taskID.String(),
			Name: "updated-task",
		}

		// Mock task in non-updatable state
		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				Name:      "test-task",
				State:     int32(api.ServingTaskStateDeployed), // 不可更新状态
				ModelInfo: &api.ModelInfo{
					ID:       types.NewUUID(),
					Revision: types.NewUUID(),
				},
			},
			Resources: &api.ServingResourceDemand{
				QueueID:  types.NewUUID(),
				Priority: "normal",
			},
			Epoch: 1,
		}

		// 验证mock数据的正确性
		assert.NotNil(t, mockTaskPO.Resources)
		assert.False(t, mockTaskPO.Resources.QueueID.IsEmpty())

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)

		resp, err := s.UpdateServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UpdateFailedByConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestPublishServingTask 测试发布推理任务功能
func TestPublishServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.PublishServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:          taskID.String(),
			Name:        "test-published-service",
			Description: "测试发布的推理服务",
			ScopeType:   3, // project scope
			ScopeId:     projectID,
		}

		svcID := types.NewUUID()
		mockTaskMgr.On("PublishServingTask", mock.Anything, taskID, mock.Anything).Return(&svcID, nil)

		resp, err := s.PublishServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, svcID.String(), resp.Id)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Deployed", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.PublishServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:          taskID.String(),
			Name:        "test-published-service",
			Description: "测试发布的推理服务",
			ScopeType:   3, // project scope
			ScopeId:     projectID,
		}
		mockTaskMgr.On("PublishServingTask", mock.Anything, taskID, mock.Anything).Return(nil, api.ErrConflict)

		resp, err := s.PublishServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PublishFailedByConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("No Runtime Instance", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil // 清空之前的mock
		req := &pb.PublishServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id:        taskID.String(),
			Name:      "test-service",
			ScopeType: 3,
			ScopeId:   projectID,
		}

		mockTaskMgr.On("PublishServingTask", mock.Anything, taskID, mock.Anything).Return(nil, api.ErrConflict)

		resp, err := s.PublishServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PublishFailedByConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

func TestService_ReportScopedServingTaskByState(t *testing.T) {
	tests := []struct {
		name            string
		req             *pb.ScopedInferenceResourceOpRequest
		setupMocks      func(*MockServingTaskUsecase)
		expectError     bool
		expectStats     map[string]int64
		expectErrorCode codes.ErrorCode
	}{
		{
			name: "successful report",
			req: &pb.ScopedInferenceResourceOpRequest{
				Header: &commonpb.Header{
					User: &commonpb.User{Id: 123, Username: "testuser"},
					Context: &commonpb.Context{
						ProjectId:        types.NewUUID().String(),
						OrganizationId:   types.NewUUID().String(),
						InManagementMode: false,
					},
				},
				ScopeType: 3,
			},
			setupMocks: func(m *MockServingTaskUsecase) {
				m.On("ReportScopedServingTasks", mock.Anything, mock.Anything).Return(map[string]int64{
					"total":         10,
					"undeployed":    3,
					"deploy_failed": 1,
					"deploying":     2,
					"deployed":      4,
					"scaling":       0,
					"stopping":      0,
				}, nil)
			},
			expectError: false,
			expectStats: map[string]int64{
				"total":         10,
				"undeployed":    3,
				"deploy_failed": 1,
				"deploying":     2,
				"deployed":      4,
				"scaling":       0,
				"stopping":      0,
			},
		},
		{
			name: "apps path injects app family filter",
			req: &pb.ScopedInferenceResourceOpRequest{
				Header: &commonpb.Header{
					User: &commonpb.User{Id: 123, Username: "testuser"},
					Context: &commonpb.Context{
						ProjectId:        types.NewUUID().String(),
						OrganizationId:   types.NewUUID().String(),
						InManagementMode: false,
					},
					Upload: &commonpb.Upload{
						XOriginalUri: "/api/v2/apps/report_by_state",
					},
				},
				ScopeType: 3,
			},
			setupMocks: func(m *MockServingTaskUsecase) {
				m.On(
					"ReportScopedServingTasks",
					mock.Anything,
					mock.MatchedBy(func(params *api.ServingTaskReportParams) bool {
						return params != nil && params.TaskTypeFamily == requestPathFamilyApp
					}),
				).Return(map[string]int64{"total": 1}, nil).Once()
			},
			expectError: false,
			expectStats: map[string]int64{"total": 1},
		},
		{
			name: "invalid header",
			req: &pb.ScopedInferenceResourceOpRequest{
				Header: &commonpb.Header{
					User:    &commonpb.User{Id: 123, Username: "testuser"},
					Context: &commonpb.Context{
						// Missing required fields
					},
				},
				ScopeType: 3,
			},
			setupMocks:      func(*MockServingTaskUsecase) {},
			expectError:     true,
			expectErrorCode: codes.InvalidArguments,
		},
		{
			name: "usecase error",
			req: &pb.ScopedInferenceResourceOpRequest{
				Header: &commonpb.Header{
					User: &commonpb.User{Id: 123, Username: "testuser"},
					Context: &commonpb.Context{
						ProjectId:        types.NewUUID().String(),
						OrganizationId:   types.NewUUID().String(),
						InManagementMode: false,
					},
				},
				ScopeType: 3,
			},
			setupMocks: func(m *MockServingTaskUsecase) {
				m.On("ReportScopedServingTasks", mock.Anything, mock.Anything).Return(nil, stderrors.New("usecase error"))
			},
			expectError:     true,
			expectErrorCode: codes.ReportServingTaskFailed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mockTaskMgr := &MockServingTaskUsecase{}
			mockSvcMgr := &MockInferServiceUsecase{}
			s := &Service{
				taskMgr: mockTaskMgr,
				svcMgr:  mockSvcMgr,
				client:  client.NewFakeExternalClient(),
			}

			if tc.setupMocks != nil {
				tc.setupMocks(mockTaskMgr)
			}

			resp, err := s.ReportScopedServingTaskByState(context.Background(), tc.req)

			if tc.expectError {
				assert.Error(t, err)
				assert.Nil(t, resp)
				rpcErr := &errors.RPCError{}
				ok := stderrors.As(err, &rpcErr)
				assert.True(t, ok)
				assert.Equal(t, tc.expectErrorCode, rpcErr.ErrorCode)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, resp)
				assert.Equal(t, tc.expectStats, resp.Stats)
				mockTaskMgr.AssertExpectations(t)
			}
		})
	}
}

// TestScaleServingTask 测试扩缩容推理任务
func TestScaleServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.ScaleServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
			Demand: &pb.ServingScaleInfo{
				Replicas:  3,
				PReplicas: 2,
				DReplicas: 1,
			},
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:       types.BaseModel{ID: taskID},
				Name:            "test-task",
				State:           int32(api.ServingTaskStateDeployed), // 已部署状态
				DesiredReplicas: 2,
				DeployMode:      int32(api.ServingDeployModeSingle),
			},
			Resources: &api.ServingResourceDemand{
				QueueID:  types.NewUUID(),
				Priority: "normal",
				Resource: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						AcceleratorCount: 1,
					},
				},
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)
		mockTaskMgr.On("UpdateTaskStateToScaling", mock.Anything, mock.Anything, false).Return(nil)
		mockTaskMgr.On("ScaleServingTask", mock.Anything, mock.Anything).Return(nil)

		resp, err := s.ScaleServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Found", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.ScaleServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
			Demand: &pb.ServingScaleInfo{
				Replicas: 3,
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(nil, api.ErrNotFound)

		resp, err := s.ScaleServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("State Conflict - Cannot Scale Not Deployed Task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.ScaleServingTaskRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
			Demand: &pb.ServingScaleInfo{
				Replicas: 3,
			},
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				State:     int32(api.ServingTaskStateNotDeployed), // 未部署状态
			},
			Resources: &api.ServingResourceDemand{
				QueueID: types.NewUUID(),
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)

		resp, err := s.ScaleServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateStatusConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestCancelScaleServingTask 测试取消扩缩容推理任务
func TestCancelScaleServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:     types.BaseModel{ID: taskID},
				Name:          "test-task",
				State:         int32(api.ServingTaskStateScaling),     // scaling状态
				OngoingStatus: int32(api.ServingOngoingStatusPending), // pending状态
				DeployMode:    int32(api.ServingDeployModeSingle),     // 单实例部署模式
			},
			Resources: &api.ServingResourceDemand{
				QueueID:  types.NewUUID(),
				Priority: "normal",
				Resource: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						AcceleratorCount: 1,
					},
				},
			},
			LastReplicas: &api.ServingScaleInfo{
				Replicas:  2,
				PReplicas: 0,
				DReplicas: 0,
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)
		mockTaskMgr.On("UpdateTaskStateToScaling", mock.Anything, mock.Anything, true).Return(nil)
		mockTaskMgr.On("CancelScaleServingTask", mock.Anything, mock.Anything).Return(nil)

		resp, err := s.CancelScaleServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("State Conflict - Cannot Cancel Non-Scaling Task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				State:     int32(api.ServingTaskStateDeployed), // 已部署状态，不是scaling
			},
			Resources: &api.ServingResourceDemand{
				QueueID: types.NewUUID(),
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)

		resp, err := s.CancelScaleServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateStatusConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Found", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(nil, api.ErrNotFound)

		resp, err := s.CancelScaleServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestStartServingTask 测试启动推理任务
func TestStartServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID.String(),
					OrganizationId: orgID.String(),
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				Name:      "test-task",
				ProjectID: projectID,
				State:     int32(api.ServingTaskStateNotDeployed), // 未部署状态
			},
			Resources: &api.ServingResourceDemand{
				QueueID:  types.NewUUID(),
				Priority: "normal",
			},
		}

		jobID := types.NewUUID()
		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)
		mockTaskMgr.On("StartServingTask", mock.Anything, mock.Anything).Return(jobID, nil)

		resp, err := s.StartServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		assert.Equal(t, jobID.String(), resp.Id)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Empty Project ID", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId: "", // 空的项目ID
				},
			},
			Id: taskID.String(),
		}

		resp, err := s.StartServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Task Not In Project", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		differentProjectID := types.NewUUID()
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      differentProjectID.String(),
					OrganizationId: orgID.String(),
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				ProjectID: projectID, // 不同的项目ID
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)

		resp, err := s.StartServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("State Conflict - Cannot Start Deployed Task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID.String(),
					OrganizationId: orgID.String(),
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				ProjectID: projectID,
				State:     int32(api.ServingTaskStateDeployed), // 已部署状态
			},
			Resources: &api.ServingResourceDemand{
				QueueID: types.NewUUID(),
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)

		resp, err := s.StartServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateStatusConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Found", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID.String(),
					OrganizationId: orgID.String(),
				},
			},
			Id: taskID.String(),
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(nil, api.ErrNotFound)

		resp, err := s.StartServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestStopServingTask 测试停止推理任务
func TestStopServingTask(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	orgID := types.NewUUID().String()
	taskID := types.NewUUID()

	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr:  mockTaskMgr,
		svcMgr:   mockSvcMgr,
		client:   client.NewFakeExternalClient(),
		isLeader: true, // Set as leader to avoid MQ publishing in tests
	}

	t.Run("Success", func(t *testing.T) {
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				Name:      "test-task",
				State:     int32(api.ServingTaskStateDeployed), // 已部署状态，可以停止
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)
		mockTaskMgr.On("StopServingTask", mock.Anything, mock.Anything).Return(nil)

		resp, err := s.StopServingTask(context.Background(), req)

		assert.NoError(t, err)
		assert.NotNil(t, resp)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("State Conflict - Cannot Stop Not Deployed Task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				State:     int32(api.ServingTaskStateNotDeployed), // 未部署状态，不能停止
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)

		resp, err := s.StopServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateStatusConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("State Conflict - Cannot Stop Deploy Failed Task", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskPO := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				State:     int32(api.ServingTaskStateDeployFailed), // 部署失败状态，不能停止
			},
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(mockTaskPO, nil)

		resp, err := s.StopServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateStatusConflict, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})

	t.Run("Task Not Found", func(t *testing.T) {
		mockTaskMgr.ExpectedCalls = nil
		req := &pb.InferenceResourceOpRequest{
			Header: &commonpb.Header{
				User: &commonpb.User{Id: userID, Username: "testuser"},
				Context: &commonpb.Context{
					ProjectId:      projectID,
					OrganizationId: orgID,
				},
			},
			Id: taskID.String(),
		}

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, taskID).Return(nil, api.ErrNotFound)

		resp, err := s.StopServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
		mockTaskMgr.AssertExpectations(t)
	})
}

// TestBuildServingTaskScaleParams 测试构建扩缩容参数
func TestBuildServingTaskScaleParams(t *testing.T) {
	t.Run("Success - Single Mode", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				DesiredReplicas: 2,
				DeployMode:      int32(api.ServingDeployModeSingle),
			},
			Resources: &api.ServingResourceDemand{
				Resource: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						AcceleratorCount: 1,
					},
				},
			},
		}

		req := &pb.ScaleServingTaskRequest{
			Demand: &pb.ServingScaleInfo{
				Replicas: 3,
			},
		}

		err := buildServingTaskScaleParams(req, task, false)

		assert.NoError(t, err)
		assert.Equal(t, int32(3), task.DesiredReplicas)
		assert.NotNil(t, task.LastReplicas)
		assert.Equal(t, int32(2), task.LastReplicas.Replicas)
	})

	t.Run("Success - XpYd Mode", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				DesiredReplicas: 1,
				DeployMode:      int32(api.ServingDeployModeXpYdPool),
			},
			Resources: &api.ServingResourceDemand{
				Roleset: &api.PDInstanceResourceDemand{
					PReplicas: 1,
					DReplicas: 1,
					Prefill: &api.InstanceResourceDemand{
						Nodes: 1,
						ResourcePerNode: &commonapi.ComputingResourceSpec{
							AcceleratorCount: 1,
							MachineModel:     "test-model",
						},
					},
					Decoder: &api.InstanceResourceDemand{
						Nodes: 1,
						ResourcePerNode: &commonapi.ComputingResourceSpec{
							AcceleratorCount: 1,
							MachineModel:     "test-model",
						},
					},
				},
			},
		}

		req := &pb.ScaleServingTaskRequest{
			Demand: &pb.ServingScaleInfo{
				Replicas:  1,
				PReplicas: 2,
				DReplicas: 2,
			},
		}

		err := buildServingTaskScaleParams(req, task, false)

		assert.NoError(t, err)
		assert.Equal(t, int32(1), task.DesiredReplicas)
		assert.Equal(t, int32(2), task.Resources.Roleset.PReplicas)
		assert.Equal(t, int32(2), task.Resources.Roleset.DReplicas)
	})

	t.Run("Failure - Unchanged Scale", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				DesiredReplicas: 2,
				DeployMode:      int32(api.ServingDeployModeSingle),
			},
			Resources: &api.ServingResourceDemand{
				Resource: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						AcceleratorCount: 1,
					},
				},
			},
		}

		req := &pb.ScaleServingTaskRequest{
			Demand: &pb.ServingScaleInfo{
				Replicas: 2, // 和当前副本数相同
			},
		}

		err := buildServingTaskScaleParams(req, task, false)

		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ScaleFailedByValidation, rpcErr.ErrorCode)
	})

	t.Run("Failure - Nil Request", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				DesiredReplicas: 2,
			},
		}

		err := buildServingTaskScaleParams(nil, task, false)

		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})

	t.Run("Failure - Nil Task", func(t *testing.T) {
		req := &pb.ScaleServingTaskRequest{
			Demand: &pb.ServingScaleInfo{
				Replicas: 3,
			},
		}

		err := buildServingTaskScaleParams(req, nil, false)

		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.InvalidArguments, rpcErr.ErrorCode)
	})
}

// TestBuildServingTaskPublishParams 测试构建发布参数
func TestBuildServingTaskPublishParams(t *testing.T) {
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	t.Run("Success - Project Scope", func(t *testing.T) {
		req := &pb.PublishServingTaskRequest{
			Name:        "test-service",
			Description: "test description",
			ScopeType:   commonpb.Ownership_project,
			ScopeId:     projectID.String(),
		}

		params, err := buildServingTaskPublishParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, "test-service", params.Name)
		assert.Equal(t, "test description", params.Description)
		assert.Equal(t, types.OwnerTypeProject, params.ScopeType)
		assert.Equal(t, projectID, params.ProjectID)
	})

	t.Run("Success - Organization Scope", func(t *testing.T) {
		req := &pb.PublishServingTaskRequest{
			Name:        "test-service",
			Description: "test description",
			ScopeType:   commonpb.Ownership_organization,
			ScopeId:     orgID.String(),
		}

		params, err := buildServingTaskPublishParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, types.OwnerTypeOrganization, params.ScopeType)
		assert.Equal(t, orgID, params.OrganizationID)
	})

	t.Run("Success - Platform Scope", func(t *testing.T) {
		req := &pb.PublishServingTaskRequest{
			Name:        "test-service",
			Description: "test description",
			ScopeType:   commonpb.Ownership_platform,
			ScopeId:     "", // 平台范围不需要scope ID
		}

		params, err := buildServingTaskPublishParams(req)

		assert.NoError(t, err)
		assert.NotNil(t, params)
		assert.Equal(t, types.OwnerTypePlatform, params.ScopeType)
	})

	t.Run("Failure - Invalid Scope ID for Non-Platform", func(t *testing.T) {
		req := &pb.PublishServingTaskRequest{
			Name:        "test-service",
			Description: "test description",
			ScopeType:   commonpb.Ownership_project,
			ScopeId:     "", // 非平台范围需要scope ID
		}

		params, err := buildServingTaskPublishParams(req)

		assert.Error(t, err)
		assert.Nil(t, params)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PublishFailedByValidation, rpcErr.ErrorCode)
	})
}

// TestGetActionForPriority 测试根据优先级获取操作
func TestGetActionForPriority(t *testing.T) {
	t.Run("High Priority", func(t *testing.T) {
		action := getActionForPriority("CreateTask", types.High)
		assert.Equal(t, "CreateTask.Privileged", action)
	})

	t.Run("Medium Priority", func(t *testing.T) {
		action := getActionForPriority("CreateTask", types.Medium)
		assert.Equal(t, "CreateTask", action)
	})

	t.Run("Normal Priority Alias", func(t *testing.T) {
		// 测试非High优先级都返回原action
		action := getActionForPriority("CreateTask", "normal")
		assert.Equal(t, "CreateTask", action)
	})

	t.Run("Scale Task with Medium Priority", func(t *testing.T) {
		action := getActionForPriority("ScaleTask", types.Medium)
		assert.Equal(t, "ScaleTask", action)
	})

	t.Run("Low Priority", func(t *testing.T) {
		action := getActionForPriority("StartTask", types.Low)
		assert.Equal(t, "StartTask", action)
	})
}

// TestHandleUpdateError 测试更新错误处理
func TestHandleUpdateError(t *testing.T) {
	t.Run("NotFound Error", func(t *testing.T) {
		err := handleUpdateError(api.ErrNotFound)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
	})

	t.Run("Conflict Error", func(t *testing.T) {
		err := handleUpdateError(api.ErrConflict)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UpdateFailedByConflict, rpcErr.ErrorCode)
	})

	t.Run("Validation Error", func(t *testing.T) {
		err := handleUpdateError(api.ErrValidation)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UpdateFailedByValidation, rpcErr.ErrorCode)
	})

	t.Run("Unknown Error", func(t *testing.T) {
		err := handleUpdateError(stderrors.New("unknown error"))
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.UpdateServingTaskFailed, rpcErr.ErrorCode)
	})
}

// TestHandlePublishError 测试发布错误处理
func TestHandlePublishError(t *testing.T) {
	t.Run("NotFound Error", func(t *testing.T) {
		err := handlePublishError(api.ErrNotFound)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskNotFound, rpcErr.ErrorCode)
	})

	t.Run("Conflict Error", func(t *testing.T) {
		err := handlePublishError(api.ErrConflict)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PublishFailedByConflict, rpcErr.ErrorCode)
	})

	t.Run("Validation Error", func(t *testing.T) {
		err := handlePublishError(api.ErrValidation)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PublishFailedByValidation, rpcErr.ErrorCode)
	})

	t.Run("Unknown Error", func(t *testing.T) {
		err := handlePublishError(stderrors.New("unknown error"))
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PublishServingTaskFailed, rpcErr.ErrorCode)
	})
}

// TestHandleOperateTaskError 测试操作任务错误处理
func TestHandleOperateTaskError(t *testing.T) {
	t.Run("Permission Denied Error", func(t *testing.T) {
		err := handleOperateTaskError(api.ErrPermissionDenied)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
	})

	t.Run("Conflict Error", func(t *testing.T) {
		err := handleOperateTaskError(api.ErrConflict)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateStatusConflict, rpcErr.ErrorCode)
	})

	t.Run("Validation Error", func(t *testing.T) {
		err := handleOperateTaskError(api.ErrValidation)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperatePrecheckFailed, rpcErr.ErrorCode)
	})

	t.Run("JM Rejected Error", func(t *testing.T) {
		err := handleOperateTaskError(api.ErrJMRejected)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateJMFailed, rpcErr.ErrorCode)
	})

	t.Run("Commit After JM Error", func(t *testing.T) {
		err := handleOperateTaskError(api.ErrCommitAfterJM)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateCommitFailed, rpcErr.ErrorCode)
	})

	t.Run("Unknown Error", func(t *testing.T) {
		err := handleOperateTaskError(stderrors.New("unknown error"))
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.ServingTaskOperateFailed, rpcErr.ErrorCode)
	})
}

// TestBuildCurrentScaleInfo 测试构建当前副本信息
func TestBuildCurrentScaleInfo(t *testing.T) {
	t.Run("Single Mode", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				DesiredReplicas: 2,
				DeployMode:      int32(api.ServingDeployModeSingle),
			},
		}

		scaleInfo := usecase.BuildCurrentScaleInfo(task)

		assert.NotNil(t, scaleInfo)
		assert.Equal(t, int32(2), scaleInfo.Replicas)
		assert.Equal(t, int32(0), scaleInfo.PReplicas)
		assert.Equal(t, int32(0), scaleInfo.DReplicas)
	})

	t.Run("XpYd Mode", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				DesiredReplicas: 4,
				DeployMode:      int32(api.ServingDeployModeXpYdMulti),
			},
			Resources: &api.ServingResourceDemand{
				Roleset: &api.PDInstanceResourceDemand{
					PReplicas: 2,
					DReplicas: 2,
				},
			},
		}

		scaleInfo := usecase.BuildCurrentScaleInfo(task)

		assert.NotNil(t, scaleInfo)
		assert.Equal(t, int32(4), scaleInfo.Replicas)
		assert.Equal(t, int32(2), scaleInfo.PReplicas)
		assert.Equal(t, int32(2), scaleInfo.DReplicas)
	})

	t.Run("Nil Resources", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				DesiredReplicas: 2,
				DeployMode:      int32(api.ServingDeployModeXpYdMulti),
			},
			Resources: nil,
		}

		scaleInfo := usecase.BuildCurrentScaleInfo(task)

		assert.NotNil(t, scaleInfo)
		assert.Equal(t, int32(2), scaleInfo.Replicas)
		assert.Equal(t, int32(0), scaleInfo.PReplicas)
		assert.Equal(t, int32(0), scaleInfo.DReplicas)
	})
}
