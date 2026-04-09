package adapter

import (
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"github.com/stretchr/testify/assert"
)

// TestServingContext_GetResourceMeta 测试 GetResourceMeta 方法
func TestServingContext_GetResourceMeta(t *testing.T) {
	tests := []struct {
		name      string
		ctx       *ServingContext
		mmodel    string
		expected  *types.AcceleratorResourceMeta
		shouldNil bool
	}{
		{
			name: "Success - nil ResourceMetaMap",
			ctx: &ServingContext{
				ResourceMetaMap: nil,
			},
			mmodel:    "",
			shouldNil: true,
		},
		{
			name: "Success - empty ResourceMetaMap",
			ctx: &ServingContext{
				ResourceMetaMap: &types.AcceleratorResourceMap{},
			},
			mmodel:    "",
			shouldNil: true,
		},
		{
			name: "Success - get first meta with empty mmodel",
			ctx: &ServingContext{
				ResourceMetaMap: &types.AcceleratorResourceMap{
					"model1": {
						AcceleratorVendor:       types.AccelVendorNvidia,
						AcceleratorResourceName: types.AccelResourceNameNvidia,
					},
				},
			},
			mmodel: "",
			expected: &types.AcceleratorResourceMeta{
				AcceleratorVendor:       types.AccelVendorNvidia,
				AcceleratorResourceName: types.AccelResourceNameNvidia,
			},
			shouldNil: false,
		},
		{
			name: "Success - get specific meta",
			ctx: &ServingContext{
				ResourceMetaMap: &types.AcceleratorResourceMap{
					"model1": {
						AcceleratorVendor:       types.AccelVendorNvidia,
						AcceleratorResourceName: types.AccelResourceNameNvidia,
					},
					"model2": {
						AcceleratorVendor:       types.AccelVendorIluvatar,
						AcceleratorResourceName: types.AccelResourceNameIluvatarVCore,
					},
				},
			},
			mmodel: "model2",
			expected: &types.AcceleratorResourceMeta{
				AcceleratorVendor:       types.AccelVendorIluvatar,
				AcceleratorResourceName: types.AccelResourceNameIluvatarVCore,
			},
			shouldNil: false,
		},
		{
			name: "Success - non-existent mmodel",
			ctx: &ServingContext{
				ResourceMetaMap: &types.AcceleratorResourceMap{
					"model1": {
						AcceleratorVendor: types.AccelVendorNvidia,
					},
				},
			},
			mmodel:    "non-existent",
			shouldNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.ctx.GetResourceMeta(tt.mmodel)
			if tt.shouldNil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
				assert.Equal(t, tt.expected.AcceleratorVendor, result.AcceleratorVendor)
				assert.Equal(t, tt.expected.AcceleratorResourceName, result.AcceleratorResourceName)
			}
		})
	}
}

// TestServingContext_GetComputingResourceSpec 测试 GetComputingResourceSpec 方法
func TestServingContext_GetComputingResourceSpec(t *testing.T) {
	tests := []struct {
		name      string
		ctx       *ServingContext
		role      string
		expected  *commonapi.ComputingResourceSpec
		shouldNil bool
	}{
		{
			name: "Success - nil Task",
			ctx: &ServingContext{
				Task: nil,
			},
			role:      "",
			shouldNil: true,
		},
		{
			name: "Success - nil Resources",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					Resources: nil,
				},
			},
			role:      "",
			shouldNil: true,
		},
		{
			name: "Success - with Resource",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								CpuCores:         4,
								HostMemMiB:       8192,
								AcceleratorCount: 2,
							},
						},
					},
				},
			},
			role: "",
			expected: &commonapi.ComputingResourceSpec{
				CpuCores:         4,
				HostMemMiB:       8192,
				AcceleratorCount: 2,
			},
			shouldNil: false,
		},
		{
			name: "Success - with Roleset prefill",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					Resources: &api.ServingResourceDemand{
						Roleset: &api.PDInstanceResourceDemand{
							Prefill: &api.InstanceResourceDemand{
								ResourcePerNode: &commonapi.ComputingResourceSpec{
									CpuCores:         8,
									HostMemMiB:       16384,
									AcceleratorCount: 4,
								},
							},
							Decoder: &api.InstanceResourceDemand{
								ResourcePerNode: &commonapi.ComputingResourceSpec{
									CpuCores:         2,
									HostMemMiB:       4096,
									AcceleratorCount: 1,
								},
							},
						},
					},
				},
			},
			role: "prefill",
			expected: &commonapi.ComputingResourceSpec{
				CpuCores:         8,
				HostMemMiB:       16384,
				AcceleratorCount: 4,
			},
			shouldNil: false,
		},
		{
			name: "Success - with Roleset decode",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					Resources: &api.ServingResourceDemand{
						Roleset: &api.PDInstanceResourceDemand{
							Prefill: &api.InstanceResourceDemand{
								ResourcePerNode: &commonapi.ComputingResourceSpec{
									CpuCores:         8,
									HostMemMiB:       16384,
									AcceleratorCount: 4,
								},
							},
							Decoder: &api.InstanceResourceDemand{
								ResourcePerNode: &commonapi.ComputingResourceSpec{
									CpuCores:         2,
									HostMemMiB:       4096,
									AcceleratorCount: 1,
								},
							},
						},
					},
				},
			},
			role: "decode",
			expected: &commonapi.ComputingResourceSpec{
				CpuCores:         2,
				HostMemMiB:       4096,
				AcceleratorCount: 1,
			},
			shouldNil: false,
		},
		{
			name: "Success - with Roleset unknown role",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					Resources: &api.ServingResourceDemand{
						Roleset: &api.PDInstanceResourceDemand{
							Prefill: &api.InstanceResourceDemand{
								ResourcePerNode: &commonapi.ComputingResourceSpec{
									CpuCores: 8,
								},
							},
						},
					},
				},
			},
			role:      "unknown",
			shouldNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.ctx.GetComputingResourceSpec(tt.role)
			if tt.shouldNil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
				assert.Equal(t, tt.expected.CpuCores, result.CpuCores)
				assert.Equal(t, tt.expected.HostMemMiB, result.HostMemMiB)
				assert.Equal(t, tt.expected.AcceleratorCount, result.AcceleratorCount)
			}
		})
	}
}

