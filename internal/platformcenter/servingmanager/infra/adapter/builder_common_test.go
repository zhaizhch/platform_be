package adapter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/dataplane"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	k8score "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/intstr"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

// TestBuildService 测试 BuildService 函数
func TestBuildService(t *testing.T) {
	taskID := types.NewUUID()
	projectID := types.NewUUID()

	tests := []struct {
		name      string
		namespace string
		modelName string
		ctx       *ServingContext
		validate  func(t *testing.T, svc *k8score.Service)
	}{
		{
			name:      "Success - Basic service",
			namespace: "test-namespace",
			modelName: "test-model",
			ctx: &ServingContext{
				Namespace: "test-namespace",
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						ModelInfo: &api.ModelInfo{
							ServedName: "test-model",
						},
					},
					ServingConfig: nil, // 默认配置
				},
			},
			validate: func(t *testing.T, svc *k8score.Service) {
				assert.NotNil(t, svc)
				assert.Equal(t, "test-model", svc.Name)
				assert.Equal(t, "test-namespace", svc.Namespace)
				assert.Equal(t, "test-model", svc.Labels[types.ServedModelAibrixLabel])
				assert.Equal(t, "true", svc.Labels[types.PrometheusDiscoveryLabel])
				assert.Equal(t, "test-model", svc.Labels[types.ServedModelIDLabel])
				assert.Equal(t, k8score.ServiceTypeClusterIP, svc.Spec.Type)

				// 现在只有一个 metrics 端口
				assert.Len(t, svc.Spec.Ports, 1)

				// 检查 metrics 端口
				metricsPort := svc.Spec.Ports[0]
				assert.Equal(t, "metrics", metricsPort.Name)
				assert.Equal(t, int32(DefaultServicePort), metricsPort.Port)
				assert.Equal(t, k8score.ProtocolTCP, metricsPort.Protocol)
				assert.Equal(t, intstr.FromInt(DefaultServicePort), metricsPort.TargetPort)

				// 检查 Prometheus annotations
				assert.Equal(t, fmt.Sprintf("%d", DefaultServicePort), svc.Annotations[AnnotationPrometheusPort])
				assert.Equal(t, DefaultMetricsPath, svc.Annotations[AnnotationPrometheusPath])
				assert.Equal(t, "http", svc.Annotations[AnnotationPrometheusScheme])

				// 检查 selector
				assert.Equal(t, "test-model", svc.Spec.Selector[types.ServedModelAibrixLabel])
			},
		},
		{
			name:      "Success - Different model name",
			namespace: "prod",
			modelName: "my-model",
			ctx: &ServingContext{
				Namespace: "prod",
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						ModelInfo: &api.ModelInfo{
							ServedName: "my-model",
						},
					},
					ServingConfig: nil, // 默认配置，使用固定 8000 端口
				},
			},
			validate: func(t *testing.T, svc *k8score.Service) {
				assert.NotNil(t, svc)
				assert.Equal(t, "my-model", svc.Name)
				assert.Equal(t, "prod", svc.Namespace)
				assert.Equal(t, "my-model", svc.Labels[types.ServedModelAibrixLabel])
				// 确保使用固定端口
				servePort := svc.Spec.Ports[0]
				assert.Equal(t, int32(DefaultServicePort), servePort.Port)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := BuildService(tt.ctx)
			tt.validate(t, svc)
		})
	}
}

// TestBuildCustomService 测试 BuildCustomService 函数
func TestBuildCustomService(t *testing.T) {
	taskID := types.NewUUID()
	projectID := types.NewUUID()

	tests := []struct {
		name      string
		namespace string
		modelName string
		ctx       *ServingContext
		validate  func(t *testing.T, svc *k8score.Service)
	}{
		{
			name:      "Success - Custom backend with custom port",
			namespace: "prod",
			modelName: "my-model",
			ctx: &ServingContext{
				Namespace: "prod",
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						ModelInfo: &api.ModelInfo{
							ServedName: "my-model",
						},
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName: api.RuntimeNameCustom,
						CustomBackend: &api.CustomBackendConfig{
							ServicePort: 9000,
						},
					},
				},
			},
			validate: func(t *testing.T, svc *k8score.Service) {
				assert.NotNil(t, svc)
				assert.Equal(t, "my-model", svc.Name)
				assert.Equal(t, "prod", svc.Namespace)
				assert.Equal(t, "my-model", svc.Labels[types.ServedModelAibrixLabel])
				assert.Equal(t, types.RuntimeTypeInfer, svc.Labels[types.PrometheusRuntimeLabel])
				assert.Equal(t, "my-model", svc.Spec.Selector[types.ServedModelIDLabel])
				// 检查自定义端口
				servePort := svc.Spec.Ports[0]
				assert.Equal(t, int32(9000), servePort.Port)
				assert.Equal(t, intstr.FromInt(9000), servePort.TargetPort)
			},
		},
		{
			name:      "Success - Custom backend with default port",
			namespace: "test-namespace",
			modelName: "test-model",
			ctx: &ServingContext{
				Namespace: "test-namespace",
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						ModelInfo: &api.ModelInfo{
							ServedName: "test-model",
						},
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName:   api.RuntimeNameCustom,
						CustomBackend: &api.CustomBackendConfig{
							// ServicePort 未设置，应该使用默认 8000
						},
					},
				},
			},
			validate: func(t *testing.T, svc *k8score.Service) {
				assert.NotNil(t, svc)
				assert.Equal(t, "test-model", svc.Name)
				assert.Equal(t, types.RuntimeTypeInfer, svc.Labels[types.PrometheusRuntimeLabel])
				// 检查默认端口
				servePort := svc.Spec.Ports[0]
				assert.Equal(t, int32(8000), servePort.Port)
			},
		},
		{
			name:      "Success - Custom backend with separate metrics port",
			namespace: "prod",
			modelName: "my-model",
			ctx: &ServingContext{
				Namespace: "prod",
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						ModelInfo: &api.ModelInfo{
							ServedName: "my-model",
						},
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName: api.RuntimeNameCustom,
						CustomBackend: &api.CustomBackendConfig{
							ServicePort: 8080, // 业务端口
							MetricsPort: 9090, // metrics 端口（不同）
							MetricsPath: "/custom/metrics",
						},
					},
				},
			},
			validate: func(t *testing.T, svc *k8score.Service) {
				assert.NotNil(t, svc)
				assert.Equal(t, "my-model", svc.Name)
				assert.Equal(t, "prod", svc.Namespace)
				assert.Equal(t, "my-model", svc.Labels[types.ServedModelAibrixLabel])
				assert.Equal(t, types.RuntimeTypeInfer, svc.Labels[types.PrometheusRuntimeLabel])

				// 验证有两个端口
				assert.Len(t, svc.Spec.Ports, 2)

				// 检查 serve 端口（业务端口）
				var servePort, metricsPort *k8score.ServicePort
				for i := range svc.Spec.Ports {
					if svc.Spec.Ports[i].Name == "serve" {
						servePort = &svc.Spec.Ports[i]
					} else if svc.Spec.Ports[i].Name == "metrics" {
						metricsPort = &svc.Spec.Ports[i]
					}
				}

				assert.NotNil(t, servePort, "serve port should exist")
				assert.Equal(t, int32(8080), servePort.Port)
				assert.Equal(t, intstr.FromInt(8080), servePort.TargetPort)

				// 检查 metrics 端口
				assert.NotNil(t, metricsPort, "metrics port should exist")
				assert.Equal(t, int32(9090), metricsPort.Port)
				assert.Equal(t, intstr.FromInt(9090), metricsPort.TargetPort)

				// 检查 Prometheus annotations
				assert.Equal(t, "9090", svc.Annotations[AnnotationPrometheusPort])
				assert.Equal(t, "/custom/metrics", svc.Annotations[AnnotationPrometheusPath])

				// 检查 Prometheus labels
				assert.Equal(t, "true", svc.Labels[types.PrometheusDiscoveryLabel])
			},
		},
		{
			name:      "Success - App custom backend uses app selector and application labels",
			namespace: "app-ns",
			modelName: "app-11111111",
			ctx: &ServingContext{
				Namespace: "app-ns",
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
						ModelInfo: &api.ModelInfo{
							ServedName: "app-11111111",
						},
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName: api.RuntimeNameAppDefault,
						CustomBackend: &api.CustomBackendConfig{
							ServicePort: 8080,
						},
					},
				},
			},
			validate: func(t *testing.T, svc *k8score.Service) {
				assert.NotNil(t, svc)
				tid := taskID.String()
				assert.Equal(t, fmt.Sprintf("app-%s", tid[len(tid)-8:]), svc.Name)
				assert.Equal(t, "app-ns", svc.Namespace)
				assert.Equal(t, types.RuntimeTypeApplication, svc.Labels[types.PrometheusRuntimeLabel])
				assert.Equal(t, taskID.String(), svc.Labels[appServiceIDLabel])
				assert.Equal(t, taskID.String(), svc.Spec.Selector[appServiceIDLabel])
				assert.Equal(t, types.RuntimeTypeApplication, svc.Spec.Selector[types.PrometheusRuntimeLabel])
				assert.Empty(t, svc.Labels[types.ServedModelIDLabel])
				assert.Empty(t, svc.Labels[types.ServedModelAibrixLabel])
				assert.Empty(t, svc.Labels[types.PrometheusDiscoveryLabel])
				assert.Nil(t, svc.Annotations)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := BuildCustomService(tt.ctx)
			tt.validate(t, svc)
		})
	}
}

