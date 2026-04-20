package handler

import (
	"context"
	"encoding/json"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	workspaceentity "gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/workspaceutil"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"

	"github.com/stretchr/testify/assert"
	"gorm.io/datatypes"
)

func TestValidateCreateWorkspaceRequest(t *testing.T) {
	// 测试有效的请求
	validReq := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			TtlHours:      24,
		},
	}
	err := validateCreateWorkspaceRequest(validReq)
	assert.NoError(t, err)

	// 测试config为nil的情况
	nilConfigReq := &pb.CreateWorkspaceRequest{
		Config: nil,
	}
	err = validateCreateWorkspaceRequest(nilConfigReq)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "config is required")

	// 测试工作空间名称为空的情况
	emptyNameReq := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "",
			TtlHours:      24,
		},
	}
	err = validateCreateWorkspaceRequest(emptyNameReq)
	assert.Error(t, err)

	// 测试TTL为0的情况
	zeroTTLReq := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			TtlHours:      0,
		},
	}
	err = validateCreateWorkspaceRequest(zeroTTLReq)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "ttl_hours must be greater than 0")

	// 测试TTL为负数的情况
	negativeTTLReq := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			TtlHours:      -1,
		},
	}
	err = validateCreateWorkspaceRequest(negativeTTLReq)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "ttl_hours must be greater than 0")

	// 测试有效的工作空间名称边界值
	validNameReq := &pb.CreateWorkspaceRequest{
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "a", // 最小长度
			TtlHours:      1,   // 最小TTL
		},
	}
	err = validateCreateWorkspaceRequest(validNameReq)
	assert.NoError(t, err)
}

func TestBuildWorkspaceEntityFromRequest(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
	}

	workspaceID := types.NewUUID()
	userID := int64(100)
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
			Description:   "Test workspace description",
			EnvType:       "jupyter",
			TtlHours:      48,
			DatasetsConfig: []*pbcommon.ResourceIdentifier{
				{
					Id:   "dataset-1",
					Name: "Dataset 1",
					Rev:  "v1",
				},
				{
					Id:   "dataset-2",
					Name: "Dataset 2",
					Rev:  "v2",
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
				Rev:  "v1.0",
			},
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId:      queueID.String(),
				Priority:     "high",
				Envs:         map[string]string{"ENV1": "value1", "ENV2": "value2"},
				PostCommands: "echo hello && echo world",
				SaveOutput:   true,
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
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/workspace/test",
			},
		},
	}

	entity := handler.buildWorkspaceEntityFromRequest(req, workspaceID, userID)

	// 验证基础字段
	assert.NotNil(t, entity)
	assert.Equal(t, workspaceID, entity.WorkspaceID)
	// ServingTaskID 现在不在 buildWorkspaceEntityFromRequest 中生成，而是在其他地方处理
	// assert.NotEmpty(t, entity.ServingTaskID)
	assert.Equal(t, userID, entity.UserID)
	assert.Equal(t, projectID, entity.ProjectID)
	assert.Equal(t, orgID, entity.OrganizationID)
	assert.Equal(t, "test-workspace", entity.WorkspaceName)
	assert.Equal(t, "Test workspace description", entity.Description)
	assert.Equal(t, "jupyter", entity.EnvType)
	assert.Equal(t, int32(48), entity.TTLHours)
	assert.Equal(t, int32(1), entity.Version)
	assert.Equal(t, int32(0), entity.DeployStatus)

	// 验证数据集配置
	assert.Equal(t, 2, len(entity.DatasetsConfig))
	assert.Equal(t, "dataset-1", entity.DatasetsConfig[0].ID)
	assert.Equal(t, "Dataset 1", entity.DatasetsConfig[0].Name)
	assert.Equal(t, "v1", entity.DatasetsConfig[0].Rev)
	assert.Equal(t, "dataset-2", entity.DatasetsConfig[1].ID)
	assert.Equal(t, "Dataset 2", entity.DatasetsConfig[1].Name)
	assert.Equal(t, "v2", entity.DatasetsConfig[1].Rev)

	// 验证模型配置
	assert.Equal(t, 1, len(entity.ModelConfig))
	assert.Equal(t, "model-1", entity.ModelConfig[0].ID)
	assert.Equal(t, "Model 1", entity.ModelConfig[0].Name)
	assert.Equal(t, "latest", entity.ModelConfig[0].Rev)

	// 验证镜像配置
	assert.Equal(t, "image-1", entity.ImageConfig.ID)
	assert.Equal(t, "Image 1", entity.ImageConfig.Name)
	assert.Equal(t, "v1.0", entity.ImageConfig.Rev)

	// 验证运行时配置
	assert.Equal(t, queueID, entity.RuntimeConfig.QueueID)
	assert.Equal(t, "high", entity.RuntimeConfig.Priority)
	assert.Equal(t, "value1", entity.RuntimeConfig.Envs["ENV1"])
	assert.Equal(t, "value2", entity.RuntimeConfig.Envs["ENV2"])
	assert.Equal(t, "echo hello && echo world", entity.RuntimeConfig.PostCommands)
	assert.True(t, entity.RuntimeConfig.SaveOutput)

	// 验证资源配置
	assert.NotNil(t, entity.ResourceConfig)
	assert.Equal(t, 1, len(entity.ResourceConfig))
	assert.Contains(t, entity.ResourceConfig, "gpu")

	// 验证存储配置
	assert.Equal(t, "/workspace/test", entity.StorageConfig.WorkDirectory)

	// 验证运行结果为空
	assert.Empty(t, entity.RunResult)
}