// TestRegisterServingAdapters 测试 RegisterServingAdapters 函数
func TestRegisterServingAdapters(t *testing.T) {
	factory, err := runtime.NewFactoryWithAdapter("../../../../template")
	if err != nil {
		t.Skipf("Skipping test: failed to create factory: %v", err)
	}

	// Register adapters
	RegisterServingAdapters(factory)

	// Verify adapters are registered
	// Note: We can't directly access adapters, but we can verify by trying to generate CR
	// This is a basic smoke test
	params := map[string]any{
		"model_id":      "test-model",
		"serv_id":       "test-serv-id",
		"project_id":    "test-project-id",
		"user_id":       "123",
		"workload_name": "test-workload",
		"runtime_name":  "test-runtime",
		"queue_id":      "test-queue-id",
		"task_epoch":    "1",
	}

	// Note: This test will fail if templates don't exist, but that's okay
	// We're just verifying the adapters are registered
	_, err = factory.GenerateCR("dl-inference/default", SingleNodeAdapterName, params)
	// We don't assert on the result, just that the adapter is registered
	// If adapter is not registered, we'd get "no adapter registered" error
	assert.NoError(t, err, "Adapter should be registered")
}

// TestNewBuilder 测试 NewBuilder 函数
func TestNewBuilder(t *testing.T) {
	taskID := types.NewUUID()
	projectID := types.NewUUID()
	queueID := types.NewUUID()

	tests := []struct {
		name            string
		factory         *runtime.FactoryWithAdapter
		runtimeSpec     *runtimemanager.RuntimeSpec
		resourceMetaMap *types.AcceleratorResourceMap
		task            *api.ServingTaskPO
		expectErr       bool
		validate        func(t *testing.T, builder ServingTaskBuilder, ctx *ServingContext)
	}{
		{
			name:            "Error - nil task",
			factory:         nil,
			runtimeSpec:     nil,
			resourceMetaMap: nil,
			task:            nil,
			expectErr:       true,
		},
		{
			name:            "Error - unsupported deploy mode",
			factory:         nil,
			runtimeSpec:     nil,
			resourceMetaMap: nil,
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:  types.BaseModel{ID: taskID},
					DeployMode: 999, // Invalid deploy mode
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath: "pvc://my-pvc:models/test",
						},
					},
				},
			},
			expectErr: true,
		},
		{
			name:            "Error - missing storage_path",
			factory:         nil,
			runtimeSpec:     nil,
			resourceMetaMap: nil,
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:  types.BaseModel{ID: taskID},
					DeployMode: int32(api.ServingDeployModeSingle),
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{},
					},
				},
			},
			expectErr: true,
		},
		{
			name: "Success - Single deploy mode",
			factory: func() *runtime.FactoryWithAdapter {
				f, _ := runtime.NewFactoryWithAdapter("../../../../template")
				return f
			}(),
			runtimeSpec: &runtimemanager.RuntimeSpec{
				Image: "test-image:latest",
			},
			resourceMetaMap: &types.AcceleratorResourceMap{},
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:  types.BaseModel{ID: taskID},
					ProjectID:  projectID,
					DeployMode: int32(api.ServingDeployModeSingle),
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath: "pvc://my-pvc:models/test",
						},
					},
				},
				Resources: &api.ServingResourceDemand{
					QueueID: queueID,
				},
			},
			expectErr: false,
			validate: func(t *testing.T, builder ServingTaskBuilder, ctx *ServingContext) {
				assert.NotNil(t, builder)
				assert.IsType(t, &SingleNodeBuilder{}, builder)
				assert.NotNil(t, ctx)
				assert.NotNil(t, ctx.ModelStorage)
				assert.Equal(t, taskID, ctx.Task.ID)
			},
		},
		{
			name: "Success - Multi deploy mode",
			factory: func() *runtime.FactoryWithAdapter {
				f, _ := runtime.NewFactoryWithAdapter("../../../../template")
				return f
			}(),
			runtimeSpec: &runtimemanager.RuntimeSpec{
				Image: "test-image:latest",
			},
			resourceMetaMap: &types.AcceleratorResourceMap{},
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:  types.BaseModel{ID: taskID},
					ProjectID:  projectID,
					DeployMode: int32(api.ServingDeployModeMulti),
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath: "pvc://my-pvc:models/test",
						},
					},
				},
				Resources: &api.ServingResourceDemand{
					QueueID: queueID,
				},
			},
			expectErr: false,
			validate: func(t *testing.T, builder ServingTaskBuilder, ctx *ServingContext) {
				assert.NotNil(t, builder)
				assert.IsType(t, &MultiNodeBuilder{}, builder)
				assert.NotNil(t, ctx)
			},
		},
		{
			name: "Success - XpYd deploy mode",
			factory: func() *runtime.FactoryWithAdapter {
				f, _ := runtime.NewFactoryWithAdapter("../../../../template")
				return f
			}(),
			runtimeSpec: &runtimemanager.RuntimeSpec{
				Image: "test-image:latest",
			},
			resourceMetaMap: &types.AcceleratorResourceMap{},
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:  types.BaseModel{ID: taskID},
					ProjectID:  projectID,
					DeployMode: int32(api.ServingDeployModeXpYdMulti),
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath: "pvc://my-pvc:models/test",
						},
					},
				},
				Resources: &api.ServingResourceDemand{
					QueueID: queueID,
				},
			},
			expectErr: false,
			validate: func(t *testing.T, builder ServingTaskBuilder, ctx *ServingContext) {
				assert.NotNil(t, builder)
				assert.IsType(t, &PDSeparationBuilder{}, builder)
				assert.NotNil(t, ctx)
			},
		},
		{
			name: "Success - internal APP with model gets ModelStorage",
			factory: func() *runtime.FactoryWithAdapter {
				f, _ := runtime.NewFactoryWithAdapter("../../../../template")
				return f
			}(),
			runtimeSpec: &runtimemanager.RuntimeSpec{
				Image: "test-image:latest",
			},
			resourceMetaMap: &types.AcceleratorResourceMap{},
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:  types.BaseModel{ID: taskID},
					ProjectID:  projectID,
					TaskType:   int32(api.ServingTaskTypeAppInternalJupyter),
					DeployMode: int32(api.ServingDeployModeSingle),
					ModelInfo: &api.ModelInfo{
						ID:         types.NewUUID(),
						Revision:   types.NewUUID(),
						ServedName: "bound-model",
						Attributes: map[string]string{
							AttrStoragePath: "pvc://my-pvc:models/test",
						},
					},
				},
				Resources: &api.ServingResourceDemand{
					QueueID: queueID,
				},
			},
			expectErr: false,
			validate: func(t *testing.T, builder ServingTaskBuilder, ctx *ServingContext) {
				assert.NotNil(t, builder)
				assert.NotNil(t, ctx)
				assert.NotNil(t, ctx.ModelStorage)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.factory == nil && !tt.expectErr {
				t.Skip("Skipping test that requires factory")
			}

			builder, ctx, err := NewBuilder(tt.factory, tt.runtimeSpec, tt.resourceMetaMap, tt.task)
			if tt.expectErr {
				assert.Error(t, err)
				assert.Nil(t, builder)
				assert.Nil(t, ctx)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					tt.validate(t, builder, ctx)
				}
			}
		})
	}
}