func TestK8sClusterServiceHostPort(t *testing.T) {
	taskID := types.NewUUID()
	tid := taskID.String()
	suffix := tid[len(tid)-8:]

	t.Run("default vLLM service", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				ModelInfo: &api.ModelInfo{ServedName: "llm-served"},
			},
		}
		assert.Equal(t, "llm-served.dp-ns:8000", K8sClusterServiceHostPort(task, "dp-ns"))
	})

	t.Run("empty namespace", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				ModelInfo: &api.ModelInfo{ServedName: "x"},
			},
		}
		assert.Equal(t, "", K8sClusterServiceHostPort(task, ""))
	})

	t.Run("custom backend port", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				ModelInfo: &api.ModelInfo{ServedName: "my-model"},
			},
			ServingConfig: &api.ServingConfig{
				RuntimeName: api.RuntimeNameCustom,
				CustomBackend: &api.CustomBackendConfig{
					ServicePort: 9000,
				},
			},
		}
		assert.Equal(t, "my-model.ns:9000", K8sClusterServiceHostPort(task, "ns"))
	})

	t.Run("general app workload name", func(t *testing.T) {
		task := &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
				TaskType:  int32(api.ServingTaskTypeAppGeneral),
			},
			ServingConfig: &api.ServingConfig{
				RuntimeName:   api.RuntimeNameCustom,
				CustomBackend: &api.CustomBackendConfig{},
			},
		}
		assert.Equal(t, fmt.Sprintf("app-%s.ns:8000", suffix), K8sClusterServiceHostPort(task, "ns"))
	})
}

// TestBuildCommonParams 测试 buildCommonParams 函数
func TestBuildCommonParams(t *testing.T) {
	taskID := types.NewUUID()
	projectID := types.NewUUID()
	queueID := types.NewUUID()
	modelName := "test-model"
	creatorID := int64(12345)
	epoch := int32(1)
	runtimeName := "test-runtime"
	runtimeImage := "test-image:latest"

	tests := []struct {
		name      string
		ctx       *ServingContext
		expectErr bool
		validate  func(t *testing.T, params map[string]any)
	}{
		{
			name:      "Error - nil task",
			ctx:       &ServingContext{Task: nil},
			expectErr: true,
		},
		{
			name: "Success - Basic params",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						ProjectID: projectID,
						CreatorID: creatorID,
						ModelInfo: &api.ModelInfo{
							ServedName: modelName,
						},
					},
					Epoch: epoch,
					Resources: &api.ServingResourceDemand{
						QueueID: queueID,
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName: runtimeName,
					},
				},
				RuntimeSpec: &runtimemanager.RuntimeSpec{
					Image: runtimeImage,
				},
			},
			expectErr: false,
			validate: func(t *testing.T, params map[string]any) {
				assert.Equal(t, modelName, params["model_id"])
				assert.Equal(t, taskID.String(), params["serv_id"])
				assert.Equal(t, projectID.String(), params["project_id"])
				assert.Equal(t, "12345", params["user_id"])
				assert.Equal(t, runtimeName, params["runtime_name"])
				assert.Equal(t, runtimeImage, params["runtime_image"])
				assert.Equal(t, "1", params["task_epoch"])
				assert.Equal(t, queueID.String(), params["queue_id"])
				workloadName := params["workload_name"].(string)
				assert.NotEqual(t, workloadName, "")
				// 格式: s{taskID后8位} 或 s{taskID后8位}-{jobID后8位}
				matched, _ := regexp.MatchString(`^s[a-f0-9]{8}(-[a-f0-9]{8})?$`, workloadName)
				assert.True(t, matched, "workload_name format should be s{8-char-uuid} or s{8-char-uuid}-{8-char-uuid}")
				assert.Contains(t, workloadName, taskID.String()[len(taskID.String())-8:])
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, err := buildCommonParams(tt.ctx)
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

// TestWorkloadName 测试 workloadName 函数
func TestWorkloadName(t *testing.T) {
	taskID := types.NewUUID()
	taskIDStr := taskID.String()
	expectedTaskSuffix := taskIDStr[len(taskIDStr)-8:]

	jobID := types.NewUUID()
	jobIDStr := jobID.String()
	expectedJobSuffix := jobIDStr[len(jobIDStr)-8:]

	tests := []struct {
		name           string
		ctx            *ServingContext
		expectedFormat string
		validate       func(t *testing.T, name string)
	}{
		{
			name: "workload name without JobID",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						JobID:     types.UUID{}, // 空的 JobID
					},
				},
			},
			expectedFormat: `^s[a-f0-9]{8}$`,
			validate: func(t *testing.T, name string) {
				// 验证格式: s{taskID后8位}
				matched, _ := regexp.MatchString(`^s[a-f0-9]{8}$`, name)
				assert.True(t, matched, "workload_name format should be s{8-char-uuid}, got: %s", name)
				// 验证前缀
				assert.Equal(t, "s", name[:1])
				// 验证包含Task ID的后8位
				assert.Contains(t, name, expectedTaskSuffix)
				assert.Equal(t, fmt.Sprintf("s%s", expectedTaskSuffix), name)
			},
		},
		{
			name: "workload name with JobID",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						JobID:     jobID,
					},
				},
			},
			expectedFormat: `^s[a-f0-9]{8}-[a-f0-9]{8}$`,
			validate: func(t *testing.T, name string) {
				// 验证格式: s{taskID后8位}-{jobID后8位}
				matched, _ := regexp.MatchString(`^s[a-f0-9]{8}-[a-f0-9]{8}$`, name)
				assert.True(t, matched, "workload_name format should be s{8-char-uuid}-{8-char-uuid}, got: %s", name)
				// 验证前缀
				assert.Equal(t, "s", name[:1])
				// 验证包含Task ID和Job ID的后8位
				assert.Contains(t, name, expectedTaskSuffix)
				assert.Contains(t, name, expectedJobSuffix)
				assert.Equal(t, fmt.Sprintf("s%s-%s", expectedTaskSuffix, expectedJobSuffix), name)
			},
		},
		{
			name: "workload name is deterministic",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						JobID:     jobID,
					},
				},
			},
			expectedFormat: `^s[a-f0-9]{8}-[a-f0-9]{8}$`,
			validate: func(t *testing.T, name string) {
				// 验证多次调用返回相同的名称（确定性）
				ctx := &ServingContext{
					Task: &api.ServingTaskPO{
						ServingTaskInfo: api.ServingTaskInfo{
							BaseModel: types.BaseModel{ID: taskID},
							JobID:     jobID,
						},
					},
				}
				name1 := workloadName(ctx)
				name2 := workloadName(ctx)
				assert.Equal(t, name1, name2, "workload_name should be deterministic")
				assert.Equal(t, name, name1)
			},
		},
		{
			name: "APP workload name without JobID",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
						JobID:     types.UUID{},
					},
				},
			},
			validate: func(t *testing.T, name string) {
				matched, _ := regexp.MatchString(`^app-[a-f0-9]{8}$`, name)
				assert.True(t, matched, "APP workload_name should be app-{8-char}, got: %s", name)
				assert.Equal(t, fmt.Sprintf("app-%s", expectedTaskSuffix), name)
			},
		},
		{
			name: "APP workload name with JobID",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
						JobID:     jobID,
					},
				},
			},
			validate: func(t *testing.T, name string) {
				matched, _ := regexp.MatchString(`^app-[a-f0-9]{8}-[a-f0-9]{8}$`, name)
				assert.True(t, matched, "APP workload_name should be app-{8}-{8}, got: %s", name)
				assert.Equal(t, fmt.Sprintf("app-%s-%s", expectedTaskSuffix, expectedJobSuffix), name)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name := workloadName(tt.ctx)
			assert.NotEqual(t, name, "")
			if tt.validate != nil {
				tt.validate(t, name)
			}
		})
	}
}

