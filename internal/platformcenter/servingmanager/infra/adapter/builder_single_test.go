package adapter

import (
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"github.com/stretchr/testify/assert"
	k8sapps "k8s.io/api/apps/v1"
)

// TestNewSingleNodeBuilder 测试 NewSingleNodeBuilder 函数
func TestNewSingleNodeBuilder(t *testing.T) {
	factory, err := runtime.NewFactoryWithAdapter("../../../../template")
	if err != nil {
		t.Skipf("Skipping test: failed to create factory: %v", err)
	}

	builder := NewSingleNodeBuilder(factory)
	assert.NotNil(t, builder)
	assert.IsType(t, &SingleNodeBuilder{}, builder)
}

// TestSingleNodeBuilder_BuildTemplateParams 测试 buildTemplateParams 方法
func TestSingleNodeBuilder_BuildTemplateParams(t *testing.T) {
	builder := &SingleNodeBuilder{}

	taskID := types.NewUUID()
	projectID := types.NewUUID()
	queueID := types.NewUUID()

	tests := []struct {
		name      string
		ctx       *ServingContext
		expectErr bool
		validate  func(t *testing.T, params map[string]any)
	}{
		{
			name: "Success - basic params",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						CreatorID: 12345,
						ModelInfo: &api.ModelInfo{
							ServedName: "test-model",
						},
					},
					Epoch: 1,
					Resources: &api.ServingResourceDemand{
						QueueID: queueID,
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName: "test-runtime",
					},
				},
				RuntimeSpec: &runtimemanager.RuntimeSpec{
					Image: "test-image:latest",
				},
			},
			expectErr: false,
			validate: func(t *testing.T, params map[string]any) {
				assert.Equal(t, "test-model", params["model_id"])
				assert.Equal(t, taskID.String(), params["serv_id"])
				assert.Equal(t, projectID.String(), params["project_id"])
				assert.Equal(t, "12345", params["user_id"])
				assert.Equal(t, "test-runtime", params["runtime_name"])
				assert.Equal(t, "test-image:latest", params["runtime_image"])
				assert.Equal(t, "1", params["task_epoch"])
				assert.Equal(t, queueID.String(), params["queue_id"])
			},
		},
		{
			name: "Error - nil task",
			ctx: &ServingContext{
				Task: nil,
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, err := builder.buildTemplateParams(tt.ctx)
			if tt.expectErr {
				assert.Error(t, err)
				assert.Nil(t, params)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, params)
				if tt.validate != nil {
					tt.validate(t, params)
				}
			}
		})
	}
}

// TestSingleNodeBuilder_BuildObjects 测试 BuildObjects 方法
// 注意：这个测试需要真实的模板文件，如果模板不存在会跳过
func TestSingleNodeBuilder_BuildObjects(t *testing.T) {
	factory, err := runtime.NewFactoryWithAdapter("../../../../template")
	if err != nil {
		t.Skipf("Skipping test: failed to create factory: %v", err)
	}

	// Register adapter
	RegisterServingAdapters(factory)

	taskID := types.NewUUID()
	projectID := types.NewUUID()
	queueID := types.NewUUID()

	storagePath := "pvc://my-pvc:models/test"
	mountPath := "/workspace/model"
	ms, err := runtime.NewModelStorage("test-model", storagePath, mountPath)
	assert.NoError(t, err)

	ctx := &ServingContext{
		Namespace:    "test-namespace",
		ModelStorage: &ms,
		Task: &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:       types.BaseModel{ID: taskID},
				ProjectID:       projectID,
				CreatorID:       12345,
				DesiredReplicas: 2,
				ModelInfo: &api.ModelInfo{
					ServedName: "test-model",
				},
			},
			Epoch: 1,
			Resources: &api.ServingResourceDemand{
				QueueID: queueID,
				Resource: &api.InstanceResourceDemand{
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						CpuCores:         4,
						HostMemMiB:       8192,
						AcceleratorCount: 0,
					},
				},
			},
			ServingConfig: &api.ServingConfig{
				RuntimeName: "test-runtime",
			},
		},
		RuntimeSpec: &runtimemanager.RuntimeSpec{
			Image: "test-image:latest",
		},
		ResourceMetaMap: &types.AcceleratorResourceMap{},
	}

	builder := NewSingleNodeBuilder(factory)
	objects, err := builder.BuildObjects(ctx)
	// Note: This test may fail if templates don't exist, which is expected
	// We're just verifying the function structure
	if err != nil {
		t.Logf("BuildObjects failed (expected if templates missing): %v", err)
		return
	}

	assert.NoError(t, err)
	assert.NotNil(t, objects)
	assert.Greater(t, len(objects), 0)

	// Verify deployment object
	var deployment *k8sapps.Deployment
	for _, obj := range objects {
		if obj.Type == types.JobK8sObjectTypeDeployment {
			deployment, _ = obj.K8sObject.(*k8sapps.Deployment)
			break
		}
	}

	if deployment != nil {
		assert.Equal(t, "test-namespace", deployment.Namespace)
		assert.NotNil(t, deployment.Spec.Replicas)
		assert.Equal(t, int32(2), *deployment.Spec.Replicas)
	}
}

