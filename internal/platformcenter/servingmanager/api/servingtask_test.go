package api

import (
	"encoding/json"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 测试SQL NULL到JSON null的转换 - 这是修复nilnil lint警告的核心测试
func TestValue_ReturnsJSONNull(t *testing.T) {
	// 测试所有具有Value方法的结构体都返回JSON null而不是SQL NULL
	t.Run("ModelInfo零值", func(t *testing.T) {
		var m ModelInfo
		value, err := m.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("ServingScaleInfo零值", func(t *testing.T) {
		var s ServingScaleInfo
		value, err := s.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("ServingResourceDemand零值", func(t *testing.T) {
		var s ServingResourceDemand
		value, err := s.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("ServingConfig零值", func(t *testing.T) {
		var s ServingConfig
		value, err := s.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("RuntimeParams空映射", func(t *testing.T) {
		r := RuntimeParams{}
		value, err := r.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte("null"), value, "空映射应该返回JSON null字符串")
	})

	t.Run("PerformanceMetrics零值", func(t *testing.T) {
		var p PerformanceMetrics
		value, err := p.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})

	t.Run("InternalEndpoints零值", func(t *testing.T) {
		var i InternalEndpoints
		value, err := i.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value, "零值应该返回JSON null字符串")
	})
}

// 测试非零值返回有效JSON
func TestValue_ReturnsValidJSON(t *testing.T) {
	t.Run("ModelInfo非零值", func(t *testing.T) {
		m := ModelInfo{
			ID:       types.NewUUID(),
			Revision: types.NewUUID(),
			Type:     "test",
		}
		value, err := m.Value()
		require.NoError(t, err)
		assert.NotEqual(t, []byte(JSONNull), value, "非零值不应该返回null")
		jsonBytes, ok := value.([]byte)
		assert.True(t, ok, "值应该是[]byte类型")
		assert.Greater(t, len(jsonBytes), 0, "JSON字节数组不应该为空")
	})

	t.Run("RuntimeParams非空映射", func(t *testing.T) {
		r := RuntimeParams{"test": "value"}
		value, err := r.Value()
		require.NoError(t, err)
		assert.NotEqual(t, []byte(JSONNull), value, "非空映射不应该返回null")
	})
}

func TestServingTaskPO_TableName(t *testing.T) {
	var po ServingTaskPO
	assert.Equal(t, "infer_serving", po.TableName())
}

func TestServingTaskPO_String(t *testing.T) {
	t.Run("nil pointer", func(t *testing.T) {
		var po *ServingTaskPO
		assert.Equal(t, "<nil>", po.String())
	})

	t.Run("empty struct", func(t *testing.T) {
		po := &ServingTaskPO{}
		result := po.String()
		assert.Contains(t, result, "ServingTaskPO")
		assert.Contains(t, result, "ID:")
		assert.Contains(t, result, "Name:")
	})

	t.Run("with all fields", func(t *testing.T) {
		po := &ServingTaskPO{
			ServingTaskInfo: ServingTaskInfo{
				BaseModel: types.BaseModel{
					ID: types.NewUUID(),
				},
				Name:      "test-task",
				JobID:     types.NewUUID(),
				ModelInfo: &ModelInfo{ID: types.NewUUID(), Revision: types.NewUUID()},
			},
			Epoch:         5,
			Description:   "test description",
			Resources:     &ServingResourceDemand{QueueID: types.NewUUID()},
			ServingConfig: &ServingConfig{RuntimeName: "test"},
			LastReplicas:  &ServingScaleInfo{Replicas: 2},
		}
		result := po.String()
		assert.Contains(t, result, "test-task")
		assert.Contains(t, result, "JobID:")
		assert.Contains(t, result, "Epoch:5")
		assert.Contains(t, result, "Description:test description")
	})
}

func TestServingInstancePO_TableName(t *testing.T) {
	var po ServingInstancePO
	assert.Equal(t, "infer_serving_instances", po.TableName())
}

func TestModelInfo_Scan(t *testing.T) {
	tests := []struct {
		name    string
		src     interface{}
		wantErr bool
	}{
		{
			name:    "nil input",
			src:     nil,
			wantErr: false,
		},
		{
			name:    "empty byte array",
			src:     []byte{},
			wantErr: false,
		},
		{
			name:    "JSON null string",
			src:     []byte(JSONNull),
			wantErr: false,
		},
		{
			name:    "valid JSON",
			src:     []byte(`{"id":"00000000-0000-0000-0000-000000000001","revision":"00000000-0000-0000-0000-000000000002","type":"test"}`),
			wantErr: false,
		},
		{
			name:    "string input",
			src:     `{"id":"00000000-0000-0000-0000-000000000001","revision":"00000000-0000-0000-0000-000000000002"}`,
			wantErr: false,
		},
		{
			name:    "invalid type",
			src:     123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m ModelInfo
			err := m.Scan(tt.src)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestModelInfo_IsZero(t *testing.T) {
	t.Run("zero value", func(t *testing.T) {
		var m ModelInfo
		assert.True(t, m.IsZero())
	})

	t.Run("with ID only", func(t *testing.T) {
		m := ModelInfo{ID: types.NewUUID()}
		assert.True(t, m.IsZero()) // Still zero because Revision is empty
	})

	t.Run("with Revision only", func(t *testing.T) {
		m := ModelInfo{Revision: types.NewUUID()}
		assert.True(t, m.IsZero()) // Still zero because ID is empty
	})

	t.Run("non-zero", func(t *testing.T) {
		m := ModelInfo{
			ID:       types.NewUUID(),
			Revision: types.NewUUID(),
		}
		assert.False(t, m.IsZero())
	})
}

func TestServingScaleInfo_Scan(t *testing.T) {
	tests := []struct {
		name    string
		src     interface{}
		wantErr bool
	}{
		{
			name:    "nil input",
			src:     nil,
			wantErr: false,
		},
		{
			name:    "JSON null string",
			src:     []byte(JSONNull),
			wantErr: false,
		},
		{
			name:    "valid JSON",
			src:     []byte(`{"replicas":2,"p_replicas":1,"d_replicas":1}`),
			wantErr: false,
		},
		{
			name:    "string input",
			src:     `{"replicas":2}`,
			wantErr: false,
		},
		{
			name:    "invalid type",
			src:     123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s ServingScaleInfo
			err := s.Scan(tt.src)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestServingScaleInfo_IsZero(t *testing.T) {
	t.Run("zero value", func(t *testing.T) {
		var s ServingScaleInfo
		assert.True(t, s.IsZero())
	})

	t.Run("non-zero", func(t *testing.T) {
		s := ServingScaleInfo{Replicas: 2}
		assert.False(t, s.IsZero())
	})
}

func TestServingScaleInfo_Equal(t *testing.T) {
	t.Run("both nil", func(t *testing.T) {
		var s1 *ServingScaleInfo
		var s2 *ServingScaleInfo
		// Both are nil, so they should be considered equal
		// Using a helper variable to avoid lint warning
		result := s1.Equal(s2)
		assert.True(t, result)
	})

	t.Run("one nil", func(t *testing.T) {
		s1 := &ServingScaleInfo{Replicas: 2}
		var s2 *ServingScaleInfo
		assert.False(t, s1.Equal(s2))
		assert.False(t, s2.Equal(s1))
	})

	t.Run("equal values", func(t *testing.T) {
		s1 := &ServingScaleInfo{
			Replicas:     2,
			PReplicas:    1,
			DReplicas:    1,
			MinReplicas:  1,
			MinPReplicas: 1,
			MinDReplicas: 1,
		}
		s2 := &ServingScaleInfo{
			Replicas:     2,
			PReplicas:    1,
			DReplicas:    1,
			MinReplicas:  1,
			MinPReplicas: 1,
			MinDReplicas: 1,
		}
		assert.True(t, s1.Equal(s2))
	})

	t.Run("different Replicas", func(t *testing.T) {
		s1 := &ServingScaleInfo{Replicas: 2}
		s2 := &ServingScaleInfo{Replicas: 3}
		assert.False(t, s1.Equal(s2))
	})

	t.Run("different PReplicas", func(t *testing.T) {
		s1 := &ServingScaleInfo{Replicas: 2, PReplicas: 1}
		s2 := &ServingScaleInfo{Replicas: 2, PReplicas: 2}
		assert.False(t, s1.Equal(s2))
	})

	t.Run("different DReplicas", func(t *testing.T) {
		s1 := &ServingScaleInfo{Replicas: 2, DReplicas: 1}
		s2 := &ServingScaleInfo{Replicas: 2, DReplicas: 2}
		assert.False(t, s1.Equal(s2))
	})

	t.Run("different MinReplicas", func(t *testing.T) {
		s1 := &ServingScaleInfo{Replicas: 2, MinReplicas: 1}
		s2 := &ServingScaleInfo{Replicas: 2, MinReplicas: 2}
		assert.False(t, s1.Equal(s2))
	})

	t.Run("zero values equal", func(t *testing.T) {
		s1 := &ServingScaleInfo{}
		s2 := &ServingScaleInfo{}
		assert.True(t, s1.Equal(s2))
	})
}

func TestServingResourceDemand_Scan(t *testing.T) {
	tests := []struct {
		name    string
		src     interface{}
		wantErr bool
	}{
		{
			name:    "nil input",
			src:     nil,
			wantErr: false,
		},
		{
			name:    "JSON null string",
			src:     []byte(JSONNull),
			wantErr: false,
		},
		{
			name:    "valid JSON with Resource",
			src:     []byte(`{"queue_id":"00000000-0000-0000-0000-000000000001","resource":{"nodes":1}}`),
			wantErr: false,
		},
		{
			name:    "valid JSON with Roleset",
			src:     []byte(`{"queue_id":"00000000-0000-0000-0000-000000000001","roleset":{"p_replicas":1,"d_replicas":1}}`),
			wantErr: false,
		},
		{
			name:    "invalid type",
			src:     123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r ServingResourceDemand
			err := r.Scan(tt.src)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestServingResourceDemand_IsZero(t *testing.T) {
	t.Run("zero value", func(t *testing.T) {
		var r ServingResourceDemand
		assert.True(t, r.IsZero())
	})

	t.Run("with QueueID only", func(t *testing.T) {
		r := ServingResourceDemand{QueueID: types.NewUUID()}
		assert.False(t, r.IsZero()) // Has QueueID, not zero
	})

	t.Run("with Resource", func(t *testing.T) {
		r := ServingResourceDemand{Resource: &InstanceResourceDemand{}}
		assert.False(t, r.IsZero()) // Has Resource, not zero
	})

	t.Run("with Roleset", func(t *testing.T) {
		r := ServingResourceDemand{Roleset: &PDInstanceResourceDemand{}}
		assert.False(t, r.IsZero()) // Has Roleset, not zero
	})
}

func TestInstanceResourceDemand_AcceleratorMachineModel(t *testing.T) {
	t.Run("nil pointer", func(t *testing.T) {
		var r *InstanceResourceDemand
		assert.Equal(t, "", r.AcceleratorMachineModel())
	})

	t.Run("nil ResourcePerNode", func(t *testing.T) {
		r := &InstanceResourceDemand{}
		assert.Equal(t, "", r.AcceleratorMachineModel())
	})

	t.Run("zero AcceleratorCount", func(t *testing.T) {
		r := &InstanceResourceDemand{
			ResourcePerNode: &api.ComputingResourceSpec{},
		}
		assert.Equal(t, "", r.AcceleratorMachineModel())
	})

	t.Run("with AcceleratorCount", func(t *testing.T) {
		r := &InstanceResourceDemand{
			ResourcePerNode: &api.ComputingResourceSpec{
				AcceleratorCount: 2,
				MachineModel:     "A100",
			},
		}
		assert.Equal(t, "A100", r.AcceleratorMachineModel())
	})
}

func TestPDInstanceResourceDemand_AcceleratorMachineModel(t *testing.T) {
	t.Run("nil pointer", func(t *testing.T) {
		var r *PDInstanceResourceDemand
		_, err := r.AcceleratorMachineModel()
		assert.Error(t, err)
	})

	t.Run("nil Prefill", func(t *testing.T) {
		r := &PDInstanceResourceDemand{Decoder: &InstanceResourceDemand{}}
		_, err := r.AcceleratorMachineModel()
		assert.Error(t, err)
	})

	t.Run("nil Decoder", func(t *testing.T) {
		r := &PDInstanceResourceDemand{Prefill: &InstanceResourceDemand{}}
		_, err := r.AcceleratorMachineModel()
		assert.Error(t, err)
	})

	t.Run("same machine model", func(t *testing.T) {
		r := &PDInstanceResourceDemand{
			Prefill: &InstanceResourceDemand{
				ResourcePerNode: &api.ComputingResourceSpec{
					AcceleratorCount: 2,
					MachineModel:     "A100",
				},
			},
			Decoder: &InstanceResourceDemand{
				ResourcePerNode: &api.ComputingResourceSpec{
					AcceleratorCount: 2,
					MachineModel:     "A100",
				},
			},
		}
		models, err := r.AcceleratorMachineModel()
		require.NoError(t, err)
		assert.Equal(t, []string{"A100"}, models)
	})

	t.Run("different machine models", func(t *testing.T) {
		r := &PDInstanceResourceDemand{
			Prefill: &InstanceResourceDemand{
				ResourcePerNode: &api.ComputingResourceSpec{
					AcceleratorCount: 2,
					MachineModel:     "A100",
				},
			},
			Decoder: &InstanceResourceDemand{
				ResourcePerNode: &api.ComputingResourceSpec{
					AcceleratorCount: 2,
					MachineModel:     "V100",
				},
			},
		}
		models, err := r.AcceleratorMachineModel()
		require.NoError(t, err)
		assert.Equal(t, []string{"A100", "V100"}, models)
	})

	t.Run("no accelerator in prefill", func(t *testing.T) {
		r := &PDInstanceResourceDemand{
			Prefill: &InstanceResourceDemand{
				ResourcePerNode: &api.ComputingResourceSpec{
					AcceleratorCount: 0,
				},
			},
			Decoder: &InstanceResourceDemand{
				ResourcePerNode: &api.ComputingResourceSpec{
					AcceleratorCount: 2,
					MachineModel:     "V100",
				},
			},
		}
		models, err := r.AcceleratorMachineModel()
		require.NoError(t, err)
		assert.Equal(t, []string{"V100"}, models)
	})
}

func TestServingConfig_Scan(t *testing.T) {
	tests := []struct {
		name    string
		src     interface{}
		wantErr bool
	}{
		{
			name:    "nil input",
			src:     nil,
			wantErr: false,
		},
		{
			name:    "JSON null string",
			src:     []byte(JSONNull),
			wantErr: false,
		},
		{
			name:    "valid JSON",
			src:     []byte(`{"runtime_name":"test","runtime_image":"test:latest"}`),
			wantErr: false,
		},
		{
			name:    "invalid type",
			src:     123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s ServingConfig
			err := s.Scan(tt.src)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestServingConfig_IsZero(t *testing.T) {
	t.Run("zero value", func(t *testing.T) {
		var s ServingConfig
		assert.True(t, s.IsZero())
	})

	t.Run("with RuntimeName", func(t *testing.T) {
		s := ServingConfig{RuntimeName: "test"}
		assert.False(t, s.IsZero())
	})

	t.Run("with CustomBackend user_command", func(t *testing.T) {
		s := ServingConfig{CustomBackend: &CustomBackendConfig{UserCommand: "python"}}
		assert.False(t, s.IsZero())
	})

	t.Run("with CustomBackend entrypoint", func(t *testing.T) {
		s := ServingConfig{CustomBackend: &CustomBackendConfig{Entrypoint: &Entrypoint{Command: []string{"python"}}}}
		assert.False(t, s.IsZero())
	})

	t.Run("with RuntimeParams", func(t *testing.T) {
		s := ServingConfig{RuntimeParams: map[string]any{"key": "value"}}
		assert.False(t, s.IsZero())
	})

	t.Run("with UserEnvs", func(t *testing.T) {
		s := ServingConfig{UserEnvs: map[string]string{"key": "value"}}
		assert.False(t, s.IsZero())
	})

	t.Run("with VllmParams", func(t *testing.T) {
		s := ServingConfig{VllmParams: map[string]any{"key": "value"}}
		assert.False(t, s.IsZero())
	})
}

func TestRuntimeParams_Scan(t *testing.T) {
	tests := []struct {
		name    string
		src     interface{}
		wantErr bool
	}{
		{
			name:    "nil input",
			src:     nil,
			wantErr: false,
		},
		{
			name:    "JSON null string",
			src:     []byte(JSONNull),
			wantErr: false,
		},
		{
			name:    "valid JSON",
			src:     []byte(`{"key":"value"}`),
			wantErr: false,
		},
		{
			name:    "invalid type",
			src:     123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r RuntimeParams
			err := r.Scan(tt.src)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestPerformanceMetrics_Scan(t *testing.T) {
	tests := []struct {
		name    string
		src     interface{}
		wantErr bool
	}{
		{
			name:    "nil input",
			src:     nil,
			wantErr: false,
		},
		{
			name:    "JSON null string",
			src:     []byte(JSONNull),
			wantErr: false,
		},
		{
			name:    "valid JSON",
			src:     []byte(`{"qps":100.0,"latency_p50":50.0}`),
			wantErr: false,
		},
		{
			name:    "invalid type",
			src:     123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p PerformanceMetrics
			err := p.Scan(tt.src)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestPerformanceMetrics_Value(t *testing.T) {
	t.Run("zero value", func(t *testing.T) {
		var p PerformanceMetrics
		value, err := p.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value)
	})

	t.Run("with QPS", func(t *testing.T) {
		p := PerformanceMetrics{QPS: 100.0}
		value, err := p.Value()
		require.NoError(t, err)
		jsonBytes, ok := value.([]byte)
		assert.True(t, ok)
		var result PerformanceMetrics
		err = json.Unmarshal(jsonBytes, &result)
		require.NoError(t, err)
		assert.Equal(t, float64(100.0), result.QPS)
	})
}

func TestInternalEndpoints_Scan(t *testing.T) {
	tests := []struct {
		name    string
		src     interface{}
		wantErr bool
	}{
		{
			name:    "nil input",
			src:     nil,
			wantErr: false,
		},
		{
			name:    "JSON null string",
			src:     []byte(JSONNull),
			wantErr: false,
		},
		{
			name:    "valid JSON",
			src:     []byte(`{"health_check":"/health","metrics":"/metrics"}`),
			wantErr: false,
		},
		{
			name:    "invalid type",
			src:     123,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var i InternalEndpoints
			err := i.Scan(tt.src)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestServingConfig_IsCustomBackend_InternalRuntimeNames(t *testing.T) {
	assert.True(t, (&ServingConfig{RuntimeName: RuntimeNameCustom}).IsCustomBackend())
	assert.True(t, (&ServingConfig{RuntimeName: RuntimeNameAppDefault}).IsCustomBackend())
	assert.True(t, (&ServingConfig{RuntimeName: "app-rt26.1-labelstudio-amd64"}).IsCustomBackend())
	assert.True(t, (&ServingConfig{RuntimeName: "app-anything"}).IsCustomBackend())
	assert.False(t, (&ServingConfig{RuntimeName: "unknown-runtime"}).IsCustomBackend())
	assert.False(t, (&ServingConfig{RuntimeName: ""}).IsCustomBackend())
	assert.False(t, ((*ServingConfig)(nil)).IsCustomBackend())
}

func TestInternalEndpoints_Value(t *testing.T) {
	t.Run("zero value", func(t *testing.T) {
		var i InternalEndpoints
		value, err := i.Value()
		require.NoError(t, err)
		assert.Equal(t, []byte(JSONNull), value)
	})

	t.Run("with HealthCheck", func(t *testing.T) {
		i := InternalEndpoints{HealthCheck: "/health"}
		value, err := i.Value()
		require.NoError(t, err)
		jsonBytes, ok := value.([]byte)
		assert.True(t, ok)
		var result InternalEndpoints
		err = json.Unmarshal(jsonBytes, &result)
		require.NoError(t, err)
		assert.Equal(t, "/health", result.HealthCheck)
	})

	t.Run("with Service only", func(t *testing.T) {
		i := InternalEndpoints{Service: "svc.prod-ns:8000"}
		value, err := i.Value()
		require.NoError(t, err)
		jsonBytes, ok := value.([]byte)
		assert.True(t, ok)
		var result InternalEndpoints
		err = json.Unmarshal(jsonBytes, &result)
		require.NoError(t, err)
		assert.Equal(t, "svc.prod-ns:8000", result.Service)
	})
}
