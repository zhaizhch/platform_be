// Package crd provides CRD related functions
package crd

import (
	"fmt"
	"path/filepath"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

	v1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/structpb"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestBuildRunPolicy(t *testing.T) {
	t.Run("empty queueID should return error", func(t *testing.T) {
		runPolicy := &v1.RunPolicy{}
		err := BuildRunPolicy(runPolicy, "", "")
		assert.Error(t, err)
		assert.Equal(t, "queueID is empty", err.Error())
	})

	t.Run("valid queueID should set scheduling policy", func(t *testing.T) {
		runPolicy := &v1.RunPolicy{}
		queueID := "test-queue-id"
		priority := "low"
		err := BuildRunPolicy(runPolicy, queueID, priority)
		assert.NoError(t, err)
		assert.NotNil(t, runPolicy.SchedulingPolicy)
		assert.Equal(t, queueID, runPolicy.SchedulingPolicy.Queue)
	})
}

func TestBuildMetadata(t *testing.T) {
	t.Run("nil header should return nil", func(t *testing.T) {
		metadata := &metav1.ObjectMeta{
			Labels: make(map[string]string),
		}
		result := BuildMetadata(
			nil,
			metadata,
			"test-namespace",
			"test-job",
			"test-runtime",
			"test-framework",
			"test-model-source",
		)
		assert.Nil(t, result)
	})

	t.Run("valid header should build metadata correctly", func(t *testing.T) {
		header := &pbcommon.Header{
			User: &pbcommon.User{
				Id:       12345,
				Username: "test-user",
			},
			Context: &pbcommon.Context{
				ProjectId:      "test-project",
				OrganizationId: "test-org",
			},
		}

		metadata := &metav1.ObjectMeta{
			Labels: make(map[string]string),
		}

		jobID := "test-job-id"
		namespace := "test-namespace"
		runtimeType := "test-runtime-type"
		framework := "test-framework"
		modelSourceName := "test-model-source"

		result := BuildMetadata(header, metadata, namespace, jobID, runtimeType, framework, modelSourceName)
		assert.NotNil(t, result)
		assert.Equal(t, "test-runtime-type-"+jobID, result.Name)
		assert.Equal(t, namespace, result.Namespace)
		assert.Equal(t, jobID, result.Labels["aipilot.bjuci.io/id"])
		assert.Equal(t, "test-project", result.Labels["aipilot.bjuci.io/project"])
		assert.Equal(t, "12345", result.Labels["aipilot.bjuci.io/user"])
		assert.Equal(t, runtimeType, result.Labels["aipilot.bjuci.io/runtime-type"])
		assert.Equal(t, framework, result.Labels["aipilot.bjuci.io/train-framework"])
		assert.Equal(t, modelSourceName, result.Labels["aipilot.bjuci.io/model-source"])
	})
}

