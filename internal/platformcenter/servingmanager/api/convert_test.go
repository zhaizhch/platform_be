package api

import (
	"testing"
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pb_common "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestBuildServingConfig(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		result := BuildServingConfig(nil)
		assert.NotNil(t, result)
		assert.Equal(t, &ServingConfig{}, result)
	})

	t.Run("with basic fields", func(t *testing.T) {
		pbConfig := &pb.ServingConfig{
			RuntimeName: "test-runtime",
			UserEnvs:    map[string]string{"KEY": "value"},
		}
		result := BuildServingConfig(pbConfig)
		assert.Equal(t, "test-runtime", result.RuntimeName)
		assert.Equal(t, map[string]string{"KEY": "value"}, result.UserEnvs)
	})

	t.Run("with custom backend", func(t *testing.T) {
		pbConfig := &pb.ServingConfig{
			CustomBackend: &pb.CustomBackendConfig{
				RuntimeImage:      "test:latest",
				StartupTimeoutSec: 600,
				CommandMode: &pb.CustomBackendConfig_Entrypoint{
					Entrypoint: &pb.Entrypoint{
						Command: []string{"launcher.sh"},
						Args:    []string{"arg1", "arg2"},
					},
				},
				Protocol:      "openai",
				ServicePort:   8080,
				ReadinessPath: "/ready",
				Annotations:   map[string]string{"key": "value"},
			},
			UserEnvs: map[string]string{"KEY": "value"},
		}
		result := BuildServingConfig(pbConfig)
		assert.NotNil(t, result.CustomBackend)
		assert.Equal(t, "test:latest", result.CustomBackend.RuntimeImage)
		assert.Equal(t, int32(600), result.CustomBackend.StartupTimeoutSec)
		assert.NotNil(t, result.CustomBackend)
		assert.NotNil(t, result.CustomBackend.Entrypoint)
		assert.Equal(t, []string{"launcher.sh"}, result.CustomBackend.Entrypoint.Command)
		assert.Equal(t, []string{"arg1", "arg2"}, result.CustomBackend.Entrypoint.Args)
		assert.Equal(t, "openai", result.CustomBackend.Protocol)
		assert.Equal(t, int32(8080), result.CustomBackend.ServicePort)
		assert.Equal(t, "/ready", result.CustomBackend.ReadinessPath)
		assert.Equal(t, map[string]string{"key": "value"}, result.CustomBackend.Annotations)
		assert.Equal(t, map[string]string{"KEY": "value"}, result.UserEnvs)
	})

	t.Run("custom backend expose_metrics and extra_service_ports from proto", func(t *testing.T) {
		em := true
		pbConfig := &pb.ServingConfig{
			CustomBackend: &pb.CustomBackendConfig{
				RuntimeImage:  "img:latest",
				ExposeMetrics: &em,
				ExtraServicePorts: []*pb.ExtraPort{
					{Name: "grpc", Port: 50051, Protocol: "TCP"},
				},
				CommandMode: &pb.CustomBackendConfig_UserCommand{UserCommand: "run"},
			},
		}
		result := BuildServingConfig(pbConfig)
		require.NotNil(t, result.CustomBackend)
		require.NotNil(t, result.CustomBackend.ExposeMetrics)
		assert.True(t, *result.CustomBackend.ExposeMetrics)
		require.Len(t, result.CustomBackend.ExtraServicePorts, 1)
		assert.Equal(t, "grpc", result.CustomBackend.ExtraServicePorts[0].Name)
		assert.Equal(t, int32(50051), result.CustomBackend.ExtraServicePorts[0].Port)
		assert.Equal(t, "TCP", result.CustomBackend.ExtraServicePorts[0].Protocol)
	})

	t.Run("custom backend has_ui maps from proto", func(t *testing.T) {
		pbConfig := &pb.ServingConfig{
			CustomBackend: &pb.CustomBackendConfig{
				RuntimeImage: "img:latest",
				HasUi:        true,
				CommandMode: &pb.CustomBackendConfig_UserCommand{
					UserCommand: "python app.py",
				},
			},
		}
		result := BuildServingConfig(pbConfig)
		require.NotNil(t, result.CustomBackend)
		assert.True(t, result.CustomBackend.HasUI)
	})

	t.Run("with VllmParams", func(t *testing.T) {
		vllmParams, err := structpb.NewStruct(map[string]interface{}{
			"tensor_parallel_size": 2,
			"max_model_len":        4096,
		})
		require.NoError(t, err)
		pbConfig := &pb.ServingConfig{
			RuntimeName: "test-runtime",
			VllmParams:  vllmParams,
		}
		result := BuildServingConfig(pbConfig)
		assert.NotNil(t, result.VllmParams)
		assert.Equal(t, float64(2), result.VllmParams["tensor_parallel_size"])
		assert.Equal(t, float64(4096), result.VllmParams["max_model_len"])
	})
}

