package handler

import (
	"context"
	"errors"
	"fmt"
	"testing"

	commonApi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/workspaceutil"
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

func (m *MockWorkspaceManager) GetBatchWorkspaces(
	ctx context.Context,
	workspaceIDs []types.UUID,
) ([]*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, workspaceIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*entity.WorkspaceJobsEntity), args.Error(1)
}

func (m *MockWorkspaceManager) GetStats(
	ctx context.Context,
	param *commonApi.WorkspaceServiceQueryParams,
) (*commonApi.WorkspaceStats, error) {
	args := m.Called(ctx, param)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*commonApi.WorkspaceStats), args.Error(1)
}

func (m *MockWorkspaceManager) GetWorkspaceLiteByTaskID(
	ctx context.Context,
	taskID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	args := m.Called(ctx, taskID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*entity.WorkspaceJobsEntity), args.Error(1)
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
			},
			ResourceConfig: &pb.WorkspaceResourceConfig{
				ResourceGroups: &pbcommon.ComputingQuotaItem{
					ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
						MachineModel:     "A100",
						AcceleratorCount: 2,
					},
					Replica:  1,
					Priority: "high",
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

	// 验证资源配置
	assert.NotNil(t, request.ResourceConfig)
	assert.Equal(t, "A100", request.ResourceConfig.ComputingResourceSpec.MachineModel)
	assert.Equal(t, int32(2), request.ResourceConfig.ComputingResourceSpec.AcceleratorCount)

	// 验证存储配置
	assert.Equal(t, "/home/workspace", request.StorageConfig.WorkDirectory)
}

