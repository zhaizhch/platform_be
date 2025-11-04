package adapter

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"

	"github.com/stretchr/testify/assert"
	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
)

// TestNewStormServiceAdapter 测试 NewStormServiceAdapter 函数
func TestNewStormServiceAdapter(t *testing.T) {
	adapter := NewStormServiceAdapter()
	assert.NotNil(t, adapter)
	assert.IsType(t, &StormServiceAdapter{}, adapter)
}

// TestStormServiceAdapter_GetResourceType 测试 GetResourceType 方法
func TestStormServiceAdapter_GetResourceType(t *testing.T) {
	adapter := NewStormServiceAdapter()
	assert.Equal(t, "STORM_SERVICE", adapter.GetResourceType())
}

// TestStormServiceAdapter_ValidateParams 测试 ValidateParams 方法
func TestStormServiceAdapter_ValidateParams(t *testing.T) {
	adapter := NewStormServiceAdapter()

	tests := []struct {
		name      string
		params    map[string]any
		expectErr bool
	}{
		{
			name: "Success - all required params",
			params: map[string]any{
				"model_id":      "test-model",
				"serv_id":       "serv-123",
				"project_id":    "proj-456",
				"user_id":       "user-789",
				"workload_name": "workload-1",
				"runtime_name":  "runtime-1",
				"queue_id":      "queue-1",
			},
			expectErr: false,
		},
		{
			name: "Error - missing model_id",
			params: map[string]any{
				"serv_id":       "serv-123",
				"project_id":    "proj-456",
				"user_id":       "user-789",
				"workload_name": "workload-1",
				"runtime_name":  "runtime-1",
				"queue_id":      "queue-1",
			},
			expectErr: true,
		},
		{
			name:      "Error - empty params",
			params:    map[string]any{},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := adapter.ValidateParams(tt.params)
			if tt.expectErr {
				assert.Error(t, err)
				if tt.params != nil {
					assert.Contains(t, err.Error(), "missing required parameter")
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestStormServiceAdapter_BuildCR 测试 BuildCR 方法
func TestStormServiceAdapter_BuildCR(t *testing.T) {
	adapter := NewStormServiceAdapter()

	tests := []struct {
		name          string
		renderedBytes []byte
		params        map[string]any
		expectErr     bool
		validate      func(t *testing.T, result any)
	}{
		{
			name: "Success - valid StormService YAML",
			renderedBytes: []byte(`apiVersion: orchestration.aibrix.ai/v1alpha1
kind: StormService
metadata:
  name: test-stormservice
spec:
  replicas: 2
  template:
    spec:
      roles:
      - name: prefill
        replicas: 1
        template:
          spec:
            containers:
            - name: prefill-container
              image: storm:latest
      - name: decoder
        replicas: 1
        template:
          spec:
            containers:
            - name: decoder-container
              image: storm:latest
`),
			params: map[string]any{
				"test": "value",
			},
			expectErr: false,
			validate: func(t *testing.T, result any) {
				stormService, ok := result.(*orchestration.StormService)
				assert.True(t, ok)
				assert.NotNil(t, stormService)
				assert.Equal(t, "orchestration.aibrix.ai/v1alpha1", stormService.APIVersion)
				assert.Equal(t, "StormService", stormService.Kind)
				assert.Equal(t, "test-stormservice", stormService.Name)
			},
		},
		{
			name: "Error - invalid YAML",
			renderedBytes: []byte(`invalid: yaml: content
  - broken
    - structure`),
			params:    map[string]any{},
			expectErr: true,
		},
		{
			name:          "Success - empty YAML (returns zero value)",
			renderedBytes: []byte(``),
			params:        map[string]any{},
			expectErr:     false,
			validate: func(t *testing.T, result any) {
				stormService, ok := result.(*orchestration.StormService)
				assert.True(t, ok)
				assert.NotNil(t, stormService)
				// Empty YAML unmarshals to zero value, not an error
				assert.Empty(t, stormService.Name)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := adapter.BuildCR(tt.renderedBytes, tt.params)
			if tt.expectErr {
				assert.Error(t, err)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
				if tt.validate != nil {
					tt.validate(t, result)
				}
			}
		})
	}
}

// TestStormServiceAdapter_ImplementsCRAdapter 测试 StormServiceAdapter 实现了 CRAdapter 接口
func TestStormServiceAdapter_ImplementsCRAdapter(t *testing.T) {
	adapter := NewStormServiceAdapter()
	var _ runtime.CRAdapter = adapter

	// Verify all methods exist
	assert.NotNil(t, adapter.GetResourceType())

	validParams := map[string]any{
		"model_id":      "test",
		"serv_id":       "test",
		"project_id":    "test",
		"user_id":       "test",
		"workload_name": "test",
		"runtime_name":  "test",
		"queue_id":      "test",
	}

	// Test ValidateParams
	err := adapter.ValidateParams(validParams)
	assert.NoError(t, err)

	// Test BuildCR with valid YAML
	stormServiceYAML := `apiVersion: orchestration.aibrix.ai/v1alpha1
kind: StormService
metadata:
  name: test
spec:
  replicas: 1
  template:
    spec:
      roles:
      - name: prefill
        replicas: 1
        template:
          spec:
            containers:
            - name: prefill
              image: storm:latest
`
	_, err = adapter.BuildCR([]byte(stormServiceYAML), validParams)
	assert.NoError(t, err)
}