func TestBuildServingResourceDemand(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		result := BuildServingResourceDemand(nil)
		assert.Nil(t, result)
	})

	t.Run("with Resource mode", func(t *testing.T) {
		queueID := types.NewUUID()
		pbDemand := &pb.ServingResourceDemand{
			QueueId:  queueID.String(),
			Priority: "high",
			Mode: &pb.ServingResourceDemand_Resource{
				Resource: &pb.InstanceResourceDemand{
					Nodes: 2,
					ResourcePerNode: &pb_common.ComputingResourceSpec{
						MachineModel:     "A100",
						AcceleratorCount: 4,
						CpuCores:         32,
						HostMemMib:       512000,
					},
				},
			},
		}
		result := BuildServingResourceDemand(pbDemand)
		assert.NotNil(t, result)
		assert.Equal(t, queueID, result.QueueID)
		assert.Equal(t, "high", result.Priority)
		assert.NotNil(t, result.Resource)
		assert.Nil(t, result.Roleset)
		assert.Equal(t, int32(2), result.Resource.Nodes)
		assert.NotNil(t, result.Resource.ResourcePerNode)
		assert.Equal(t, "A100", result.Resource.ResourcePerNode.MachineModel)
		assert.Equal(t, int32(4), result.Resource.ResourcePerNode.AcceleratorCount)
	})

	t.Run("with Roleset mode", func(t *testing.T) {
		queueID := types.NewUUID()
		pbDemand := &pb.ServingResourceDemand{
			QueueId:  queueID.String(),
			Priority: "medium",
			Mode: &pb.ServingResourceDemand_Roleset{
				Roleset: &pb.PDInstanceResourceDemand{
					PReplicas: 2,
					Prefill: &pb.InstanceResourceDemand{
						Nodes: 1,
						ResourcePerNode: &pb_common.ComputingResourceSpec{
							MachineModel:     "A100",
							AcceleratorCount: 4,
						},
					},
					DReplicas: 4,
					Decoder: &pb.InstanceResourceDemand{
						Nodes: 1,
						ResourcePerNode: &pb_common.ComputingResourceSpec{
							MachineModel:     "V100",
							AcceleratorCount: 2,
						},
					},
				},
			},
		}
		result := BuildServingResourceDemand(pbDemand)
		assert.NotNil(t, result)
		assert.Equal(t, queueID, result.QueueID)
		assert.Equal(t, "medium", result.Priority)
		assert.Nil(t, result.Resource)
		assert.NotNil(t, result.Roleset)
		assert.Equal(t, int32(2), result.Roleset.PReplicas)
		assert.Equal(t, int32(4), result.Roleset.DReplicas)
	})
}

func TestComputingResourceSpecToDTO(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		result := ComputingResourceSpecToDTO(nil)
		assert.Nil(t, result)
	})

	t.Run("with all fields", func(t *testing.T) {
		spec := &commonapi.ComputingResourceSpec{
			MachineModel:     "A100",
			AcceleratorCount: 4,
			CpuCores:         32,
			HostMemMiB:       512000,
		}
		result := ComputingResourceSpecToDTO(spec)
		assert.NotNil(t, result)
		assert.Equal(t, "A100", result.MachineModel)
		assert.Equal(t, int32(4), result.AcceleratorCount)
		assert.Equal(t, int32(32), result.CpuCores)
		assert.Equal(t, int64(512000), result.HostMemMib)
	})
}

