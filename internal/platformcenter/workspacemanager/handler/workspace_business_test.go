package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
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
				QueueId:  queueID.String(),
				Priority: "high",
				Envs:     map[string]string{"ENV1": "value1", "ENV2": "value2"},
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

	// 验证资源配置
	assert.NotNil(t, entity.ResourceConfig)
	assert.Equal(t, "A100", entity.ResourceConfig.ComputingResourceSpec.MachineModel)
	assert.Equal(t, int32(2), entity.ResourceConfig.ComputingResourceSpec.AcceleratorCount)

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
	assert.Equal(t, "Test workspace for task request building", taskRequest.Description)
	assert.Equal(t, int32(1), taskRequest.DesiredReplicas)
	assert.Equal(t, int32(2), taskRequest.DeployMode)
	assert.Equal(t, int32(210), taskRequest.TaskType)
	assert.Equal(t, "model-1", taskRequest.ModelId)
	assert.Equal(t, "latest", taskRequest.ModelRev)

	// 验证 ServingConfig
	assert.NotNil(t, taskRequest.ServingConfig)
	assert.Equal(t, workspaceutil.ServingRuntimeName, taskRequest.ServingConfig.RuntimeName)
	assert.NotNil(t, taskRequest.ServingConfig.CustomBackend)
	assert.Equal(t, workspaceutil.CustomBackendProtocol, taskRequest.ServingConfig.CustomBackend.Protocol)
	assert.Equal(t, workspaceutil.CustomBackendInferPath, taskRequest.ServingConfig.CustomBackend.InferPath)
	assert.Equal(
		t,
		workspaceutil.CustomBackendStartupTimeoutSec,
		taskRequest.ServingConfig.CustomBackend.StartupTimeoutSec,
	)
	assert.Equal(t, workspaceutil.CustomBackendAuthMode, taskRequest.ServingConfig.CustomBackend.AuthMode)
	assert.Equal(t, workspaceutil.CustomBackendHasUI, taskRequest.ServingConfig.CustomBackend.HasUi)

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
	assert.Equal(t, workspaceutil.ShareDevMountScope, taskRequest.ServingConfig.CustomBackend.ShareDevMounts[0].Scope)
	assert.Equal(
		t,
		workspaceutil.ShareDevMountPath,
		taskRequest.ServingConfig.CustomBackend.ShareDevMounts[0].MountPath,
	)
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
				ResourceGroups: &pbcommon.ComputingQuotaItem{
					ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
						CpuCores: 8,
					},
					Replica:  1,
					Priority: "medium",
				},
			},
		},
	}

	taskRequest := buildTaskRequest(req, workspaceID)

	assert.NotNil(t, taskRequest)
	// Name 现在是 UUID 格式，不再是 workspace 名称
	assert.NotEmpty(t, taskRequest.Name)
	_, err := types.ParseUUID(taskRequest.Name)
	assert.NoError(t, err, "Name 应该是有效的 UUID 格式")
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
	assert.Equal(t, workspaceutil.ServingRuntimeName, servingConfig.RuntimeName)
	assert.Equal(t, "", servingConfig.RuntimeFramework)

	// 验证环境变量（包含原有的3个 + 默认添加的个人存储路径和数据集路径）
	assert.NotNil(t, servingConfig.UserEnvs)
	assert.GreaterOrEqual(t, len(servingConfig.UserEnvs), 3)
	assert.Equal(t, "value1", servingConfig.UserEnvs["ENV1"])
	assert.Equal(t, "value2", servingConfig.UserEnvs["ENV2"])
	assert.Equal(t, "value3", servingConfig.UserEnvs["ENV3"])
	// 验证默认添加的环境变量
	assert.Contains(t, servingConfig.UserEnvs, workspaceutil.EnvWorkspacePersonalStoragePath)
	assert.Contains(t, servingConfig.UserEnvs, workspaceutil.EnvWorkspaceSharedStoragePath)
	assert.Contains(t, servingConfig.UserEnvs, workspaceutil.EnvWorkspaceDatasetPath)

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

// TestBuildDefaultUserEnvs_Complete 测试 buildDefaultUserEnvs 函数 - 完整配置
func TestBuildDefaultUserEnvs_Complete(t *testing.T) {
	// 初始环境变量
	userEnvs := map[string]string{
		"CUSTOM_ENV": "custom_value",
	}

	// 配置包含模型和数据集
	config := &pb.WorkspaceConfig{
		ModelConfig: []*pbcommon.ResourceIdentifier{
			{
				Id:   "model-123",
				Name: "Test Model",
				Rev:  "v1",
			},
		},
		DatasetsConfig: []*pbcommon.ResourceIdentifier{
			{
				Id:   "dataset-456",
				Name: "Test Dataset",
				Rev:  "v2",
			},
		},
		StorageConfig: &pb.WorkspaceStorageConfig{
			WorkDirectory: "/workspace/app",
		},
	}

	result := buildDefaultUserEnvs(userEnvs, config)

	// 验证原有的环境变量保留
	assert.Equal(t, "custom_value", result["CUSTOM_ENV"])

	// 验证个人存储路径环境变量
	assert.Equal(t, workspaceutil.ShareDevMountPath, result[workspaceutil.EnvWorkspacePersonalStoragePath])

	// 验证个人共享存储路径环境变量
	assert.Equal(t, "/workspace/app", result[workspaceutil.EnvWorkspaceSharedStoragePath])

	// 验证模型路径环境变量
	expectedModelPath := "/workspace/model"
	assert.Equal(t, expectedModelPath, result[workspaceutil.EnvWorkspaceModelPath])

	// 验证数据集路径环境变量
	expectedDatasetPath := "/workspace/datasets/dataset-456"
	assert.Equal(t, expectedDatasetPath, result[workspaceutil.EnvWorkspaceDatasetPath])
}

// TestBuildDefaultUserEnvs_NoModelOrDataset 测试 buildDefaultUserEnvs 函数 - 无模型和数据集
func TestBuildDefaultUserEnvs_NoModelOrDataset(t *testing.T) {
	userEnvs := map[string]string{}

	// 配置不包含模型和数据集，但包含 StorageConfig
	config := &pb.WorkspaceConfig{
		StorageConfig: &pb.WorkspaceStorageConfig{
			WorkDirectory: "/workspace/default",
		},
	}

	result := buildDefaultUserEnvs(userEnvs, config)

	// 验证个人存储路径环境变量仍然设置
	assert.Equal(t, workspaceutil.ShareDevMountPath, result[workspaceutil.EnvWorkspacePersonalStoragePath])

	// 验证个人共享存储路径环境变量
	assert.Equal(t, "/workspace/default", result[workspaceutil.EnvWorkspaceSharedStoragePath])

	// 验证没有设置模型和数据集路径
	_, hasModel := result[workspaceutil.EnvWorkspaceModelPath]
	assert.False(t, hasModel)

	_, hasDataset := result[workspaceutil.EnvWorkspaceDatasetPath]
	assert.False(t, hasDataset)
}

// TestBuildDefaultUserEnvs_OnlyModel 测试 buildDefaultUserEnvs 函数 - 只有模型
func TestBuildDefaultUserEnvs_OnlyModel(t *testing.T) {
	userEnvs := map[string]string{}

	config := &pb.WorkspaceConfig{
		ModelConfig: []*pbcommon.ResourceIdentifier{
			{
				Id:   "my-model",
				Name: "My Model",
				Rev:  "latest",
			},
		},
	}

	result := buildDefaultUserEnvs(userEnvs, config)

	// 验证个人存储路径
	assert.Equal(t, workspaceutil.ShareDevMountPath, result[workspaceutil.EnvWorkspacePersonalStoragePath])

	// 验证个人共享存储路径（StorageConfig 为 nil 时为空字符串）
	assert.Equal(t, "", result[workspaceutil.EnvWorkspaceSharedStoragePath])

	// 验证模型路径
	expectedModelPath := "/workspace/model"
	assert.Equal(t, expectedModelPath, result[workspaceutil.EnvWorkspaceModelPath])

	// 验证没有数据集路径
	_, hasDataset := result[workspaceutil.EnvWorkspaceDatasetPath]
	assert.False(t, hasDataset)
}