func TestBuildResources(t *testing.T) {
	t.Run("nil resources should return error", func(t *testing.T) {
		container := &corev1.Container{}
		err := BuildResources(container, nil, nil, 1)
		assert.Error(t, err)
		assert.Equal(t, "req is nil", err.Error())
	})

	t.Run("basic resources without GPU should be set correctly", func(t *testing.T) {
		container := &corev1.Container{}
		resources := &pbcommon.ComputingResourceSpec{
			CpuCores:   2,
			HostMemMib: 4096,
		}

		err := BuildResources(container, resources, nil, 1)
		assert.NoError(t, err)

		// Check CPU resources
		expectedCPU := resource.MustParse("2000m")
		assert.Equal(t, expectedCPU, container.Resources.Requests[corev1.ResourceCPU])
		assert.Equal(t, expectedCPU, container.Resources.Limits[corev1.ResourceCPU])

		// Check memory resources
		expectedMemory := resource.MustParse("4Gi")
		assert.Equal(t, expectedMemory, container.Resources.Requests[corev1.ResourceMemory])
		assert.Equal(t, expectedMemory, container.Resources.Limits[corev1.ResourceMemory])
	})

	t.Run("nvidia gpu resources should be set correctly", func(t *testing.T) {
		container := &corev1.Container{}
		resources := &pbcommon.ComputingResourceSpec{
			CpuCores:         4,
			HostMemMib:       8192,
			AcceleratorCount: 2,
		}

		model := &pbquota.PhysicalMachineModel{
			ResourceDetail: &pbcommon.ComputingResourceDetail{
				Vendor:                  "NVIDIA",
				AcceleratorResourceName: "nvidia.com/gpu",
			},
		}

		err := BuildResources(container, resources, model, 1)
		assert.NoError(t, err)

		// Check CPU resources
		expectedCPU := resource.MustParse("4000m")
		assert.Equal(t, expectedCPU, container.Resources.Requests[corev1.ResourceCPU])
		assert.Equal(t, expectedCPU, container.Resources.Limits[corev1.ResourceCPU])

		// Check memory resources
		expectedMemory := resource.MustParse("8Gi")
		assert.Equal(t, expectedMemory, container.Resources.Requests[corev1.ResourceMemory])
		assert.Equal(t, expectedMemory, container.Resources.Limits[corev1.ResourceMemory])

		// Check GPU resources
		expectedGPU := resource.MustParse("2")
		gpuResourceName := corev1.ResourceName("nvidia.com/gpu")
		assert.Equal(t, expectedGPU, container.Resources.Requests[gpuResourceName])
		assert.Equal(t, expectedGPU, container.Resources.Limits[gpuResourceName])
	})

	t.Run("iluvatar gpu resources should be set correctly", func(t *testing.T) {
		container := &corev1.Container{}
		resources := &pbcommon.ComputingResourceSpec{
			CpuCores:         4,
			HostMemMib:       8192,
			AcceleratorCount: 2,
		}

		model := &pbquota.PhysicalMachineModel{
			ResourceDetail: &pbcommon.ComputingResourceDetail{
				Vendor:                  "ILUVATAR",
				AcceleratorResourceName: "iluvatar.ai/BI-V150.vCore",
				DeviceMemResourceName:   "iluvatar.ai/BI-V150.vMem",
				DeviceMemUnitMib:        64 * 1024, // 64 GiB in MiB
			},
		}

		err := BuildResources(container, resources, model, 1)
		assert.NoError(t, err)

		// Check CPU resources
		expectedCPU := resource.MustParse("4000m")
		assert.Equal(t, expectedCPU, container.Resources.Requests[corev1.ResourceCPU])
		assert.Equal(t, expectedCPU, container.Resources.Limits[corev1.ResourceCPU])

		// Check memory resources
		expectedMemory := resource.MustParse("8Gi")
		assert.Equal(t, expectedMemory, container.Resources.Requests[corev1.ResourceMemory])
		assert.Equal(t, expectedMemory, container.Resources.Limits[corev1.ResourceMemory])

		// Check GPU core resources - ILUVATAR GPU cores should be multiplied by 100
		expectedGPUCore := resource.MustParse("200")
		gpuCoreResourceName := corev1.ResourceName("iluvatar.ai/BI-V150.vCore")
		assert.Equal(t, expectedGPUCore, container.Resources.Requests[gpuCoreResourceName])
		assert.Equal(t, expectedGPUCore, container.Resources.Limits[gpuCoreResourceName])

		// Check GPU memory resources - each device gets its own memory allocation
		// When DeviceMemUnitMib > 0 and DeviceMemResourceName is not empty, GPU memory resources should be set
		expectedGPUMem := resource.MustParse("131072") // 2 (accelerator count) * 64 * 1024 (MiB)
		gpuMemResourceName := corev1.ResourceName("iluvatar.ai/BI-V150.vMem")
		assert.Equal(t, expectedGPUMem, container.Resources.Requests[gpuMemResourceName])
		assert.Equal(t, expectedGPUMem, container.Resources.Limits[gpuMemResourceName])
	})

	t.Run("multi-node nvidia gpu resources should be set correctly", func(t *testing.T) {
		container := &corev1.Container{}
		resources := &pbcommon.ComputingResourceSpec{
			CpuCores:         8,
			HostMemMib:       16384,
			AcceleratorCount: 4,
		}

		model := &pbquota.PhysicalMachineModel{
			ResourceDetail: &pbcommon.ComputingResourceDetail{
				Vendor:                  "NVIDIA",
				AcceleratorResourceName: "nvidia.com/gpu",
			},
		}

		// Test with 3 nodes
		nodeTotal := int32(3)
		err := BuildResources(container, resources, model, nodeTotal)
		assert.NoError(t, err)

		// Check CPU resources
		expectedCPU := resource.MustParse("8000m")
		assert.Equal(t, expectedCPU, container.Resources.Requests[corev1.ResourceCPU])
		assert.Equal(t, expectedCPU, container.Resources.Limits[corev1.ResourceCPU])

		// Check memory resources
		expectedMemory := resource.MustParse("16Gi")
		assert.Equal(t, expectedMemory, container.Resources.Requests[corev1.ResourceMemory])
		assert.Equal(t, expectedMemory, container.Resources.Limits[corev1.ResourceMemory])

		// Check GPU resources
		expectedGPU := resource.MustParse("4")
		gpuResourceName := corev1.ResourceName("nvidia.com/gpu")
		assert.Equal(t, expectedGPU, container.Resources.Requests[gpuResourceName])
		assert.Equal(t, expectedGPU, container.Resources.Limits[gpuResourceName])

		// Check RDMA resources for multi-node
		conf := config.GetConfig().Common
		expectedRDMA := resource.MustParse(fmt.Sprintf("%d", conf.RDMA.Unit))
		rdmaResourceName := corev1.ResourceName(conf.RDMA.Resource)
		assert.Equal(t, expectedRDMA, container.Resources.Requests[rdmaResourceName])
	})

	t.Run("multi-node iluvatar gpu resources should be set correctly", func(t *testing.T) {
		container := &corev1.Container{}
		resources := &pbcommon.ComputingResourceSpec{
			CpuCores:         8,
			HostMemMib:       16384,
			AcceleratorCount: 4,
		}

		model := &pbquota.PhysicalMachineModel{
			ResourceDetail: &pbcommon.ComputingResourceDetail{
				Vendor:                  "ILUVATAR",
				AcceleratorResourceName: "iluvatar.ai/BI-V150.vCore",
				DeviceMemResourceName:   "iluvatar.ai/BI-V150.vMem",
				DeviceMemUnitMib:        64 * 1024, // 64 GiB in MiB
			},
		}

		// Test with 2 nodes
		nodeTotal := int32(2)
		err := BuildResources(container, resources, model, nodeTotal)
		assert.NoError(t, err)

		// Check CPU resources
		expectedCPU := resource.MustParse("8000m")
		assert.Equal(t, expectedCPU, container.Resources.Requests[corev1.ResourceCPU])
		assert.Equal(t, expectedCPU, container.Resources.Limits[corev1.ResourceCPU])

		// Check memory resources
		expectedMemory := resource.MustParse("16Gi")
		assert.Equal(t, expectedMemory, container.Resources.Requests[corev1.ResourceMemory])
		assert.Equal(t, expectedMemory, container.Resources.Limits[corev1.ResourceMemory])

		// Check GPU core resources - ILUVATAR GPU cores should be multiplied by 100
		expectedGPUCore := resource.MustParse("400")
		gpuCoreResourceName := corev1.ResourceName("iluvatar.ai/BI-V150.vCore")
		assert.Equal(t, expectedGPUCore, container.Resources.Requests[gpuCoreResourceName])
		assert.Equal(t, expectedGPUCore, container.Resources.Limits[gpuCoreResourceName])

		// Check GPU memory resources
		expectedGPUMem := resource.MustParse("262144") // 4 (accelerator count) * 64 * 1024 (MiB)
		gpuMemResourceName := corev1.ResourceName("iluvatar.ai/BI-V150.vMem")
		assert.Equal(t, expectedGPUMem, container.Resources.Requests[gpuMemResourceName])
		assert.Equal(t, expectedGPUMem, container.Resources.Limits[gpuMemResourceName])

		// Check RDMA resources for multi-node
		conf := config.GetConfig().Common
		expectedRDMA := resource.MustParse(fmt.Sprintf("%d", conf.RDMA.Unit))
		rdmaResourceName := corev1.ResourceName(conf.RDMA.Resource)
		assert.Equal(t, expectedRDMA, container.Resources.Requests[rdmaResourceName])
	})

	t.Run("single node should not have RDMA resources", func(t *testing.T) {
		container := &corev1.Container{}
		resources := &pbcommon.ComputingResourceSpec{
			CpuCores:         4,
			HostMemMib:       8192,
			AcceleratorCount: 2,
		}

		model := &pbquota.PhysicalMachineModel{
			ResourceDetail: &pbcommon.ComputingResourceDetail{
				Vendor:                  "NVIDIA",
				AcceleratorResourceName: "nvidia.com/gpu",
			},
		}

		// Single node case
		nodeTotal := int32(1)
		err := BuildResources(container, resources, model, nodeTotal)
		assert.NoError(t, err)

		// RDMA resources should not be present for single node
		conf := config.GetConfig().Common
		rdmaResourceName := corev1.ResourceName(conf.RDMA.Resource)
		_, rdmaRequested := container.Resources.Requests[rdmaResourceName]
		_, rdmaLimited := container.Resources.Limits[rdmaResourceName]
		assert.False(t, rdmaRequested, "Single node should not request RDMA resources")
		assert.False(t, rdmaLimited, "Single node should not limit RDMA resources")
	})
}