func TestBuildWorkspaceEntityFromRequest_MinimalConfig(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
	}

	workspaceID := types.NewUUID()
	userID := int64(100)
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// 测试最小化配置
	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "minimal-workspace",
			TtlHours:      1,
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{},
			StorageConfig: &pb.WorkspaceStorageConfig{},
		},
	}

	entity := handler.buildWorkspaceEntityFromRequest(req, workspaceID, userID)

	assert.NotNil(t, entity)
	assert.Equal(t, workspaceID, entity.WorkspaceID)
	assert.Equal(t, "minimal-workspace", entity.WorkspaceName)
	assert.Equal(t, int32(1), entity.TTLHours)
	assert.Empty(t, entity.DatasetsConfig)
	assert.Empty(t, entity.ModelConfig)
	assert.Empty(t, entity.ImageConfig.ID)
	assert.Empty(t, entity.RuntimeConfig.QueueID)
	assert.Empty(t, entity.StorageConfig.WorkDirectory)
}

func TestCheckHeaderAndCreatePermissions_HeaderValidation(t *testing.T) {
	// 由于checkHeaderAndCreatePermissions需要真实的数据库连接和权限服务，
	// 我们只测试header验证失败的情况

	ctx := context.Background()

	// 测试nil header
	_, err := checkHeaderAndCreatePermissions(ctx, nil, nil, types.NewUUID(), "high")
	assert.Error(t, err)

	// 测试缺少必要字段的header
	invalidHeader := &pbcommon.Header{}
	_, err = checkHeaderAndCreatePermissions(ctx, nil, invalidHeader, types.NewUUID(), "high")
	assert.Error(t, err)
}