// TestServedModelName 测试 servedModelName 函数
func TestServedModelName(t *testing.T) {
	tests := []struct {
		name     string
		task     *api.ServingTaskPO
		expected string
	}{
		{
			name: "Success - With served name",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						ServedName: "my-model",
					},
				},
			},
			expected: "my-model",
		},
		{
			name: "Success - Empty served name",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						ServedName: "",
					},
				},
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := servedModelName(tt.task)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestGenerateVLLMParams 测试 generateVLLMParams 函数
func TestGenerateVLLMParams(t *testing.T) {
	tests := []struct {
		name     string
		ctx      *ServingContext
		expected string
		validate func(t *testing.T, result string)
	}{
		{
			name: "Success - nil VllmParams",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingConfig: &api.ServingConfig{
						VllmParams: nil,
					},
				},
			},
			expected: "",
		},
		{
			name: "Success - empty VllmParams",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingConfig: &api.ServingConfig{
						VllmParams: map[string]any{},
					},
				},
			},
			validate: func(t *testing.T, result string) {
				assert.Empty(t, result)
			},
		},
		{
			name: "Success - with VllmParams",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingConfig: &api.ServingConfig{
						VllmParams: map[string]any{
							"tensor_parallel_size": 2,
							"max_model_len":        4096,
							"trust_remote_code":    true,
						},
					},
				},
			},
			validate: func(t *testing.T, result string) {
				decoded, err := base64.RawStdEncoding.DecodeString(result)
				assert.NoError(t, err)
				var wrapped map[string]any
				err = json.Unmarshal(decoded, &wrapped)
				assert.NoError(t, err)
				params, ok := wrapped["params"].(map[string]any)
				assert.True(t, ok)
				assert.Equal(t, float64(2), params["tensor_parallel_size"])
				assert.Equal(t, float64(4096), params["max_model_len"])
				assert.Equal(t, true, params["trust_remote_code"])
			},
		},
		{
			name: "Success - with RuntimeParams (prefer runtime_params over vllm_params)",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingConfig: &api.ServingConfig{
						RuntimeParams: map[string]any{
							"tensor_parallel_size": 4,
							"max_model_len":        8192,
						},
						VllmParams: map[string]any{
							"tensor_parallel_size": 2,
						},
					},
				},
			},
			validate: func(t *testing.T, result string) {
				decoded, err := base64.RawStdEncoding.DecodeString(result)
				assert.NoError(t, err)
				var wrapped map[string]any
				err = json.Unmarshal(decoded, &wrapped)
				assert.NoError(t, err)
				params, ok := wrapped["params"].(map[string]any)
				assert.True(t, ok)
				assert.Equal(t, float64(4), params["tensor_parallel_size"])
				assert.Equal(t, float64(8192), params["max_model_len"])
			},
		},
		{
			name: "Success - with kv-transfer-config as string with single quotes (already wrapped)",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingConfig: &api.ServingConfig{
						VllmParams: map[string]any{
							"tensor_parallel_size": 2,
							"kv-transfer-config":   `'{"kv_connector":"NixlConnector","kv_role":"kv_both"}'`,
						},
					},
				},
			},
			validate: func(t *testing.T, result string) {
				decoded, err := base64.RawStdEncoding.DecodeString(result)
				assert.NoError(t, err)
				var wrapped map[string]any
				err = json.Unmarshal(decoded, &wrapped)
				assert.NoError(t, err)
				params, ok := wrapped["params"].(map[string]any)
				assert.True(t, ok)
				assert.Equal(t, float64(2), params["tensor_parallel_size"])
				kvConfig, exists := params["kv-transfer-config"]
				assert.True(t, exists)
				// 已经用单引号括起来的，应该保持不变
				kvConfigStr, ok := kvConfig.(string)
				assert.True(t, ok)
				assert.Equal(t, `'{"kv_connector":"NixlConnector","kv_role":"kv_both"}'`, kvConfigStr)
			},
		},
		{
			name: "Success - auto wrap JSON string with single quotes",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingConfig: &api.ServingConfig{
						VllmParams: map[string]any{
							"tensor_parallel_size": 2,
							"kv-transfer-config":   `{"kv_connector":"NixlConnector","kv_role":"kv_both"}`,
						},
					},
				},
			},
			validate: func(t *testing.T, result string) {
				decoded, err := base64.RawStdEncoding.DecodeString(result)
				assert.NoError(t, err)
				var wrapped map[string]any
				err = json.Unmarshal(decoded, &wrapped)
				assert.NoError(t, err)
				params, ok := wrapped["params"].(map[string]any)
				assert.True(t, ok)
				assert.Equal(t, float64(2), params["tensor_parallel_size"])
				kvConfig, exists := params["kv-transfer-config"]
				assert.True(t, exists)
				// JSON字符串应该自动被单引号括起来
				kvConfigStr, ok := kvConfig.(string)
				assert.True(t, ok)
				assert.Equal(t, `'{"kv_connector":"NixlConnector","kv_role":"kv_both"}'`, kvConfigStr)
			},
		},
		{
			name: "Success - non-JSON string should not be wrapped",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingConfig: &api.ServingConfig{
						VllmParams: map[string]any{
							"tensor_parallel_size": 2,
							"some_config":          "normal string value",
						},
					},
				},
			},
			validate: func(t *testing.T, result string) {
				decoded, err := base64.RawStdEncoding.DecodeString(result)
				assert.NoError(t, err)
				var wrapped map[string]any
				err = json.Unmarshal(decoded, &wrapped)
				assert.NoError(t, err)
				params, ok := wrapped["params"].(map[string]any)
				assert.True(t, ok)
				assert.Equal(t, float64(2), params["tensor_parallel_size"])
				someConfig, exists := params["some_config"]
				assert.True(t, exists)
				// 非JSON字符串不应该被单引号括起来
				someConfigStr, ok := someConfig.(string)
				assert.True(t, ok)
				assert.Equal(t, "normal string value", someConfigStr)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := generateVLLMParams(tt.ctx)
			assert.NoError(t, err)
			if tt.expected != "" {
				assert.Equal(t, tt.expected, result)
			}
			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestAddAcceleratorResources 测试 addAcceleratorResources 函数
func TestAddAcceleratorResources(t *testing.T) {
	tests := []struct {
		name         string
		container    *k8score.Container
		rtRes        *commonapi.ComputingResourceSpec
		resourceMeta *types.AcceleratorResourceMeta
		validate     func(t *testing.T, c *k8score.Container)
	}{
		{
			name: "Success - NVIDIA GPU",
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{
					Requests: k8score.ResourceList{},
					Limits:   k8score.ResourceList{},
				},
			},
			rtRes: &commonapi.ComputingResourceSpec{
				AcceleratorCount: 2,
			},
			resourceMeta: &types.AcceleratorResourceMeta{
				AcceleratorVendor:       types.AccelVendorNvidia,
				AcceleratorResourceName: types.AccelResourceNameNvidia,
			},
			validate: func(t *testing.T, c *k8score.Container) {
				requests := c.Resources.Requests[k8score.ResourceName(types.AccelResourceNameNvidia)]
				limits := c.Resources.Limits[k8score.ResourceName(types.AccelResourceNameNvidia)]
				assert.Equal(t, resource.MustParse("2"), requests)
				assert.Equal(t, resource.MustParse("2"), limits)
			},
		},
		{
			name: "Success - Iluvatar GPU without vGPU",
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{
					Requests: k8score.ResourceList{},
					Limits:   k8score.ResourceList{},
				},
			},
			rtRes: &commonapi.ComputingResourceSpec{
				AcceleratorCount: 1,
			},
			resourceMeta: &types.AcceleratorResourceMeta{
				AcceleratorVendor:       types.AccelVendorIluvatar,
				AcceleratorResourceName: types.AccelResourceNameIluvatarVCore,
				DeviceMemUnitMiB:        0,
			},
			validate: func(t *testing.T, c *k8score.Container) {
				requests := c.Resources.Requests[k8score.ResourceName(types.AccelResourceNameIluvatarVCore)]
				limits := c.Resources.Limits[k8score.ResourceName(types.AccelResourceNameIluvatarVCore)]
				assert.Equal(t, resource.MustParse("1"), requests)
				assert.Equal(t, resource.MustParse("1"), limits)
			},
		},
		{
			name: "Success - Iluvatar GPU with vGPU",
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{
					Requests: k8score.ResourceList{},
					Limits:   k8score.ResourceList{},
				},
			},
			rtRes: &commonapi.ComputingResourceSpec{
				AcceleratorCount: 2,
			},
			resourceMeta: &types.AcceleratorResourceMeta{
				AcceleratorVendor:       types.AccelVendorIluvatar,
				AcceleratorResourceName: types.AccelResourceNameIluvatarVCore,
				DeviceMemResourceName:   types.AccelResourceNameIluvatarVMem,
				DeviceMemUnitMiB:        128,
			},
			validate: func(t *testing.T, c *k8score.Container) {
				// 检查 vCore 资源 (2 * 100 = 200)
				vCoreRequests := c.Resources.Requests[k8score.ResourceName(types.AccelResourceNameIluvatarVCore)]
				vCoreLimits := c.Resources.Limits[k8score.ResourceName(types.AccelResourceNameIluvatarVCore)]
				assert.Equal(t, resource.MustParse("200"), vCoreRequests)
				assert.Equal(t, resource.MustParse("200"), vCoreLimits)

				// 检查 vMem 资源 (2 * 128 = 256)
				vMemRequests := c.Resources.Requests[k8score.ResourceName(types.AccelResourceNameIluvatarVMem)]
				vMemLimits := c.Resources.Limits[k8score.ResourceName(types.AccelResourceNameIluvatarVMem)]
				assert.Equal(t, resource.MustParse("256"), vMemRequests)
				assert.Equal(t, resource.MustParse("256"), vMemLimits)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addAcceleratorResources(tt.container, tt.rtRes, tt.resourceMeta)
			tt.validate(t, tt.container)
		})
	}
}