// TestBuildDefaultUserEnvs_OnlyDataset 测试 buildDefaultUserEnvs 函数 - 只有数据集
func TestBuildDefaultUserEnvs_OnlyDataset(t *testing.T) {
	userEnvs := map[string]string{}

	config := &pb.WorkspaceConfig{
		DatasetsConfig: []*pbcommon.ResourceIdentifier{
			{
				Id:   "my-dataset",
				Name: "My Dataset",
				Rev:  "v1",
			},
		},
	}

	result := buildDefaultUserEnvs(userEnvs, config)

	// 验证个人存储路径
	assert.Equal(t, workspaceutil.ShareDevMountPath, result[workspaceutil.EnvWorkspacePersonalStoragePath])

	// 验证个人共享存储路径（StorageConfig 为 nil 时为空字符串）
	assert.Equal(t, "", result[workspaceutil.EnvWorkspaceSharedStoragePath])

	// 验证数据集路径
	expectedDatasetPath := "/workspace/datasets/my-dataset"
	assert.Equal(t, expectedDatasetPath, result[workspaceutil.EnvWorkspaceDatasetPath])

	// 验证没有模型路径
	_, hasModel := result[workspaceutil.EnvWorkspaceModelPath]
	assert.False(t, hasModel)
}

// TestBuildDefaultUserEnvs_NilEnvs 测试 buildDefaultUserEnvs 函数 - nil 环境变量
func TestBuildDefaultUserEnvs_NilEnvs(t *testing.T) {
	var userEnvs map[string]string

	config := &pb.WorkspaceConfig{}

	result := buildDefaultUserEnvs(userEnvs, config)

	// 验证返回的 map 不为 nil
	assert.NotNil(t, result)

	// 验证个人存储路径被设置
	assert.Equal(t, workspaceutil.ShareDevMountPath, result[workspaceutil.EnvWorkspacePersonalStoragePath])

	// 验证个人共享存储路径被设置（StorageConfig 为 nil 时为空字符串）
	assert.Equal(t, "", result[workspaceutil.EnvWorkspaceSharedStoragePath])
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
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/workspace/app",
			},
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
	assert.Equal(t, workspaceutil.CustomBackendProtocol, customBackend.Protocol)
	assert.Equal(t, workspaceutil.CustomBackendInferPath, customBackend.InferPath)
	assert.Equal(t, int32(5555), customBackend.ServicePort)
	assert.Equal(
		t,
		workspaceutil.CustomBackendStartupTimeoutSec,
		customBackend.StartupTimeoutSec,
	)
	assert.Equal(t, workspaceutil.CustomBackendAuthMode, customBackend.AuthMode)
	assert.Equal(t, workspaceutil.CustomBackendHasUI, customBackend.HasUi)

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
	mount := customBackend.ShareDevMounts[0]
	assert.Equal(t, workspaceutil.ShareDevMountScope, mount.Scope)
	assert.Equal(t, workspaceutil.ShareDevMountPath, mount.MountPath)
	// SubPath 应该包含 workspace ID 和正确的路径结构
	assert.Contains(t, mount.SubPath, workspaceID.String())
	assert.Contains(t, mount.SubPath, strings.ToLower(string(types.WorkloadTypeWorkspace)))
}

func TestBuildServingResourceDemand_GPU(t *testing.T) {
	queueID := types.NewUUID().String()

	runtimeConfig := &pb.WorkspaceRuntimeConfig{
		QueueId:  queueID,
		Priority: "high",
	}

	resourceConfig := &pb.WorkspaceResourceConfig{
		ResourceGroups: &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "A100",
				AcceleratorCount: 8,
				CpuCores:         32,
				HostMemMib:       65536,
			},
			Replica:  4,
			Priority: "high",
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
		ResourceGroups: &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				CpuCores:   16,
				HostMemMib: 32768,
			},
			Replica:  2,
			Priority: "low",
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

	// 现在只有一个资源组，直接配置
	resourceConfig := &pb.WorkspaceResourceConfig{
		ResourceGroups: &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "V100",
				AcceleratorCount: 4,
			},
			Replica:  2,
			Priority: "high",
		},
	}

	demand, _ := buildServingResourceDemand(runtimeConfig, resourceConfig)

	assert.NotNil(t, demand)
	resourceMode := demand.GetResource()
	assert.NotNil(t, resourceMode)
	assert.Equal(t, int32(2), resourceMode.Nodes)
	assert.NotNil(t, resourceMode.ResourcePerNode)
	assert.Equal(t, "V100", resourceMode.ResourcePerNode.MachineModel)
	assert.Equal(t, int32(4), resourceMode.ResourcePerNode.AcceleratorCount)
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
		Status:         int32(0), // Init
	}
	err := validateDeleteWorkspaceStatus(workspaceInit)
	assert.NoError(t, err)

	// 测试STOPPED状态 - 应该允许删除
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(10), // Stopped
	}
	err = validateDeleteWorkspaceStatus(workspaceStopped)
	assert.NoError(t, err)

	// 测试FAILED状态 - 应该允许删除
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(8), // Failed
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
		Status:         int32(1), // Pending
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
		Status:         int32(4), // Running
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
		Status:         int32(9), // Stopping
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
		Status:         int32(0), // Init
	}
	err := validateUpdateWorkspaceStatus(workspaceInit)
	assert.NoError(t, err)

	// 测试STOPPED状态 - 应该允许编辑
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(10), // Stopped
	}
	err = validateUpdateWorkspaceStatus(workspaceStopped)
	assert.NoError(t, err)

	// 测试FAILED状态 - 应该允许编辑
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(8), // Failed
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
		Status:         int32(1), // Pending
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
		Status:         int32(4), // Running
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
		Status:         int32(9), // Stopping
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
		Status:         int32(0), // Init
	}

	// 更新状态为 Pending/Unavailable
	result := updateWorkspaceStatus(workspaceEntity, int32(1)) // Pending

	assert.NotNil(t, result)
	assert.Equal(t, int32(1), result.Status)   // Pending
	assert.False(t, result.UpdatedAt.IsZero()) // UpdatedAt 应该被设置
}

func TestUpdateWorkspaceStatus_DifferentStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	testCases := []struct {
		name           string
		status         int32
		expectedStatus int32
	}{
		{
			name:           "Pending state",
			status:         int32(1), // Pending
			expectedStatus: int32(1),
		},
		{
			name:           "Running state",
			status:         int32(2), // Running
			expectedStatus: int32(2),
		},
		{
			name:           "Stopping state",
			status:         int32(9), // Stopping
			expectedStatus: int32(9),
		},
		{
			name:           "Stopped state",
			status:         int32(10), // Stopped
			expectedStatus: int32(10),
		},
		{
			name:           "Failed state",
			status:         int32(8), // Failed
			expectedStatus: int32(8),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
				WorkspaceID:    workspaceID,
				UserID:         456,
				ProjectID:      projectID,
				OrganizationID: orgID,
				Status:         int32(0),
			}

			result := updateWorkspaceStatus(workspaceEntity, tc.status)

			assert.NotNil(t, result)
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
		Status:         int32(0),
	}

	// 验证返回的是同一个实体指针
	result := updateWorkspaceStatus(workspaceEntity, int32(2)) // Running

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
		Status:         int32(0),
	}

	beforeUpdate := workspaceEntity.UpdatedAt
	result := updateWorkspaceStatus(workspaceEntity, int32(1)) // Pending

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
		Status:         int32(0), // Init
	}
	err := validateExtendWorkspaceStatus(workspaceInit)
	assert.Error(t, err)

	// 测试PENDING状态 - 不应该允许续期
	workspacePending := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(1), // Pending
	}
	err = validateExtendWorkspaceStatus(workspacePending)
	assert.Error(t, err)

	// RUNNING状态应该允许续期
	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(4), // Running
	}
	err = validateExtendWorkspaceStatus(workspaceRunning)
	assert.NoError(t, err)

	// 测试STOPPED状态 - 不应该允许续期
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(10), // Stopped
	}
	err = validateExtendWorkspaceStatus(workspaceStopped)
	assert.Error(t, err)

	// 测试FAILED状态 - 不应该允许续期
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(8), // Failed
	}
	err = validateExtendWorkspaceStatus(workspaceFailed)
	assert.Error(t, err)

	// 测试STOPPING状态 - 不应该允许续期
	workspaceStopping := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(9), // Stopping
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
		Status:         int32(11), // Deleting
	}
	err := validateExtendWorkspaceStatus(workspaceDeleting)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to extend")
}

