package handler

import (
	"context"
	"errors"
	"testing"

	commonApi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockWorkspaceManager 是WorkspaceManagerInterface的mock实现
type MockWorkspaceManager struct {
	mock.Mock
}

func (m *MockWorkspaceManager) GetWorkspaceDetail(
	ctx context.Context,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, workspaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceManager) GetWorkspaceLite(
	ctx context.Context,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, workspaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceManager) BatchGetLite(
	ctx context.Context,
	workspaceIDs []types.UUID,
) ([]*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, workspaceIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceManager) ListWorkspaces(
	ctx context.Context,
	params *commonApi.WorkspaceServiceQueryParams,
) ([]*entity.WorkspaceJobsEntity, int64, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, 0, args.Error(2)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Get(1).(int64), args.Error(2)
}

func (m *MockWorkspaceManager) DeleteWorkspace(
	ctx context.Context,
	workspace *entity.WorkspaceJobsEntity,
) error {
	args := m.Called(ctx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceManager) BatchDeleteWorkspaces(
	ctx context.Context,
	workspaces []*entity.WorkspaceJobsEntity,
) ([]string, error) {
	args := m.Called(ctx, workspaces)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockWorkspaceManager) AddWorkspace(
	ctx context.Context,
	workspace *entity.WorkspaceJobsEntity,
) error {
	args := m.Called(ctx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceManager) UpdateWorkspace(
	ctx context.Context,
	workspace *entity.WorkspaceJobsEntity,
) error {
	args := m.Called(ctx, workspace)
	return args.Error(0)
}

func (m *MockWorkspaceManager) BatchUpdateWorkspaces(
	ctx context.Context,
	workspaces []*entity.WorkspaceJobsEntity,
	status int32,
) ([]string, error) {
	args := m.Called(ctx, workspaces, status)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func TestNewWorkspaceHandler(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)

	// 创建 mock 的 GRPCClients
	mockGRPCClients := &traininternalapi.GRPCClients{}

	// 测试正常创建 handler
	handler, err := NewWorkspaceHandler(
		mockWorkspaceMgr,
		nil,             // db
		mockGRPCClients, // grpcClients
		nil,             // factory
	)

	// 应该成功创建 handler，即使某些依赖为 nil
	assert.NoError(t, err)
	assert.NotNil(t, handler)
	assert.Equal(t, mockWorkspaceMgr, handler.workspaceMgr)
}

func TestWorkspaceHandler_CreateWorkspace_Success(t *testing.T) {
	// 创建mock manager实例
	mockWorkspaceMgr := new(MockWorkspaceManager)

	// 创建handler实例（注意：由于需要真实的数据库和gRPC连接，这里我们只测试逻辑部分）
	// 在实际测试中，你可能需要使用集成测试或者mock更多的依赖
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
		db:           nil, // 在实际使用中需要真实的db连接
	}

	// 构建一个有效的请求
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 123,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
			Trace: &pbcommon.Trace{
				Id: "test-trace-id",
			},
		},
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			Description:   "Test workspace description",
			EnvType:       "jupyter",
			TtlHours:      24,
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId:  queueID.String(),
				Priority: "normal",
				Envs: map[string]string{
					"TEST_ENV": "value",
				},
			},
		},
	}

	// 由于CreateWorkspace依赖于checkHeaderAndCreatePermissions函数，
	// 该函数需要真实的数据库连接和权限检查，在单元测试中难以完全mock
	// 因此我们主要测试validateCreateWorkspaceRequest和buildWorkspaceEntityFromRequest的逻辑

	// 测试参数校验 - 成功情况
	err := validateCreateWorkspaceRequest(req)
	assert.NoError(t, err)

	// 测试实体构建
	workspaceEntity := handler.buildWorkspaceEntityFromRequest(req, workspaceID, 123)
	assert.NotNil(t, workspaceEntity)
	assert.Equal(t, workspaceID, workspaceEntity.WorkspaceID)
	assert.Equal(t, "test-workspace", workspaceEntity.WorkspaceName)
	assert.Equal(t, "Test workspace description", workspaceEntity.Description)
	assert.Equal(t, "jupyter", workspaceEntity.EnvType)
	assert.Equal(t, int32(24), workspaceEntity.TTLHours)
	assert.Equal(t, int32(1), workspaceEntity.Version)
	assert.Equal(t, int64(123), workspaceEntity.UserID)
	assert.Equal(t, projectID, workspaceEntity.ProjectID)
	assert.Equal(t, orgID, workspaceEntity.OrganizationID)
	assert.Equal(t, queueID, workspaceEntity.RuntimeConfig.QueueID)
	assert.Equal(t, "normal", workspaceEntity.RuntimeConfig.Priority)
	// 由于在CreateWorkspace_Success测试中没有设置StorageConfig，所以这里不验证
	// assert.Equal(t, "/workspace", workspaceEntity.StorageConfig.WorkDirectory)
}