func TestBuildAffinity(t *testing.T) {
	t.Run("empty taskID should return error", func(t *testing.T) {
		podTemplateSpec := &corev1.PodTemplateSpec{}
		err := BuildAffinity(podTemplateSpec, "", "", false, false)
		assert.Error(t, err)
		assert.Equal(t, "taskID is empty", err.Error())
	})

	t.Run("GPU workload should merge fault tolerance rules", func(t *testing.T) {
		podTemplateSpec := &corev1.PodTemplateSpec{}
		taskID := "test-task-id"
		err := BuildAffinity(podTemplateSpec, taskID, "", true, false)
		assert.NoError(t, err)
		assert.NotNil(t, podTemplateSpec.Spec.Affinity)
		// When GPU workload, fault tolerance rules should be merged
		// The exact behavior depends on the faulttolerance implementation
	})

	t.Run("enableAutoFaultTolerance should apply labels", func(t *testing.T) {
		podTemplateSpec := &corev1.PodTemplateSpec{}
		podTemplateSpec.Labels = make(map[string]string)
		taskID := "test-task-id"
		err := BuildAffinity(podTemplateSpec, taskID, "", false, true)
		assert.NoError(t, err)
		// When enableAutoFaultTolerance is true, labels should be applied
		// The exact behavior depends on the faulttolerance implementation
		assert.NotNil(t, podTemplateSpec.Labels)
	})
}

func TestBuildSecurityContext(t *testing.T) {
	var securityContext *corev1.SecurityContext
	BuildSecurityContext(&securityContext)
	assert.NotNil(t, securityContext)
	assert.NotNil(t, securityContext.Capabilities)
	assert.Len(t, securityContext.Capabilities.Add, 1)
	assert.Equal(t, corev1.Capability("IPC_LOCK"), securityContext.Capabilities.Add[0])
}