func TestModelInfo_ToDTO(t *testing.T) {
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	m := ModelInfo{
		ID:         modelID,
		Revision:   revisionID,
		Type:       "LLM",
		ServedName: "model-name",
		Attributes: map[string]string{"key": "value"},
	}
	result := m.ToDTO()
	assert.NotNil(t, result)
	assert.Equal(t, modelID.String(), result.Id)
	assert.Equal(t, revisionID.String(), result.Revision)
	assert.Equal(t, "LLM", result.Type)
	assert.Equal(t, "model-name", result.ServedName)
	assert.Equal(t, map[string]string{"key": "value"}, result.Attributes)
}

func TestServingScaleInfo_ToDTO(t *testing.T) {
	s := ServingScaleInfo{
		Replicas:     4,
		PReplicas:    2,
		DReplicas:    2,
		MinReplicas:  1,
		MinPReplicas: 1,
		MinDReplicas: 1,
	}
	result := s.ToDTO()
	assert.NotNil(t, result)
	assert.Equal(t, int32(4), result.Replicas)
	assert.Equal(t, int32(2), result.PReplicas)
	assert.Equal(t, int32(2), result.DReplicas)
	assert.Equal(t, int32(1), result.MinReplicas)
	assert.Equal(t, int32(1), result.MinPReplicas)
	assert.Equal(t, int32(1), result.MinDReplicas)
}

func TestServingResourceDemand_ToDTO(t *testing.T) {
	t.Run("with Resource mode", func(t *testing.T) {
		queueID := types.NewUUID()
		demand := &ServingResourceDemand{
			QueueID:  queueID,
			Priority: "high",
			Resource: &InstanceResourceDemand{
				Nodes: 2,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					MachineModel:     "A100",
					AcceleratorCount: 4,
				},
			},
		}
		result := demand.ToDTO()
		assert.NotNil(t, result)
		assert.Equal(t, queueID.String(), result.QueueId)
		assert.Equal(t, "high", result.Priority)
		assert.NotNil(t, result.GetResource())
		assert.Nil(t, result.GetRoleset())
		assert.Equal(t, int32(2), result.GetResource().Nodes)
		assert.NotNil(t, result.GetResource().ResourcePerNode)
	})

	t.Run("with Roleset mode", func(t *testing.T) {
		queueID := types.NewUUID()
		demand := &ServingResourceDemand{
			QueueID:  queueID,
			Priority: "medium",
			Roleset: &PDInstanceResourceDemand{
				PReplicas: 2,
				Prefill: &InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						MachineModel:     "A100",
						AcceleratorCount: 4,
					},
				},
				DReplicas: 4,
				Decoder: &InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						MachineModel:     "V100",
						AcceleratorCount: 2,
					},
				},
			},
		}
		result := demand.ToDTO()
		assert.NotNil(t, result)
		assert.Equal(t, queueID.String(), result.QueueId)
		assert.Equal(t, "medium", result.Priority)
		assert.Nil(t, result.GetResource())
		assert.NotNil(t, result.GetRoleset())
		assert.Equal(t, int32(2), result.GetRoleset().PReplicas)
		assert.Equal(t, int32(4), result.GetRoleset().DReplicas)
	})
}

