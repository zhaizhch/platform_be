package service

import (
	"context"
	stderrors "errors"
	"testing"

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
)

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
				State:        "1,2,3",
				MachineModel: "gpu-model",
				DeployMode:   "1",
				UserId:       userID,
				Paging:       &commonpb.PagingRequest{Page: 1, PageSize: 10},
			},
			expectErr: false,
			validate: func(t *testing.T, params *api.ServingTaskQueryParams) {
				assert.Equal(t, "test-task", params.Name)
				assert.Equal(t, userID, params.CreatorID)
				assert.Len(t, params.States, 3)
				assert.Contains(t, params.States, api.ServingTaskState(1))
				assert.Contains(t, params.States, api.ServingTaskState(2))
				assert.Contains(t, params.States, api.ServingTaskState(3))
				assert.Equal(t, "gpu-model", params.MachineModel)
				assert.Equal(t, "1", params.DeployMode)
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
				UserId: userID,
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
				UserId: 456, // different user ID
				Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
			},
			expectErr: true,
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
			RuntimeName:  "test-runtime",
			RuntimeImage: "test-image:latest",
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

		updatedTask := buildServingTaskUpdateParams(req, oldTask)

		assert.NotNil(t, updatedTask)
		assert.Equal(t, req.Name, updatedTask.Name)
		assert.Equal(t, *req.Description, updatedTask.Description)
		assert.Equal(t, req.DesiredReplicas, updatedTask.DesiredReplicas)
		assert.Equal(t, req.DeployMode, updatedTask.DeployMode)

		// 验证状态重置
		assert.Equal(t, int32(api.ServingTaskStateNotDeployed), updatedTask.State)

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

		updatedTask := buildServingTaskUpdateParams(req, oldTask)

		assert.NotNil(t, updatedTask)
		// 验证模型ID保持不变，只更新版本
		assert.Equal(t, oldTask.ModelInfo.ID.String(), updatedTask.ModelInfo.ID.String())
		assert.Equal(t, req.ModelRev, updatedTask.ModelInfo.Revision.String())

		// 验证其他字段保持不变
		assert.Equal(t, oldTask.Name, updatedTask.Name)
		assert.Equal(t, oldTask.DesiredReplicas, updatedTask.DesiredReplicas)
	})

	t.Run("Failure - Nil request", func(t *testing.T) {
		result := buildServingTaskUpdateParams(nil, oldTask)
		assert.Nil(t, result)
	})

	t.Run("Failure - Nil old task", func(t *testing.T) {
		req := &pb.UpdateServingTaskRequest{
			Id:   taskID.String(),
			Name: "new-task",
		}

		result := buildServingTaskUpdateParams(req, nil)
		assert.Nil(t, result)
	})
}

// TestValidateHeaderScenarios 测试各种Header验证场景
func TestValidateHeaderScenarios(t *testing.T) {
	userID := int64(123)
	projectID := types.NewUUID().String()
	// TODO - uncomment when fixed
	// orgID := types.NewUUID().String()

	t.Run("Valid header", func(t *testing.T) {
		header := &commonpb.Header{
			User: &commonpb.User{Id: userID, Username: "testuser"},
			Context: &commonpb.Context{
				ProjectId: projectID,
			},
		}

		err := types.ValidateHeader(header, true, false, false, true)
		assert.NoError(t, err)
	})

	t.Run("Missing user", func(t *testing.T) {
		header := &commonpb.Header{
			Context: &commonpb.Context{
				ProjectId: projectID,
			},
		}

		err := types.ValidateHeader(header, true, false, false, true)
		assert.Error(t, err)
	})

	t.Run("Missing context", func(t *testing.T) {
		header := &commonpb.Header{
			User: &commonpb.User{Id: userID, Username: "testuser"},
		}

		err := types.ValidateHeader(header, true, false, false, true)
		assert.Error(t, err)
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
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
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
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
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

		mockTaskMgr.On("ListServingTask", mock.Anything, mock.Anything, mock.Anything).Return(mockTasks, int64(1), nil)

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
			UserId: 456, // different user
			Paging: &commonpb.PagingRequest{Page: 1, PageSize: 10},
		}

		resp, err := s.ListServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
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
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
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

		mockTaskMgr.On("GetServingTask", mock.Anything, mock.Anything, taskID).Return(mockTask, nil)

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

		mockTaskMgr.On("GetServingTask", mock.Anything, mock.Anything, taskID).Return(nil, api.ErrNotFound)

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

		mockTaskMgr.On("GetServingTask", mock.Anything, mock.Anything, taskID).Return(nil, api.ErrPermissionDenied)

		resp, err := s.GetServingTask(context.Background(), req)

		assert.Error(t, err)
		assert.Nil(t, resp)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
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
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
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

		mockTaskMgr.On("GetServingTask", mock.Anything, mock.Anything, taskID).Return(mockTask, nil)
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

		mockTaskMgr.On("GetServingTask", mock.Anything, mock.Anything, taskID).Return(nil, api.ErrNotFound)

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

		mockTaskMgr.On("GetServingTask", mock.Anything, mock.Anything, taskID).Return(mockTask, nil)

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
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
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

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, mock.Anything, taskID).Return(mockTaskPO, nil)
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

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, mock.Anything, taskID).Return(nil, api.ErrNotFound)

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

		mockTaskMgr.On("GetServingTaskPO", mock.Anything, mock.Anything, taskID).Return(mockTaskPO, nil)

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

// TestUnimplementedMethods 测试未实现的方法返回Unimplemented错误
func TestUnimplementedMethods(t *testing.T) {
	mockTaskMgr := &MockServingTaskUsecase{}
	mockSvcMgr := &MockInferServiceUsecase{}
	s := &Service{
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
	}

	t.Run("DeleteScopedServingTask", func(t *testing.T) {
		resp, err := s.DeleteScopedServingTask(context.Background(), &pb.ScopedInferenceResourceOpRequest{})
		assert.Nil(t, resp)
		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.Unimplemented, rpcErr.ErrorCode)
	})

	t.Run("ScaleServingTask", func(t *testing.T) {
		resp, err := s.ScaleServingTask(context.Background(), &pb.ScaleServingTaskRequest{})
		assert.Nil(t, resp)
		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.Unimplemented, rpcErr.ErrorCode)
	})

	t.Run("CancelScaleServingTask", func(t *testing.T) {
		resp, err := s.CancelScaleServingTask(context.Background(), &pb.InferenceResourceOpRequest{})
		assert.Nil(t, resp)
		assert.Error(t, err)
		rpcErr := &errors.RPCError{}
		ok := stderrors.As(err, &rpcErr)
		assert.True(t, ok)
		assert.Equal(t, codes.Unimplemented, rpcErr.ErrorCode)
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
		taskMgr: mockTaskMgr,
		svcMgr:  mockSvcMgr,
		client:  client.NewFakeExternalClient(),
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