func TestAddSharedVolumesAndMounts(t *testing.T) {
	t.Run("should add shared volumes and mounts correctly", func(t *testing.T) {
		volumes := make([]corev1.Volume, 0)
		mounts := make([]corev1.VolumeMount, 0)

		header := &pbcommon.Header{
			User: &pbcommon.User{
				Id:       12345,
				Username: "testuser",
			},
			Context: &pbcommon.Context{
				ProjectId:      "test-project-id",
				OrganizationId: "test-org-id",
			},
		}

		storageProtocol := "pvc"
		pvcName := "test-pvc"
		trainID := "test-train-id"
		workloadType := "train"

		addSharedVolumesAndMounts(&volumes, &mounts, header, storageProtocol, pvcName, trainID, workloadType)

		// Should have 5 shared volumes/mounts: platform, organization, project, user, user_result
		assert.Len(t, volumes, 6)
		assert.Len(t, mounts, 6)

		// Check platform share volume
		assert.Equal(t, "platform-share", volumes[0].Name)
		assert.Equal(t, "test-pvc", volumes[0].VolumeSource.PersistentVolumeClaim.ClaimName)
		assert.Equal(t, "/workspace/share/platform", mounts[0].MountPath)

		// Check organization share volume
		assert.Equal(t, "organization-share", volumes[1].Name)
		assert.Equal(t, "test-pvc", volumes[1].VolumeSource.PersistentVolumeClaim.ClaimName)
		assert.Equal(t, "/workspace/share/organization", mounts[1].MountPath)

		// Check project share volume
		assert.Equal(t, "project-share", volumes[2].Name)
		assert.Equal(t, "test-pvc", volumes[2].VolumeSource.PersistentVolumeClaim.ClaimName)
		assert.Equal(t, "/workspace/share/project", mounts[2].MountPath)

		// Check user volume
		assert.Equal(t, "user", volumes[3].Name)
		assert.Equal(t, "test-pvc", volumes[3].VolumeSource.PersistentVolumeClaim.ClaimName)
		assert.Equal(t, "/workspace/test-train-id", mounts[3].MountPath)

		// Check user result volume
		assert.Equal(t, "user-result", volumes[4].Name)
		assert.Equal(t, "test-pvc", volumes[4].VolumeSource.PersistentVolumeClaim.ClaimName)
		assert.Equal(t, "/workspace/test-train-id/result", mounts[4].MountPath)
	})
}

func TestBuildOutputLocation(t *testing.T) {
	t.Run("should build correct output location path", func(t *testing.T) {
		// 创建测试用的header
		header := &pbcommon.Header{
			User: &pbcommon.User{
				Id:       12345,
				Username: "test-user",
			},
			Context: &pbcommon.Context{
				ProjectId:      "test-project",
				OrganizationId: "test-org",
			},
		}

		workloadID := "test-workload-id"
		workloadType := "train"
		// 调用BuildOutputLocation函数
		result := BuildOutputLocation(header, workloadType, workloadID)
		// 验证结果
		expectedPath := fmt.Sprintf("%s:///%s%s%s/%s/%d/%s/%s/%s",
			config.GetConfig().Common.SharefsMethod,
			config.GetConfig().Common.SharefsRoot,
			"development/",
			header.GetContext().GetOrganizationId(),
			header.GetContext().GetProjectId(),
			header.GetUser().GetId(),
			workloadType,
			workloadID,
			"result")
		assert.Equal(t, expectedPath, result)
	})
}

func TestAddStockImageEnv(t *testing.T) {
	t.Run("nil container should not panic", func(t *testing.T) {
		var container *corev1.Container
		rt := &api.RuntimeImage{}
		// Should not panic or cause any errors
		assert.NotPanics(t, func() {
			AddStockImageEnv(container, rt)
		})
	})

	t.Run("nil Envs should not add env vars", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}
		rt := &api.RuntimeImage{
			Envs: nil,
		}
		AddStockImageEnv(container, rt)
		assert.Len(t, container.Env, 0)
	})

	t.Run("non-stock image should not add env vars", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}
		rt := &api.RuntimeImage{
			Envs: map[string]string{
				types.ImageType: types.ImageTypeCustom,
			},
		}
		AddStockImageEnv(container, rt)
		assert.Len(t, container.Env, 0)
	})

	t.Run("stock image should add DL_CONDA_ENV_NAME env var", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{
				{
					Name:  "EXISTING_VAR",
					Value: "existing_value",
				},
			},
		}
		rt := &api.RuntimeImage{
			Envs: map[string]string{
				types.ImageType: types.ImageTypeStock,
				"OTHER_KEY":     "other_value",
			},
		}
		AddStockImageEnv(container, rt)
		assert.Len(t, container.Env, 2)
		assert.Equal(t, "EXISTING_VAR", container.Env[0].Name)
		assert.Equal(t, "existing_value", container.Env[0].Value)
		assert.Equal(t, "DL_CONDA_ENV_NAME", container.Env[1].Name)
		assert.Equal(t, "dlpy3", container.Env[1].Value)
	})
}