func TestWorkspaceHandler_DealManagerError(t *testing.T) {
	// 创建 handler 实例
	handler := &WorkspaceHandler{}

	// 测试ErrNotFound的情况
	err1 := handler.dealManagerError(commonApi.ErrNotFound)
	assert.Error(t, err1)
	assert.Contains(t, err1.Error(), "failed to get workspace")

	// 测试ErrAlreadyExists的情况
	err2 := handler.dealManagerError(commonApi.ErrAlreadyExists)
	assert.Error(t, err2)
	assert.Contains(t, err2.Error(), "failed to get workspace")

	// 测试其他错误的情况
	err3 := handler.dealManagerError(errors.New("some other error"))
	assert.Error(t, err3)
	assert.Contains(t, err3.Error(), "failed to get workspace")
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
				ResourceGroups: &pbcommon.ComputingQuotaItem{
					ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
						MachineModel:     "A100",
						AcceleratorCount: 2,
					},
					Replica:  1,
					Priority: "high",
				},
			},
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/workspace/app",
			},
		},
	}

	taskRequest := buildTaskRequest(req, workspaceID)

	assert.NotNil(t, taskRequest)
	// Name 现在是 UUID 格式，不再是 workspace 名称
	assert.NotEmpty(t, taskRequest.Name)
	_, err := types.ParseUUID(taskRequest.Name)
	assert.NoError(t, err, "Name 应该是有效的 UUID 格式")
	assert.Equal(t, "Test workspace for task request", taskRequest.Description)
	assert.Equal(
		t,
		workspaceutil.DefaultDesiredReplicas,
		taskRequest.DesiredReplicas,
	) // 应该使用常量 DefaultDesiredReplicas
	assert.Equal(
		t,
		workspaceutil.DeployModeNonDistributedWithGPU,
		taskRequest.DeployMode,
	) // 应该使用常量 DeployModeNonDistributedWithGPU (因为有GPU)
	assert.Equal(t, workspaceutil.TaskTypeApp, taskRequest.TaskType) // 应该使用常量 TaskTypeApp
	assert.Equal(t, "model-1", taskRequest.ModelId)
	assert.Equal(t, "latest", taskRequest.ModelRev)

	// 验证 ServingConfig
	assert.NotNil(t, taskRequest.ServingConfig)
	assert.Equal(
		t,
		workspaceutil.ServingRuntimeName,
		taskRequest.ServingConfig.RuntimeName,
	) // 应该使用常量 ServingRuntimeName
	assert.NotNil(t, taskRequest.ServingConfig.CustomBackend)
	assert.Equal(
		t,
		workspaceutil.CustomBackendProtocol,
		taskRequest.ServingConfig.CustomBackend.Protocol,
	) // 应该使用常量 CustomBackendProtocol
	assert.Equal(
		t,
		workspaceutil.CustomBackendInferPath,
		taskRequest.ServingConfig.CustomBackend.InferPath,
	) // 应该使用常量 CustomBackendInferPath
	assert.Equal(
		t,
		workspaceutil.CustomBackendStartupTimeoutSec,
		taskRequest.ServingConfig.CustomBackend.StartupTimeoutSec,
	) // 应该使用常量 CustomBackendStartupTimeoutSec
	assert.Equal(
		t,
		workspaceutil.CustomBackendAuthMode,
		taskRequest.ServingConfig.CustomBackend.AuthMode,
	) // 应该使用常量 CustomBackendAuthMode
	assert.Equal(
		t,
		workspaceutil.CustomBackendHasUI,
		taskRequest.ServingConfig.CustomBackend.HasUi,
	) // 应该使用常量 CustomBackendHasUI

	// 验证 Entrypoint
	assert.NotNil(t, taskRequest.ServingConfig.CustomBackend.CommandMode)
	entrypoint := taskRequest.ServingConfig.CustomBackend.GetEntrypoint()
	assert.NotNil(t, entrypoint)
	assert.Equal(t, []string{workspaceutil.EntrypointCommand}, entrypoint.Command)
	// 验证启动参数包含 bash -c 和完整的 Jupyter 启动命令
	// 注意：Args 应该为 ["-c", "exec jupyter lab ..."]
	assert.GreaterOrEqual(t, len(entrypoint.Args), 1)
	assert.Equal(t, "-c", entrypoint.Args[0])
	if len(entrypoint.Args) > 1 {
		assert.Contains(t, entrypoint.Args[1], "exec jupyter lab")
		assert.Contains(t, entrypoint.Args[1], "--ip=0.0.0.0")
		assert.Contains(t, entrypoint.Args[1], fmt.Sprintf("--port=%d", req.Config.ServicePort))
		assert.Contains(t, entrypoint.Args[1], "--ServerApp.base_url=${AIPILOT_APP_HTTP_PATH_PREFIX}")
		assert.Contains(t, entrypoint.Args[1], "--allow-root")
	}

	// 验证 ShareDevMounts - 包含个人存储、个人共享存储、conda env 和 conda pkgs 挂载点
	assert.Equal(t, 4, len(taskRequest.ServingConfig.CustomBackend.ShareDevMounts))
	// 个人存储挂载点
	assert.Equal(
		t,
		workspaceutil.ShareDevMountScope,
		taskRequest.ServingConfig.CustomBackend.ShareDevMounts[0].Scope,
	) // 应该使用常量 ShareDevMountScope
	assert.Equal(
		t,
		workspaceutil.ShareDevMountPath,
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
	assert.Equal(t, workspaceutil.ServingRuntimeName, servingConfig.RuntimeName) // 应该使用常量 ServingRuntimeName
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
	// 应该至少包含个人存储路径和个人共享存储路径环境变量
	assert.GreaterOrEqual(t, len(servingConfig.UserEnvs), 2)
	assert.Contains(t, servingConfig.UserEnvs, workspaceutil.EnvWorkspacePersonalStoragePath)
	assert.Contains(t, servingConfig.UserEnvs, workspaceutil.EnvWorkspaceSharedStoragePath)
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
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/workspace/app",
			},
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
	assert.Equal(t, workspaceutil.CustomBackendProtocol, customBackend.Protocol)   // 应该使用常量 CustomBackendProtocol
	assert.Equal(t, workspaceutil.CustomBackendInferPath, customBackend.InferPath) // 应该使用常量 CustomBackendInferPath
	assert.Equal(t, int32(7777), customBackend.ServicePort)
	assert.Equal(
		t,
		workspaceutil.CustomBackendStartupTimeoutSec,
		customBackend.StartupTimeoutSec,
	) // 应该使用常量 CustomBackendStartupTimeoutSec
	assert.Equal(
		t,
		workspaceutil.CustomBackendAuthMode,
		customBackend.AuthMode,
	) // 应该使用常量 CustomBackendAuthMode
	assert.Equal(
		t,
		workspaceutil.CustomBackendHasUI,
		customBackend.HasUi,
	) // 应该使用常量 CustomBackendHasUI

	// 验证 Entrypoint
	assert.NotNil(t, customBackend.CommandMode)
	entrypoint := customBackend.GetEntrypoint()
	assert.NotNil(t, entrypoint)
	assert.Equal(t, []string{workspaceutil.EntrypointCommand}, entrypoint.Command)
	// 验证启动参数包含 bash -c 和完整的 Jupyter 启动命令
	// 注意：Args 应该为 ["-c", "exec jupyter lab ..."]
	assert.GreaterOrEqual(t, len(entrypoint.Args), 1)
	assert.Equal(t, "-c", entrypoint.Args[0])
	if len(entrypoint.Args) > 1 {
		assert.Contains(t, entrypoint.Args[1], "exec jupyter lab")
		assert.Contains(t, entrypoint.Args[1], "--ip=0.0.0.0")
		assert.Contains(t, entrypoint.Args[1], fmt.Sprintf("--port=%d", req.Config.ServicePort))
		assert.Contains(t, entrypoint.Args[1], "--ServerApp.base_url=${AIPILOT_APP_HTTP_PATH_PREFIX}")
		assert.Contains(t, entrypoint.Args[1], "--allow-root")
	}

	// 验证 ShareDevMounts - 包含个人存储、个人共享存储、conda env 和 conda pkgs 挂载点
	assert.Equal(t, 4, len(customBackend.ShareDevMounts))
	// 个人存储挂载点
	assert.Equal(
		t,
		workspaceutil.ShareDevMountScope,
		customBackend.ShareDevMounts[0].Scope,
	) // 应该使用常量 ShareDevMountScope
	assert.Equal(
		t,
		workspaceutil.ShareDevMountPath,
		customBackend.ShareDevMounts[0].MountPath,
	) // 应该使用常量 ShareDevMountPath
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
		ResourceGroups: &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "A100",
				AcceleratorCount: 4,
				CpuCores:         16,
			},
			Replica:  2,
			Priority: "high",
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
		ResourceGroups: &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				CpuCores: 8,
			},
			Replica:  0, // replica 为 0
			Priority: "medium",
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

	// 测试 resourceGroups 为 nil
	demand3, _ := buildServingResourceDemand(
		&pb.WorkspaceRuntimeConfig{},
		&pb.WorkspaceResourceConfig{
			ResourceGroups: nil,
		},
	)
	assert.Nil(t, demand3)

	// 测试 ComputingResourceSpec 为 nil
	demand4, _ := buildServingResourceDemand(
		&pb.WorkspaceRuntimeConfig{},
		&pb.WorkspaceResourceConfig{
			ResourceGroups: &pbcommon.ComputingQuotaItem{
				ComputingResourceSpec: nil,
			},
		},
	)
	assert.Nil(t, demand4)
}