func TestWorkspaceHandler_CreateWorkspace_ValidationErrors(t *testing.T) {
	// 测试config为nil的情况
	req1 := &pb.CreateWorkspaceRequest{
		Config: nil,
	}
	err := validateCreateWorkspaceRequest(req1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "config is required")

	// 测试工作空间名称无效的情况
	req2 := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "", // 空名称
			TtlHours:      24,
		},
	}
	err = validateCreateWorkspaceRequest(req2)
	assert.Error(t, err)

	// 测试TTL无效的情况
	req3 := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			TtlHours:      0, // TTL为0
		},
	}
	err = validateCreateWorkspaceRequest(req3)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "ttl_hours must be greater than 0")

	// 测试TTL为负数的情况
	req4 := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			TtlHours:      -1, // 负数TTL
		},
	}
	err = validateCreateWorkspaceRequest(req4)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "ttl_hours must be greater than 0")
}

func TestWorkspaceHandler_BuildWorkspaceEntityFromRequest(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
	}

	workspaceID := types.NewUUID()
	userID := int64(123)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			Description:   "Test description",
			EnvType:       "vscode",
			TtlHours:      48,
			DatasetsConfig: []*pbcommon.ResourceIdentifier{
				{
					Id:   "dataset-1",
					Name: "Dataset 1",
					Rev:  "v1",
				},
			},
			ModelConfig: []*pbcommon.ResourceIdentifier{
				{
					Id:   "model-1",
					Name: "Model 1",
					Rev:  "latest",
				},
			},
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "image-1",
				Name: "Image 1",
				Rev:  "v2",
			},
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId:  queueID.String(),
				Priority: "high",
				Envs: map[string]string{
					"ENV1": "value1",
					"ENV2": "value2",
				},
				PostCommands: "command1 && command2",
				SaveOutput:   true,
			},
			ResourceConfig: &pb.WorkspaceResourceConfig{
				ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
					"cpu": {
						ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
							CpuCores: 4,
						},
						Replica:  1,
						Priority: "medium",
					},
					"gpu": {
						ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 2,
						},
						Replica:  1,
						Priority: "high",
					},
				},
			},
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/home/workspace",
			},
		},
	}

	request := handler.buildWorkspaceEntityFromRequest(req, workspaceID, userID)

	assert.NotNil(t, request)
	assert.Equal(t, workspaceID, request.WorkspaceID)
	// ServingTaskID 现在不在 buildWorkspaceEntityFromRequest 中生成，而是在其他地方处理
	// assert.NotEmpty(t, request.ServingTaskID)
	assert.Equal(t, userID, request.UserID)
	assert.Equal(t, projectID, request.ProjectID)
	assert.Equal(t, orgID, request.OrganizationID)
	assert.Equal(t, "test-workspace", request.WorkspaceName)
	assert.Equal(t, "Test description", request.Description)
	assert.Equal(t, "vscode", request.EnvType)
	assert.Equal(t, int32(48), request.TTLHours)
	assert.Equal(t, int32(1), request.Version)

	// 验证数据集配置
	assert.Equal(t, 1, len(request.DatasetsConfig))
	assert.Equal(t, "dataset-1", request.DatasetsConfig[0].ID)
	assert.Equal(t, "Dataset 1", request.DatasetsConfig[0].Name)
	assert.Equal(t, "v1", request.DatasetsConfig[0].Rev)

	// 验证模型配置
	assert.Equal(t, 1, len(request.ModelConfig))
	assert.Equal(t, "model-1", request.ModelConfig[0].ID)
	assert.Equal(t, "Model 1", request.ModelConfig[0].Name)
	assert.Equal(t, "latest", request.ModelConfig[0].Rev)

	// 验证镜像配置
	assert.Equal(t, "image-1", request.ImageConfig.ID)
	assert.Equal(t, "Image 1", request.ImageConfig.Name)
	assert.Equal(t, "v2", request.ImageConfig.Rev)

	// 验证运行时配置
	assert.Equal(t, queueID, request.RuntimeConfig.QueueID)
	assert.Equal(t, "high", request.RuntimeConfig.Priority)
	assert.Equal(t, "value1", request.RuntimeConfig.Envs["ENV1"])
	assert.Equal(t, "value2", request.RuntimeConfig.Envs["ENV2"])
	assert.Equal(t, "command1 && command2", request.RuntimeConfig.PostCommands)
	assert.True(t, request.RuntimeConfig.SaveOutput)

	// 验证资源配置
	assert.NotNil(t, request.ResourceConfig)
	assert.Equal(t, 2, len(request.ResourceConfig))
	assert.Contains(t, request.ResourceConfig, "cpu")
	assert.Contains(t, request.ResourceConfig, "gpu")

	// 验证存储配置
	assert.Equal(t, "/home/workspace", request.StorageConfig.WorkDirectory)
}