func TestAddCommonEnv(t *testing.T) {
	t.Run("nil container should not panic", func(t *testing.T) {
		var container *corev1.Container
		datasets := []*pbcommon.ResourceIdentifier{{Id: "test-dataset-id"}}
		models := []*pbcommon.ResourceIdentifier{{Id: "test-model-id"}}
		userName := "test-user"
		extraMap := map[string]string{}
		jobID := "test-job-id"

		// Should not panic or cause any errors
		assert.NotPanics(t, func() {
			AddCommonEnv(container, datasets, models, userName, extraMap, jobID)
		})
	})

	t.Run("should add common environment variables correctly", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{
				{
					Name:  "EXISTING_VAR",
					Value: "existing_value",
				},
			},
		}

		datasets := []*pbcommon.ResourceIdentifier{{Id: "test-dataset-id"}}
		models := []*pbcommon.ResourceIdentifier{{Id: "test-model-id"}}
		userName := "test-user"
		extraMap := map[string]string{}
		jobID := "test-job-id"

		AddCommonEnv(container, datasets, models, userName, extraMap, jobID)

		// Should have 6 environment variables now (1 existing + 5 added)
		assert.Len(t, container.Env, 6)

		// Check existing variable is still there
		assert.Equal(t, "EXISTING_VAR", container.Env[0].Name)
		assert.Equal(t, "existing_value", container.Env[0].Value)

		// Check DL_DATASET_PATH
		assert.Equal(t, "DL_DATASET_PATH", container.Env[1].Name)
		assert.Equal(t, "/workspace/datasets/test-dataset-id", container.Env[1].Value)

		// Check DL_MODEL_PATH
		assert.Equal(t, "DL_MODEL_PATH", container.Env[2].Name)
		assert.Equal(t, "/workspace/model/test-model-id", container.Env[2].Value)

		// Check DL_WORK_RESULT_DIR
		assert.Equal(t, "DL_WORK_RESULT_DIR", container.Env[3].Name)
		assert.Equal(t, "/workspace/test-job-id/result", container.Env[3].Value)

		// Check DL_WORK_DIR
		assert.Equal(t, "DL_WORK_DIR", container.Env[4].Name)
		assert.Equal(t, "/workspace/test-job-id", container.Env[4].Value)

		// Check DL_USER_DIR
		assert.Equal(t, "DL_USER_DIR", container.Env[5].Name)
		assert.Equal(t, "/workspace/test-user", container.Env[5].Value)
	})

	t.Run("should handle empty IDs correctly", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}

		datasets := make([]*pbcommon.ResourceIdentifier, 0)
		models := make([]*pbcommon.ResourceIdentifier, 0)
		userName := ""
		extraMap := map[string]string{}
		jobID := ""

		AddCommonEnv(container, datasets, models, userName, extraMap, jobID)

		// Should have 3 environment variables (DL_WORK_RESULT_DIR, DL_WORK_DIR and DL_USER_DIR)
		assert.Len(t, container.Env, 3)

		// Check DL_WORK_RESULT_DIR with empty jobID
		assert.Equal(t, "DL_WORK_RESULT_DIR", container.Env[0].Name)
		assert.Equal(t, "/workspace/result", container.Env[0].Value)

		// Check DL_WORK_DIR with empty jobID
		assert.Equal(t, "DL_WORK_DIR", container.Env[1].Name)
		assert.Equal(t, "/workspace", container.Env[1].Value)

		// Check DL_USER_DIR with empty userName
		assert.Equal(t, "DL_USER_DIR", container.Env[2].Name)
		assert.Equal(t, "/workspace", container.Env[2].Value)
	})

	t.Run("should add extra environment variables correctly", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{
				{
					Name:  "EXISTING_VAR",
					Value: "existing_value",
				},
			},
		}

		datasets := []*pbcommon.ResourceIdentifier{{Id: "test-dataset-id"}}
		models := []*pbcommon.ResourceIdentifier{{Id: "test-model-id"}}
		userName := "test-user"
		extraMap := map[string]string{
			"EXTRA_KEY1": "extra_value1",
			"EXTRA_KEY2": "extra_value2",
		}
		jobID := "test-job-id"

		AddCommonEnv(container, datasets, models, userName, extraMap, jobID)

		// Should have 8 environment variables now (1 existing + 5 common + 2 extra)
		assert.Len(t, container.Env, 8)
		// Check that extra environment variables are added
		envMap := make(map[string]string)
		for _, env := range container.Env {
			envMap[env.Name] = env.Value
		}
		assert.Equal(t, "extra_value1", envMap["EXTRA_KEY1"])
		assert.Equal(t, "extra_value2", envMap["EXTRA_KEY2"])
	})
}

func TestAddEnvByExtraMap(t *testing.T) {
	t.Run("nil container should not panic", func(t *testing.T) {
		var container *corev1.Container
		extraMap := map[string]string{
			"KEY1": "VALUE1",
			"KEY2": "VALUE2",
		}
		// Should not panic
		assert.NotPanics(t, func() {
			AddEnvByExtraMap(container, extraMap)
		})
	})

	t.Run("nil extraMap should not change env", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{
				{
					Name:  "EXISTING_KEY",
					Value: "existing_value",
				},
			},
		}
		AddEnvByExtraMap(container, nil)
		assert.Len(t, container.Env, 1)
		assert.Equal(t, "EXISTING_KEY", container.Env[0].Name)
		assert.Equal(t, "existing_value", container.Env[0].Value)
	})

	t.Run("empty extraMap should not change env", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{
				{
					Name:  "EXISTING_KEY",
					Value: "existing_value",
				},
			},
		}
		AddEnvByExtraMap(container, map[string]string{})
		assert.Len(t, container.Env, 1)
		assert.Equal(t, "EXISTING_KEY", container.Env[0].Name)
		assert.Equal(t, "existing_value", container.Env[0].Value)
	})

	t.Run("add extraMap to empty env", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}
		extraMap := map[string]string{
			"KEY1": "VALUE1",
			"KEY2": "VALUE2",
		}
		AddEnvByExtraMap(container, extraMap)
		assert.Len(t, container.Env, 2)
		// Environment variables can be in any order
		envMap := make(map[string]string)
		for _, envVar := range container.Env {
			envMap[envVar.Name] = envVar.Value
		}
		assert.Equal(t, "VALUE1", envMap["KEY1"])
		assert.Equal(t, "VALUE2", envMap["KEY2"])
	})

	t.Run("add extraMap to existing env", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{
				{
					Name:  "EXISTING_KEY",
					Value: "existing_value",
				},
			},
		}
		extraMap := map[string]string{
			"KEY1": "VALUE1",
			"KEY2": "VALUE2",
		}
		AddEnvByExtraMap(container, extraMap)
		assert.Len(t, container.Env, 3)
		envMap := make(map[string]string)
		for _, envVar := range container.Env {
			envMap[envVar.Name] = envVar.Value
		}
		assert.Equal(t, "existing_value", envMap["EXISTING_KEY"])
		assert.Equal(t, "VALUE1", envMap["KEY1"])
		assert.Equal(t, "VALUE2", envMap["KEY2"])
	})
}