func TestBuildTaskRequest_Complete(t *testing.T) {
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
			WorkspaceName: "test-workspace-task",
			Description:   "Test workspace for task request building",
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
	assert.Equal(t, "test-workspace-task", taskRequest.Name)
	assert.Equal(t, "Test workspace for task request building", taskRequest.Description)
	assert.Equal(t, int32(1), taskRequest.DesiredReplicas)
	assert.Equal(t, int32(2), taskRequest.DeployMode)
	assert.Equal(t, int32(210), taskRequest.TaskType)
	assert.Equal(t, "model-1", taskRequest.ModelId)
	assert.Equal(t, "latest", taskRequest.ModelRev)

	// 验证 ServingConfig
	assert.NotNil(t, taskRequest.ServingConfig)
	assert.Equal(t, "app-default", taskRequest.ServingConfig.RuntimeName)
	assert.NotNil(t, taskRequest.ServingConfig.CustomBackend)
	assert.Equal(t, "custom", taskRequest.ServingConfig.CustomBackend.Protocol)
	assert.Equal(t, "/", taskRequest.ServingConfig.CustomBackend.InferPath)
	assert.Equal(t, int32(600), taskRequest.ServingConfig.CustomBackend.StartupTimeoutSec)
	assert.Equal(t, "passthrough", taskRequest.ServingConfig.CustomBackend.AuthMode)
	assert.True(t, taskRequest.ServingConfig.CustomBackend.HasUi)

	// 验证 Entrypoint
	assert.NotNil(t, taskRequest.ServingConfig.CustomBackend.CommandMode)
	entrypoint := taskRequest.ServingConfig.CustomBackend.GetEntrypoint()
	assert.NotNil(t, entrypoint)
	assert.Equal(t, []string{"tini"}, entrypoint.Command)
	assert.Equal(t, []string{"-g", "--", "start.sh", "start-notebook.py"}, entrypoint.Args)

	// 验证 ShareDevMounts
	assert.Equal(t, 1, len(taskRequest.ServingConfig.CustomBackend.ShareDevMounts))
	assert.Equal(t, "user", taskRequest.ServingConfig.CustomBackend.ShareDevMounts[0].Scope)
	assert.Equal(t, "/workspace/app", taskRequest.ServingConfig.CustomBackend.ShareDevMounts[0].MountPath)
}

func TestBuildTaskRequest_WithoutModel(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	// 测试没有配置模型的情况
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
			WorkspaceName: "workspace-no-model",
			Description:   "Workspace without model configuration",
			ServicePort:   9999,
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "image-no-model",
				Name: "Image Without Model",
				Rev:  "v2",
			},
			ModelConfig: []*pbcommon.ResourceIdentifier{}, // 空模型配置
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId:  queueID.String(),
				Priority: "medium",
			},
			ResourceConfig: &pb.WorkspaceResourceConfig{
				ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
					"cpu": {
						ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
							CpuCores: 8,
						},
						Replica:  1,
						Priority: "medium",
					},
				},
			},
		},
	}

	taskRequest := buildTaskRequest(req, workspaceID)

	assert.NotNil(t, taskRequest)
	assert.Equal(t, "workspace-no-model", taskRequest.Name)
	assert.Empty(t, taskRequest.ModelId)  // 应该为空
	assert.Empty(t, taskRequest.ModelRev) // 应该为空
}

func TestBuildServingConfig_Complete(t *testing.T) {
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
			ServicePort: 7777,
			DatasetsConfig: []*pbcommon.ResourceIdentifier{
				{
					Id:   "dataset-complete",
					Name: "Complete Dataset",
					Rev:  "v3",
				},
			},
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "image-complete",
				Name: "Complete Image",
				Rev:  "v1",
			},
		},
	}

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		Envs: map[string]string{
			"ENV1": "value1",
			"ENV2": "value2",
			"ENV3": "value3",
		},
	}

	servingConfig := buildServingConfig(req.Config, runtimeConfig, req, workspaceID)

	assert.NotNil(t, servingConfig)
	assert.Equal(t, "app-default", servingConfig.RuntimeName)
	assert.Equal(t, "", servingConfig.RuntimeFramework)

	// 验证环境变量
	assert.NotNil(t, servingConfig.UserEnvs)
	assert.Equal(t, 3, len(servingConfig.UserEnvs))
	assert.Equal(t, "value1", servingConfig.UserEnvs["ENV1"])
	assert.Equal(t, "value2", servingConfig.UserEnvs["ENV2"])
	assert.Equal(t, "value3", servingConfig.UserEnvs["ENV3"])

	// 验证数据集引用
	assert.Equal(t, 1, len(servingConfig.DatasetRefs))
	assert.Equal(t, "dataset-complete", servingConfig.DatasetRefs[0].Id)
	assert.Equal(t, "v3", servingConfig.DatasetRefs[0].Revision)

	// 验证自定义后端配置
	assert.NotNil(t, servingConfig.CustomBackend)
	assert.Equal(t, "image-complete", servingConfig.CustomBackend.RuntimeImage)
	assert.Equal(t, int32(7777), servingConfig.CustomBackend.ServicePort)
}