func TestWorkspaceHandler_DealManagerError(t *testing.T) {
	// 测试ErrNotFound的情况
	err1 := dealManagerError(commonApi.ErrNotFound)
	assert.Error(t, err1)
	assert.Contains(t, err1.Error(), "failed to get workspace")

	// 测试ErrAlreadyExists的情况
	err2 := dealManagerError(commonApi.ErrAlreadyExists)
	assert.Error(t, err2)
	assert.Contains(t, err2.Error(), "failed to get workspace")

	// 测试其他错误的情况
	err3 := dealManagerError(errors.New("some other error"))
	assert.Error(t, err3)
	assert.Contains(t, err3.Error(), "failed to get workspace")
}

func TestConvertResourceConfig(t *testing.T) {
	// 测试正常转换
	config := &pb.WorkspaceResourceConfig{
		ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
			"cpu": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					CpuCores: 4,
				},
				Replica:  1,
				Priority: "medium",
			},
			"gpu": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 2,
				},
				Replica:  1,
				Priority: "high",
			},
			"mem": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					HostMemMib: 8192,
				},
				Replica:  1,
				Priority: "low",
			},
		},
	}
	result := convertResourceConfig(config)
	assert.NotNil(t, result)
	assert.Equal(t, 3, len(result))

	// 测试nil输入
	resultNil := convertResourceConfig(nil)
	assert.NotNil(t, resultNil)
	assert.Equal(t, 0, len(resultNil))
}

func TestConvertResourceIdentifiersToAPI(t *testing.T) {
	// 测试正常转换
	configs := []*pbcommon.ResourceIdentifier{
		{
			Id:   "id-1",
			Name: "Name 1",
			Rev:  "v1",
		},
		{
			Id:   "id-2",
			Name: "Name 2",
			Rev:  "v2",
		},
	}
	result := convertResourceIdentifiersToAPI(configs)
	assert.NotNil(t, result)
	assert.Equal(t, 2, len(result))
	assert.Equal(t, "id-1", result[0].ID)
	assert.Equal(t, "Name 1", result[0].Name)
	assert.Equal(t, "v1", result[0].Rev)
	assert.Equal(t, "id-2", result[1].ID)
	assert.Equal(t, "Name 2", result[1].Name)
	assert.Equal(t, "v2", result[1].Rev)

	// 测试空列表
	resultEmpty := convertResourceIdentifiersToAPI([]*pbcommon.ResourceIdentifier{})
	assert.NotNil(t, resultEmpty)
	assert.Equal(t, 0, len(resultEmpty))

	// 测试nil输入
	resultNil := convertResourceIdentifiersToAPI(nil)
	assert.NotNil(t, resultNil)
	assert.Equal(t, 0, len(resultNil))
}