// TestCreateModelStorage 测试 createModelStorage 函数
func TestCreateModelStorage(t *testing.T) {
	tests := []struct {
		name      string
		task      *api.ServingTaskPO
		expectErr bool
		validate  func(t *testing.T, ms *runtime.ModelStorage)
	}{
		{
			name: "Error - nil ModelInfo",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: nil,
				},
			},
			expectErr: true,
		},
		{
			name: "Error - nil Attributes",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						Attributes: nil,
					},
				},
			},
			expectErr: true,
		},
		{
			name: "Error - missing storage_path",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{},
					},
				},
			},
			expectErr: true,
		},
		{
			name: "Success - with PVC storage_path and mount_path",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath:    "pvc://my-pvc:models/test",
							AttrModelMountPath: "/custom/mount",
						},
					},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, ms *runtime.ModelStorage) {
				assert.NotNil(t, ms)
				// 验证 ModelStorage 的基本属性
				vm := ms.GetVolumeMount()
				assert.NotNil(t, vm)
				assert.Equal(t, "/custom/mount", vm.MountPath)
				assert.Equal(t, "pvc", ms.Protocol)
				assert.Equal(t, "my-pvc", ms.PvcName)
			},
		},
		{
			name: "Success - with HostPath storage_path and mount_path",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath:    "hostpath:///data/models",
							AttrModelMountPath: "/custom/mount",
						},
					},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, ms *runtime.ModelStorage) {
				assert.NotNil(t, ms)
				vm := ms.GetVolumeMount()
				assert.NotNil(t, vm)
				assert.Equal(t, "/custom/mount", vm.MountPath)
				assert.Equal(t, "hostpath", ms.Protocol)
				assert.Equal(t, "/data/models", ms.HostPath)
			},
		},
		{
			name: "Success - with PVC storage_path only, use default mount_path",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath: "pvc://my-pvc:models/test",
						},
					},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, ms *runtime.ModelStorage) {
				assert.NotNil(t, ms)
				vm := ms.GetVolumeMount()
				assert.NotNil(t, vm)
				assert.Equal(t, DefaultModelMountPath, vm.MountPath)
			},
		},
		{
			name: "Success - with HostPath storage_path only, use default mount_path",
			task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					ModelInfo: &api.ModelInfo{
						ServedName: "test-model",
						Attributes: map[string]string{
							AttrStoragePath: "hostpath:///data/models",
						},
					},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, ms *runtime.ModelStorage) {
				assert.NotNil(t, ms)
				vm := ms.GetVolumeMount()
				assert.NotNil(t, vm)
				assert.Equal(t, DefaultModelMountPath, vm.MountPath)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms, err := createModelStorage(tt.task)
			if tt.expectErr {
				assert.Error(t, err)
				assert.Nil(t, ms)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, ms)
				if tt.validate != nil {
					tt.validate(t, ms)
				}
			}
		})
	}
}

// TestAddModelStorage 测试 addModelStorage 函数
func TestAddModelStorage(t *testing.T) {
	storagePath := "pvc://my-pvc:models/test"
	mountPath := "/workspace/model"
	ms, err := runtime.NewModelStorage("test-model", storagePath, mountPath)
	assert.NoError(t, err)

	tests := []struct {
		name      string
		ctx       *ServingContext
		container *k8score.Container
		expectErr bool
		validate  func(t *testing.T, c *k8score.Container)
	}{
		{
			name: "Error - nil ModelStorage",
			ctx: &ServingContext{
				ModelStorage: nil,
			},
			container: &k8score.Container{},
			expectErr: true,
		},
		{
			name: "Success - add model storage",
			ctx: &ServingContext{
				ModelStorage: &ms,
			},
			container: &k8score.Container{
				VolumeMounts: []k8score.VolumeMount{},
			},
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				assert.Len(t, c.VolumeMounts, 1)
				assert.Equal(t, mountPath, c.VolumeMounts[0].MountPath)
			},
		},
		{
			name: "Success - add to existing volume mounts",
			ctx: &ServingContext{
				ModelStorage: &ms,
			},
			container: &k8score.Container{
				VolumeMounts: []k8score.VolumeMount{
					{
						Name:      "existing",
						MountPath: "/existing",
					},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				assert.Len(t, c.VolumeMounts, 2)
				assert.Equal(t, mountPath, c.VolumeMounts[1].MountPath)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := addModelStorage(tt.ctx, tt.container)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					tt.validate(t, tt.container)
				}
			}
		})
	}
}

func envSliceToMap(envs []k8score.EnvVar) map[string]string {
	m := make(map[string]string, len(envs))
	for _, e := range envs {
		m[e.Name] = e.Value
	}
	return m
}

// TestAddRuntimeEnv 测试 addRuntimeEnv 函数
func TestAddRuntimeEnv(t *testing.T) {
	taskID := types.NewUUID()

	tests := []struct {
		name      string
		ctx       *ServingContext
		container *k8score.Container
		role      string
		expectErr bool
		validate  func(t *testing.T, c *k8score.Container)
	}{
		{
			name: "Error - nil container",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{},
			},
			container: nil,
			role:      "",
			expectErr: true,
		},
		{
			name: "Error - nil context",
			ctx:  nil,
			container: &k8score.Container{
				Env: []k8score.EnvVar{},
			},
			role:      "",
			expectErr: true,
		},
		{
			name: "Success - basic env vars",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								AcceleratorCount: 0,
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						VllmParams: nil,
					},
				},
				RuntimeSpec: nil,
			},
			container: &k8score.Container{
				Env: []k8score.EnvVar{},
			},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				assert.Len(t, c.Env, 1)
				assert.Equal(t, RuntimeEnvNameInferBackend, c.Env[0].Name)
				assert.Equal(t, "vllm", c.Env[0].Value)
			},
		},
		{
			name: "Success - with GPU and accelerator",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								AcceleratorCount: 2,
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						VllmParams: nil,
					},
				},
				RuntimeSpec: nil,
				ResourceMetaMap: &types.AcceleratorResourceMap{
					"test-model": &types.AcceleratorResourceMeta{
						AcceleratorVendor: types.AccelVendorNvidia,
					},
				},
			},
			container: &k8score.Container{
				Env: []k8score.EnvVar{},
			},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := make(map[string]string)
				for _, env := range c.Env {
					envMap[env.Name] = env.Value
				}
				assert.Equal(t, "vllm", envMap[RuntimeEnvNameInferBackend])
				assert.Equal(t, "2", envMap[RuntimeEnvNameInferNunProcs])
				assert.Equal(t, types.AccelVendorNvidia, envMap[RuntimeEnvNameInferAccellerator])
			},
		},
		{
			name: "Success - with vLLM params",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								AcceleratorCount: 0,
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						VllmParams: map[string]any{
							"tensor_parallel_size": 2,
						},
					},
				},
				RuntimeSpec: nil,
			},
			container: &k8score.Container{
				Env: []k8score.EnvVar{},
			},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := make(map[string]string)
				for _, env := range c.Env {
					envMap[env.Name] = env.Value
				}
				assert.Equal(t, "vllm", envMap[RuntimeEnvNameInferBackend])
				assert.NotEmpty(t, envMap[RuntimeEnvNameInferParams])
				// 验证 base64 编码
				decoded, err := base64.RawStdEncoding.DecodeString(envMap[RuntimeEnvNameInferParams])
				assert.NoError(t, err)
				var wrapped map[string]any
				err = json.Unmarshal(decoded, &wrapped)
				assert.NoError(t, err)
				params, ok := wrapped["params"].(map[string]any)
				assert.True(t, ok)
				assert.Equal(t, float64(2), params["tensor_parallel_size"])
			},
		},
		{
			name: "Success - with conda config",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								AcceleratorCount: 0,
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						VllmParams: nil,
					},
				},
				RuntimeSpec: &runtimemanager.RuntimeSpec{
					CondaHome:    "/opt/conda",
					CondaEnvname: "myenv",
				},
			},
			container: &k8score.Container{
				Env: []k8score.EnvVar{},
			},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := make(map[string]string)
				for _, env := range c.Env {
					envMap[env.Name] = env.Value
				}
				assert.Equal(t, "vllm", envMap[RuntimeEnvNameInferBackend])
				assert.Equal(t, "/opt/conda", envMap[RuntimeEnvNameCondaHome])
				assert.Equal(t, "myenv", envMap[RuntimeEnvNameCondaEnvName])
			},
		},
		{
			name: "Success - with role prefill",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Roleset: &api.PDInstanceResourceDemand{
							Prefill: &api.InstanceResourceDemand{
								ResourcePerNode: &commonapi.ComputingResourceSpec{
									AcceleratorCount: 4,
								},
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						VllmParams: nil,
					},
				},
				RuntimeSpec: nil,
			},
			container: &k8score.Container{
				Env: []k8score.EnvVar{},
			},
			role:      "prefill",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := make(map[string]string)
				for _, env := range c.Env {
					envMap[env.Name] = env.Value
				}
				assert.Equal(t, "vllm", envMap[RuntimeEnvNameInferBackend])
				assert.Equal(t, "4", envMap[RuntimeEnvNameInferNunProcs])
			},
		},
		{
			name: "Success - APP injects AIPILOT_* public URL envs",
			ctx: &ServingContext{
				CommonCfg: &config.CommonConfig{
					Dataplane: config.DataplaneConfig{Endpoint: "https://dev.example.com/"},
				},
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeAppAgent),
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{AcceleratorCount: 0},
						},
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName:   api.RuntimeNameAppDefault,
						CustomBackend: &api.CustomBackendConfig{RuntimeImage: "img"},
						VllmParams:    nil,
					},
				},
				RuntimeSpec: nil,
			},
			container: &k8score.Container{Env: []k8score.EnvVar{}},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := envSliceToMap(c.Env)
				wantPrefix := AppGatewayHTTPPathPrefix(int32(api.ServingTaskTypeAppAgent), taskID.String())
				assert.Equal(t, wantPrefix, envMap[EnvAIPilotAppHTTPPathPrefix])
				assert.Equal(t, "https://dev.example.com", envMap[EnvAIPilotGatewayEndpoint])
				assert.Equal(t, "https://dev.example.com"+wantPrefix, envMap[EnvAIPilotAppPublicBaseURL])
				assert.Equal(t, "custom", envMap[RuntimeEnvNameInferBackend])
				assert.NotContains(t, envMap, "DL_USER_CMD")
			},
		},
		{
			name: "Success - APP path prefix only when gateway endpoint missing",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{AcceleratorCount: 0},
						},
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName:   api.RuntimeNameAppDefault,
						CustomBackend: &api.CustomBackendConfig{RuntimeImage: "img"},
					},
				},
			},
			container: &k8score.Container{Env: []k8score.EnvVar{}},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := envSliceToMap(c.Env)
				wantPrefix := AppGatewayHTTPPathPrefix(int32(api.ServingTaskTypeAppGeneral), taskID.String())
				assert.Equal(t, wantPrefix, envMap[EnvAIPilotAppHTTPPathPrefix])
				assert.NotContains(t, envMap, EnvAIPilotGatewayEndpoint)
				assert.NotContains(t, envMap, EnvAIPilotAppPublicBaseURL)
			},
		},

		{
			name: "Success - non-APP custom backend launcher keeps DL_USER_CMD",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeInference),
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{AcceleratorCount: 0},
						},
					},
					ServingConfig: &api.ServingConfig{
						RuntimeName: api.RuntimeNameCustom,
						CustomBackend: &api.CustomBackendConfig{
							RuntimeImage: "img",
							UserCommand:  "python -m app",
						},
					},
				},
				RuntimeSpec: &runtimemanager.RuntimeSpec{Launcher: "/opt/uci/ai-platform/launcher/dlserv.sh"},
			},
			container: &k8score.Container{Env: []k8score.EnvVar{}},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := envSliceToMap(c.Env)
				assert.Equal(t, "python -m app", envMap["DL_USER_CMD"])
				assert.Equal(t, "custom", envMap[RuntimeEnvNameInferBackend])
			},
		},
		{
			name: "Success - with user env vars",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								AcceleratorCount: 0,
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						VllmParams: nil,
						UserEnvs: map[string]string{
							"CUSTOM_VAR1": "value1",
							"CUSTOM_VAR2": "value2",
						},
					},
				},
				RuntimeSpec: nil,
			},
			container: &k8score.Container{
				Env: []k8score.EnvVar{},
			},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				envMap := make(map[string]string)
				for _, env := range c.Env {
					envMap[env.Name] = env.Value
				}
				// 验证用户环境变量在最前面
				assert.Equal(t, "value1", envMap["CUSTOM_VAR1"])
				assert.Equal(t, "value2", envMap["CUSTOM_VAR2"])
				// 验证系统环境变量也在
				assert.Equal(t, "vllm", envMap[RuntimeEnvNameInferBackend])
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := addRuntimeEnv(tt.ctx, tt.container, tt.role)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					tt.validate(t, tt.container)
				}
			}
		})
	}
}