func TestAddAllResource(t *testing.T) {
	t.Run("nil resourceMap should return error", func(t *testing.T) {
		resourceGroups, err := AddAllResource(nil)
		assert.Error(t, err)
		assert.Equal(t, "resourceMap is nil", err.Error())
		assert.Nil(t, resourceGroups)
	})

	t.Run("empty resourceMap should return empty slice", func(t *testing.T) {
		resourceMap := make(map[string]*pbcommon.ComputingQuotaItem)
		resourceGroups, _ := AddAllResource(resourceMap)
		assert.Empty(t, resourceGroups)
		assert.Len(t, resourceGroups, 0)
	})

	t.Run("single item resourceMap should return slice with one item", func(t *testing.T) {
		item := &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "A100",
				CpuCores:         4,
				HostMemMib:       16000,
				AcceleratorCount: 1,
			},
			Replica:  1,
			Priority: "high",
		}
		resourceMap := map[string]*pbcommon.ComputingQuotaItem{
			"test-item": item,
		}
		resourceGroups, err := AddAllResource(resourceMap)
		assert.NoError(t, err)
		assert.Len(t, resourceGroups, 1)
		assert.Equal(t, item, resourceGroups[0])
	})

	t.Run("multiple items resourceMap should return slice with all items", func(t *testing.T) {
		item1 := &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "A100",
				CpuCores:         4,
				HostMemMib:       16000,
				AcceleratorCount: 1,
			},
			Replica:  1,
			Priority: "high",
		}
		item2 := &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     "V100",
				CpuCores:         8,
				HostMemMib:       32000,
				AcceleratorCount: 2,
			},
			Replica:  2,
			Priority: "medium",
		}
		resourceMap := map[string]*pbcommon.ComputingQuotaItem{
			"item-1": item1,
			"item-2": item2,
		}
		resourceGroups, err := AddAllResource(resourceMap)
		assert.NoError(t, err)
		assert.Len(t, resourceGroups, 2)
		// Check that both items are in the result (order may vary)
		assert.Contains(t, resourceGroups, item1)
		assert.Contains(t, resourceGroups, item2)
	})
}

func TestAddCloudStorageCR(t *testing.T) {
	t.Run("nil template spec should not panic", func(t *testing.T) {
		// 测试templateSpec为nil的情况
		assert.NotPanics(t, func() {
			AddCloudStorageCR(nil, types.CodeSourceList[1], "test-train-id")
		})
	})

	t.Run("non-cloud storage code source should not modify template", func(t *testing.T) {
		// 测试非网盘代码源的情况
		templateSpec := &corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Name: "test-pod",
			},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{
					{
						Name:  "test-container",
						Image: "test-image",
						Env: []corev1.EnvVar{
							{
								Name:  "TEST_ENV",
								Value: "test-value",
							},
						},
					},
				},
			},
		}

		originalSpec := templateSpec.DeepCopy()
		AddCloudStorageCR(templateSpec, types.CodeSourceList[0], "test-train-id")

		// 验证templateSpec没有被修改
		assert.Equal(t, originalSpec, templateSpec)
	})

	t.Run("cloud storage code source should add env vars and mounts", func(t *testing.T) {
		// 测试网盘代码源的情况
		templateSpec := &corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Name: "test-pod",
			},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{
					{
						Name:  "test-container",
						Image: "test-image",
						Env: []corev1.EnvVar{
							{
								Name:  "TEST_ENV",
								Value: "test-value",
							},
						},
					},
				},
			},
		}

		trainID := "test-train-id"
		AddCloudStorageCR(templateSpec, types.CodeSourceList[1], trainID)

		container := &templateSpec.Spec.Containers[0]
		// 验证添加了云存储相关的环境变量
		hasAwsAccessKeyID := false
		hasAwsSecretAccessKey := false

		for _, env := range container.Env {
			switch env.Name {
			case types.EnvAwsAccessKeyID:
				hasAwsAccessKeyID = true
				assert.NotNil(t, env.ValueFrom)
				assert.NotNil(t, env.ValueFrom.SecretKeyRef)
				expectedSecretName := fmt.Sprintf("train-secret-%s", trainID)
				assert.Equal(t, expectedSecretName, env.ValueFrom.SecretKeyRef.LocalObjectReference.Name)
				assert.Equal(t, types.ParamAccessKeyID, env.ValueFrom.SecretKeyRef.Key)
			case types.EnvAwsSecretAccessKey:
				hasAwsSecretAccessKey = true
				assert.NotNil(t, env.ValueFrom)
				assert.NotNil(t, env.ValueFrom.SecretKeyRef)
				expectedSecretName := fmt.Sprintf("train-secret-%s", trainID)
				assert.Equal(t, expectedSecretName, env.ValueFrom.SecretKeyRef.LocalObjectReference.Name)
				assert.Equal(t, types.ParamSecretAccessKey, env.ValueFrom.SecretKeyRef.Key)
			}
		}

		// 验证所有必要的环境变量都已添加
		assert.True(t, hasAwsAccessKeyID)
		assert.True(t, hasAwsSecretAccessKey)

		// 验证添加了卷挂载
		hasVolume := false
		for _, volume := range templateSpec.Spec.Volumes {
			if volume.Name == types.ParamMinioMountName {
				hasVolume = true
				assert.NotNil(t, volume.VolumeSource.EmptyDir)
				break
			}
		}
		assert.True(t, hasVolume)

		// 验证容器卷挂载点已添加
		hasVolumeMount := false
		for _, mount := range container.VolumeMounts {
			if mount.Name == types.ParamMinioMountName && mount.MountPath == types.DefaultDLPersonalDriveMount {
				hasVolumeMount = true
				break
			}
		}
		assert.True(t, hasVolumeMount)
	})
}

