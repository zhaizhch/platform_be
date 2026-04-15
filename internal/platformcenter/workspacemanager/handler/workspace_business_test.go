package handler

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"

	"github.com/stretchr/testify/assert"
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
	assert.NotEmpty(t, entity.ServingTaskID) // 应该生成一个新的UUID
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