func TestConvertSingleResourceIdentifierToAPI(t *testing.T) {
	// 测试正常转换
	config := &pbcommon.ResourceIdentifier{
		Id:   "test-id",
		Name: "Test Name",
		Rev:  "v1.0",
	}
	result := convertSingleResourceIdentifierToAPI(config)
	assert.Equal(t, "test-id", result.ID)
	assert.Equal(t, "Test Name", result.Name)
	assert.Equal(t, "v1.0", result.Rev)

	// 测试nil输入
	resultNil := convertSingleResourceIdentifierToAPI(nil)
	assert.Equal(t, "", resultNil.ID)
	assert.Equal(t, "", resultNil.Name)
	assert.Equal(t, "", resultNil.Rev)
}

func TestBuildTaskRequest(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 123,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			Description:   "Test workspace for task request",
			EnvType:       "jupyter",
			ServicePort:   8888,
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "test-image",
				Name: "Test Image",
				Rev:  "v1",
			},
			ModelConfig: []*pbcommon.ResourceIdentifier{
				{
					Id:   "model-1",
					Name: "Test Model",
					Rev:  "latest",
				},
			},
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId:  queueID.String(),
				Priority: "high",
				Envs: map[string]string{
					"TEST_ENV": "value",
				},
			},
			ResourceConfig: &pb.WorkspaceResourceConfig{
				ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
					"gpu": {
						ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 2,
						},
						Replica:  1,
						Priority: "high",
					},
				},
			},
		},
	}

	taskRequest := buildTaskRequest(req, workspaceID)

	assert.NotNil(t, taskRequest)
	assert.Equal(t, "test-workspace", taskRequest.Name)
	assert.Equal(t, "Test workspace for task request", taskRequest.Description)
	assert.Equal(t, int32(1), taskRequest.DesiredReplicas) // 应该使用常量 DefaultDesiredReplicas
	assert.Equal(t, int32(2), taskRequest.DeployMode)      // 应该使用常量 DeployModeNonDistributedWithGPU (因为有GPU)
	assert.Equal(t, int32(210), taskRequest.TaskType)      // 应该使用常量 TaskTypeApp
	assert.Equal(t, "model-1", taskRequest.ModelId)
	assert.Equal(t, "latest", taskRequest.ModelRev)

	// 验证 ServingConfig
	assert.NotNil(t, taskRequest.ServingConfig)
	assert.Equal(t, "app-default", taskRequest.ServingConfig.RuntimeName) // 应该使用常量 ServingRuntimeName
	assert.NotNil(t, taskRequest.ServingConfig.CustomBackend)
	assert.Equal(
		t,
		"custom",
		taskRequest.ServingConfig.CustomBackend.Protocol,
	) // 应该使用常量 CustomBackendProtocol
	assert.Equal(
		t,
		"/",
		taskRequest.ServingConfig.CustomBackend.InferPath,
	) // 应该使用常量 CustomBackendInferPath
	assert.Equal(
		t,
		int32(600),
		taskRequest.ServingConfig.CustomBackend.StartupTimeoutSec,
	) // 应该使用常量 CustomBackendStartupTimeoutSec
	assert.Equal(
		t,
		"passthrough",
		taskRequest.ServingConfig.CustomBackend.AuthMode,
	) // 应该使用常量 CustomBackendAuthMode
	assert.True(
		t,
		taskRequest.ServingConfig.CustomBackend.HasUi,
	) // 应该使用常量 CustomBackendHasUI

	// 验证 Entrypoint
	assert.NotNil(t, taskRequest.ServingConfig.CustomBackend.CommandMode)
	entrypoint := taskRequest.ServingConfig.CustomBackend.GetEntrypoint()
	assert.NotNil(t, entrypoint)
	assert.Equal(t, []string{"tini"}, entrypoint.Command)
	assert.Equal(t, []string{"-g", "--", "start.sh", "start-notebook.py"}, entrypoint.Args)

	// 验证 ShareDevMounts
	assert.Equal(t, 1, len(taskRequest.ServingConfig.CustomBackend.ShareDevMounts))
	assert.Equal(
		t,
		"user",
		taskRequest.ServingConfig.CustomBackend.ShareDevMounts[0].Scope,
	) // 应该使用常量 ShareDevMountScope
	assert.Equal(
		t,
		"/workspace/app",
		taskRequest.ServingConfig.CustomBackend.ShareDevMounts[0].MountPath,
	) // 应该使用常量 ShareDevMountPath
}