// TestAddRuntimeResources 测试 addRuntimeResources 函数
func TestAddRuntimeResources(t *testing.T) {
	taskID := types.NewUUID()

	tests := []struct {
		name      string
		ctx       *ServingContext
		container *k8score.Container
		role      string
		expectErr bool
		validate  func(t *testing.T, c *k8score.Container)
	}{
		{
			name: "Error - nil container",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{},
			},
			container: nil,
			role:      "",
			expectErr: true,
		},
		{
			name: "Error - nil context",
			ctx:  nil,
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{},
			},
			role:      "",
			expectErr: true,
		},
		{
			name: "Error - nil ComputingResourceSpec",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					Resources: &api.ServingResourceDemand{},
				},
			},
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{},
			},
			role:      "",
			expectErr: true,
		},
		{
			name: "Success - basic resources without GPU",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								CpuCores:         4,
								HostMemMiB:       8192,
								AcceleratorCount: 0,
							},
						},
					},
				},
			},
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{},
			},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				assert.Equal(t, resource.MustParse("4000m"), c.Resources.Requests[k8score.ResourceCPU])
				assert.Equal(t, resource.MustParse("4000m"), c.Resources.Limits[k8score.ResourceCPU])
				assert.Equal(t, resource.MustParse("8Gi"), c.Resources.Requests[k8score.ResourceMemory])
				assert.Equal(t, resource.MustParse("8Gi"), c.Resources.Limits[k8score.ResourceMemory])
			},
		},
		{
			name: "Success - with GPU",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								CpuCores:         8,
								HostMemMiB:       16384,
								AcceleratorCount: 2,
							},
						},
					},
				},
				ResourceMetaMap: &types.AcceleratorResourceMap{
					"test-model": &types.AcceleratorResourceMeta{
						AcceleratorVendor:       types.AccelVendorNvidia,
						AcceleratorResourceName: types.AccelResourceNameNvidia,
					},
				},
			},
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{
					Requests: k8score.ResourceList{},
					Limits:   k8score.ResourceList{},
				},
			},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				// 检查 CPU 和内存
				assert.Equal(t, resource.MustParse("8000m"), c.Resources.Requests[k8score.ResourceCPU])
				assert.Equal(t, resource.MustParse("16Gi"), c.Resources.Requests[k8score.ResourceMemory])

				// 检查 GPU
				gpuRequests := c.Resources.Requests[k8score.ResourceName(types.AccelResourceNameNvidia)]
				gpuLimits := c.Resources.Limits[k8score.ResourceName(types.AccelResourceNameNvidia)]
				assert.Equal(t, resource.MustParse("2"), gpuRequests)
				assert.Equal(t, resource.MustParse("2"), gpuLimits)
			},
		},
		{
			name: "Error - GPU without ResourceMeta",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								CpuCores:         8,
								HostMemMiB:       16384,
								AcceleratorCount: 2,
							},
						},
					},
				},
				ResourceMetaMap: nil,
			},
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{
					Requests: k8score.ResourceList{},
					Limits:   k8score.ResourceList{},
				},
			},
			role:      "",
			expectErr: true,
		},
		{
			name: "Success - with role decode",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
					},
					Resources: &api.ServingResourceDemand{
						Roleset: &api.PDInstanceResourceDemand{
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
				ResourceMetaMap: &types.AcceleratorResourceMap{
					"test-model": &types.AcceleratorResourceMeta{
						AcceleratorVendor:       types.AccelVendorNvidia,
						AcceleratorResourceName: types.AccelResourceNameNvidia,
					},
				},
			},
			container: &k8score.Container{
				Resources: k8score.ResourceRequirements{
					Requests: k8score.ResourceList{},
					Limits:   k8score.ResourceList{},
				},
			},
			role:      "decode",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				assert.Equal(t, resource.MustParse("2000m"), c.Resources.Requests[k8score.ResourceCPU])
				assert.Equal(t, resource.MustParse("4Gi"), c.Resources.Requests[k8score.ResourceMemory])
				gpuRequests := c.Resources.Requests[k8score.ResourceName(types.AccelResourceNameNvidia)]
				assert.Equal(t, resource.MustParse("1"), gpuRequests)
			},
		},
		{
			name: "Success - APP sets default ephemeral-storage",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								CpuCores:         2,
								HostMemMiB:       4096,
								AcceleratorCount: 0,
							},
						},
					},
				},
			},
			container: &k8score.Container{Resources: k8score.ResourceRequirements{}},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				eph := resource.MustParse("1Gi")
				assert.Equal(t, eph, c.Resources.Requests[k8score.ResourceEphemeralStorage])
				assert.Equal(t, eph, c.Resources.Limits[k8score.ResourceEphemeralStorage])
			},
		},
		{
			name: "Success - APP ephemeral-storage from ephemeral_storage_limit_gib",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								CpuCores:         2,
								HostMemMiB:       4096,
								AcceleratorCount: 0,
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{EphemeralStorageLimitGiB: 5},
					},
				},
			},
			container: &k8score.Container{Resources: k8score.ResourceRequirements{}},
			role:      "",
			expectErr: false,
			validate: func(t *testing.T, c *k8score.Container) {
				ep := resource.MustParse("5Gi")
				assert.Equal(t, ep, c.Resources.Requests[k8score.ResourceEphemeralStorage])
				assert.Equal(t, ep, c.Resources.Limits[k8score.ResourceEphemeralStorage])
			},
		},
		{
			name: "Error - APP ephemeral_storage_limit_gib out of range",
			ctx: &ServingContext{
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: taskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
					},
					Resources: &api.ServingResourceDemand{
						Resource: &api.InstanceResourceDemand{
							ResourcePerNode: &commonapi.ComputingResourceSpec{
								CpuCores:         2,
								HostMemMiB:       4096,
								AcceleratorCount: 0,
							},
						},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{EphemeralStorageLimitGiB: 11},
					},
				},
			},
			container: &k8score.Container{Resources: k8score.ResourceRequirements{}},
			role:      "",
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := addRuntimeResources(tt.ctx, tt.container, tt.role)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					tt.validate(t, tt.container)
				}
			}
		})
	}
}