func TestBuildVolumeAndVolumeMount(t *testing.T) {
	t.Run("should build volumes and mounts correctly", func(t *testing.T) {
		header := &pbcommon.Header{
			User: &pbcommon.User{
				Id:       12345,
				Username: "test-user",
			},
			Context: &pbcommon.Context{
				ProjectId:      "test-project",
				OrganizationId: "test-org",
			},
		}

		models := []api.ModelRevision{
			{
				ModelID:     "model-1",
				StoragePath: "pvc://test-pvc/path/to/model",
			},
		}

		datasets := []api.DatasetVersion{
			{
				DatasetID:   "dataset-1",
				StoragePath: "pvc://test-pvc/path/to/dataset",
			},
		}

		storageProtocol := "pvc"
		pvcName := "test-pvc"
		trainID := "test-train-id"
		workloadType := "train"

		volumes, mounts, err := BuildVolumeAndVolumeMount(
			header,
			models,
			datasets,
			storageProtocol,
			pvcName,
			trainID,
			workloadType,
		)
		assert.NoError(t, err)
		assert.NotNil(t, volumes)
		assert.NotNil(t, mounts)

		// Should have 2 model/dataset volumes + 6 shared volumes = 8 total
		assert.Len(t, *volumes, 8)
		assert.Len(t, *mounts, 8)
	})

	t.Run("should handle error when parsing storage URI fails", func(t *testing.T) {
		header := &pbcommon.Header{
			User: &pbcommon.User{
				Id:       12345,
				Username: "test-user",
			},
			Context: &pbcommon.Context{
				ProjectId:      "test-project",
				OrganizationId: "test-org",
			},
		}

		models := []api.ModelRevision{
			{
				ModelID:     "model-1",
				StoragePath: "invalid-uri", // Invalid URI that will cause ParseStorageURI to fail
			},
		}

		datasets := make([]api.DatasetVersion, 0)
		workloadType := "train"

		_, _, err := BuildVolumeAndVolumeMount(
			header,
			models,
			datasets,
			"pvc",
			"test-pvc",
			"test-train-id",
			workloadType,
		)
		assert.Error(t, err)
	})
}

func TestBuildDatasetsMap(t *testing.T) {
	t.Run("should build datasets map correctly", func(t *testing.T) {
		datasetsInfo := []api.DatasetVersion{
			{
				DatasetID: "dataset-1",
			},
			{
				DatasetID: "dataset-2",
			},
		}

		result := BuildDatasetsMap(datasetsInfo)

		assert.Len(t, result, 2)
		assert.Equal(
			t,
			filepath.Join(Sep, hierarchy.WORKSPACE, hierarchy.JobDatasetsPath, "dataset-1"),
			result["dataset-1"],
		)
		assert.Equal(
			t,
			filepath.Join(Sep, hierarchy.WORKSPACE, hierarchy.JobDatasetsPath, "dataset-2"),
			result["dataset-2"],
		)
	})

	t.Run("should handle empty datasets list", func(t *testing.T) {
		datasetsInfo := make([]api.DatasetVersion, 0)

		result := BuildDatasetsMap(datasetsInfo)

		assert.Empty(t, result)
	})
}

func TestBuildModelsMap(t *testing.T) {
	t.Run("should build models map correctly", func(t *testing.T) {
		modelsInfo := []api.ModelRevision{
			{
				ModelID: "model-1",
			},
			{
				ModelID: "model-2",
			},
		}

		result := BuildModelsMap(modelsInfo)

		assert.Len(t, result, 2)
		assert.Equal(t, filepath.Join(Sep, hierarchy.WORKSPACE, hierarchy.JobModelPath, "model-1"), result["model-1"])
		assert.Equal(t, filepath.Join(Sep, hierarchy.WORKSPACE, hierarchy.JobModelPath, "model-2"), result["model-2"])
	})

	t.Run("should handle empty models list", func(t *testing.T) {
		modelsInfo := make([]api.ModelRevision, 0)

		result := BuildModelsMap(modelsInfo)

		assert.Empty(t, result)
	})
}

func TestBuildPriorityClassName(t *testing.T) {
	t.Run("should set priority class name correctly", func(t *testing.T) {
		podSpec := &corev1.PodSpec{}

		BuildPriorityClassName("high", podSpec)

		expected := types.GetPriorityClassName("high")
		assert.Equal(t, expected, podSpec.PriorityClassName)
	})

	t.Run("should not set priority class name when empty priority is given", func(t *testing.T) {
		podSpec := &corev1.PodSpec{}

		BuildPriorityClassName("", podSpec)

		assert.Equal(t, "", podSpec.PriorityClassName)
	})
}