func TestBuildServingConfig_MultipleDatasets(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 111,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			ServicePort: 6666,
			// 配置多个数据集，但只取第一个
			DatasetsConfig: []*pbcommon.ResourceIdentifier{
				{
					Id:   "dataset-first",
					Name: "First Dataset",
					Rev:  "v1",
				},
				{
					Id:   "dataset-second",
					Name: "Second Dataset",
					Rev:  "v2",
				},
			},
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "image-multi-dataset",
				Name: "Multi Dataset Image",
				Rev:  "v1",
			},
		},
	}

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		Envs: map[string]string{},
	}

	servingConfig := buildServingConfig(req.Config, runtimeConfig, req, workspaceID)

	assert.NotNil(t, servingConfig)
	// 应该只取第一个数据集
	assert.Equal(t, 1, len(servingConfig.DatasetRefs))
	assert.Equal(t, "dataset-first", servingConfig.DatasetRefs[0].Id)
	assert.Equal(t, "v1", servingConfig.DatasetRefs[0].Revision)
}

func TestBuildCustomBackendConfig_Complete(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			User: &pbcommon.User{
				Id: 222,
			},
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			ServicePort: 5555,
		},
	}

	imageConfig := &pbcommon.ResourceIdentifier{
		Id:   "custom-backend-image",
		Name: "Custom Backend Image",
		Rev:  "v4",
	}

	customBackend := buildCustomBackendConfig(imageConfig, req, workspaceID)

	assert.NotNil(t, customBackend)
	assert.Equal(t, "custom-backend-image", customBackend.RuntimeImage)
	assert.Equal(t, "custom", customBackend.Protocol)
	assert.Equal(t, "/", customBackend.InferPath)
	assert.Equal(t, int32(5555), customBackend.ServicePort)
	assert.Equal(t, int32(600), customBackend.StartupTimeoutSec)
	assert.Equal(t, "passthrough", customBackend.AuthMode)
	assert.True(t, customBackend.HasUi)

	// 验证 Entrypoint
	assert.NotNil(t, customBackend.CommandMode)
	entrypoint := customBackend.GetEntrypoint()
	assert.NotNil(t, entrypoint)
	assert.Equal(t, []string{"tini"}, entrypoint.Command)
	assert.Equal(t, []string{"-g", "--", "start.sh", "start-notebook.py"}, entrypoint.Args)

	// 验证 ShareDevMounts
	assert.Equal(t, 1, len(customBackend.ShareDevMounts))
	mount := customBackend.ShareDevMounts[0]
	assert.Equal(t, "user", mount.Scope)
	assert.Equal(t, "/workspace/app", mount.MountPath)
	// SubPath 应该包含 workspace ID 和正确的路径结构
	assert.Contains(t, mount.SubPath, workspaceID.String())
	assert.Contains(t, mount.SubPath, "development")
}

func TestBuildServingResourceDemand_GPU(t *testing.T) {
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
					AcceleratorCount: 8,
					CpuCores:         32,
					HostMemMib:       65536,
				},
				Replica:  4,
				Priority: "high",
			},
		},
	}

	demand, _ := buildServingResourceDemand(runtimeConfig, resourceConfig)

	assert.NotNil(t, demand)
	assert.Equal(t, queueID, demand.QueueId)
	assert.Equal(t, "high", demand.Priority)

	resourceMode := demand.GetResource()
	assert.NotNil(t, resourceMode)
	assert.Equal(t, int32(4), resourceMode.Nodes)
	assert.NotNil(t, resourceMode.ResourcePerNode)
	assert.Equal(t, "A100", resourceMode.ResourcePerNode.MachineModel)
	assert.Equal(t, int32(8), resourceMode.ResourcePerNode.AcceleratorCount)
	assert.Equal(t, int32(32), resourceMode.ResourcePerNode.CpuCores)
	assert.Equal(t, int64(65536), resourceMode.ResourcePerNode.HostMemMib)
}