// TestAddSharedMemoryVolume 测试 addSharedMemoryVolume 函数
func TestAddSharedMemoryVolume(t *testing.T) {
	tests := []struct {
		name             string
		sharedMemorySize int64
		pdSpec           *k8score.PodSpec
		expectErr        bool
		validate         func(t *testing.T, pdSpec *k8score.PodSpec)
	}{
		{
			name:             "Error - nil pod spec",
			sharedMemorySize: 1024 * 1024 * 1024, // 1GB
			pdSpec:           nil,
			expectErr:        true,
		},
		{
			name:             "Error - empty containers",
			sharedMemorySize: 1024 * 1024 * 1024,
			pdSpec: &k8score.PodSpec{
				Containers: []k8score.Container{},
				Volumes:    []k8score.Volume{},
			},
			expectErr: true,
		},
		{
			name:             "Error - empty volumes",
			sharedMemorySize: 1024 * 1024 * 1024,
			pdSpec: &k8score.PodSpec{
				Containers: []k8score.Container{
					{Name: "test-container"},
				},
				Volumes: []k8score.Volume{},
			},
			expectErr: true,
		},
		{
			name:             "Success - with size limit",
			sharedMemorySize: 1024 * 1024 * 1024, // 1GB
			pdSpec: &k8score.PodSpec{
				Containers: []k8score.Container{
					{
						Name:         "test-container",
						VolumeMounts: []k8score.VolumeMount{},
					},
				},
				Volumes: []k8score.Volume{
					{Name: "existing-volume"},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, pdSpec *k8score.PodSpec) {
				// 验证添加了共享内存 volume
				var shmVolume *k8score.Volume
				for i := range pdSpec.Volumes {
					if pdSpec.Volumes[i].Name == types.SharedMemoryVolumeName {
						shmVolume = &pdSpec.Volumes[i]
						break
					}
				}
				assert.NotNil(t, shmVolume, "shared memory volume should be added")
				assert.NotNil(t, shmVolume.EmptyDir)
				assert.Equal(t, k8score.StorageMediumMemory, shmVolume.EmptyDir.Medium)
				assert.NotNil(t, shmVolume.EmptyDir.SizeLimit)
				expectedSize := resource.MustParse("1Gi")
				assert.Equal(t, expectedSize.Value(), shmVolume.EmptyDir.SizeLimit.Value(), "size limit should be 1Gi")

				// 验证添加了共享内存 volume mount
				var shmMount *k8score.VolumeMount
				for i := range pdSpec.Containers[0].VolumeMounts {
					if pdSpec.Containers[0].VolumeMounts[i].Name == types.SharedMemoryVolumeName {
						shmMount = &pdSpec.Containers[0].VolumeMounts[i]
						break
					}
				}
				assert.NotNil(t, shmMount, "shared memory volume mount should be added")
				assert.Equal(t, types.SharedMemoryMountPath, shmMount.MountPath)
			},
		},
		{
			name:             "Success - without size limit (0)",
			sharedMemorySize: 0,
			pdSpec: &k8score.PodSpec{
				Containers: []k8score.Container{
					{
						Name:         "test-container",
						VolumeMounts: []k8score.VolumeMount{},
					},
				},
				Volumes: []k8score.Volume{
					{Name: "existing-volume"},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, pdSpec *k8score.PodSpec) {
				// 验证添加了共享内存 volume
				var shmVolume *k8score.Volume
				for i := range pdSpec.Volumes {
					if pdSpec.Volumes[i].Name == types.SharedMemoryVolumeName {
						shmVolume = &pdSpec.Volumes[i]
						break
					}
				}
				assert.NotNil(t, shmVolume, "shared memory volume should be added")
				assert.NotNil(t, shmVolume.EmptyDir)
				assert.Equal(t, k8score.StorageMediumMemory, shmVolume.EmptyDir.Medium)
				// 当 size 为 0 时，SizeLimit 应该为 nil
				assert.Nil(t, shmVolume.EmptyDir.SizeLimit)
			},
		},
		{
			name:             "Success - with existing volume mounts",
			sharedMemorySize: 512 * 1024 * 1024, // 512MB
			pdSpec: &k8score.PodSpec{
				Containers: []k8score.Container{
					{
						Name: "test-container",
						VolumeMounts: []k8score.VolumeMount{
							{
								Name:      "existing-mount",
								MountPath: "/existing",
							},
						},
					},
				},
				Volumes: []k8score.Volume{
					{Name: "existing-volume"},
				},
			},
			expectErr: false,
			validate: func(t *testing.T, pdSpec *k8score.PodSpec) {
				// 验证原有的 volume mount 还在
				assert.Len(t, pdSpec.Containers[0].VolumeMounts, 2)
				// 验证共享内存 volume mount 被添加
				var shmMount *k8score.VolumeMount
				for i := range pdSpec.Containers[0].VolumeMounts {
					if pdSpec.Containers[0].VolumeMounts[i].Name == types.SharedMemoryVolumeName {
						shmMount = &pdSpec.Containers[0].VolumeMounts[i]
						break
					}
				}
				assert.NotNil(t, shmMount, "shared memory volume mount should be added")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := addSharedMemoryVolume(tt.sharedMemorySize, tt.pdSpec)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					tt.validate(t, tt.pdSpec)
				}
			}
		})
	}
}

// TestPrintObjectJSON 测试 printObjectJSON 函数
func TestPrintObjectJSON(t *testing.T) {
	tests := []struct {
		name        string
		obj         interface{}
		objectType  string
		expectError bool
	}{
		{
			name: "Success - simple object",
			obj: map[string]any{
				"key": "value",
				"num": 123,
			},
			objectType:  "TestObject",
			expectError: false,
		},
		{
			name: "Success - complex object",
			obj: map[string]any{
				"nested": map[string]any{
					"inner": "value",
				},
				"array": []int{1, 2, 3},
			},
			objectType:  "ComplexObject",
			expectError: false,
		},
		{
			name:        "Success - nil object",
			obj:         nil,
			objectType:  "NilObject",
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := printObjectJSON(tt.obj, tt.objectType)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				// printObjectJSON 主要用于调试，即使出错也返回 nil
				// 这里只验证函数不会 panic
				assert.NoError(t, err)
			}
		})
	}
}

type buildHTTPRoutePathByTaskFamilyCase struct {
	name                  string
	ctx                   *ServingContext
	expectedHTTPRouteName string
	expectedMatchPath     string
	expectedRewritePath   string
	expectedBackendName   string
	expectedRuntimeType   string
	expectedAppExtProc    string // "true" | "false" for APP; empty when not APP
	expectAppURLRewrite   bool   // APP: true when gateway_strip_prefix (default) strips prefix via URLRewrite
}

func assertHTTPRouteRulePathByTaskFamily(
	t *testing.T,
	tt *buildHTTPRoutePathByTaskFamilyCase,
	route *gatewayv1.HTTPRoute,
) {
	t.Helper()
	require.Len(t, route.Spec.Rules, 1)
	rule := route.Spec.Rules[0]
	require.Len(t, rule.Matches, 1)
	require.NotNil(t, rule.Matches[0].Path)
	assert.Equal(t, tt.expectedMatchPath, *rule.Matches[0].Path.Value)

	isApp := tt.ctx.Task != nil && api.ServingTaskType(tt.ctx.Task.TaskType).IsApp()
	if !isApp {
		require.Len(t, rule.Filters, 1)
		require.NotNil(t, rule.Filters[0].URLRewrite)
		require.NotNil(t, rule.Filters[0].URLRewrite.Path)
		require.NotNil(t, rule.Filters[0].URLRewrite.Path.ReplacePrefixMatch)
		assert.Equal(t, tt.expectedRewritePath, *rule.Filters[0].URLRewrite.Path.ReplacePrefixMatch)
		require.Len(t, rule.BackendRefs, 1)
		assert.Equal(t, gatewayv1.ObjectName(tt.expectedBackendName), rule.BackendRefs[0].Name)
		return
	}

	if tt.expectedAppExtProc != "" {
		assert.Equal(t, tt.expectedAppExtProc, route.Labels[types.AppGatewayExtProcLabel])
	}
	taskID := tt.ctx.Task.ID.String()

	var foundRewrite bool
	var metaTaskID, metaStrip string
	for _, f := range rule.Filters {
		switch f.Type {
		case gatewayv1.HTTPRouteFilterURLRewrite:
			foundRewrite = true
			require.NotNil(t, f.URLRewrite.Path)
			require.NotNil(t, f.URLRewrite.Path.ReplacePrefixMatch)
			assert.Equal(t, tt.expectedRewritePath, *f.URLRewrite.Path.ReplacePrefixMatch)
		case gatewayv1.HTTPRouteFilterRequestHeaderModifier:
			if f.RequestHeaderModifier == nil {
				continue
			}
			for _, h := range f.RequestHeaderModifier.Set {
				switch string(h.Name) {
				case dataplane.AppTaskIDHeader:
					metaTaskID = h.Value
				case dataplane.GatewayStripPrefixHeader:
					metaStrip = h.Value
				}
			}
		}
	}
	if tt.expectAppURLRewrite {
		require.True(t, foundRewrite, "expected URL rewrite filter")
		require.Equal(t, taskID, metaTaskID)
		require.Equal(t, "true", metaStrip)
	} else {
		require.False(t, foundRewrite, "unexpected URL rewrite")
		require.Equal(t, taskID, metaTaskID)
		require.Equal(t, "false", metaStrip)
	}
	require.Len(t, rule.BackendRefs, 1)
	assert.Equal(t, gatewayv1.ObjectName(tt.expectedBackendName), rule.BackendRefs[0].Name)
}