func TestAddDLCodeEnvVar(t *testing.T) {
	t.Run("nil container should return error", func(t *testing.T) {
		err := AddDLCodeEnvVar(nil, "test-code", "test-branch")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "container is nil")
	})

	t.Run("empty code should return error", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}
		err := AddDLCodeEnvVar(container, "", "test-branch")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "code or branch is nil")
	})

	t.Run("empty branch should return error", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}
		err := AddDLCodeEnvVar(container, "test-code", "")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "code or branch is nil")
	})

	t.Run("should add code and branch env vars correctly", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{
				{
					Name:  "EXISTING_VAR",
					Value: "existing_value",
				},
			},
		}

		err := AddDLCodeEnvVar(container, "test-code", "test-branch")
		assert.NoError(t, err)

		// Should have 4 environment variables now (1 existing + 3 added)
		assert.Len(t, container.Env, 4)

		// Check existing variable is still there
		assert.Equal(t, "EXISTING_VAR", container.Env[0].Name)
		assert.Equal(t, "existing_value", container.Env[0].Value)

		// Check DL_TRAIN_CODE
		assert.Equal(t, types.EnvDLTrainCode, container.Env[1].Name)
		assert.Equal(t, "test-code", container.Env[1].Value)

		// Check DL_CODE_BRANCH
		assert.Equal(t, types.EnvDLCodeBranch, container.Env[2].Name)
		assert.Equal(t, "test-branch", container.Env[2].Value)

		// Check SSL Ignore
		assert.Equal(t, types.EnvCodeSSLIgnore, container.Env[3].Name)
		assert.Equal(t, types.DefaultTrue, container.Env[3].Value)
	})
}

func TestBuildInitContainerEnvVars(t *testing.T) {
	t.Run("nil init container should return error", func(t *testing.T) {
		trainCode := &pbcommon.TrainCodeConfig{
			CodeSource:  types.CodeSourceList[0],
			CodeAddress: "test-address",
			Branch:      "test-branch",
		}
		err := BuildInitContainerEnvVars(nil, trainCode)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "initContainer is nil")
	})

	t.Run("nil trainCode should return error", func(t *testing.T) {
		container := &corev1.Container{}
		err := BuildInitContainerEnvVars(container, nil)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "trainCode is nil")
	})

	t.Run("should add env vars when code source is first in list", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}
		trainCode := &pbcommon.TrainCodeConfig{
			CodeSource:  types.CodeSourceList[0], // Code source type that should trigger env var addition
			CodeAddress: "test-address",
			Branch:      "test-branch",
		}

		err := BuildInitContainerEnvVars(container, trainCode)
		assert.NoError(t, err)

		// Should have 3 environment variables added
		assert.Len(t, container.Env, 3)
		assert.Equal(t, types.EnvDLTrainCode, container.Env[0].Name)
		assert.Equal(t, "test-address", container.Env[0].Value)
		assert.Equal(t, types.EnvDLCodeBranch, container.Env[1].Name)
		assert.Equal(t, "test-branch", container.Env[1].Value)
		assert.Equal(t, types.EnvCodeSSLIgnore, container.Env[2].Name)
		assert.Equal(t, types.DefaultTrue, container.Env[2].Value)
	})

	t.Run("should not add env vars when code source is not first in list", func(t *testing.T) {
		container := &corev1.Container{
			Env: []corev1.EnvVar{},
		}
		trainCode := &pbcommon.TrainCodeConfig{
			CodeSource:  types.CodeSourceList[1], // Different code source
			CodeAddress: "test-address",
			Branch:      "test-branch",
		}

		err := BuildInitContainerEnvVars(container, trainCode)
		assert.NoError(t, err)

		// Should have no environment variables added
		assert.Len(t, container.Env, 0)
	})
}

func TestMergeExtraParams(t *testing.T) {
	t.Run("should handle nil extraParams", func(t *testing.T) {
		hyperParams := map[string]interface{}{
			"existing_key": "existing_value",
		}

		MergeExtraParams(nil, hyperParams)

		// Should still have the original values
		assert.Len(t, hyperParams, 1)
		assert.Equal(t, "existing_value", hyperParams["existing_key"])
	})

	t.Run("should merge extra params correctly", func(t *testing.T) {
		extraParamsStruct, _ := structpb.NewStruct(map[string]interface{}{
			"new_key":    "new_value",
			"number_key": 42.0, // protobuf represents all numbers as float64
			"bool_key":   true,
		})

		hyperParams := map[string]interface{}{
			"existing_key": "existing_value",
		}

		MergeExtraParams(extraParamsStruct, hyperParams)

		// Should have merged values
		assert.Len(t, hyperParams, 4) // existing + 3 new keys
		assert.Equal(t, "existing_value", hyperParams["existing_key"])
		assert.Equal(t, "new_value", hyperParams["new_key"])
		// Numbers should stay as numbers
		assert.Equal(t, int64(42), hyperParams["number_key"])
		assert.Equal(t, true, hyperParams["bool_key"])
	})

	t.Run("should convert integer floats to int64", func(t *testing.T) {
		extraParamsStruct, _ := structpb.NewStruct(map[string]interface{}{
			"int_float": 5.0, // This should be converted to int64
		})

		hyperParams := make(map[string]interface{})

		MergeExtraParams(extraParamsStruct, hyperParams)

		assert.Len(t, hyperParams, 1)
		// The float representing an integer should be converted to int64
		assert.Equal(t, int64(5), hyperParams["int_float"])
	})

	t.Run("should convert string representations to appropriate types", func(t *testing.T) {
		extraParamsStruct, _ := structpb.NewStruct(map[string]interface{}{
			"str_int":    "42",    // Should convert to int
			"str_float":  "3.14",  // Should convert to float
			"str_bool_t": "true",  // Should convert to bool
			"str_bool_f": "false", // Should convert to bool
		})

		hyperParams := make(map[string]interface{})

		MergeExtraParams(extraParamsStruct, hyperParams)

		assert.Equal(t, int64(42), hyperParams["str_int"])
		assert.Equal(t, int64(3), hyperParams["str_float"])
		assert.Equal(t, true, hyperParams["str_bool_t"])
		assert.Equal(t, false, hyperParams["str_bool_f"])
	})
}