func TestWorkspaceHandler_StartWorkspace_Success(t *testing.T) {
	// 注意：StartWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
	// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_StartWorkspace_StateConflict(t *testing.T) {
	// 注意：StartWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
	// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_StartWorkspace_ProjectMismatch(t *testing.T) {
	// 注意：StartWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
	// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_StopWorkspace_Success(t *testing.T) {
	// 注意：StopWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
	// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_StopWorkspace_StateConflict(t *testing.T) {
	// 注意：StopWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
	// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_StopWorkspace_ProjectMismatch(t *testing.T) {
	// 注意：StopWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
	// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_StopWorkspace_UserMismatch(t *testing.T) {
	// 注意：StopWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
	// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

// 测试 validateWorkspaceOwnership 函数 - 非管理员模式
func TestValidateWorkspaceOwnership_Success(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &entity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
	}

	checkResult := &commonApi.HeaderAndPermissionCheckResult{
		UserID:      123,
		AllowManage: false, // 非管理员
	}

	err := validateWorkspaceOwnership(workspaceEntity, projectID, checkResult)
	assert.NoError(t, err)
}

// 测试 validateWorkspaceOwnership 函数 - 管理员模式
func TestValidateWorkspaceOwnership_AdminMode(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	wrongProjectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &entity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
	}

	// 管理员模式下，即使项目和用户不匹配也应该通过
	checkResult := &commonApi.HeaderAndPermissionCheckResult{
		UserID:      999,  // 不同的用户 ID
		AllowManage: true, // 管理员
	}

	err := validateWorkspaceOwnership(workspaceEntity, wrongProjectID, checkResult)
	assert.NoError(t, err) // 管理员可以操作任何 workspace
}