func TestBuildHTTPRoute_PathByTaskFamily(t *testing.T) {
	inferTaskID := types.MustParseUUID("11111111-1111-1111-1111-111111111111")
	appTaskID := types.MustParseUUID("22222222-2222-2222-2222-222222222222")

	tests := []buildHTTPRoutePathByTaskFamilyCase{
		{
			name: "Inference route uses serving prefix and served name",
			ctx: &ServingContext{
				Namespace: "ns-infer",
				CommonCfg: &config.CommonConfig{
					Dataplane: config.DataplaneConfig{
						InferURLPrefix: "/serving",
					},
				},
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: inferTaskID},
						TaskType:  int32(api.ServingTaskTypeInference),
						ModelInfo: &api.ModelInfo{
							ServedName: "qwen-32b",
						},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{
							Protocol:    "custom",
							ServicePort: 8080,
							InferPath:   "/v1/chat/completions",
						},
					},
				},
			},
			expectedHTTPRouteName: "qwen-32b",
			expectedMatchPath:     "/serving/qwen-32b/v1/chat/completions",
			expectedRewritePath:   "/v1/chat/completions",
			expectedBackendName:   "qwen-32b",
			expectedRuntimeType:   types.RuntimeTypeInfer,
			expectedAppExtProc:    "",
			expectAppURLRewrite:   false,
		},
		{
			name: "App route platform sets app-ext-proc true",
			ctx: &ServingContext{
				Namespace: "ns-app",
				CommonCfg: &config.CommonConfig{
					Dataplane: config.DataplaneConfig{
						InferURLPrefix: "/custom-serving",
					},
				},
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: appTaskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
						ModelInfo: &api.ModelInfo{
							ServedName: "app-22222222",
						},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{
							Protocol:    "custom",
							ServicePort: 8080,
							InferPath:   "/ui",
							AuthMode:    "platform",
						},
					},
				},
			},
			expectedHTTPRouteName: "app-22222222",
			expectedMatchPath:     "/apps/22222222-2222-2222-2222-222222222222/ui",
			expectedRewritePath:   "/ui",
			expectedBackendName:   "app-22222222",
			expectedRuntimeType:   types.RuntimeTypeApplication,
			expectedAppExtProc:    "true",
			expectAppURLRewrite:   true,
		},
		{
			name: "App route uses apps prefix and task id",
			ctx: &ServingContext{
				Namespace: "ns-app",
				CommonCfg: &config.CommonConfig{
					Dataplane: config.DataplaneConfig{
						InferURLPrefix: "/custom-serving",
					},
				},
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: appTaskID},
						TaskType:  int32(api.ServingTaskTypeAppGeneral),
						ModelInfo: &api.ModelInfo{
							ServedName: "app-22222222",
						},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{
							Protocol:    "custom",
							ServicePort: 8080,
							InferPath:   "/ui",
							AuthMode:    "passthrough",
						},
					},
				},
			},
			expectedHTTPRouteName: "app-22222222",
			expectedMatchPath:     "/apps/22222222-2222-2222-2222-222222222222/ui",
			expectedRewritePath:   "/ui",
			expectedBackendName:   "app-22222222",
			expectedRuntimeType:   types.RuntimeTypeApplication,
			expectedAppExtProc:    "false",
			expectAppURLRewrite:   true,
		},
		{
			name: "Internal labelstudio app uses /apps/labelstudio/<task_id>",
			ctx: &ServingContext{
				Namespace: "ns-app",
				CommonCfg: &config.CommonConfig{
					Dataplane: config.DataplaneConfig{InferURLPrefix: "/serving"},
				},
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: appTaskID},
						TaskType:  int32(api.ServingTaskTypeAppInternalDataLabel),
						ModelInfo: &api.ModelInfo{ServedName: "app-22222222"},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{
							Protocol: "custom", ServicePort: 8080, InferPath: "/ui",
						},
					},
				},
			},
			expectedHTTPRouteName: "app-22222222",
			expectedMatchPath:     "/apps/labelstudio/22222222-2222-2222-2222-222222222222/ui",
			expectedRewritePath:   "/ui",
			expectedBackendName:   "app-22222222",
			expectedRuntimeType:   types.RuntimeTypeApplication,
			expectedAppExtProc:    "false",
			expectAppURLRewrite:   true,
		},
		{
			name: "Internal jupyter app uses /apps/jupyter/<task_id>",
			ctx: &ServingContext{
				Namespace: "ns-app",
				CommonCfg: &config.CommonConfig{
					Dataplane: config.DataplaneConfig{InferURLPrefix: "/serving"},
				},
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: appTaskID},
						TaskType:  int32(api.ServingTaskTypeAppInternalJupyter),
						ModelInfo: &api.ModelInfo{ServedName: "app-22222222"},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{
							Protocol: "custom", ServicePort: 8080, InferPath: "/",
							GatewayStripPrefix: func() *bool { v := false; return &v }(),
						},
					},
				},
			},
			expectedHTTPRouteName: "app-22222222",
			expectedMatchPath:     "/apps/jupyter/22222222-2222-2222-2222-222222222222/",
			expectedRewritePath:   "/",
			expectedBackendName:   "app-22222222",
			expectedRuntimeType:   types.RuntimeTypeApplication,
			expectedAppExtProc:    "false",
			expectAppURLRewrite:   false,
		},
		{
			name: "Agent app uses /apps/agent/<task_id>",
			ctx: &ServingContext{
				Namespace: "ns-app",
				CommonCfg: &config.CommonConfig{
					Dataplane: config.DataplaneConfig{InferURLPrefix: "/serving"},
				},
				Task: &api.ServingTaskPO{
					ServingTaskInfo: api.ServingTaskInfo{
						BaseModel: types.BaseModel{ID: appTaskID},
						TaskType:  int32(api.ServingTaskTypeAppAgent),
						ModelInfo: &api.ModelInfo{ServedName: "app-22222222"},
					},
					ServingConfig: &api.ServingConfig{
						CustomBackend: &api.CustomBackendConfig{
							Protocol: "custom", ServicePort: 8080, InferPath: "/v1",
						},
					},
				},
			},
			expectedHTTPRouteName: "app-22222222",
			expectedMatchPath:     "/apps/agent/22222222-2222-2222-2222-222222222222/v1",
			expectedRewritePath:   "/v1",
			expectedBackendName:   "app-22222222",
			expectedRuntimeType:   types.RuntimeTypeApplication,
			expectedAppExtProc:    "false",
			expectAppURLRewrite:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objs, err := BuildHTTPRoute(tt.ctx)
			assert.NoError(t, err)
			require.Len(t, objs, 1)

			route, ok := objs[0].(*gatewayv1.HTTPRoute)
			require.True(t, ok)
			assert.Equal(t, tt.expectedHTTPRouteName, route.Name)
			assert.Equal(t, tt.expectedRuntimeType, route.Labels[types.PrometheusRuntimeLabel])
			if tt.expectedAppExtProc == "" {
				_, has := route.Labels[types.AppGatewayExtProcLabel]
				assert.False(t, has, "inference HTTPRoute must not set app-ext-proc")
			}
			assertHTTPRouteRulePathByTaskFamily(t, &tt, route)
		})
	}
}

func TestBuildHTTPRoute_AppDedicatedHostname(t *testing.T) {
	appTaskID := types.MustParseUUID("22222222-2222-2222-2222-222222222222")
	dp := "https://gw.platform.example"
	customHost := dataplane.AppDedicatedHostnameFQDN(appTaskID, dp)
	ctx := &ServingContext{
		Namespace: "ns-app",
		CommonCfg: &config.CommonConfig{
			Dataplane: config.DataplaneConfig{
				Endpoint: dp,
			},
		},
		Task: &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: appTaskID},
				TaskType:  int32(api.ServingTaskTypeAppGeneral),
				ModelInfo: &api.ModelInfo{
					ServedName: "app-22222222",
				},
			},
			ServingConfig: &api.ServingConfig{
				CustomBackend: &api.CustomBackendConfig{
					Protocol:    "custom",
					ServicePort: 8080,
					InferPath:   "/ui",
					AppHostname: customHost,
				},
			},
		},
	}

	objs, err := BuildHTTPRoute(ctx)
	require.NoError(t, err)
	require.Len(t, objs, 2)

	main, ok := objs[0].(*gatewayv1.HTTPRoute)
	require.True(t, ok)
	assert.Equal(t, "app-22222222", main.Name)
	assert.Equal(t, "false", main.Labels[types.AppGatewayExtProcLabel])
	require.Len(t, main.Spec.Hostnames, 1)
	assert.Equal(t, gatewayv1.Hostname("gw.platform.example"), main.Spec.Hostnames[0])
	require.Len(t, main.Spec.Rules, 1)
	require.Len(t, main.Spec.Rules[0].Filters, 2)
	var mainTaskID, mainStrip string
	for _, f := range main.Spec.Rules[0].Filters {
		if f.Type != gatewayv1.HTTPRouteFilterRequestHeaderModifier || f.RequestHeaderModifier == nil {
			continue
		}
		for _, h := range f.RequestHeaderModifier.Set {
			switch string(h.Name) {
			case dataplane.AppTaskIDHeader:
				mainTaskID = h.Value
			case dataplane.GatewayStripPrefixHeader:
				mainStrip = h.Value
			}
		}
	}
	assert.Equal(t, appTaskID.String(), mainTaskID)
	assert.Equal(t, "true", mainStrip)
	var hasMainRewrite bool
	for _, f := range main.Spec.Rules[0].Filters {
		if f.Type == gatewayv1.HTTPRouteFilterURLRewrite {
			hasMainRewrite = true
			break
		}
	}
	require.True(t, hasMainRewrite)

	custom, ok := objs[1].(*gatewayv1.HTTPRoute)
	require.True(t, ok)
	assert.Equal(t, "app-22222222-custom-host", custom.Name)
	assert.Equal(t, "false", custom.Labels[types.AppGatewayExtProcLabel])
	require.Len(t, custom.Spec.Hostnames, 1)
	assert.Equal(t, gatewayv1.Hostname(customHost), custom.Spec.Hostnames[0])
	require.Len(t, custom.Spec.Rules, 1)
	require.Len(t, custom.Spec.Rules[0].Filters, 1)
	require.Equal(t, gatewayv1.HTTPRouteFilterRequestHeaderModifier, custom.Spec.Rules[0].Filters[0].Type)
	require.Len(t, custom.Spec.Rules[0].Filters[0].RequestHeaderModifier.Set, 2)
	var cTaskID, cStrip string
	for _, h := range custom.Spec.Rules[0].Filters[0].RequestHeaderModifier.Set {
		switch string(h.Name) {
		case dataplane.AppTaskIDHeader:
			cTaskID = h.Value
		case dataplane.GatewayStripPrefixHeader:
			cStrip = h.Value
		}
	}
	assert.Equal(t, appTaskID.String(), cTaskID)
	assert.Equal(t, "false", cStrip)
	if assert.NotNil(t, custom.Spec.Rules[0].Matches[0].Path) {
		assert.Equal(t, "/ui", *custom.Spec.Rules[0].Matches[0].Path.Value)
	}
}