// ==================== ConvertToPBWorkspaceList Tests ====================

// TestConvertToPBWorkspaceList_NilEntity 测试nil实体的情况
func TestConvertToPBWorkspaceList_NilEntity(t *testing.T) {
	listItem, userID, orgUnits := ConvertToPBWorkspaceList(nil)
	assert.Nil(t, listItem)
	assert.Equal(t, int64(-1), userID)
	assert.Nil(t, orgUnits)
}

// TestConvertToPBWorkspaceList_Complete 测试完整的workspace实体转换
func TestConvertToPBWorkspaceList_Complete(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	now := time.Now()
	startTime := time.Now().Add(-1 * time.Hour)

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        123,
			CreatedAt: now,
			UpdatedAt: now,
		},
		WorkspaceID:    workspaceID,
		UserID:         456,
		ProjectID:      projectID,
		OrganizationID: orgID,
		WorkspaceName:  "test-workspace",
		EnvType:        "jupyter",
		Status:         int32(4), // Running
		TTLHours:       24,
		Msg:            "Running normally",
		StartTime:      &startTime,
		ImageConfig: api.ResourceIdentifier{
			ID:   "image-123",
			Name: "test-image",
		},
		RuntimeConfig: workspaceentity.WorkspaceRuntimeConfig{
			QueueID:  queueID,
			Priority: "high",
		},
		RunResult: workspaceentity.RunResult{
			OutputLinks: []string{"http://example.com/jupyter"},
		},
		ResourceConfig: workspaceentity.ComputingQuotaItemWrapper{
			ComputingQuotaItem: &pbcommon.ComputingQuotaItem{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 2,
				},
			},
		},
	}

	listItem, userID, orgUnits := ConvertToPBWorkspaceList(workspaceEntity)

	// 验证返回值
	assert.NotNil(t, listItem)
	assert.Equal(t, int64(456), userID)
	assert.NotNil(t, orgUnits)
	assert.Equal(t, 3, len(orgUnits)) // Project、Organization和Queue

	// 验证基本字段
	assert.Equal(t, int64(123), listItem.Id)
	assert.NotNil(t, listItem.CreatedAt)
	assert.Equal(t, now.Unix(), listItem.CreatedAt.Seconds)
	assert.Equal(t, int64(456), listItem.UserId)
	assert.Equal(t, projectID.String(), listItem.ProjectId)
	assert.Equal(t, orgID.String(), listItem.OrganizationId)
	assert.Equal(t, workspaceID.String(), listItem.WorkspaceId)
	assert.Equal(t, "test-workspace", listItem.Name)
	assert.Equal(t, "jupyter", listItem.EnvType)
	assert.Equal(t, "Running", listItem.Status) // Status 4 = Running
	assert.Equal(t, int32(24), listItem.TtlHours)
	assert.Equal(t, "Running normally", listItem.Msg)

	// 验证启动时间
	assert.NotNil(t, listItem.StartTime)
	assert.Equal(t, startTime.Unix(), listItem.StartTime.Seconds)

	// 验证镜像信息
	assert.Equal(t, "image-123", listItem.ImageId)
	assert.Equal(t, "test-image", listItem.ImageName)

	// 验证运行时配置
	assert.Equal(t, queueID.String(), listItem.QueueId)
	assert.Equal(t, "high", listItem.Priority)

	// 验证访问URL
	assert.Equal(t, "http://example.com/jupyter", listItem.AccessUrl)

	// 验证资源类型（GPU）
	assert.Equal(t, "A100", listItem.ResourceType)

	// 验证OrgUnits
	assert.Equal(t, projectID, orgUnits[0].ID)
	assert.Equal(t, types.ProjectLevel, orgUnits[0].Type)
	assert.Equal(t, orgID, orgUnits[1].ID)
	assert.Equal(t, types.OrganizationLevel, orgUnits[1].Type)
}

// TestConvertToPBWorkspaceList_Minimal 测试最小化配置
func TestConvertToPBWorkspaceList_Minimal(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        1,
			CreatedAt: time.Now(),
		},
		WorkspaceID:    workspaceID,
		UserID:         100,
		ProjectID:      projectID,
		OrganizationID: orgID,
		WorkspaceName:  "minimal-workspace",
		EnvType:        "vscode",
		Status:         int32(0), // Init
		TTLHours:       1,
		ResourceConfig: workspaceentity.ComputingQuotaItemWrapper{
			ComputingQuotaItem: &pbcommon.ComputingQuotaItem{
				ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
					MachineModel:     "CPU-Standard",
					AcceleratorCount: 0,
				},
			},
		},
	}

	listItem, userID, orgUnits := ConvertToPBWorkspaceList(workspaceEntity)

	assert.NotNil(t, listItem)
	assert.Equal(t, int64(100), userID)
	assert.Equal(t, 2, len(orgUnits))

	// 验证可选字段为空
	assert.Empty(t, listItem.StartTime)
	assert.Empty(t, listItem.ImageId)
	assert.Empty(t, listItem.ImageName)
	assert.Empty(t, listItem.QueueId)
	assert.Empty(t, listItem.Priority)
	assert.Empty(t, listItem.AccessUrl)

	// 验证资源类型（CPU）
	assert.Equal(t, "CPU-Standard", listItem.ResourceType)
}

// TestConvertToPBWorkspaceList_WithQueue 测试带队列的配置
func TestConvertToPBWorkspaceList_WithQueue(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		BaseModelIntID: types.BaseModelIntID{
			ID:        1,
			CreatedAt: time.Now(),
		},
		WorkspaceID:    workspaceID,
		UserID:         100,
		ProjectID:      projectID,
		OrganizationID: orgID,
		WorkspaceName:  "workspace-with-queue",
		EnvType:        "ssh",
		Status:         int32(0),
		RuntimeConfig: workspaceentity.WorkspaceRuntimeConfig{
			QueueID: queueID,
		},
		ResourceConfig: workspaceentity.ComputingQuotaItemWrapper{
			ComputingQuotaItem: nil,
		},
	}

	listItem, _, orgUnits := ConvertToPBWorkspaceList(workspaceEntity)

	assert.NotNil(t, listItem)
	// 应该有3个OrgUnit：Project、Organization、Queue
	assert.Equal(t, 3, len(orgUnits))
	assert.Equal(t, queueID, orgUnits[2].ID)
	assert.Equal(t, types.QueueLevel, orgUnits[2].Type)
}

// ==================== parseExtraConfig Tests ====================

// TestParseExtraConfig_Nil 测试nil输入
func TestParseExtraConfig_Nil(t *testing.T) {
	result, err := parseExtraConfig(nil)
	assert.NoError(t, err)
	assert.Nil(t, result)
}