func TestBuildServingResourceDemand_CPU(t *testing.T) {
	queueID := types.NewUUID().String()

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		QueueId:  queueID,
		Priority: "low",
	}

	resourceConfig := &pb.WorkspaceResourceConfig{
		ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
			"cpu": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					CpuCores:   16,
					HostMemMib: 32768,
				},
				Replica:  2,
				Priority: "low",
			},
		},
	}

	demand, _ := buildServingResourceDemand(runtimeConfig, resourceConfig)

	assert.NotNil(t, demand)
	assert.Equal(t, queueID, demand.QueueId)
	assert.Equal(t, "low", demand.Priority)

	resourceMode := demand.GetResource()
	assert.NotNil(t, resourceMode)
	assert.Equal(t, int32(2), resourceMode.Nodes)
	assert.Equal(t, int32(16), resourceMode.ResourcePerNode.CpuCores)
	assert.Equal(t, int64(32768), resourceMode.ResourcePerNode.HostMemMib)
}

func TestBuildServingResourceDemand_MultipleResourceGroups(t *testing.T) {
	queueID := types.NewUUID().String()

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		QueueId:  queueID,
		Priority: "medium",
	}

	// 测试有多个资源组的情况，应该取第一个
	resourceConfig := &pb.WorkspaceResourceConfig{
		ResourceGroups: map[string]*pbcommon.ComputingQuotaItem{
			"gpu": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "V100",
					AcceleratorCount: 4,
				},
				Replica:  2,
				Priority: "high",
			},
			"cpu": {
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					CpuCores: 8,
				},
				Replica:  1,
				Priority: "medium",
			},
		},
	}

	demand, _ := buildServingResourceDemand(runtimeConfig, resourceConfig)

	assert.NotNil(t, demand)
	resourceMode := demand.GetResource()
	assert.NotNil(t, resourceMode)
	// 应该取其中一个资源组的配置（map遍历顺序不确定，但至少有一个）
	assert.Greater(t, resourceMode.Nodes, int32(0))
	assert.NotNil(t, resourceMode.ResourcePerNode)
}

// 测试 buildPermissionCheckContext 函数
func TestBuildPermissionCheckContext_Success(t *testing.T) {
	ctx := context.Background()
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id:       123,
			Username: "testuser",
		},
		Context: &pbcommon.Context{
			ProjectId:      types.NewUUID().String(),
			OrganizationId: types.NewUUID().String(),
		},
		Trace: &pbcommon.Trace{
			Id: "test-trace-id",
		},
	}

	returnedCtx, userID, traceID, logger, err := buildPermissionCheckContext(ctx, header, true)

	assert.NoError(t, err)
	assert.NotNil(t, returnedCtx)
	assert.Equal(t, int64(123), userID)
	assert.Equal(t, "test-trace-id", traceID)
	assert.NotNil(t, logger)
}

func TestBuildPermissionCheckContext_InvalidHeader(t *testing.T) {
	ctx := context.Background()

	// 测试 nil header
	_, _, _, _, err := buildPermissionCheckContext(ctx, nil, true)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid header params")

	// 测试缺少必要字段的 header
	invalidHeader := &pbcommon.Header{}
	_, _, _, _, err = buildPermissionCheckContext(ctx, invalidHeader, true)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid header params")
}

func TestBuildPermissionCheckContext_SkipValidation(t *testing.T) {
	ctx := context.Background()
	// 即使 header 不完整，如果 validateHeader 为 false，也应该成功
	header := &pbcommon.Header{
		User: &pbcommon.User{
			Id: 456,
		},
		Trace: &pbcommon.Trace{
			Id: "trace-without-validation",
		},
	}

	returnedCtx, userID, traceID, logger, err := buildPermissionCheckContext(ctx, header, false)

	assert.NoError(t, err)
	assert.NotNil(t, returnedCtx)
	assert.Equal(t, int64(456), userID)
	assert.Equal(t, "trace-without-validation", traceID)
	assert.NotNil(t, logger)
}