func TestReplaceGatewayPathPlaceholder(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		identifier string
		expected   string
	}{
		{
			name:       "Replaces legacy model placeholder",
			path:       "/serving/{model-id}/predict",
			identifier: "qwen-32b",
			expected:   "/serving/qwen-32b/predict",
		},
		{
			name:       "Replaces app placeholder",
			path:       "/apps/{app-id}/ui",
			identifier: "task-uuid",
			expected:   "/apps/task-uuid/ui",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, ReplaceGatewayPathPlaceholder(tt.path, tt.identifier))
		})
	}
}

// BenchmarkWorkloadName 基准测试 workloadName 函数
func BenchmarkWorkloadName(b *testing.B) {
	taskID := types.NewUUID()
	ctx := &ServingContext{
		Task: &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel: types.BaseModel{ID: taskID},
			},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = workloadName(ctx)
	}
}

// BenchmarkServedModelName 基准测试 servedModelName 函数
func BenchmarkServedModelName(b *testing.B) {
	task := &api.ServingTaskPO{
		ServingTaskInfo: api.ServingTaskInfo{
			ModelInfo: &api.ModelInfo{
				ServedName: "test-model",
			},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = servedModelName(task)
	}
}

func TestBuildAppStorageVolumesAndMounts(t *testing.T) {
	org := types.NewUUID()
	proj := types.NewUUID()
	taskID := types.NewUUID()
	dsID := types.NewUUID()
	verID := types.NewUUID()

	ctx := &ServingContext{
		CommonCfg: &config.CommonConfig{
			SharefsMethod: "hostpath",
			SharefsRoot:   "sharefs",
		},
		Task: &api.ServingTaskPO{
			ServingTaskInfo: api.ServingTaskInfo{
				BaseModel:      types.BaseModel{ID: taskID},
				OrganizationID: org,
				ProjectID:      proj,
				CreatorID:      42,
			},
			ServingConfig: &api.ServingConfig{
				DatasetRefs: []api.DatasetVersionRef{{ID: dsID, Revision: verID}},
				CustomBackend: &api.CustomBackendConfig{
					ShareDevMounts: []api.ShareDevMount{{
						Scope:     "user",
						SubPath:   "apps/" + taskID.String(),
						MountPath: "/workspace/app",
					}},
				},
			},
		},
	}

	vols, mounts, err := buildAppStorageVolumesAndMounts(ctx)
	require.NoError(t, err)
	require.Len(t, vols, 2)
	require.Len(t, mounts, 2)
	assert.Equal(t, "app-share-0", vols[0].Name)
	assert.False(t, mounts[0].ReadOnly)
	assert.Equal(t, "/workspace/app", mounts[0].MountPath)
	assert.Equal(t, "app-dataset-0", vols[1].Name)
	assert.True(t, mounts[1].ReadOnly)
	assert.Equal(t, "/workspace/datasets/"+verID.String(), mounts[1].MountPath)
}

func TestApplyCustomBackendSecurityContext(t *testing.T) {
	gid := int64(1000)

	t.Run("noop without flags", func(t *testing.T) {
		pod := &k8score.PodSpec{Containers: []k8score.Container{{Name: "agent"}}}
		applyCustomBackendSecurityContext(&ServingContext{
			Task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{
					CustomBackend: &api.CustomBackendConfig{},
				},
			},
		}, pod)
		assert.Nil(t, pod.Containers[0].SecurityContext)
	})

	t.Run("non-root with CommonCfg sets runAsGroup and fsGroup only", func(t *testing.T) {
		pod := &k8score.PodSpec{Containers: []k8score.Container{{Name: "agent"}}}
		applyCustomBackendSecurityContext(&ServingContext{
			CommonCfg: &config.CommonConfig{SharefsGroup: gid},
			Task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{
					CustomBackend: &api.CustomBackendConfig{},
				},
			},
		}, pod)
		sc := pod.Containers[0].SecurityContext
		require.NotNil(t, sc)
		assert.Nil(t, sc.RunAsUser)
		assert.EqualValues(t, gid, *sc.RunAsGroup)
		require.NotNil(t, pod.SecurityContext)
		assert.EqualValues(t, gid, *pod.SecurityContext.FSGroup)
	})

	t.Run("no CustomBackend still sets groups when CommonCfg present", func(t *testing.T) {
		pod := &k8score.PodSpec{Containers: []k8score.Container{{Name: "agent"}}}
		applyCustomBackendSecurityContext(&ServingContext{
			CommonCfg: &config.CommonConfig{SharefsGroup: gid},
			Task:      &api.ServingTaskPO{ServingConfig: &api.ServingConfig{}},
		}, pod)
		sc := pod.Containers[0].SecurityContext
		require.NotNil(t, sc)
		assert.Nil(t, sc.RunAsUser)
		assert.EqualValues(t, gid, *sc.RunAsGroup)
		require.NotNil(t, pod.SecurityContext)
		assert.EqualValues(t, gid, *pod.SecurityContext.FSGroup)
	})

	t.Run("run_as_root without CommonCfg leaves group unset", func(t *testing.T) {
		pod := &k8score.PodSpec{Containers: []k8score.Container{{Name: "agent"}}}
		applyCustomBackendSecurityContext(&ServingContext{
			Task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{
					CustomBackend: &api.CustomBackendConfig{RunAsRoot: true},
				},
			},
		}, pod)
		sc := pod.Containers[0].SecurityContext
		require.NotNil(t, sc)
		assert.Nil(t, sc.RunAsGroup)
		assert.Nil(t, pod.SecurityContext)
	})

	t.Run("run as root hardening", func(t *testing.T) {
		pod := &k8score.PodSpec{Containers: []k8score.Container{{Name: "agent"}}}
		applyCustomBackendSecurityContext(&ServingContext{
			CommonCfg: &config.CommonConfig{SharefsGroup: 0},
			Task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{
					CustomBackend: &api.CustomBackendConfig{RunAsRoot: true},
				},
			},
		}, pod)
		sc := pod.Containers[0].SecurityContext
		require.NotNil(t, sc)
		assert.EqualValues(t, 0, *sc.RunAsUser)
		require.NotNil(t, sc.RunAsNonRoot)
		assert.False(t, *sc.RunAsNonRoot)
		require.NotNil(t, sc.Privileged)
		assert.False(t, *sc.Privileged)
		require.NotNil(t, sc.AllowPrivilegeEscalation)
		assert.False(t, *sc.AllowPrivilegeEscalation)
		require.NotNil(t, sc.Capabilities)
		assert.Equal(t, []k8score.Capability{k8score.Capability("ALL")}, sc.Capabilities.Drop)
		assert.Equal(t, []k8score.Capability{k8score.Capability("DAC_OVERRIDE")}, sc.Capabilities.Add)
		require.NotNil(t, sc.SeccompProfile)
		assert.Equal(t, k8score.SeccompProfileTypeRuntimeDefault, sc.SeccompProfile.Type)
		require.NotNil(t, sc.RunAsGroup)
		assert.EqualValues(t, 0, *sc.RunAsGroup)
		require.NotNil(t, pod.SecurityContext)
		require.NotNil(t, pod.SecurityContext.FSGroup)
		assert.EqualValues(t, 0, *pod.SecurityContext.FSGroup)
	})

	t.Run("run_as_root with common SharefsGroup sets fsGroup", func(t *testing.T) {
		pod := &k8score.PodSpec{Containers: []k8score.Container{{Name: "agent"}}}
		cc := &config.CommonConfig{SharefsGroup: gid}
		applyCustomBackendSecurityContext(&ServingContext{
			CommonCfg: cc,
			Task: &api.ServingTaskPO{
				ServingConfig: &api.ServingConfig{
					CustomBackend: &api.CustomBackendConfig{RunAsRoot: true},
				},
			},
		}, pod)
		sc := pod.Containers[0].SecurityContext
		require.NotNil(t, sc)
		assert.EqualValues(t, gid, *sc.RunAsGroup)
		require.NotNil(t, pod.SecurityContext)
		assert.EqualValues(t, gid, *pod.SecurityContext.FSGroup)
	})
}

// BenchmarkGenerateVLLMParams 基准测试 generateVLLMParams 函数
func BenchmarkGenerateVLLMParams(b *testing.B) {
	ctx := &ServingContext{
		Task: &api.ServingTaskPO{
			ServingConfig: &api.ServingConfig{
				VllmParams: map[string]any{
					"tensor_parallel_size": 2,
					"max_model_len":        4096,
					"trust_remote_code":    true,
				},
			},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = generateVLLMParams(ctx)
	}
}