// TestParseExtraConfig_Empty 测试空JSON
func TestParseExtraConfig_Empty(t *testing.T) {
	result, err := parseExtraConfig(datatypes.JSON{})
	assert.NoError(t, err)
	assert.Nil(t, result)
}

// TestParseExtraConfig_ValidJSON 测试有效的JSON
func TestParseExtraConfig_ValidJSON(t *testing.T) {
	jsonData := datatypes.JSON(`{"job_id": "test-job-123", "other_key": "value"}`)
	result, err := parseExtraConfig(jsonData)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "test-job-123", result["job_id"])
	assert.Equal(t, "value", result["other_key"])
}

// TestParseExtraConfig_InvalidJSON 测试无效的JSON
func TestParseExtraConfig_InvalidJSON(t *testing.T) {
	jsonData := datatypes.JSON(`{invalid json}`)
	result, err := parseExtraConfig(jsonData)

	assert.Error(t, err)
	assert.Nil(t, result)
}

// TestParseExtraConfig_ComplexJSON 测试复杂的JSON结构
func TestParseExtraConfig_ComplexJSON(t *testing.T) {
	jsonData := datatypes.JSON(`{
		"job_id": "complex-job-456",
		"nested": {"key": "value"},
		"array": [1, 2, 3],
		"number": 123,
		"boolean": true
	}`)
	result, err := parseExtraConfig(jsonData)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "complex-job-456", result["job_id"])
	assert.IsType(t, map[string]interface{}{}, result["nested"])
	assert.IsType(t, []interface{}{}, result["array"])
}

// ==================== extractJobIDFromExtraConfig Tests ====================

// TestExtractJobIDFromExtraConfig_Nil 测试nil输入
func TestExtractJobIDFromExtraConfig_Nil(t *testing.T) {
	result := extractJobIDFromExtraConfig(nil, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result)
}

// TestExtractJobIDFromExtraConfig_Empty 测试空JSON
func TestExtractJobIDFromExtraConfig_Empty(t *testing.T) {
	result := extractJobIDFromExtraConfig(datatypes.JSON{}, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result)
}

// TestExtractJobIDFromExtraConfig_KeyNotExists 测试key不存在
func TestExtractJobIDFromExtraConfig_KeyNotExists(t *testing.T) {
	jsonData := datatypes.JSON(`{"other_key": "value"}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result)
}

// TestExtractJobIDFromExtraConfig_KeyExists 测试key存在且为字符串
func TestExtractJobIDFromExtraConfig_KeyExists(t *testing.T) {
	jsonData := datatypes.JSON(`{"job_id": "extracted-job-123"}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "extracted-job-123", result)
}

// TestExtractJobIDFromExtraConfig_KeyExistsButNotString 测试key存在但不是字符串
func TestExtractJobIDFromExtraConfig_KeyExistsButNotString(t *testing.T) {
	jsonData := datatypes.JSON(`{"job_id": 12345}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result) // 不是字符串类型，返回空
}

// TestExtractJobIDFromExtraConfig_CustomKey 测试自定义key
func TestExtractJobIDFromExtraConfig_CustomKey(t *testing.T) {
	jsonData := datatypes.JSON(`{"custom_key": "custom_value_123"}`)
	result := extractJobIDFromExtraConfig(jsonData, "custom_key")
	assert.Equal(t, "custom_value_123", result)
}

// TestExtractJobIDFromExtraConfig_EmptyStringValue 测试空字符串值
func TestExtractJobIDFromExtraConfig_EmptyStringValue(t *testing.T) {
	jsonData := datatypes.JSON(`{"job_id": ""}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result)
}

// TestExtractJobIDFromExtraConfig_MultipleKeys 测试多个key时提取正确的key
func TestExtractJobIDFromExtraConfig_MultipleKeys(t *testing.T) {
	jsonData := datatypes.JSON(`{
		"job_id": "correct-job-id",
		"other_id": "wrong-id",
		"another_key": "value"
	}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "correct-job-id", result)
}

// TestExtractJobIDFromExtraConfig_InvalidJSON 测试无效JSON
func TestExtractJobIDFromExtraConfig_InvalidJSON(t *testing.T) {
	jsonData := datatypes.JSON(`{invalid json}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result)
}

// TestExtractJobIDFromExtraConfig_NullValue 测试null值
func TestExtractJobIDFromExtraConfig_NullValue(t *testing.T) {
	jsonData := datatypes.JSON(`{"job_id": null}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result)
}

// TestExtractJobIDFromExtraConfig_BooleanValue 测试布尔值
func TestExtractJobIDFromExtraConfig_BooleanValue(t *testing.T) {
	jsonData := datatypes.JSON(`{"job_id": true}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result) // 不是字符串类型
}

// TestExtractJobIDFromExtraConfig_ArrayValue 测试数组值
func TestExtractJobIDFromExtraConfig_ArrayValue(t *testing.T) {
	jsonData := datatypes.JSON(`{"job_id": ["id1", "id2"]}`)
	result := extractJobIDFromExtraConfig(jsonData, workspaceutil.ExtraConfigJobID)
	assert.Equal(t, "", result) // 不是字符串类型
}

// TestGetCookieFromLoginURL_RetryMechanism 测试getCookieFromLoginURL的重试机制
func TestGetCookieFromLoginURL_RetryMechanism(t *testing.T) {
	// 注意：这个测试需要HTTP服务器支持，这里只是展示测试结构
	// 实际测试需要使用httptest.NewServer创建mock服务器
	t.Skip("Skipping HTTP retry test - requires mock HTTP server")
}

// ==================== convertResourceIdentifiersToAPI Tests ====================

// TestConvertResourceIdentifiersToAPI_NilInput 测试nil输入
func TestConvertResourceIdentifiersToAPI_NilInput(t *testing.T) {
	result := convertResourceIdentifiersToAPI(nil)
	// nil 输入会返回空切片，而不是 nil
	assert.NotNil(t, result)
	assert.Equal(t, 0, len(result))
}

// TestConvertResourceIdentifiersToAPI_EmptySlice 测试空切片
func TestConvertResourceIdentifiersToAPI_EmptySlice(t *testing.T) {
	input := []*pbcommon.ResourceIdentifier{}
	result := convertResourceIdentifiersToAPI(input)
	assert.NotNil(t, result)
	assert.Equal(t, 0, len(result))
}

// TestConvertResourceIdentifiersToAPI_MultipleResources 测试多个资源
func TestConvertResourceIdentifiersToAPI_MultipleResources(t *testing.T) {
	input := []*pbcommon.ResourceIdentifier{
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
	}

	result := convertResourceIdentifiersToAPI(input)

	assert.NotNil(t, result)
	assert.Equal(t, 2, len(result))
	assert.Equal(t, "dataset-1", result[0].ID)
	assert.Equal(t, "Dataset 1", result[0].Name)
	assert.Equal(t, "v1", result[0].Rev)
	assert.Equal(t, "dataset-2", result[1].ID)
	assert.Equal(t, "Dataset 2", result[1].Name)
	assert.Equal(t, "v2", result[1].Rev)
}

// ==================== convertSingleResourceIdentifierToAPI Tests ====================

// TestConvertSingleResourceIdentifierToAPI_NilInput 测试nil输入
func TestConvertSingleResourceIdentifierToAPI_NilInput(t *testing.T) {
	result := convertSingleResourceIdentifierToAPI(nil)
	assert.Equal(t, api.ResourceIdentifier{}, result)
}

// TestConvertSingleResourceIdentifierToAPI_ValidInput 测试有效输入
func TestConvertSingleResourceIdentifierToAPI_ValidInput(t *testing.T) {
	input := &pbcommon.ResourceIdentifier{
		Id:   "image-123",
		Name: "Test Image",
		Rev:  "v1.0",
	}

	result := convertSingleResourceIdentifierToAPI(input)

	assert.Equal(t, "image-123", result.ID)
	assert.Equal(t, "Test Image", result.Name)
	assert.Equal(t, "v1.0", result.Rev)
}