func TestValidateWorkspaceOwnership_ProjectMismatch(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	wrongProjectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &entity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
	}

	checkResult := &commonApi.HeaderAndPermissionCheckResult{
		UserID:      123,
		AllowManage: false,
	}

	err := validateWorkspaceOwnership(workspaceEntity, wrongProjectID, checkResult)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "does not belong to the specified project")
}

// 测试 prepareWorkspaceOperation 函数
// 注意：由于 prepareWorkspaceOperation 依赖 checkHeaderAndManagementPermissions，
// 该函数需要真实的数据库连接，所以在单元测试中会因权限检查失败而提前返回
// 这里主要验证函数的基本结构和错误处理
func TestPrepareWorkspaceOperation_WithInvalidDB(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
		db:           nil, // 没有数据库连接
	}

	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	req := &pb.QueryWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id:       123,
				Username: "testuser",
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
			Trace: &pbcommon.Trace{
				Id: "test-trace-id",
			},
		},
		WorkspaceId: workspaceID.String(),
	}

	ctx, _, returnedWorkspaceID, workspaceEntity, err := handler.prepareWorkspaceOperation(
		context.Background(), req, "TestOperation", false)

	// 验证返回值的基本结构
	assert.NotNil(t, ctx)
	// 由于权限检查需要数据库，会失败并返回空 UUID
	assert.Equal(t, types.UUID{}, returnedWorkspaceID)
	assert.Nil(t, workspaceEntity)
	assert.Error(t, err) // 预期会因缺少数据库连接而失败

	// GetWorkspaceLite 不应该被调用，因为权限检查会先失败
	mockWorkspaceMgr.AssertNotCalled(t, "GetWorkspaceLite")
}

func TestValidateWorkspaceOwnership_UserMismatch(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &entity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
	}

	checkResult := &commonApi.HeaderAndPermissionCheckResult{
		UserID:      456, // 不同的用户 ID
		AllowManage: false,
	}

	err := validateWorkspaceOwnership(workspaceEntity, projectID, checkResult)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "does not belong to the specified user")
}

func TestValidateWorkspaceOwnership_BothMismatch(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	wrongProjectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &entity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
	}

	checkResult := &commonApi.HeaderAndPermissionCheckResult{
		UserID:      456, // 不同的用户 ID
		AllowManage: false,
	}

	// 先检查项目，应该返回项目不匹配错误
	err := validateWorkspaceOwnership(workspaceEntity, wrongProjectID, checkResult)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "does not belong to the specified project")
}

// 测试 validateServingTaskExists 函数
func TestValidateServingTaskExists_Success(t *testing.T) {
	workspaceID := types.NewUUID()
	servingTaskID := types.NewUUID()

	workspaceEntity := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: servingTaskID,
	}

	err := validateServingTaskExists(workspaceEntity)
	assert.NoError(t, err)
}

func TestValidateServingTaskExists_EmptyServingTaskID(t *testing.T) {
	workspaceID := types.NewUUID()

	workspaceEntity := &entity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: types.UUID{}, // 空的 UUID
	}

	err := validateServingTaskExists(workspaceEntity)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "has no associated serving task")
}

// 测试 DeleteWorkspace 函数
// 注意：DeleteWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
func TestWorkspaceHandler_DeleteWorkspace_Success(t *testing.T) {
	// 由于DeleteWorkspace需要真实的数据库连接和权限检查，以及serving client的mock
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接和serving client mock，请在集成测试中验证")
}