func TestServingContext_RequestsAccelerator(t *testing.T) {
	queueID := types.NewUUID()
	specCPU := &commonapi.ComputingResourceSpec{
		MachineModel:     "CPU-1",
		AcceleratorCount: 0,
		CpuCores:         2,
		HostMemMiB:       4096,
	}
	ctx := &ServingContext{
		Task: &api.ServingTaskPO{
			Resources: &api.ServingResourceDemand{
				QueueID: queueID,
				Resource: &api.InstanceResourceDemand{
					Nodes:           1,
					ResourcePerNode: specCPU,
				},
			},
		},
	}
	assert.False(t, ctx.RequestsAccelerator(""))

	specGPU := &commonapi.ComputingResourceSpec{
		MachineModel:     "H100",
		AcceleratorCount: 1,
		CpuCores:         8,
		HostMemMiB:       32768,
	}
	ctx.Task.Resources.Resource.ResourcePerNode = specGPU
	assert.True(t, ctx.RequestsAccelerator(""))
}

func TestNeedsServingModelStorage(t *testing.T) {
	mid, mrev := types.NewUUID(), types.NewUUID()
	assert.True(t, needsServingModelStorage(&api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			TaskType: int32(api.ServingTaskTypeInference),
			ModelInfo: &api.ModelInfo{
				ServedName: "x",
				Attributes: map[string]string{AttrStoragePath: "pvc://x"},
			},
		},
	}))
	assert.False(t, needsServingModelStorage(&api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			TaskType: int32(api.ServingTaskTypeAppInternalJupyter),
			ModelInfo: &api.ModelInfo{
				ServedName: "app-xxxx",
			},
		},
	}))
	assert.True(t, needsServingModelStorage(&api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			TaskType: int32(api.ServingTaskTypeAppInternalJupyter),
			ModelInfo: &api.ModelInfo{
				ID:         mid,
				Revision:   mrev,
				ServedName: "m",
				Attributes: map[string]string{AttrStoragePath: "pvc://x"},
			},
		},
	}))
	assert.False(t, needsServingModelStorage(&api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			TaskType: int32(api.ServingTaskTypeAppGeneral),
			ModelInfo: &api.ModelInfo{
				ID: mid, Revision: mrev,
				Attributes: map[string]string{AttrStoragePath: "pvc://x"},
			},
		},
	}))
}