// 测试 getPermissionCode 函数
func TestGetPermissionCode_NormalMode(t *testing.T) {
	header := &pbcommon.Header{
		Context: &pbcommon.Context{
			InManagementMode: false, // 非管理模式
		},
	}

	permissionCode := getPermissionCode(header)
	assert.Equal(t, "ViewProjectMeta", permissionCode.String())
}

func TestGetPermissionCode_ManagementMode(t *testing.T) {
	header := &pbcommon.Header{
		Context: &pbcommon.Context{
			InManagementMode: true, // 管理模式
		},
	}

	permissionCode := getPermissionCode(header)
	assert.Equal(t, "ViewUserTask", permissionCode.String())
}

func TestGetPermissionCode_NilContext(t *testing.T) {
	header := &pbcommon.Header{
		Context: nil,
	}

	// 应该返回默认权限码
	permissionCode := getPermissionCode(header)
	assert.Equal(t, "ViewProjectMeta", permissionCode.String())
}

// 测试 updateWorkspaceStatusByResponse 函数
func TestUpdateWorkspaceStatusByResponse_Success(t *testing.T) {
	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID: types.NewUUID(),
		ExtraConfig: nil,
	}

	resp := &pbcommon.SuccessResponse{
		Id: "test-job-id-12345",
	}

	result := updateWorkspaceStatusByResponse(workspaceEntity, resp)

	assert.NotNil(t, result)
	assert.NotNil(t, result.ExtraConfig)
	// 验证 ExtraConfig 中包含 job_id
	var extraConfig map[string]string
	err := json.Unmarshal(result.ExtraConfig, &extraConfig)
	assert.NoError(t, err)
	assert.Equal(t, "test-job-id-12345", extraConfig[workspaceutil.ExtraConfigJobID])
}

func TestUpdateWorkspaceStatusByResponse_NilResponse(t *testing.T) {
	originalExtraConfig := datatypes.JSON(`{"existing_key": "value"}`)
	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID: types.NewUUID(),
		ExtraConfig: originalExtraConfig,
	}

	// 传入 nil response
	result := updateWorkspaceStatusByResponse(workspaceEntity, nil)

	assert.NotNil(t, result)
	// ExtraConfig 应该保持不变
	assert.Equal(t, originalExtraConfig, result.ExtraConfig)
}

func TestUpdateWorkspaceStatusByResponse_EmptyJobID(t *testing.T) {
	originalExtraConfig := datatypes.JSON(`{"existing_key": "value"}`)
	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID: types.NewUUID(),
		ExtraConfig: originalExtraConfig,
	}

	// 传入空 ID 的 response
	resp := &pbcommon.SuccessResponse{
		Id: "",
	}

	result := updateWorkspaceStatusByResponse(workspaceEntity, resp)

	assert.NotNil(t, result)
	// ExtraConfig 应该保持不变
	assert.Equal(t, originalExtraConfig, result.ExtraConfig)
}

func TestUpdateWorkspaceStatusByResponse_OverwriteExistingConfig(t *testing.T) {
	// 测试覆盖已存在的 ExtraConfig
	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID: types.NewUUID(),
		ExtraConfig: datatypes.JSON(`{"old_key": "old_value"}`),
	}

	resp := &pbcommon.SuccessResponse{
		Id: "new-job-id-67890",
	}

	result := updateWorkspaceStatusByResponse(workspaceEntity, resp)

	assert.NotNil(t, result)
	assert.NotNil(t, result.ExtraConfig)
	// 验证 ExtraConfig 被覆盖为新的 job_id
	var extraConfig map[string]string
	err := json.Unmarshal(result.ExtraConfig, &extraConfig)
	assert.NoError(t, err)
	assert.Equal(t, "new-job-id-67890", extraConfig[workspaceutil.ExtraConfigJobID])
	// 旧的 key 应该不存在
	_, exists := extraConfig["old_key"]
	assert.False(t, exists)
}