func TestWorkspaceHandler_DeleteWorkspace_StateConflict(t *testing.T) {
	// 测试删除处于不允许状态的workspace
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_DeleteWorkspace_AdminNotAllowed(t *testing.T) {
	// 测试管理员不能删除workspace（仅限本人/本项目及工程）
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

// 测试 UpdateWorkspace 函数
// 注意：UpdateWorkspace 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
func TestWorkspaceHandler_UpdateWorkspace_Success(t *testing.T) {
	// 由于UpdateWorkspace需要真实的数据库连接和权限检查，以及serving client的mock
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接和serving client mock，请在集成测试中验证")
}

func TestWorkspaceHandler_UpdateWorkspace_StateConflict(t *testing.T) {
	// 测试编辑处于不允许状态的workspace
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_UpdateWorkspace_AdminNotAllowed(t *testing.T) {
	// 测试管理员不能编辑workspace（仅限本人/本项目及工程）
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

// 测试 ExtendWorkspaceLease 函数
// 注意：ExtendWorkspaceLease 现在使用 prepareWorkspaceOperation，该函数需要真实的数据库连接进行权限检查
// 因此这个单元测试无法完全执行，需要在集成测试或 LocalFVT 中验证完整流程
func TestWorkspaceHandler_ExtendWorkspace_Success(t *testing.T) {
	// 由于ExtendWorkspace需要真实的数据库连接和权限检查
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_ExtendWorkspace_StateConflict(t *testing.T) {
	// 测试续期处于DELETING状态的workspace
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_ExtendWorkspace_AdminNotAllowed(t *testing.T) {
	// 测试管理员不能续期workspace（仅限本人/本项目及工程）
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_ExtendWorkspace_TTLValidation(t *testing.T) {
	// 测试TTL参数校验逻辑
	// 注意：由于ExtendWorkspace需要先通过prepareWorkspaceOperation的header和权限检查
	// 而这些检查需要真实的数据库连接，因此无法在单元测试中直接测试TTL校验
	// TTL校验实际上由proto validate规则保证（gt: 0, lte: 336）
	// 这里仅保留测试框架，实际TTL校验测试应该在集成测试或LocalFVT中进行
	t.Skip("此测试需要数据库连接进行权限检查，请在集成测试或LocalFVT中验证TTL校验")
}

// 测试 BatchStopWorkspace 函数
// 注意：BatchStopWorkspace 需要真实的数据库连接进行权限检查
func TestWorkspaceHandler_BatchStopWorkspace_Success(t *testing.T) {
	// 由于BatchStopWorkspace需要真实的数据库连接和权限检查
	// 这里仅保留测试框架，实际测试应该在有数据库环境的集成测试中进行
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

func TestWorkspaceHandler_BatchStopWorkspace_NonAdminNotAllowed(t *testing.T) {
	// 测试非管理员不能批量停止workspace
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
		db:           nil,
	}

	projectID := types.NewUUID()
	orgID := types.NewUUID()
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()

	req := &pb.BatchWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 123,
			},
			Context: &pbcommon.Context{
				ProjectId:        projectID.String(),
				OrganizationId:   orgID.String(),
				InManagementMode: false, // 非管理员模式
			},
		},
		WorkspaceIds: []string{
			workspaceID1.String(),
			workspaceID2.String(),
		},
	}

	resp, err := handler.BatchStopWorkspace(context.Background(), req)

	// 应该返回权限错误
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "only allowed for administrators")
}

func TestWorkspaceHandler_BatchStopWorkspace_StatusConflict(t *testing.T) {
	// 测试状态冲突的workspace不能被批量停止
	t.Skip("此测试需要数据库连接，请在集成测试中验证")
}

// ==================== Business Layer Tests ====================

// TestValidateAndCollectServingTasks_Success 测试成功收集有效的serving-task-id
func TestValidateAndCollectServingTasks_Success(t *testing.T) {
	ctx := context.Background()

	// 准备测试数据
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	workspaceID3 := types.NewUUID()
	servingTaskID1 := types.NewUUID()
	servingTaskID2 := types.NewUUID()
	servingTaskID3 := types.NewUUID()

	workspaceIDs := []types.UUID{workspaceID1, workspaceID2, workspaceID3}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: servingTaskID1,
			Status:        int32(types.Running), // RUNNING状态可以停止
		},
		workspaceID2: {
			WorkspaceID:   workspaceID2,
			ServingTaskID: servingTaskID2,
			Status:        int32(types.Pending), // PENDING状态可以停止
		},
		workspaceID3: {
			WorkspaceID:   workspaceID3,
			ServingTaskID: servingTaskID3,
			Status:        int32(types.Stopping), // STOPPING状态可以停止
		},
	}

	// 执行测试
	result := validateAndCollectServingTasks(ctx, workspaceIDs, workspaceMap)

	// 验证结果
	assert.NotNil(t, result)
	assert.Empty(t, result.failedIDs, "所有workspace都应该有效")
	assert.Len(t, result.servingTaskIDs, 3, "应该收集到3个serving-task-id")
	assert.Len(t, result.servingTaskToWorkspace, 3, "映射应该有3个元素")

	// 验证收集的serving-task-id
	expectedServingTaskIDs := map[string]bool{
		servingTaskID1.String(): true,
		servingTaskID2.String(): true,
		servingTaskID3.String(): true,
	}
	for _, id := range result.servingTaskIDs {
		assert.True(t, expectedServingTaskIDs[id], "serving-task-id应该在预期列表中")
	}

	// 验证映射关系
	assert.Equal(t, workspaceID1, result.servingTaskToWorkspace[servingTaskID1.String()])
	assert.Equal(t, workspaceID2, result.servingTaskToWorkspace[servingTaskID2.String()])
	assert.Equal(t, workspaceID3, result.servingTaskToWorkspace[servingTaskID3.String()])
}

// TestValidateAndCollectServingTasks_WorkspaceNotFound 测试workspace不存在的情况
func TestValidateAndCollectServingTasks_WorkspaceNotFound(t *testing.T) {
	ctx := context.Background()

	// 准备测试数据
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	workspaceID3 := types.NewUUID() // 这个不在workspaceMap中
	servingTaskID1 := types.NewUUID()

	workspaceIDs := []types.UUID{workspaceID1, workspaceID2, workspaceID3}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: servingTaskID1,
			Status:        int32(types.Running),
		},
		// workspaceID2 和 workspaceID3 不在map中
	}

	// 执行测试
	result := validateAndCollectServingTasks(ctx, workspaceIDs, workspaceMap)

	// 验证结果
	assert.NotNil(t, result)
	assert.Len(t, result.failedIDs, 2, "应该有2个失败的workspace（不存在）")
	assert.Contains(t, result.failedIDs, workspaceID2.String())
	assert.Contains(t, result.failedIDs, workspaceID3.String())
	assert.Len(t, result.servingTaskIDs, 1, "只应该收集到1个有效的serving-task-id")
	assert.Equal(t, servingTaskID1.String(), result.servingTaskIDs[0])
}