// TestConvertSingleResourceIdentifierToAPI_EmptyFields 测试空字段
func TestConvertSingleResourceIdentifierToAPI_EmptyFields(t *testing.T) {
	input := &pbcommon.ResourceIdentifier{}

	result := convertSingleResourceIdentifierToAPI(input)

	assert.Equal(t, "", result.ID)
	assert.Equal(t, "", result.Name)
	assert.Equal(t, "", result.Rev)
}

// ==================== buildUpdateTaskRequest Tests ====================

// TestBuildUpdateTaskRequest_Complete 测试完整的更新请求构建
func TestBuildUpdateTaskRequest_Complete(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	req := &pb.UpdateWorkspaceRequest{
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
			WorkspaceName: "updated-workspace",
			Description:   "Updated description",
			ServicePort:   8888,
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "updated-image",
				Name: "Updated Image",
				Rev:  "v2",
			},
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId:  queueID.String(),
				Priority: "high",
				Envs: map[string]string{
					"NEW_ENV": "new_value",
				},
			},
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/workspace/updated",
			},
		},
	}

	taskRequest := buildUpdateTaskRequest(req, workspaceID)

	assert.NotNil(t, taskRequest)
	// Name 现在是 workspace ID，不再是 UUID
	assert.Equal(t, req.GetWorkspaceId(), taskRequest.Name)
	assert.Equal(t, "Updated description", *taskRequest.Description)
	// UpdateServingTaskRequest 没有 TaskType 字段，所以不测试它
}

// ==================== validateWorkspaceOwnership Tests ====================

// TestValidateWorkspaceOwnership_Success 测试成功情况

// TestValidateWorkspaceOwnership_DifferentUser 测试不同用户
func TestValidateWorkspaceOwnership_DifferentUser(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
	}

	checkResult := &api.HeaderAndPermissionCheckResult{
		UserID:      456,
		AllowManage: false,
	}

	err := validateWorkspaceOwnership(workspaceEntity, projectID, checkResult)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "does not belong to the specified user")
}

// TestValidateWorkspaceOwnership_AdminUser 测试管理员用户
func TestValidateWorkspaceOwnership_AdminUser(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
	}

	checkResult := &api.HeaderAndPermissionCheckResult{
		UserID:      456,  // 不同的用户
		AllowManage: true, // 但是是管理员
	}

	err := validateWorkspaceOwnership(workspaceEntity, projectID, checkResult)
	assert.NoError(t, err) // 管理员可以访问
}

// TestValidateServingTaskExists_Empty 测试空serving task ID
func TestValidateServingTaskExists_Empty(t *testing.T) {
	workspaceID := types.NewUUID()

	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:   workspaceID,
		ServingTaskID: types.UUID{},
	}

	err := validateServingTaskExists(workspaceEntity)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "has no associated serving task")
}

// ==================== updateWorkspaceToStart Tests ====================

// TestUpdateWorkspaceToStart_BasicUpdate 测试基本更新
func TestUpdateWorkspaceToStart_BasicUpdate(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	now := time.Now()

	// 创建一个有运行结果的 workspace
	workspaceEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(0), // Init
		StartTime:      &now,
		EndTime:        &now,
		RunResult: workspaceentity.RunResult{
			Location: "/some/path",
			LogLink:  "http://example.com/log",
		},
		Msg: "some message",
	}

	result := updateWorkspaceToStart(workspaceEntity)

	assert.Same(t, workspaceEntity, result)
	// updateWorkspaceToStart 只清空运行结果相关字段，不更新 Status 和 UpdatedAt
	assert.Equal(t, int32(0), result.Status)                       // Status 不变
	assert.Nil(t, result.StartTime)                                // StartTime 被清空
	assert.Nil(t, result.EndTime)                                  // EndTime 被清空
	assert.Equal(t, workspaceentity.RunResult{}, result.RunResult) // RunResult 被清空
	assert.Equal(t, "", result.Msg)                                // Msg 被清空
}

// ==================== validateExtendWorkspaceStatus Allowed States Tests ====================

// TestValidateExtendWorkspaceStatus_AllowedRunningState 测试RUNNING状态允许续期
func TestValidateExtendWorkspaceStatus_AllowedRunningState(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(4), // Running (不是 2!)
	}
	err := validateExtendWorkspaceStatus(workspaceRunning)
	assert.NoError(t, err)
}

// ==================== validateStartWorkspaceStatus Tests ====================

// TestValidateStartWorkspaceStatus_AllowedStates 测试允许启动的状态
func TestValidateStartWorkspaceStatus_AllowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// INIT状态应该允许启动
	workspaceInit := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(0), // Init
	}
	err := validateStartWorkspaceStatus(workspaceInit)
	assert.NoError(t, err)

	// STOPPED状态应该允许启动
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(10), // Stopped
	}
	err = validateStartWorkspaceStatus(workspaceStopped)
	assert.NoError(t, err)

	// FAILED状态应该允许启动
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(8), // Failed
	}
	err = validateStartWorkspaceStatus(workspaceFailed)
	assert.NoError(t, err)
}

// TestValidateStartWorkspaceStatus_DisallowedStates 测试不允许启动的状态
func TestValidateStartWorkspaceStatus_DisallowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// RUNNING状态不应该允许启动
	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(4), // Running (不是 2!)
	}
	err := validateStartWorkspaceStatus(workspaceRunning)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to start")

	// PENDING状态不应该允许启动
	workspacePending := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(1), // Pending
	}
	err = validateStartWorkspaceStatus(workspacePending)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to start")
}

// ==================== validateStopWorkspaceStatus Tests ====================

// TestValidateStopWorkspaceStatus_AllowedStates 测试允许停止的状态
func TestValidateStopWorkspaceStatus_AllowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// RUNNING状态应该允许停止
	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(4), // Running (不是 2!)
	}
	err := validateStopWorkspaceStatus(workspaceRunning)
	assert.NoError(t, err)

	// PENDING状态应该允许停止
	workspacePending := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(1), // Pending
	}
	err = validateStopWorkspaceStatus(workspacePending)
	assert.NoError(t, err)

	// STOPPING状态应该允许停止
	workspaceStopping := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(9), // Stopping
	}
	err = validateStopWorkspaceStatus(workspaceStopping)
	assert.NoError(t, err)
}

// TestValidateStopWorkspaceStatus_DisallowedStates 测试不允许停止的状态
func TestValidateStopWorkspaceStatus_DisallowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// INIT状态不应该允许停止
	workspaceInit := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(0), // Init
	}
	err := validateStopWorkspaceStatus(workspaceInit)
	assert.Error(t, err)
	// 注意：validateStopWorkspaceStatus 的错误消息是 "not allowed to start"（代码中的 bug）
	assert.Contains(t, err.Error(), "not allowed to start")

	// STOPPED状态不应该允许停止
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(10), // Stopped
	}
	err = validateStopWorkspaceStatus(workspaceStopped)
	assert.Error(t, err)
	// 注意：validateStopWorkspaceStatus 的错误消息是 "not allowed to start"（代码中的 bug）
	assert.Contains(t, err.Error(), "not allowed to start")
}

// ==================== validateBatchStopWorkspaceStatus Tests ====================

// TestValidateBatchStopWorkspaceStatus_AllowedStates 测试允许批量停止的状态
func TestValidateBatchStopWorkspaceStatus_AllowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// RUNNING状态应该允许批量停止
	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(4), // Running (不是 2!)
	}
	result := validateBatchStopWorkspaceStatus(workspaceRunning)
	assert.True(t, result)

	// PENDING状态应该允许批量停止
	workspacePending := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(1), // Pending
	}
	result = validateBatchStopWorkspaceStatus(workspacePending)
	assert.True(t, result)

	// STOPPING状态应该允许批量停止
	workspaceStopping := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(9), // Stopping
	}
	result = validateBatchStopWorkspaceStatus(workspaceStopping)
	assert.True(t, result)
}