// 测试 validateDeleteWorkspaceStatus 函数
func TestValidateDeleteWorkspaceStatus_AllowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// 测试INIT状态 - 应该允许删除
	workspaceInit := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(0), // Init
	}
	err := validateDeleteWorkspaceStatus(workspaceInit)
	assert.NoError(t, err)

	// 测试STOPPED状态 - 应该允许删除
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(10), // Stopped
	}
	err = validateDeleteWorkspaceStatus(workspaceStopped)
	assert.NoError(t, err)

	// 测试FAILED状态 - 应该允许删除
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(8), // Failed
	}
	err = validateDeleteWorkspaceStatus(workspaceFailed)
	assert.NoError(t, err)
}

func TestValidateDeleteWorkspaceStatus_DisallowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// 测试PENDING状态 - 不应该允许删除
	workspacePending := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(1), // Pending
	}
	err := validateDeleteWorkspaceStatus(workspacePending)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to delete")

	// 测试RUNNING状态 - 不应该允许删除
	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(2), // Running
	}
	err = validateDeleteWorkspaceStatus(workspaceRunning)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to delete")

	// 测试STOPPING状态 - 不应该允许删除
	workspaceStopping := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(9), // Stopping
	}
	err = validateDeleteWorkspaceStatus(workspaceStopping)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to delete")
}

// 测试 validateUpdateWorkspaceStatus 函数
func TestValidateUpdateWorkspaceStatus_AllowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// 测试INIT状态 - 应该允许编辑
	workspaceInit := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(0), // Init
	}
	err := validateUpdateWorkspaceStatus(workspaceInit)
	assert.NoError(t, err)

	// 测试STOPPED状态 - 应该允许编辑
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(10), // Stopped
	}
	err = validateUpdateWorkspaceStatus(workspaceStopped)
	assert.NoError(t, err)

	// 测试FAILED状态 - 应该允许编辑
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(8), // Failed
	}
	err = validateUpdateWorkspaceStatus(workspaceFailed)
	assert.NoError(t, err)
}

func TestValidateUpdateWorkspaceStatus_DisallowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// 测试PENDING状态 - 不应该允许编辑
	workspacePending := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(1), // Pending
	}
	err := validateUpdateWorkspaceStatus(workspacePending)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to update")

	// 测试RUNNING状态 - 不应该允许编辑
	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(2), // Running
	}
	err = validateUpdateWorkspaceStatus(workspaceRunning)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to update")

	// 测试STOPPING状态 - 不应该允许编辑
	workspaceStopping := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(9), // Stopping
	}
	err = validateUpdateWorkspaceStatus(workspaceStopping)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to update")
}

// 测试 updateWorkspaceStatus 函数
func TestUpdateWorkspaceStatus_BasicUpdate(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(0), // Init
		Status:         int32(0), // Unavailable
	}

	// 更新状态为 Pending/Unavailable
	result := updateWorkspaceStatus(workspaceEntity, int32(1), int32(0)) // Pending, Unavailable

	assert.NotNil(t, result)
	assert.Equal(t, int32(1), result.DeployStatus) // Pending
	assert.Equal(t, int32(0), result.Status)       // Unavailable
	assert.False(t, result.UpdatedAt.IsZero())     // UpdatedAt 应该被设置
}