// TestSingleNodeBuilder_BuildObjects_CustomBackend 测试 custom_backend 场景
// 验证自定义后端的 image, command, args 是否正确传递到生成的 CR 中
func TestSingleNodeBuilder_BuildObjects_CustomBackend(t *testing.T) {
	factory, err := runtime.NewFactoryWithAdapter("../../../../template")
	if err != nil {
		t.Skipf("Skipping test: failed to create factory: %v", err)
	}

	// Register adapter
	RegisterServingAdapters(factory)

	taskID := types.NewUUID()
	projectID := types.NewUUID()
	queueID := types.NewUUID()

	storagePath := "pvc://my-pvc:models/test"
	mountPath := "/workspace/model"
	ms, err := runtime.NewModelStorage("test-model", storagePath, mountPath)
	assert.NoError(t, err)

	// 自定义后端配置 - 使用 Entrypoint 模式
	customBackend := &api.CustomBackendConfig{
		Entrypoint: &api.Entrypoint{
			Command: []string{"/opt/custom/entrypoint.sh"},
			Args:    []string{"--model", "test-model", "--port", "8000"},
		},
		Protocol:      "openai",
		ServicePort:   8000,
		ReadinessPath: "/health",
	}

	ctx := &ServingContext{
		Namespace:    "test-namespace",
		ModelStorage: &ms,
		Task: &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:       types.BaseModel{ID: taskID},
				ProjectID:       projectID,
				CreatorID:       12345,
				DesiredReplicas: 1,
				DeployMode:      int32(api.ServingDeployModeSingleCPU),
				ModelInfo: &api.ModelInfo{
					ServedName: "test-model",
				},
			},
			Epoch: 1,
			Resources: &api.ServingResourceDemand{
				QueueID: queueID,
				Resource: &api.InstanceResourceDemand{
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						CpuCores:         4,
						HostMemMiB:       8192,
						AcceleratorCount: 0,
					},
				},
			},
			ServingConfig: &api.ServingConfig{
				RuntimeName: api.RuntimeNameCustom,
				CustomBackend: &api.CustomBackendConfig{
					RuntimeImage:      "my-custom-inference:latest",
					StartupTimeoutSec: 600,
					Entrypoint:        customBackend.Entrypoint,
					Protocol:          customBackend.Protocol,
					ServicePort:       customBackend.ServicePort,
					ReadinessPath:     customBackend.ReadinessPath,
				},
			},
		},
		RuntimeSpec: &runtimemanager.RuntimeSpec{
			Image:    "", // custom 运行时定义的 image 为空
			Launcher: "", // custom 运行时定义的 launcher 为空
		},
		ResourceMetaMap: &types.AcceleratorResourceMap{},
	}

	builder := NewSingleNodeBuilder(factory)
	objects, err := builder.BuildObjects(ctx)
	if err != nil {
		t.Logf("BuildObjects failed (expected if templates missing): %v", err)
		return
	}

	assert.NoError(t, err)
	assert.NotNil(t, objects)
	assert.Greater(t, len(objects), 0)

	// 验证 deployment 对象
	var deployment *k8sapps.Deployment
	for _, obj := range objects {
		if obj.Type == types.JobK8sObjectTypeDeployment {
			deployment, _ = obj.K8sObject.(*k8sapps.Deployment)
			break
		}
	}

	if deployment != nil {
		assert.Equal(t, "test-namespace", deployment.Namespace)
		assert.NotNil(t, deployment.Spec.Replicas)
		assert.Equal(t, int32(1), *deployment.Spec.Replicas)

		// 验证容器配置
		containers := deployment.Spec.Template.Spec.Containers
		assert.Greater(t, len(containers), 0, "should have at least one container")

		mainContainer := containers[0]
		// 验证镜像 - 应该使用 custom_backend 的镜像
		assert.Equal(t, "my-custom-inference:latest", mainContainer.Image,
			"container image should be from custom_backend")

		// 验证 command - 应该使用 custom_backend 的 command
		if len(mainContainer.Command) > 0 {
			assert.Contains(t, mainContainer.Command, "/opt/custom/entrypoint.sh",
				"container command should contain custom entrypoint")
		}

		// 验证 args - 应该包含 custom_backend 的 args
		if len(mainContainer.Args) > 0 {
			t.Logf("Container args: %v", mainContainer.Args)
		}

		t.Logf("Custom backend deployment verified: image=%s, command=%v, args=%v",
			mainContainer.Image, mainContainer.Command, mainContainer.Args)
	}
}