// TestValidateAndCollectServingTasks_InvalidStatus 测试状态不允许停止的情况
func TestValidateAndCollectServingTasks_InvalidStatus(t *testing.T) {
	ctx := context.Background()

	// 准备测试数据
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	workspaceID3 := types.NewUUID()
	servingTaskID1 := types.NewUUID()
	servingTaskID2 := types.NewUUID()
	servingTaskID3 := types.NewUUID()

	workspaceIDs := []types.UUID{workspaceID1, workspaceID2, workspaceID3}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: servingTaskID1,
			Status:        int32(types.Init), // INIT状态不能停止
		},
		workspaceID2: {
			WorkspaceID:   workspaceID2,
			ServingTaskID: servingTaskID2,
			Status:        int32(types.Stopped), // STOPPED状态不能停止
		},
		workspaceID3: {
			WorkspaceID:   workspaceID3,
			ServingTaskID: servingTaskID3,
			Status:        int32(types.Failed), // FAILED状态不能停止
		},
	}

	// 执行测试
	result := validateAndCollectServingTasks(ctx, workspaceIDs, workspaceMap)

	// 验证结果
	assert.NotNil(t, result)
	assert.Len(t, result.failedIDs, 3, "所有workspace都应该因为状态问题而失败")
	assert.Empty(t, result.servingTaskIDs, "不应该收集到任何serving-task-id")
	assert.Empty(t, result.servingTaskToWorkspace, "映射应该为空")
}

// TestValidateAndCollectServingTasks_MixedScenarios 测试混合场景
func TestValidateAndCollectServingTasks_MixedScenarios(t *testing.T) {
	ctx := context.Background()

	// 准备测试数据
	workspaceID1 := types.NewUUID() // 存在且状态有效
	workspaceID2 := types.NewUUID() // 不存在
	workspaceID3 := types.NewUUID() // 存在但状态无效
	workspaceID4 := types.NewUUID() // 存在且状态有效
	servingTaskID1 := types.NewUUID()
	servingTaskID4 := types.NewUUID()

	workspaceIDs := []types.UUID{workspaceID1, workspaceID2, workspaceID3, workspaceID4}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: servingTaskID1,
			Status:        int32(types.Running),
		},
		// workspaceID2 不在map中
		workspaceID3: {
			WorkspaceID:   workspaceID3,
			ServingTaskID: types.NewUUID(),
			Status:        int32(types.Stopping), // Stopping状态不能停止
		},
		workspaceID4: {
			WorkspaceID:   workspaceID4,
			ServingTaskID: servingTaskID4,
			Status:        int32(types.Pending),
		},
	}

	// 执行测试
	result := validateAndCollectServingTasks(ctx, workspaceIDs, workspaceMap)

	// 验证结果
	assert.NotNil(t, result)
	assert.Len(t, result.failedIDs, 1, "应该有1个失败的workspace")
	assert.Contains(t, result.failedIDs, workspaceID2.String(), "不存在的workspace应该失败")
	assert.Len(t, result.servingTaskIDs, 3, "应该收集到3个有效的serving-task-id")
	assert.Len(t, result.servingTaskToWorkspace, 3, "映射应该有3个元素")
}