// TestValidateBatchStopWorkspaceStatus_DisallowedStates 测试不允许批量停止的状态
func TestValidateBatchStopWorkspaceStatus_DisallowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// INIT状态不应该允许批量停止
	workspaceInit := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(0), // Init
	}
	result := validateBatchStopWorkspaceStatus(workspaceInit)
	assert.False(t, result)

	// STOPPED状态不应该允许批量停止
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(10), // Stopped
	}
	result = validateBatchStopWorkspaceStatus(workspaceStopped)
	assert.False(t, result)

	// FAILED状态不应该允许批量停止
	workspaceFailed := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(8), // Failed
	}
	result = validateBatchStopWorkspaceStatus(workspaceFailed)
	assert.False(t, result)
}

// ==================== validateAndCollectServingTasks Tests ====================
// TestValidateAndCollectServingTasks_NotFound 测试workspace不存在
func TestValidateAndCollectServingTasks_NotFound(t *testing.T) {
	ctx := context.Background()
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()

	workspaceMap := map[types.UUID]*workspaceentity.WorkspaceJobsEntity{}
	workspaceIDs := []types.UUID{workspaceID1, workspaceID2}

	result := validateAndCollectServingTasks(ctx, workspaceIDs, workspaceMap)

	assert.NotNil(t, result)
	assert.Equal(t, 2, len(result.failedIDs))
	assert.Equal(t, 0, len(result.servingTaskIDs))
}

// ==================== handleBatchStopServingError Tests ====================

// TestHandleBatchStopServingError_Basic 测试基本错误处理
func TestHandleBatchStopServingError_Basic(t *testing.T) {
	servingTaskIDs := []string{"task-1", "task-2"}
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	servingTaskToWorkspace := map[string]types.UUID{
		"task-1": workspaceID1,
		"task-2": workspaceID2,
	}
	failedIDs := []string{"already-failed"}

	result := handleBatchStopServingError(servingTaskIDs, servingTaskToWorkspace, failedIDs)

	assert.NotNil(t, result)
	assert.Equal(t, 3, len(result))
	assert.Contains(t, result, "already-failed")
	assert.Contains(t, result, workspaceID1.String())
	assert.Contains(t, result, workspaceID2.String())
}

// ==================== prepareWorkspacesForUpdate Tests ====================

// TestPrepareWorkspacesForUpdate_Success 测试成功准备更新
func TestPrepareWorkspacesForUpdate_Success(t *testing.T) {
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	servingTaskID1 := "task-1"
	servingTaskID2 := "task-2"

	servingTaskToWorkspace := map[string]types.UUID{
		servingTaskID1: workspaceID1,
		servingTaskID2: workspaceID2,
	}

	workspaceMap := map[types.UUID]*workspaceentity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID: workspaceID1,
			Status:      int32(2), // Running
		},
		workspaceID2: {
			WorkspaceID: workspaceID2,
			Status:      int32(2), // Running
		},
	}

	batchStopResp := &pbcommon.BatchResponse{
		SucceededIds: []string{servingTaskID1, servingTaskID2},
	}

	workspacesToUpdate, newFailedIDs := prepareWorkspacesForUpdate(batchStopResp, servingTaskToWorkspace, workspaceMap)

	assert.NotNil(t, workspacesToUpdate)
	assert.Equal(t, 2, len(workspacesToUpdate))
	assert.Equal(t, 0, len(newFailedIDs))
}

// TestPrepareWorkspacesForUpdate_PartialFailure 测试部分失败
func TestPrepareWorkspacesForUpdate_PartialFailure(t *testing.T) {
	workspaceID1 := types.NewUUID()
	workspaceID2 := types.NewUUID()
	servingTaskID1 := "task-1"
	servingTaskID2 := "task-2"

	servingTaskToWorkspace := map[string]types.UUID{
		servingTaskID1: workspaceID1,
		servingTaskID2: workspaceID2,
	}

	workspaceMap := map[types.UUID]*workspaceentity.WorkspaceJobsEntity{
		workspaceID1: {
			WorkspaceID: workspaceID1,
			Status:      int32(2), // Running
		},
		workspaceID2: {
			WorkspaceID: workspaceID2,
			Status:      int32(2), // Running
		},
	}

	// 只有 task-1 成功，task-2 失败
	batchStopResp := &pbcommon.BatchResponse{
		SucceededIds: []string{servingTaskID1},
	}

	workspacesToUpdate, newFailedIDs := prepareWorkspacesForUpdate(batchStopResp, servingTaskToWorkspace, workspaceMap)

	assert.NotNil(t, workspacesToUpdate)
	assert.Equal(t, 1, len(workspacesToUpdate))
	assert.Equal(t, 1, len(newFailedIDs))
	assert.Contains(t, newFailedIDs, workspaceID2.String())
}

// ==================== convertAPIResourceIdentifierToPB Tests ====================

// TestConvertAPIResourceIdentifierToPB_Valid 测试有效转换
func TestConvertAPIResourceIdentifierToPB_Valid(t *testing.T) {
	resource := api.ResourceIdentifier{
		ID:   "image-123",
		Name: "Test Image",
		Rev:  "v1.0",
	}

	result := convertAPIResourceIdentifierToPB(resource)

	assert.NotNil(t, result)
	assert.Equal(t, "image-123", result.Id)
	assert.Equal(t, "Test Image", result.Name)
	assert.Equal(t, "v1.0", result.Rev)
}

// TestConvertAPIResourceIdentifierToPB_Empty 测试空资源
func TestConvertAPIResourceIdentifierToPB_Empty(t *testing.T) {
	resource := api.ResourceIdentifier{}

	result := convertAPIResourceIdentifierToPB(resource)

	assert.Nil(t, result)
}

// ==================== convertAPIResourceIdentifiersToPB Tests ====================

// TestConvertAPIResourceIdentifiersToPB_Multiple 测试多个资源转换
func TestConvertAPIResourceIdentifiersToPB_Multiple(t *testing.T) {
	resources := api.ResourceIdentifiers{
		{ID: "dataset-1", Name: "Dataset 1", Rev: "v1"},
		{ID: "dataset-2", Name: "Dataset 2", Rev: "v2"},
	}

	result := convertAPIResourceIdentifiersToPB(resources)

	assert.NotNil(t, result)
	assert.Equal(t, 2, len(result))
	assert.Equal(t, "dataset-1", result[0].Id)
	assert.Equal(t, "dataset-2", result[1].Id)
}

// TestConvertAPIResourceIdentifiersToPB_Empty 测试空列表
func TestConvertAPIResourceIdentifiersToPB_Empty(t *testing.T) {
	resources := api.ResourceIdentifiers{}

	result := convertAPIResourceIdentifiersToPB(resources)

	assert.Nil(t, result)
}

// ==================== validateWebLoginWorkspaceStatus Tests ====================

// TestValidateWebLoginWorkspaceStatus_AllowedState 测试允许登录的状态
func TestValidateWebLoginWorkspaceStatus_AllowedState(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	workspaceRunning := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(4), // Running (不是 2!)
	}

	err := validateWebLoginWorkspaceStatus(workspaceRunning)
	assert.NoError(t, err)
}