func TestServingConfig_ToDTO(t *testing.T) {
	t.Run("with runtime_name", func(t *testing.T) {
		config := &ServingConfig{
			RuntimeName: "test-runtime",
			UserEnvs:    map[string]string{"KEY": "value"},
		}
		result := config.ToDTO(ServingTaskTypeInference)
		assert.NotNil(t, result)
		assert.Equal(t, "test-runtime", result.RuntimeName)
		assert.Equal(t, map[string]string{"KEY": "value"}, result.UserEnvs)
		assert.Nil(t, result.CustomBackend)
	})

	t.Run("with custom_backend entrypoint mode", func(t *testing.T) {
		config := &ServingConfig{
			CustomBackend: &CustomBackendConfig{
				RuntimeImage:      "test:latest",
				StartupTimeoutSec: 600,
				Entrypoint: &Entrypoint{
					Command: []string{"launcher.sh"},
					Args:    []string{"arg1"},
				},
				Protocol:      "custom",
				InferPath:     "/api/predict",
				ServicePort:   9000,
				ReadinessPath: "/ready",
				Annotations:   map[string]string{"key": "value"},
			},
			UserEnvs: map[string]string{"KEY": "value"},
		}
		result := config.ToDTO(ServingTaskTypeInference)
		assert.NotNil(t, result)
		assert.NotNil(t, result.CustomBackend)
		assert.Equal(t, "test:latest", result.CustomBackend.RuntimeImage)
		assert.Equal(t, int32(600), result.CustomBackend.StartupTimeoutSec)
		assert.NotNil(t, result.CustomBackend)
		assert.NotNil(t, result.CustomBackend.GetEntrypoint())
		assert.Equal(t, []string{"launcher.sh"}, result.CustomBackend.GetEntrypoint().Command)
		assert.Equal(t, []string{"arg1"}, result.CustomBackend.GetEntrypoint().Args)
		assert.Equal(t, "custom", result.CustomBackend.Protocol)
		assert.Equal(t, "/api/predict", result.CustomBackend.InferPath)
		assert.Equal(t, int32(9000), result.CustomBackend.ServicePort)
		assert.Equal(t, "/ready", result.CustomBackend.ReadinessPath)
		assert.Equal(t, map[string]string{"key": "value"}, result.CustomBackend.Annotations)
		assert.Equal(t, map[string]string{"KEY": "value"}, result.UserEnvs)
		assert.Nil(t, result.VllmParams)
	})

	t.Run("custom_backend expose_metrics and extra_service_ports to proto", func(t *testing.T) {
		em := false
		config := &ServingConfig{
			CustomBackend: &CustomBackendConfig{
				RuntimeImage:  "img:latest",
				ExposeMetrics: &em,
				ExtraServicePorts: []ExtraPort{
					{Name: "sidecar", Port: 9090, Protocol: "UDP"},
				},
				UserCommand: "run",
			},
		}
		result := config.ToDTO(ServingTaskTypeInference)
		require.NotNil(t, result.CustomBackend)
		require.NotNil(t, result.CustomBackend.ExposeMetrics)
		assert.False(t, *result.CustomBackend.ExposeMetrics)
		require.Len(t, result.CustomBackend.ExtraServicePorts, 1)
		assert.Equal(t, "sidecar", result.CustomBackend.ExtraServicePorts[0].Name)
		assert.Equal(t, int32(9090), result.CustomBackend.ExtraServicePorts[0].Port)
		assert.Equal(t, "UDP", result.CustomBackend.ExtraServicePorts[0].Protocol)
	})

	t.Run("custom_backend has_ui maps to proto", func(t *testing.T) {
		config := &ServingConfig{
			CustomBackend: &CustomBackendConfig{
				RuntimeImage: "img:latest",
				HasUI:        true,
				UserCommand:  "python app.py",
			},
		}
		result := config.ToDTO(ServingTaskTypeInference)
		require.NotNil(t, result.CustomBackend)
		assert.True(t, result.CustomBackend.HasUi)
	})

	t.Run("APP bind_app_dedicated_hostname defaults to false when unset in domain", func(t *testing.T) {
		config := &ServingConfig{
			CustomBackend: &CustomBackendConfig{
				RuntimeImage: "img:latest",
				UserCommand:  "run",
			},
		}
		result := config.ToDTO(ServingTaskTypeAppGeneral)
		require.NotNil(t, result.CustomBackend)
		require.NotNil(t, result.CustomBackend.BindAppDedicatedHostname)
		assert.False(t, *result.CustomBackend.BindAppDedicatedHostname)
	})

	t.Run("APP bind_app_dedicated_hostname false is preserved", func(t *testing.T) {
		f := false
		config := &ServingConfig{
			CustomBackend: &CustomBackendConfig{
				RuntimeImage:             "img:latest",
				UserCommand:              "run",
				BindAppDedicatedHostname: &f,
			},
		}
		result := config.ToDTO(ServingTaskTypeAppGeneral)
		require.NotNil(t, result.CustomBackend)
		require.NotNil(t, result.CustomBackend.BindAppDedicatedHostname)
		assert.False(t, *result.CustomBackend.BindAppDedicatedHostname)
	})

	t.Run("inference custom_backend does not set bind_app_dedicated_hostname when unset", func(t *testing.T) {
		config := &ServingConfig{
			CustomBackend: &CustomBackendConfig{
				RuntimeImage: "img:latest",
				UserCommand:  "run",
			},
		}
		result := config.ToDTO(ServingTaskTypeInference)
		require.NotNil(t, result.CustomBackend)
		assert.Nil(t, result.CustomBackend.BindAppDedicatedHostname)
	})

	t.Run("with VllmParams", func(t *testing.T) {
		config := &ServingConfig{
			RuntimeName: "test-runtime",
			VllmParams: map[string]any{
				"tensor_parallel_size": 2,
				"max_model_len":        4096,
			},
		}
		result := config.ToDTO(ServingTaskTypeInference)
		assert.NotNil(t, result)
		assert.NotNil(t, result.VllmParams)
		assert.Equal(t, float64(2), result.VllmParams.AsMap()["tensor_parallel_size"])
		assert.Equal(t, float64(4096), result.VllmParams.AsMap()["max_model_len"])
	})
}