func TestUpdateWorkspaceStatus_DifferentStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	testCases := []struct {
		name           string
		deployStatus   int32
		status         int32
		expectedDeploy int32
		expectedStatus int32
	}{
		{
			name:           "Pending state",
			deployStatus:   int32(1), // Pending
			status:         int32(0), // Unavailable
			expectedDeploy: int32(1),
			expectedStatus: int32(0),
		},
		{
			name:           "Running state",
			deployStatus:   int32(2), // Running
			status:         int32(0), // Unavailable
			expectedDeploy: int32(2),
			expectedStatus: int32(0),
		},
		{
			name:           "Stopping state",
			deployStatus:   int32(9), // Stopping
			status:         int32(0), // Unavailable
			expectedDeploy: int32(9),
			expectedStatus: int32(0),
		},
		{
			name:           "Stopped state",
			deployStatus:   int32(10), // Stopped
			status:         int32(0),  // Unavailable
			expectedDeploy: int32(10),
			expectedStatus: int32(0),
		},
		{
			name:           "Failed state",
			deployStatus:   int32(8), // Failed
			status:         int32(0), // Unavailable
			expectedDeploy: int32(8),
			expectedStatus: int32(0),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
				WorkspaceID:    workspaceID,
				UserID:         456,
				ProjectID:      projectID,
				OrganizationID: orgID,
				DeployStatus:   int32(0),
				Status:         int32(0),
			}

			result := updateWorkspaceStatus(workspaceEntity, tc.deployStatus, tc.status)

			assert.NotNil(t, result)
			assert.Equal(t, tc.expectedDeploy, result.DeployStatus)
			assert.Equal(t, tc.expectedStatus, result.Status)
			assert.False(t, result.UpdatedAt.IsZero())
		})
	}
}

func TestUpdateWorkspaceStatus_ReturnsSameEntity(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         789,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(0),
		Status:         int32(0),
	}

	// 验证返回的是同一个实体指针
	result := updateWorkspaceStatus(workspaceEntity, int32(2), int32(0)) // Running, Unavailable

	assert.Same(t, workspaceEntity, result, "应该返回同一个实体指针")
}

func TestUpdateWorkspaceStatus_UpdatesTimestamp(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         101,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(0),
		Status:         int32(0),
	}

	beforeUpdate := workspaceEntity.UpdatedAt
	result := updateWorkspaceStatus(workspaceEntity, int32(1), int32(0)) // Pending, Unavailable

	assert.NotNil(t, result)
	// UpdatedAt 应该被更新为当前时间
	assert.False(t, result.UpdatedAt.IsZero())
	if !beforeUpdate.IsZero() {
		assert.True(t, result.UpdatedAt.After(beforeUpdate), "UpdatedAt 应该晚于更新前的时间")
	}
}

// 测试 validateExtendWorkspaceStatus 函数 - 允许的状态
func TestValidateExtendWorkspaceStatus_AllowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// 测试INIT状态 - 不应该允许续期
	workspaceInit := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(0), // Init
	}
	err := validateExtendWorkspaceStatus(workspaceInit)
	assert.Error(t, err)

	// 测试PENDING状态 - 不应该允许续期
	workspacePending := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(1), // Pending
	}
	err = validateExtendWorkspaceStatus(workspacePending)
	assert.Error(t, err)

	// 测试RUNNING状态 - 应该允许续期
	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(2), // Running
	}
	err = validateExtendWorkspaceStatus(workspaceRunning)
	assert.Error(t, err)

	// 测试STOPPED状态 - 不应该允许续期
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(10), // Stopped
	}
	err = validateExtendWorkspaceStatus(workspaceStopped)
	assert.Error(t, err)

	// 测试FAILED状态 - 不应该允许续期
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(8), // Failed
	}
	err = validateExtendWorkspaceStatus(workspaceFailed)
	assert.Error(t, err)

	// 测试STOPPING状态 - 不应该允许续期
	workspaceStopping := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(9), // Stopping
	}
	err = validateExtendWorkspaceStatus(workspaceStopping)
	assert.Error(t, err)
}

// 测试 validateExtendWorkspaceStatus 函数 - 不允许的状态
func TestValidateExtendWorkspaceStatus_DisallowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// 测试DELETING状态 - 不应该允许续期
	workspaceDeleting := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		DeployStatus:   int32(11), // Deleting
	}
	err := validateExtendWorkspaceStatus(workspaceDeleting)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to extend")
}