// TestHandleBatchStopServingError 测试处理批量停止失败的情况
func TestHandleBatchStopServingError(t *testing.T) {
	// 准备测试数据
	servingTaskID1 := types.NewUUID().String()
	servingTaskID2 := types.NewUUID().String()
	servingTaskID3 := types.NewUUID().String()
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	workspaceID3 := types.NewUUID()

	servingTaskIDs := []string{servingTaskID1, servingTaskID2, servingTaskID3}
	servingTaskToWorkspace := map[string]types.UUID{
		servingTaskID1: workspaceID1,
		servingTaskID2: workspaceID2,
		servingTaskID3: workspaceID3,
	}
	existingFailedIDs := []string{"already-failed-id"}

	// 执行测试
	result := handleBatchStopServingError(servingTaskIDs, servingTaskToWorkspace, existingFailedIDs)

	// 验证结果
	assert.Len(t, result, 4, "应该有4个失败的ID（1个原有 + 3个新增）")
	assert.Contains(t, result, "already-failed-id")
	assert.Contains(t, result, workspaceID1.String())
	assert.Contains(t, result, workspaceID2.String())
	assert.Contains(t, result, workspaceID3.String())
}

// TestHandleBatchStopServingError_EmptyServingTasks 测试空的serving task列表
func TestHandleBatchStopServingError_EmptyServingTasks(t *testing.T) {
	servingTaskIDs := []string{}
	servingTaskToWorkspace := map[string]types.UUID{}
	existingFailedIDs := []string{"already-failed-id"}

	// 执行测试
	result := handleBatchStopServingError(servingTaskIDs, servingTaskToWorkspace, existingFailedIDs)

	// 验证结果
	assert.Len(t, result, 1, "应该只有原有的失败ID")
	assert.Contains(t, result, "already-failed-id")
}

// TestPrepareWorkspacesForUpdate_AllSuccess 测试所有serving task都成功停止
func TestPrepareWorkspacesForUpdate_AllSuccess(t *testing.T) {
	// 准备测试数据
	servingTaskID1 := types.NewUUID().String()
	servingTaskID2 := types.NewUUID().String()
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()

	batchStopResp := &pbcommon.BatchResponse{
		SucceededIds: []string{servingTaskID1, servingTaskID2},
	}

	servingTaskToWorkspace := map[string]types.UUID{
		servingTaskID1: workspaceID1,
		servingTaskID2: workspaceID2,
	}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: types.MustParseUUID(servingTaskID1),
			Status:        int32(types.Available),
		},
		workspaceID2: {
			WorkspaceID:   workspaceID2,
			ServingTaskID: types.MustParseUUID(servingTaskID2),
			Status:        int32(types.Available),
		},
	}

	// 执行测试
	workspacesToUpdate, newFailedIDs := prepareWorkspacesForUpdate(
		batchStopResp, servingTaskToWorkspace, workspaceMap)

	// 验证结果
	assert.Len(t, workspacesToUpdate, 2, "应该有2个workspace需要更新")
	assert.Empty(t, newFailedIDs, "不应该有新的失败ID")

	// 验证状态已更新
	for _, ws := range workspacesToUpdate {
		assert.Equal(t, int32(types.Stopping), ws.Status, "Status应该为Stopping")
	}
}