func TestServingInstancePO_ToDTO(t *testing.T) {
	t.Run("nil input", func(t *testing.T) {
		var po *ServingInstancePO
		result := po.ToDTO()
		assert.Nil(t, result)
	})

	t.Run("with all fields", func(t *testing.T) {
		instanceID := types.NewUUID()
		servingID := types.NewUUID()
		now := time.Now()
		po := &ServingInstancePO{
			BaseModel: types.BaseModel{
				ID:        instanceID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			InferServingID:        servingID,
			Name:                  "test-instance",
			ActualReplicas:        4,
			ActualPrefillReplicas: 2,
			ActualDecoderReplicas: 2,
			InstanceState:         "running",
			HealthStatus:          1,
			StateReason:           "normal",
			EndpointURL:           "http://test:8000",
			StartedAt:             now,
			LastHealthCheck:       now,
			RuntimeInfo: &RuntimeParams{
				"tensor_parallel_size": 2,
			},
			Metrics: &PerformanceMetrics{
				QPS:        100.0,
				LatencyP50: 50.0,
			},
			InternalEndpoints: &InternalEndpoints{
				HealthCheck: "/health",
				Metrics:     "/metrics",
			},
		}
		result := po.ToDTO()
		assert.NotNil(t, result)
		assert.Equal(t, instanceID.String(), result.Id)
		assert.Equal(t, servingID.String(), result.InferServingId)
		assert.Equal(t, "test-instance", result.Name)
		assert.Equal(t, int32(4), result.ActualReplicas)
		assert.Equal(t, int32(2), result.ActualPrefillReplicas)
		assert.Equal(t, int32(2), result.ActualDecoderReplicas)
		assert.Equal(t, "running", result.InstanceState)
		assert.Equal(t, int32(1), result.HealthStatus)
		assert.Equal(t, "normal", result.StateReason)
		assert.Equal(t, "http://test:8000", result.EndpointUrl)
		assert.NotEmpty(t, result.StartedAt)
		assert.NotEmpty(t, result.LastHealthCheck)
		assert.NotNil(t, result.RuntimeInfo)
		assert.NotNil(t, result.Metrics)
		assert.NotNil(t, result.InternalEndpoints)
	})
}

func TestServingTaskInfo_ToDTO(t *testing.T) {
	taskID := types.NewUUID()
	orgID := types.NewUUID()
	projID := types.NewUUID()
	queueID := types.NewUUID()
	jobID := types.NewUUID()
	modelID := types.NewUUID()
	revisionID := types.NewUUID()
	now := time.Now()

	task := &ServingTaskInfo{
		BaseModel: types.BaseModel{
			ID:        taskID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Name:            "test-task",
		Version:         "v1",
		OrganizationID:  orgID,
		ProjectID:       projID,
		CreatorID:       123,
		State:           4, // ServingTaskStateDeployed
		DesiredReplicas: 4,
		StartedAt:       now,
		StoppedAt:       time.Time{},
		DeployMode:      2,
		OngoingStatus:   3,
		QueueID:         queueID,
		QueueName:       "test-queue",
		Priority:        "high",
		HealthStatus:    1,
		JobID:           jobID,
		ModelInfo: &ModelInfo{
			ID:         modelID,
			Revision:   revisionID,
			Type:       "LLM",
			ServedName: "model-name",
		},
	}

	result := task.ToDTO()
	assert.NotNil(t, result)
	assert.Equal(t, taskID.String(), result.Id)
	assert.Equal(t, "test-task", result.Name)
	assert.Equal(t, "v1", result.Version)
	assert.Equal(t, orgID.String(), result.OrganizationId)
	assert.Equal(t, projID.String(), result.ProjectId)
	assert.Equal(t, int64(123), result.UserId)
	assert.Equal(t, int32(4), result.State)
	assert.Equal(t, int32(4), result.DesiredReplicas)
	assert.NotEmpty(t, result.CreatedAt)
	assert.NotEmpty(t, result.UpdatedAt)
	assert.NotEmpty(t, result.StartedAt)
	assert.Empty(t, result.StoppedAt)
	assert.Equal(t, int32(2), result.DeployMode)
	assert.Equal(t, int32(3), result.OngoingStatus)
	assert.Equal(t, queueID.String(), result.QueueId)
	assert.Equal(t, "test-queue", result.QueueName)
	assert.Equal(t, "high", result.Priority)
	assert.Equal(t, int32(1), result.HealthStatus)
	assert.Equal(t, jobID.String(), result.JobId)
	assert.NotNil(t, result.Model)
}

func TestServingTaskPO_ToDTO(t *testing.T) {
	t.Run("with all fields", func(t *testing.T) {
		taskID := types.NewUUID()
		queueID := types.NewUUID()
		po := &ServingTaskPO{
			ServingTaskInfo: ServingTaskInfo{
				BaseModel: types.BaseModel{
					ID: taskID,
				},
				Name: "test-task",
			},
			Epoch: 5,
			Resources: &ServingResourceDemand{
				QueueID:  queueID,
				Priority: "high",
			},
			ServingConfig: &ServingConfig{
				RuntimeName: "test-runtime",
			},
			LastReplicas: &ServingScaleInfo{
				Replicas: 4,
			},
			RuntimeInstance: &ServingInstancePO{
				Name: "test-instance",
			},
		}
		result := po.ToDTO()
		assert.NotNil(t, result)
		assert.NotNil(t, result.Task)
		assert.Equal(t, int32(5), result.Epoch)
		assert.NotNil(t, result.Demand)
		assert.NotNil(t, result.ServingConfig)
		assert.NotNil(t, result.LastReplicas)
		assert.NotNil(t, result.RuntimeInstance)
	})

	t.Run("with nil TaskInfo", func(t *testing.T) {
		// This shouldn't happen in practice, but test edge case
		po := &ServingTaskPO{
			ServingTaskInfo: ServingTaskInfo{
				BaseModel: types.BaseModel{},
			},
		}
		result := po.ToDTO()
		// Should still return a result, but Task might be empty
		assert.NotNil(t, result)
	})
}