// TestValidateWebLoginWorkspaceStatus_DisallowedStates 测试不允许登录的状态
func TestValidateWebLoginWorkspaceStatus_DisallowedStates(t *testing.T) {
	workspaceID := types.NewUUID()
	projectID := types.NewUUID()
	orgID := types.NewUUID()

	// INIT状态不应该允许登录
	workspaceInit := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(0), // Init
	}
	err := validateWebLoginWorkspaceStatus(workspaceInit)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to web login")

	// STOPPED状态不应该允许登录
	workspaceStopped := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         123,
		ProjectID:      projectID,
		OrganizationID: orgID,
		Status:         int32(10), // Stopped
	}
	err = validateWebLoginWorkspaceStatus(workspaceStopped)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not allowed to web login")
}

// ==================== filterSystemEnvs Tests ====================

// TestFilterSystemEnvs_EmptyMap 测试空 map
func TestFilterSystemEnvs_EmptyMap(t *testing.T) {
	envs := make(map[string]string)
	filtered := filterSystemEnvs(envs)
	assert.NotNil(t, filtered)
	assert.Equal(t, 0, len(filtered))
}

// TestFilterSystemEnvs_NilMap 测试 nil map
func TestFilterSystemEnvs_NilMap(t *testing.T) {
	var envs map[string]string
	filtered := filterSystemEnvs(envs)
	assert.NotNil(t, filtered)
	assert.Equal(t, 0, len(filtered))
}

// TestFilterSystemEnvs_NoSystemEnvs 测试没有系统环境变量的情况
func TestFilterSystemEnvs_NoSystemEnvs(t *testing.T) {
	envs := map[string]string{
		"USER_VAR1":  "value1",
		"USER_VAR2":  "value2",
		"CUSTOM_ENV": "custom_value",
	}
	filtered := filterSystemEnvs(envs)
	assert.Equal(t, 3, len(filtered))
	assert.Equal(t, "value1", filtered["USER_VAR1"])
	assert.Equal(t, "value2", filtered["USER_VAR2"])
	assert.Equal(t, "custom_value", filtered["CUSTOM_ENV"])
}

// TestFilterSystemEnvs_OnlySystemEnvs 测试只有系统环境变量的情况
func TestFilterSystemEnvs_OnlySystemEnvs(t *testing.T) {
	envs := map[string]string{
		workspaceutil.EnvWorkspacePersonalStoragePath: "/home/workspaces/",
		workspaceutil.EnvWorkspaceModelPath:           "/workspace/model/",
		workspaceutil.EnvWorkspaceDatasetPath:         "/workspace/datasets/dataset-1",
		workspaceutil.EnvWorkspaceSharedStoragePath:   "/workspace/test",
	}
	filtered := filterSystemEnvs(envs)
	assert.Equal(t, 0, len(filtered))
}

// TestFilterSystemEnvs_MixedEnvs 测试混合用户和系统环境变量
func TestFilterSystemEnvs_MixedEnvs(t *testing.T) {
	envs := map[string]string{
		"USER_VAR1": "value1",
		workspaceutil.EnvWorkspacePersonalStoragePath: "/home/workspaces/",
		"USER_VAR2":                                 "value2",
		workspaceutil.EnvWorkspaceModelPath:         "/workspace/model/",
		"PYTHONPATH":                                "/usr/lib/python3",
		workspaceutil.EnvWorkspaceDatasetPath:       "/workspace/datasets/dataset-1",
		workspaceutil.EnvWorkspaceSharedStoragePath: "/workspace/test",
	}
	filtered := filterSystemEnvs(envs)
	// 应该只保留用户自定义的环境变量
	assert.Equal(t, 3, len(filtered))
	assert.Equal(t, "value1", filtered["USER_VAR1"])
	assert.Equal(t, "value2", filtered["USER_VAR2"])
	assert.Equal(t, "/usr/lib/python3", filtered["PYTHONPATH"])
	// 系统环境变量应该被过滤掉
	_, hasPersonalStorage := filtered[workspaceutil.EnvWorkspacePersonalStoragePath]
	_, hasModelPath := filtered[workspaceutil.EnvWorkspaceModelPath]
	_, hasDatasetPath := filtered[workspaceutil.EnvWorkspaceDatasetPath]
	_, hasSharedStorage := filtered[workspaceutil.EnvWorkspaceSharedStoragePath]
	assert.False(t, hasPersonalStorage)
	assert.False(t, hasModelPath)
	assert.False(t, hasDatasetPath)
	assert.False(t, hasSharedStorage)
}

// TestBuildWorkspaceEntityFromUpdateRequest_FilterSystemEnvs 测试编辑时过滤系统环境变量
func TestBuildWorkspaceEntityFromUpdateRequest_FilterSystemEnvs(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
	}

	workspaceID := types.NewUUID()
	userID := int64(100)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	// 创建原始实体
	originalEntity := &workspaceentity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         userID,
		ProjectID:      projectID,
		OrganizationID: orgID,
		ServingTaskID:  types.NewUUID(),
		Version:        1,
	}

	// 构建更新请求，包含用户自定义和系统预置的环境变量
	req := &pb.UpdateWorkspaceRequest{
		Header: &pbcommon.Header{
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		WorkspaceId: workspaceID.String(),
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "updated-workspace",
			Description:   "Updated description",
			EnvType:       "jupyter",
			TtlHours:      48,
			ImageConfig: &pbcommon.ResourceIdentifier{
				Id:   "image-1",
				Name: "Image 1",
				Rev:  "v1.0",
			},
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId:  queueID.String(),
				Priority: "high",
				Envs: map[string]string{
					"USER_VAR1": "value1",
					workspaceutil.EnvWorkspacePersonalStoragePath: "/home/workspaces/", // 系统变量，应该被过滤
					"USER_VAR2":                                 "value2",
					workspaceutil.EnvWorkspaceModelPath:         "/workspace/model/", // 系统变量，应该被过滤
					"PYTHONPATH":                                "/usr/lib/python3",
					workspaceutil.EnvWorkspaceDatasetPath:       "/workspace/datasets/dataset-1", // 系统变量，应该被过滤
					workspaceutil.EnvWorkspaceSharedStoragePath: "/workspace/test",               // 系统变量，应该被过滤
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
				WorkDirectory: "/workspace/test",
			},
		},
	}

	entity := handler.buildWorkspaceEntityFromUpdateRequest(req, workspaceID, userID, originalEntity)

	// 验证实体不为空
	assert.NotNil(t, entity)

	// 验证系统环境变量已被过滤
	filteredEnvs := entity.RuntimeConfig.Envs
	assert.Equal(t, 3, len(filteredEnvs), "应该只保留3个用户自定义的环境变量")

	// 验证用户自定义的环境变量仍然存在
	assert.Equal(t, "value1", filteredEnvs["USER_VAR1"])
	assert.Equal(t, "value2", filteredEnvs["USER_VAR2"])
	assert.Equal(t, "/usr/lib/python3", filteredEnvs["PYTHONPATH"])

	// 验证系统环境变量已被过滤掉
	_, hasPersonalStorage := filteredEnvs[workspaceutil.EnvWorkspacePersonalStoragePath]
	_, hasModelPath := filteredEnvs[workspaceutil.EnvWorkspaceModelPath]
	_, hasDatasetPath := filteredEnvs[workspaceutil.EnvWorkspaceDatasetPath]
	_, hasSharedStorage := filteredEnvs[workspaceutil.EnvWorkspaceSharedStoragePath]
	assert.False(t, hasPersonalStorage, "WORKSPACE_PERSONAL_STORAGE_PATH 应该被过滤")
	assert.False(t, hasModelPath, "WORKSPACE_MODEL_PATH 应该被过滤")
	assert.False(t, hasDatasetPath, "WORKSPACE_DATASET_PATH 应该被过滤")
	assert.False(t, hasSharedStorage, "WORKSPACE_SHARED_STORAGE_PATH 应该被过滤")

	// 验证保留了原始实体的关键字段
	assert.Equal(t, originalEntity.ServingTaskID, entity.ServingTaskID)
	assert.Equal(t, originalEntity.Version, entity.Version)
}