// TestPrepareWorkspacesForUpdate_PartialSuccess 测试部分serving task成功停止
func TestPrepareWorkspacesForUpdate_PartialSuccess(t *testing.T) {
	// 准备测试数据
	servingTaskID1 := types.NewUUID().String()
	servingTaskID2 := types.NewUUID().String()
	servingTaskID3 := types.NewUUID().String()
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	workspaceID3 := types.NewUUID()

	batchStopResp := &pbcommon.BatchResponse{
		SucceededIds: []string{servingTaskID1}, // 只有第一个成功
	}

	servingTaskToWorkspace := map[string]types.UUID{
		servingTaskID1: workspaceID1,
		servingTaskID2: workspaceID2,
		servingTaskID3: workspaceID3,
	}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: types.MustParseUUID(servingTaskID1),
			Status:        int32(types.Running),
		},
		workspaceID2: {
			WorkspaceID:   workspaceID2,
			ServingTaskID: types.MustParseUUID(servingTaskID2),
			Status:        int32(types.Running),
		},
		workspaceID3: {
			WorkspaceID:   workspaceID3,
			ServingTaskID: types.MustParseUUID(servingTaskID3),
			Status:        int32(types.Running),
		},
	}

	// 执行测试
	workspacesToUpdate, newFailedIDs := prepareWorkspacesForUpdate(
		batchStopResp, servingTaskToWorkspace, workspaceMap)

	// 验证结果
	assert.Len(t, workspacesToUpdate, 1, "应该只有1个workspace需要更新")
	assert.Len(t, newFailedIDs, 2, "应该有2个新的失败ID")
	assert.Contains(t, newFailedIDs, workspaceID2.String())
	assert.Contains(t, newFailedIDs, workspaceID3.String())

	// 验证成功的workspace状态已更新
	if len(workspacesToUpdate) > 0 {
		ws := workspacesToUpdate[0]
		assert.Equal(t, workspaceID1, ws.WorkspaceID)
		assert.Equal(t, int32(types.Stopping), ws.Status)
	}
}

// TestPrepareWorkspacesForUpdate_AllFailed 测试所有serving task都失败
func TestPrepareWorkspacesForUpdate_AllFailed(t *testing.T) {
	// 准备测试数据
	servingTaskID1 := types.NewUUID().String()
	servingTaskID2 := types.NewUUID().String()
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()

	batchStopResp := &pbcommon.BatchResponse{
		SucceededIds: []string{}, // 全部失败
	}

	servingTaskToWorkspace := map[string]types.UUID{
		servingTaskID1: workspaceID1,
		servingTaskID2: workspaceID2,
	}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: types.MustParseUUID(servingTaskID1),
			Status:        int32(types.Running),
		},
		workspaceID2: {
			WorkspaceID:   workspaceID2,
			ServingTaskID: types.MustParseUUID(servingTaskID2),
			Status:        int32(types.Running),
		},
	}

	// 执行测试
	workspacesToUpdate, newFailedIDs := prepareWorkspacesForUpdate(
		batchStopResp, servingTaskToWorkspace, workspaceMap)

	// 验证结果
	assert.Empty(t, workspacesToUpdate, "不应该有workspace需要更新")
	assert.Len(t, newFailedIDs, 2, "应该有2个新的失败ID")
	assert.Contains(t, newFailedIDs, workspaceID1.String())
	assert.Contains(t, newFailedIDs, workspaceID2.String())
}

// TestPrepareWorkspacesForUpdate_WorkspaceNotInMap 测试workspace不在map中的情况
func TestPrepareWorkspacesForUpdate_WorkspaceNotInMap(t *testing.T) {
	// 准备测试数据
	servingTaskID1 := types.NewUUID().String()
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID() // 这个不在workspaceMap中

	batchStopResp := &pbcommon.BatchResponse{
		SucceededIds: []string{servingTaskID1},
	}

	servingTaskToWorkspace := map[string]types.UUID{
		servingTaskID1: workspaceID2, // 指向一个不在workspaceMap中的workspace
	}

	workspaceMap := map[types.UUID]*entity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID:   workspaceID1,
			ServingTaskID: types.MustParseUUID(servingTaskID1),
			Status:        int32(types.Running),
		},
		// workspaceID2 不在map中
	}

	// 执行测试
	workspacesToUpdate, newFailedIDs := prepareWorkspacesForUpdate(
		batchStopResp, servingTaskToWorkspace, workspaceMap)

	// 验证结果
	assert.Empty(t, workspacesToUpdate, "workspace不在map中，不应该被更新")
	assert.Empty(t, newFailedIDs, "不应该有新的失败ID")
}
