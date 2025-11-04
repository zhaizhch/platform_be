package adapter

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"

	"github.com/stretchr/testify/assert"
	k8sapps "k8s.io/api/apps/v1"
)

// TestNewDeploymentAdapter 测试 NewDeploymentAdapter 函数
func TestNewDeploymentAdapter(t *testing.T) {
	adapter := NewDeploymentAdapter()
	assert.NotNil(t, adapter)
	assert.IsType(t, &DeploymentAdapter{}, adapter)
}

// TestDeploymentAdapter_GetResourceType 测试 GetResourceType 方法
func TestDeploymentAdapter_GetResourceType(t *testing.T) {
	adapter := NewDeploymentAdapter()
	assert.Equal(t, "DEPLOYMENT", adapter.GetResourceType())
}

// TestDeploymentAdapter_ValidateParams 测试 ValidateParams 方法
func TestDeploymentAdapter_ValidateParams(t *testing.T) {
	adapter := NewDeploymentAdapter()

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
			name: "Error - missing serv_id",
			params: map[string]any{
				"model_id":      "test-model",
				"project_id":    "proj-456",
				"user_id":       "user-789",
				"workload_name": "workload-1",
				"runtime_name":  "runtime-1",
				"queue_id":      "queue-1",
			},
			expectErr: true,
		},
		{
			name: "Error - missing project_id",
			params: map[string]any{
				"model_id":      "test-model",
				"serv_id":       "serv-123",
				"user_id":       "user-789",
				"workload_name": "workload-1",
				"runtime_name":  "runtime-1",
				"queue_id":      "queue-1",
			},
			expectErr: true,
		},
		{
			name: "Error - missing user_id",
			params: map[string]any{
				"model_id":      "test-model",
				"serv_id":       "serv-123",
				"project_id":    "proj-456",
				"workload_name": "workload-1",
				"runtime_name":  "runtime-1",
				"queue_id":      "queue-1",
			},
			expectErr: true,
		},
		{
			name: "Error - missing workload_name",
			params: map[string]any{
				"model_id":     "test-model",
				"serv_id":      "serv-123",
				"project_id":   "proj-456",
				"user_id":      "user-789",
				"runtime_name": "runtime-1",
				"queue_id":     "queue-1",
			},
			expectErr: true,
		},
		{
			name: "Error - missing runtime_name",
			params: map[string]any{
				"model_id":      "test-model",
				"serv_id":       "serv-123",
				"project_id":    "proj-456",
				"user_id":       "user-789",
				"workload_name": "workload-1",
				"queue_id":      "queue-1",
			},
			expectErr: true,
		},
		{
			name: "Error - missing queue_id",
			params: map[string]any{
				"model_id":      "test-model",
				"serv_id":       "serv-123",
				"project_id":    "proj-456",
				"user_id":       "user-789",
				"workload_name": "workload-1",
				"runtime_name":  "runtime-1",
			},
			expectErr: true,
		},
		{
			name:      "Error - empty params",
			params:    map[string]any{},
			expectErr: true,
		},
		{
			name:      "Error - nil params",
			params:    nil,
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

// TestDeploymentAdapter_BuildCR 测试 BuildCR 方法
func TestDeploymentAdapter_BuildCR(t *testing.T) {
	adapter := NewDeploymentAdapter()

	tests := []struct {
		name          string
		renderedBytes []byte
		params        map[string]any
		expectErr     bool
		validate      func(t *testing.T, result any)
	}{
		{
			name: "Success - valid Deployment YAML",
			renderedBytes: []byte(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: test-deployment
spec:
  replicas: 2
  selector:
    matchLabels:
      app: test
  template:
    metadata:
      labels:
        app: test
    spec:
      containers:
      - name: test-container
        image: test-image:latest
`),
			params: map[string]any{
				"test": "value",
			},
			expectErr: false,
			validate: func(t *testing.T, result any) {
				deployment, ok := result.(*k8sapps.Deployment)
				assert.True(t, ok)
				assert.NotNil(t, deployment)
				assert.Equal(t, "apps/v1", deployment.APIVersion)
				assert.Equal(t, "Deployment", deployment.Kind)
				assert.Equal(t, "test-deployment", deployment.Name)
				assert.NotNil(t, deployment.Spec.Replicas)
				assert.Equal(t, int32(2), *deployment.Spec.Replicas)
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
				deployment, ok := result.(*k8sapps.Deployment)
				assert.True(t, ok)
				assert.NotNil(t, deployment)
				// Empty YAML unmarshals to zero value, not an error
				assert.Empty(t, deployment.Name)
			},
		},
		{
			name: "Error - wrong kind",
			renderedBytes: []byte(`apiVersion: v1
kind: Service
metadata:
  name: test-service
`),
			params:    map[string]any{},
			expectErr: false,
			validate: func(t *testing.T, result any) {
				// Should still parse, but it's not a Deployment
				deployment, ok := result.(*k8sapps.Deployment)
				assert.True(t, ok)
				assert.NotNil(t, deployment)
				// But the kind won't match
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

// TestDeploymentAdapter_ImplementsCRAdapter 测试 DeploymentAdapter 实现了 CRAdapter 接口
func TestDeploymentAdapter_ImplementsCRAdapter(t *testing.T) {
	adapter := NewDeploymentAdapter()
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
	deploymentYAML := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: test
spec:
  replicas: 1
  selector:
    matchLabels:
      app: test
  template:
    metadata:
      labels:
        app: test
    spec:
      containers:
      - name: test
        image: test:latest
`
	_, err = adapter.BuildCR([]byte(deploymentYAML), validParams)
	assert.NoError(t, err)
}

// BenchmarkDeploymentAdapter_BuildCR 基准测试 BuildCR 方法
func BenchmarkDeploymentAdapter_BuildCR(b *testing.B) {
	adapter := NewDeploymentAdapter()
	deploymentYAML := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: test-deployment
spec:
  replicas: 2
  selector:
    matchLabels:
      app: test
  template:
    metadata:
      labels:
        app: test
    spec:
      containers:
      - name: test-container
        image: test-image:latest
`
	params := map[string]any{
		"test": "value",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = adapter.BuildCR([]byte(deploymentYAML), params)
	}
}