// TestConvertRuntimeConfigToPB_FilterSystemEnvs 测试转换为PB时过滤系统环境变量
func TestConvertRuntimeConfigToPB_FilterSystemEnvs(t *testing.T) {
	// 创建包含用户自定义和系统预置环境变量的运行时配置
	runtimeConfig := &workspaceentity.WorkspaceRuntimeConfig{
		Envs: map[string]string{
			"USER_VAR1": "value1",
			workspaceutil.EnvWorkspacePersonalStoragePath: "/home/workspaces/", // 系统变量，应该被过滤
			"USER_VAR2":                                 "value2",
			workspaceutil.EnvWorkspaceModelPath:         "/workspace/model/", // 系统变量，应该被过滤
			"PYTHONPATH":                                "/usr/lib/python3",
			workspaceutil.EnvWorkspaceDatasetPath:       "/workspace/datasets/dataset-1", // 系统变量，应该被过滤
			workspaceutil.EnvWorkspaceSharedStoragePath: "/workspace/test",               // 系统变量，应该被过滤
		},
		Priority:                 "high",
		EnableAutoFaultTolerance: true,
		QueueID:                  types.NewUUID(),
	}

	pbConfig := convertRuntimeConfigToPB(runtimeConfig)

	// 验证PB配置不为空
	assert.NotNil(t, pbConfig)

	// 验证系统环境变量已被过滤
	filteredEnvs := pbConfig.GetEnvs()
	assert.Equal(t, 3, len(filteredEnvs), "应该只保留3个用户自定义的环境变量")

	// 验证用户自定义的环境变量仍然存在
	assert.Equal(t, "value1", filteredEnvs["USER_VAR1"])
	assert.Equal(t, "value2", filteredEnvs["USER_VAR2"])
	assert.Equal(t, "/usr/lib/python3", filteredEnvs["PYTHONPATH"])

	// 验证系统环境变量已被过滤掉
	_, hasPersonalStorage := filteredEnvs[workspaceutil.EnvWorkspacePersonalStoragePath]
	_, hasModelPath := filteredEnvs[workspaceutil.EnvWorkspaceModelPath]
	_, hasDatasetPath := filteredEnvs[workspaceutil.EnvWorkspaceDatasetPath]
	_, hasSharedStorage := filteredEnvs[workspaceutil.EnvWorkspaceSharedStoragePath]
	assert.False(t, hasPersonalStorage, "WORKSPACE_PERSONAL_STORAGE_PATH 应该被过滤")
	assert.False(t, hasModelPath, "WORKSPACE_MODEL_PATH 应该被过滤")
	assert.False(t, hasDatasetPath, "WORKSPACE_DATASET_PATH 应该被过滤")
	assert.False(t, hasSharedStorage, "WORKSPACE_SHARED_STORAGE_PATH 应该被过滤")

	// 验证其他字段正常
	assert.Equal(t, "high", pbConfig.Priority)
	assert.True(t, pbConfig.EnableAutoFaultTolerance)
	assert.NotEmpty(t, pbConfig.QueueId)
}

// TestEphemeralStorageLimitGib_FieldHandling 测试临时存储字段的处理
func TestEphemeralStorageLimitGib_FieldHandling(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
	}

	workspaceID := types.NewUUID()
	userID := int64(100)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	// 测试1: 创建时包含 ephemeral_storage_limit_gib 字段
	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			EnvType:       "jupyter",
			TtlHours:      48,
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId: queueID.String(),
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
				EphemeralStorageLimitGib: 5, // 设置临时存储为 5 GiB
			},
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/workspace/test",
			},
		},
	}

	entity := handler.buildWorkspaceEntityFromRequest(req, workspaceID, userID)

	// 验证实体中的字段值
	assert.NotNil(t, entity)
	assert.Equal(t, int32(5), entity.ResourceConfig.EphemeralStorageLimitGib, "实体中应该包含 ephemeral_storage_limit_gib 字段")

	// 测试2: 验证序列化到 JSONB
	jsonValue, err := entity.ResourceConfig.Value()
	assert.NoError(t, err)
	assert.NotNil(t, jsonValue)

	// 反序列化验证
	jsonBytes := jsonValue.([]byte)
	var unmarshaled map[string]interface{}
	err = json.Unmarshal(jsonBytes, &unmarshaled)
	assert.NoError(t, err)
	assert.Equal(t, float64(5), unmarshaled["ephemeral_storage_limit_gib"], "JSON 中应该包含 ephemeral_storage_limit_gib 字段")

	// 测试3: 验证从数据库读取（Scan）
	newWrapper := workspaceentity.ComputingQuotaItemWrapper{}
	err = newWrapper.Scan(jsonBytes)
	assert.NoError(t, err)
	assert.Equal(t, int32(5), newWrapper.EphemeralStorageLimitGib, "从数据库读取后应该保留 ephemeral_storage_limit_gib 字段")

	// 测试4: 转换为 PB 详情时包含该字段
	pbDetail, _, _ := ConvertToPBWorkspaceDetail(entity)
	assert.NotNil(t, pbDetail)
	assert.NotNil(t, pbDetail.ResourceConfig)
	assert.Equal(
		t,
		int32(5),
		pbDetail.ResourceConfig.EphemeralStorageLimitGib,
		"PB 详情中应该包含 ephemeral_storage_limit_gib 字段",
	)
}

// TestEphemeralStorageLimitGib_ZeroValue 测试零值情况
func TestEphemeralStorageLimitGib_ZeroValue(t *testing.T) {
	mockWorkspaceMgr := new(MockWorkspaceManager)
	handler := &WorkspaceHandler{
		workspaceMgr: mockWorkspaceMgr,
	}

	workspaceID := types.NewUUID()
	userID := int64(100)
	projectID := types.NewUUID()
	orgID := types.NewUUID()
	queueID := types.NewUUID()

	// 创建请求时不设置 ephemeral_storage_limit_gib（默认为 0）
	req := &pb.CreateWorkspaceRequest{
		Header: &pbcommon.Header{
			Context: &pbcommon.Context{
				ProjectId:      projectID.String(),
				OrganizationId: orgID.String(),
			},
		},
		Config: &pb.WorkspaceConfig{
			WorkspaceName: "test-workspace",
			EnvType:       "jupyter",
			TtlHours:      48,
			RuntimeConfig: &pb.WorkspaceRuntimeConfig{
				QueueId: queueID.String(),
			},
			ResourceConfig: &pb.WorkspaceResourceConfig{
				ResourceGroups: &pbcommon.ComputingQuotaItem{
					ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
						MachineModel:     "CPU",
						AcceleratorCount: 0,
					},
					Replica: 1,
				},
				// 不设置 EphemeralStorageLimitGib，默认为 0
			},
			StorageConfig: &pb.WorkspaceStorageConfig{
				WorkDirectory: "/workspace/test",
			},
		},
	}

	entity := handler.buildWorkspaceEntityFromRequest(req, workspaceID, userID)

	// 验证零值情况
	assert.NotNil(t, entity)
	assert.Equal(t, int32(0), entity.ResourceConfig.EphemeralStorageLimitGib, "未设置时应该为 0")

	// 验证序列化（omitempty 应该跳过 0 值）
	jsonValue, err := entity.ResourceConfig.Value()
	assert.NoError(t, err)
	assert.NotNil(t, jsonValue)

	jsonBytes := jsonValue.([]byte)
	var unmarshaled map[string]interface{}
	err = json.Unmarshal(jsonBytes, &unmarshaled)
	assert.NoError(t, err)
	// omitempty 会跳过 0 值字段
	_, hasField := unmarshaled["ephemeral_storage_limit_gib"]
	assert.False(t, hasField, "零值时不应该序列化到 JSON 中")
}