func TestBuildServingConfig(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 456,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			ServicePort: 9999,
			DatasetsConfig: []*pbcommon.ResourceIdentifier{
				{
					Id:   "dataset-test",
					Name: "Test Dataset",
					Rev:  "v2",
				},
			},
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "image-test",
				Name: "Test Image",
				Rev:  "v1",
			},
		},
	}

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		Envs: map[string]string{
			"ENV1": "value1",
			"ENV2": "value2",
		},
	}

	servingConfig := buildServingConfig(req.Config, runtimeConfig, req, workspaceID)

	assert.NotNil(t, servingConfig)
	assert.Equal(t, "app-default", servingConfig.RuntimeName) // 应该使用常量 ServingRuntimeName
	assert.Equal(t, "", servingConfig.RuntimeFramework)

	// 验证环境变量
	assert.NotNil(t, servingConfig.UserEnvs)
	assert.Equal(t, "value1", servingConfig.UserEnvs["ENV1"])
	assert.Equal(t, "value2", servingConfig.UserEnvs["ENV2"])

	// 验证数据集引用
	assert.Equal(t, 1, len(servingConfig.DatasetRefs))
	assert.Equal(t, "dataset-test", servingConfig.DatasetRefs[0].Id)
	assert.Equal(t, "v2", servingConfig.DatasetRefs[0].Revision)

	// 验证自定义后端配置
	assert.NotNil(t, servingConfig.CustomBackend)
	assert.Equal(t, "image-test", servingConfig.CustomBackend.RuntimeImage)
	assert.Equal(t, int32(9999), servingConfig.CustomBackend.ServicePort)
}

func TestBuildServingConfig_WithNilEnvs(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 789,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			ServicePort: 8080,
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "image-nil-envs",
				Name: "Test Image",
				Rev:  "v1",
			},
		},
	}

	// 测试 runtimeConfig.Envs 为 nil 的情况
	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		Envs: nil,
	}

	servingConfig := buildServingConfig(req.Config, runtimeConfig, req, workspaceID)

	assert.NotNil(t, servingConfig)
	assert.NotNil(t, servingConfig.UserEnvs)
	assert.Equal(t, 0, len(servingConfig.UserEnvs)) // 应该是空的 map，而不是 nil
}

func TestBuildCustomBackendConfig(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 999,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			ServicePort: 7777,
		},
	}

	imageConfig := &pbcommon.ResourceIdentifier{
		Id:   "custom-image",
		Name: "Custom Image",
		Rev:  "v3",
	}

	customBackend := buildCustomBackendConfig(imageConfig, req, workspaceID)

	assert.NotNil(t, customBackend)
	assert.Equal(t, "custom-image", customBackend.RuntimeImage)
	assert.Equal(t, "custom", customBackend.Protocol) // 应该使用常量 CustomBackendProtocol
	assert.Equal(t, "/", customBackend.InferPath)     // 应该使用常量 CustomBackendInferPath
	assert.Equal(t, int32(7777), customBackend.ServicePort)
	assert.Equal(t, int32(600), customBackend.StartupTimeoutSec) // 应该使用常量 CustomBackendStartupTimeoutSec
	assert.Equal(t, "passthrough", customBackend.AuthMode)       // 应该使用常量 CustomBackendAuthMode
	assert.True(t, customBackend.HasUi)                          // 应该使用常量 CustomBackendHasUI

	// 验证 Entrypoint
	assert.NotNil(t, customBackend.CommandMode)
	entrypoint := customBackend.GetEntrypoint()
	assert.NotNil(t, entrypoint)
	assert.Equal(t, []string{"tini"}, entrypoint.Command)
	assert.Equal(t, []string{"-g", "--", "start.sh", "start-notebook.py"}, entrypoint.Args)

	// 验证 ShareDevMounts
	assert.Equal(t, 1, len(customBackend.ShareDevMounts))
	assert.Equal(t, "user", customBackend.ShareDevMounts[0].Scope)               // 应该使用常量 ShareDevMountScope
	assert.Equal(t, "/workspace/app", customBackend.ShareDevMounts[0].MountPath) // 应该使用常量 ShareDevMountPath
	// SubPath 应该包含 workspace ID
	assert.Contains(t, customBackend.ShareDevMounts[0].SubPath, workspaceID.String())
}