func TestAppGatewayHTTPPathPrefix(t *testing.T) {
	id := "22222222-2222-2222-2222-222222222222"
	assert.Equal(t, "/apps/"+id, AppGatewayHTTPPathPrefix(int32(api.ServingTaskTypeAppGeneral), id))
	assert.Equal(t, "/apps/labelstudio/"+id, AppGatewayHTTPPathPrefix(int32(api.ServingTaskTypeAppInternalDataLabel), id))
	assert.Equal(t, "/apps/jupyter/"+id, AppGatewayHTTPPathPrefix(int32(api.ServingTaskTypeAppInternalJupyter), id))
	assert.Equal(t, "/apps/agent/"+id, AppGatewayHTTPPathPrefix(int32(api.ServingTaskTypeAppAgent), id))
	assert.Equal(t, "", AppGatewayHTTPPathPrefix(int32(api.ServingTaskTypeInference), id))
}

func TestResolveRuntimeConfig_AppLauncherUsesShCAndArgs(t *testing.T) {
	ctx := &ServingContext{
		Task: &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{TaskType: int32(api.ServingTaskTypeAppGeneral)},
			ServingConfig: &api.ServingConfig{
				CustomBackend: &api.CustomBackendConfig{
					UserCommand: "cd /app && exec ./start.sh",
				},
			},
		},
		RuntimeSpec: &runtimemanager.RuntimeSpec{Image: "img:1"},
	}
	rc := ctx.GetRuntimeConfig()
	assert.Equal(t, []string{"/bin/sh", "-c"}, rc.Command)
	assert.Equal(t, []string{"cd /app && exec ./start.sh"}, rc.Args)
	assert.Equal(t, "cd /app && exec ./start.sh", rc.UserCommand)
}

func TestResolveRuntimeConfig_AppLauncherWithRuntimeLauncherKeepsDlserv(t *testing.T) {
	ctx := &ServingContext{
		Task: &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{TaskType: int32(api.ServingTaskTypeAppGeneral)},
			ServingConfig: &api.ServingConfig{
				CustomBackend: &api.CustomBackendConfig{
					UserCommand: "echo hi",
				},
			},
		},
		RuntimeSpec: &runtimemanager.RuntimeSpec{
			Image:    "img:1",
			Launcher: "/opt/uci/ai-platform/launcher/dlserv.sh",
		},
	}
	rc := ctx.GetRuntimeConfig()
	assert.Equal(t, []string{"/opt/uci/ai-platform/launcher/dlserv.sh"}, rc.Command)
	assert.Nil(t, rc.Args)
}
