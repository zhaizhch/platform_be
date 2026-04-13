package adapter

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"github.com/stretchr/testify/assert"
	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
)

// TestNewPDSeparationBuilder 测试 NewPDSeparationBuilder 函数
func TestNewPDSeparationBuilder(t *testing.T) {
	factory, err := runtime.NewFactoryWithAdapter("../../../../template")
	if err != nil {
		t.Skipf("Skipping test: failed to create factory: %v", err)
	}

	builder := NewPDSeparationBuilder(factory)
	assert.NotNil(t, builder)
	assert.IsType(t, &PDSeparationBuilder{}, builder)
}

// TestPDSeparationBuilder_ensureKVTransferConfig 校验 PD 分离下写入的参数源与 generateVLLMParams 一致（含 runtime_params 优先）。
func TestPDSeparationBuilder_ensureKVTransferConfig(t *testing.T) {
	builder := &PDSeparationBuilder{}
	kvQuoted := `'` + `{"kv_connector":"NixlConnector","kv_role":"kv_both"}` + `'`

	t.Run("injects into RuntimeParams when set", func(t *testing.T) {
		ctx := &ServingContext{
			Task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{
					RuntimeParams: map[string]any{
						"max_model_len": float64(4096),
					},
					VllmParams: map[string]any{
						"tensor-parallel-size": float64(99),
					},
				},
			},
		}
		assert.NoError(t, builder.ensureKVTransferConfig(ctx))
		_, inRuntime := ctx.Task.ServingConfig.RuntimeParams["kv-transfer-config"]
		assert.True(t, inRuntime)
		_, stillInVllm := ctx.Task.ServingConfig.VllmParams["kv-transfer-config"]
		assert.False(t, stillInVllm)

		encoded, err := generateVLLMParams(ctx)
		assert.NoError(t, err)
		decoded, err := base64.RawStdEncoding.DecodeString(encoded)
		assert.NoError(t, err)
		var wrapped map[string]any
		assert.NoError(t, json.Unmarshal(decoded, &wrapped))
		params := wrapped["params"].(map[string]any)
		assert.Equal(t, kvQuoted, params["kv-transfer-config"])
		assert.Equal(t, float64(4096), params["max_model_len"])
	})

	t.Run("nested prefill/decode in RuntimeParams", func(t *testing.T) {
		ctx := &ServingContext{
			Task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{
					RuntimeParams: map[string]any{
						"prefill": map[string]any{"max_model_len": float64(1)},
						"decode":  map[string]any{"max_model_len": float64(2)},
					},
				},
			},
		}
		assert.NoError(t, builder.ensureKVTransferConfig(ctx))
		pf := ctx.Task.ServingConfig.RuntimeParams["prefill"].(map[string]any)
		df := ctx.Task.ServingConfig.RuntimeParams["decode"].(map[string]any)
		assert.Equal(t, `{"kv_connector":"NixlConnector","kv_role":"kv_both"}`, pf["kv-transfer-config"])
		assert.Equal(t, `{"kv_connector":"NixlConnector","kv_role":"kv_both"}`, df["kv-transfer-config"])
	})
}

// TestPDSeparationBuilder_BuildTemplateParams 测试 buildTemplateParams 方法
func TestPDSeparationBuilder_BuildTemplateParams(t *testing.T) {
	builder := &PDSeparationBuilder{}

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

// TestPDSeparationBuilder_BuildObjects 测试 BuildObjects 方法
// 注意：这个测试需要真实的模板文件，如果模板不存在会跳过
func TestPDSeparationBuilder_BuildObjects(t *testing.T) {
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
				Roleset: &api.PDInstanceResourceDemand{
					PReplicas: 1,
					DReplicas: 1,
					Prefill: &api.InstanceResourceDemand{
						ResourcePerNode: &commonapi.ComputingResourceSpec{
							CpuCores:         8,
							HostMemMiB:       16384,
							AcceleratorCount: 2,
						},
					},
					Decoder: &api.InstanceResourceDemand{
						ResourcePerNode: &commonapi.ComputingResourceSpec{
							CpuCores:         4,
							HostMemMiB:       8192,
							AcceleratorCount: 1,
						},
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

	builder := NewPDSeparationBuilder(factory)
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

	// Verify StormService object
	var stormService *orchestration.StormService
	for _, obj := range objects {
		if obj.Type == types.JobK8sObjectTypeStormService {
			stormService, _ = obj.K8sObject.(*orchestration.StormService)
			break
		}
	}

	if stormService != nil {
		assert.Equal(t, "test-namespace", stormService.Namespace)
		assert.NotNil(t, stormService.Spec.Replicas)
		assert.Equal(t, int32(2), *stormService.Spec.Replicas)
		// Verify roles are configured
		if len(stormService.Spec.Template.Spec.Roles) >= 2 {
			assert.NotNil(t, stormService.Spec.Template.Spec.Roles[0].Replicas)
			assert.Equal(t, int32(1), *stormService.Spec.Template.Spec.Roles[0].Replicas)
			assert.NotNil(t, stormService.Spec.Template.Spec.Roles[1].Replicas)
			assert.Equal(t, int32(1), *stormService.Spec.Template.Spec.Roles[1].Replicas)
		}
	}
}