func TestBuildCustomBackendConfig_NilImageConfig(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 888,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			ServicePort: 6666,
		},
	}

	// 测试 imageConfig 为 nil 的情况
	customBackend := buildCustomBackendConfig(nil, req, workspaceID)

	assert.Nil(t, customBackend)
}

func TestBuildServingResourceDemand(t *testing.T) {
	queueID := types.NewUUID().String()

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		QueueId:  queueID,
		Priority: "high",
	}

	resourceConfig := &pb.WorkspaceResourceConfig{
		ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
			"gpu": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 4,
					CpuCores:         16,
				},
				Replica:  2,
				Priority: "high",
			},
		},
	}

	demand, _ := buildServingResourceDemand(runtimeConfig, resourceConfig)

	assert.NotNil(t, demand)
	assert.Equal(t, queueID, demand.QueueId)
	assert.Equal(t, "high", demand.Priority)

	// 验证资源模式
	assert.NotNil(t, demand.Mode)
	resourceMode := demand.GetResource()
	assert.NotNil(t, resourceMode)
	assert.Equal(t, int32(2), resourceMode.Nodes) // 应该使用 replica 值
	assert.NotNil(t, resourceMode.ResourcePerNode)
	assert.Equal(t, "A100", resourceMode.ResourcePerNode.MachineModel)
	assert.Equal(t, int32(4), resourceMode.ResourcePerNode.AcceleratorCount)
	assert.Equal(t, int32(16), resourceMode.ResourcePerNode.CpuCores)
}

func TestBuildServingResourceDemand_DefaultReplica(t *testing.T) {
	queueID := types.NewUUID().String()

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		QueueId:  queueID,
		Priority: "medium",
	}

	// 测试 replica 为 0 的情况，应该默认为 1
	resourceConfig := &pb.WorkspaceResourceConfig{
		ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
			"cpu": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					CpuCores: 8,
				},
				Replica:  0, // replica 为 0
				Priority: "medium",
			},
		},
	}

	demand, _ := buildServingResourceDemand(runtimeConfig, resourceConfig)

	assert.NotNil(t, demand)
	resourceMode := demand.GetResource()
	assert.NotNil(t, resourceMode)
	assert.Equal(t, int32(1), resourceMode.Nodes) // 应该默认为 1
}

func TestBuildServingResourceDemand_NilInputs(t *testing.T) {
	// 测试 runtimeConfig 为 nil
	demand1, _ := buildServingResourceDemand(nil, &pb.WorkspaceResourceConfig{})
	assert.Nil(t, demand1)

	// 测试 resourceConfig 为 nil
	demand2, _ := buildServingResourceDemand(&pb.WorkspaceRuntimeConfig{}, nil)
	assert.Nil(t, demand2)

	// 测试 resourceGroups 为空
	demand3, _ := buildServingResourceDemand(
		&pb.WorkspaceRuntimeConfig{},
		&pb.WorkspaceResourceConfig{
			ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{},
		},
	)
	assert.Nil(t, demand3)

	// 测试 ComputingResourceSpec 为 nil
	demand4, _ := buildServingResourceDemand(
		&pb.WorkspaceRuntimeConfig{},
		&pb.WorkspaceResourceConfig{
			ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
				"gpu": {
					ComputingResourceSpec: nil,
				},
			},
		},
	)
	assert.Nil(t, demand4)
}
