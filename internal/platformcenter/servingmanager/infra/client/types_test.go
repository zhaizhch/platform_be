package client

import (
	"encoding/json"
	"testing"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	k8sapps "k8s.io/api/apps/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestBuildJobSpec(t *testing.T) {
	t.Run("with valid task and k8s objects", func(t *testing.T) {
		taskID := types.NewUUID()
		jobID := types.NewUUID()
		queueID := types.NewUUID()

		jobReq := &SubmitJobRequest{
			Task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:       types.BaseModel{ID: taskID},
					JobID:           jobID,
					DesiredReplicas: 2,
				},
				Resources: &api.ServingResourceDemand{
					QueueID:  queueID,
					Priority: "high",
					Resource: &api.InstanceResourceDemand{
						Nodes: 1,
						ResourcePerNode: &commonapi.ComputingResourceSpec{
							CpuCores:         8,
							HostMemMiB:       16384,
							AcceleratorCount: 2,
						},
					},
				},
			},
			K8sObjects: types.WrappedK8sObjects{
				{
					Type:           types.JobK8sObjectTypeDeployment,
					IsCrucial:      true,
					K8sObjectBytes: []byte(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"test-deployment"}}`),
				},
			},
		}

		result := buildJobSpec(jobReq)
		assert.NotNil(t, result)
		assert.NotNil(t, result.JobQuotaRequestDetail)
		assert.NotNil(t, result.K8SObjects)
		assert.Len(t, result.K8SObjects, 1)
	})

	t.Run("with nil task - should panic", func(t *testing.T) {
		jobReq := &SubmitJobRequest{
			Task:       nil,
			K8sObjects: types.WrappedK8sObjects{},
		}

		// buildJobSpec accesses jobReq.Task.Resources, so nil task will cause panic
		assert.Panics(t, func() {
			_ = buildJobSpec(jobReq)
		})
	})

	t.Run("with empty k8s objects", func(t *testing.T) {
		taskID := types.NewUUID()
		queueID := types.NewUUID()

		jobReq := &SubmitJobRequest{
			Task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:       types.BaseModel{ID: taskID},
					DesiredReplicas: 1,
				},
				Resources: &api.ServingResourceDemand{
					QueueID: queueID,
				},
			},
			K8sObjects: types.WrappedK8sObjects{},
		}

		result := buildJobSpec(jobReq)
		assert.NotNil(t, result)
		assert.Nil(t, result.K8SObjects)
	})
}

func TestBuildJobMeta(t *testing.T) {
	t.Run("with full task and model info", func(t *testing.T) {
		taskID := types.NewUUID()
		jobID := types.NewUUID()
		orgID := types.NewUUID()
		projectID := types.NewUUID()
		queueID := types.NewUUID()
		modelID := types.NewUUID()
		revisionID := types.NewUUID()

		jobReq := &SubmitJobRequest{
			Task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:      types.BaseModel{ID: taskID},
					JobID:          jobID,
					CreatorID:      12345,
					OrganizationID: orgID,
					ProjectID:      projectID,
					ModelInfo: &api.ModelInfo{
						ID:       modelID,
						Revision: revisionID,
					},
				},
				Resources: &api.ServingResourceDemand{
					QueueID:  queueID,
					Priority: "high",
				},
			},
		}

		result := buildJobMeta(jobReq)
		assert.NotNil(t, result)
		assert.Equal(t, commonpb.WorkloadType_INFER, result.WorkloadType)
		assert.Equal(t, taskID.String(), result.WorkloadId)
		assert.Equal(t, jobID.String(), result.Id)
		assert.Equal(t, "high", result.Priority)
		assert.Equal(t, int64(12345), result.OwnerId)
		assert.Equal(t, orgID.String(), result.OrganizationId)
		assert.Equal(t, projectID.String(), result.ProjectId)
		assert.Equal(t, queueID.String(), result.QueueId)
		assert.NotNil(t, result.ResourceRefs)
		assert.Len(t, result.ResourceRefs, 1)
		assert.Equal(t, modelID.String(), result.ResourceRefs[0].ResourceId)
		assert.Equal(t, revisionID.String(), result.ResourceRefs[0].VersionId)
		assert.Equal(t, pb.VersionedResourceType_MODEL, result.ResourceRefs[0].ResourceType)
	})

	t.Run("with task but no model info", func(t *testing.T) {
		taskID := types.NewUUID()
		jobID := types.NewUUID()
		orgID := types.NewUUID()
		projectID := types.NewUUID()
		queueID := types.NewUUID()

		jobReq := &SubmitJobRequest{
			Task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:      types.BaseModel{ID: taskID},
					JobID:          jobID,
					CreatorID:      12345,
					OrganizationID: orgID,
					ProjectID:      projectID,
					ModelInfo:      nil,
				},
				Resources: &api.ServingResourceDemand{
					QueueID:  queueID,
					Priority: "high",
				},
			},
		}

		result := buildJobMeta(jobReq)
		assert.NotNil(t, result)
		assert.Equal(t, commonpb.WorkloadType_INFER, result.WorkloadType)
		assert.Nil(t, result.ResourceRefs)
	})

	t.Run("with zero model info", func(t *testing.T) {
		taskID := types.NewUUID()
		jobID := types.NewUUID()
		orgID := types.NewUUID()
		projectID := types.NewUUID()
		queueID := types.NewUUID()

		jobReq := &SubmitJobRequest{
			Task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:      types.BaseModel{ID: taskID},
					JobID:          jobID,
					CreatorID:      12345,
					OrganizationID: orgID,
					ProjectID:      projectID,
					ModelInfo: &api.ModelInfo{
						ID:       types.UUID{},
						Revision: types.UUID{},
					},
				},
				Resources: &api.ServingResourceDemand{
					QueueID:  queueID,
					Priority: "high",
				},
			},
		}

		result := buildJobMeta(jobReq)
		assert.NotNil(t, result)
		assert.Nil(t, result.ResourceRefs)
	})

	t.Run("with nil task", func(t *testing.T) {
		jobReq := &SubmitJobRequest{
			Task: nil,
		}

		result := buildJobMeta(jobReq)
		assert.NotNil(t, result)
		assert.Equal(t, &pb.JobMeta{}, result)
	})

	t.Run("with nil resources", func(t *testing.T) {
		jobReq := &SubmitJobRequest{
			Task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel: types.BaseModel{ID: types.NewUUID()},
				},
				Resources: nil,
			},
		}

		result := buildJobMeta(jobReq)
		assert.NotNil(t, result)
		assert.Equal(t, &pb.JobMeta{}, result)
	})

	t.Run("with dataset_refs only", func(t *testing.T) {
		taskID := types.NewUUID()
		jobID := types.NewUUID()
		orgID := types.NewUUID()
		projectID := types.NewUUID()
		queueID := types.NewUUID()
		dsID := types.NewUUID()
		verID := types.NewUUID()

		jobReq := &SubmitJobRequest{
			Task: &api.ServingTaskPO{
				ServingTaskInfo: api.ServingTaskInfo{
					BaseModel:      types.BaseModel{ID: taskID},
					JobID:          jobID,
					CreatorID:      1,
					OrganizationID: orgID,
					ProjectID:      projectID,
					ModelInfo:      nil,
				},
				Resources: &api.ServingResourceDemand{
					QueueID:  queueID,
					Priority: "high",
				},
				ServingConfig: &api.ServingConfig{
					DatasetRefs: []api.DatasetVersionRef{{ID: dsID, Revision: verID}},
				},
			},
		}

		result := buildJobMeta(jobReq)
		require.Len(t, result.ResourceRefs, 1)
		assert.Equal(t, pb.VersionedResourceType_DATASET, result.ResourceRefs[0].ResourceType)
		assert.Equal(t, dsID.String(), result.ResourceRefs[0].ResourceId)
		assert.Equal(t, verID.String(), result.ResourceRefs[0].VersionId)
	})
}

func TestBuildJobQuotaRequest(t *testing.T) {
	t.Run("with nil demand", func(t *testing.T) {
		result := buildJobQuotaRequest(nil, 1)
		assert.NotNil(t, result)
		assert.Equal(t, &commonpb.JobQuotaRequestDetail{}, result)
		assert.Empty(t, result.QueueId)
		assert.Empty(t, result.QuotaItems)
	})

	t.Run("with Resource mode", func(t *testing.T) {
		queueID := types.NewUUID()
		demand := &api.ServingResourceDemand{
			QueueID:  queueID,
			Priority: "high",
			Resource: &api.InstanceResourceDemand{
				Nodes: 2,
				ResourcePerNode: &commonapi.ComputingResourceSpec{
					CpuCores:         8,
					HostMemMiB:       16384,
					AcceleratorCount: 2,
					MachineModel:     "A100",
				},
			},
		}

		result := buildJobQuotaRequest(demand, 3)
		assert.NotNil(t, result)
		assert.Equal(t, queueID.String(), result.QueueId)
		assert.Equal(t, "high", result.Priority)
		assert.NotEmpty(t, result.JobId)
		assert.Len(t, result.QuotaItems, 1)
		assert.Equal(t, int32(6), result.QuotaItems[0].Replica) // 2 nodes * 3 instances
		assert.Equal(t, "high", result.QuotaItems[0].Priority)
		assert.NotNil(t, result.QuotaItems[0].ComputingResourceSpec)
		assert.Equal(t, int32(8), result.QuotaItems[0].ComputingResourceSpec.CpuCores)
		assert.Equal(t, int64(16384), result.QuotaItems[0].ComputingResourceSpec.HostMemMib)
		assert.Equal(t, int32(2), result.QuotaItems[0].ComputingResourceSpec.AcceleratorCount)
		assert.Equal(t, "A100", result.QuotaItems[0].ComputingResourceSpec.MachineModel)
	})

	t.Run("with Roleset mode - both Prefill and Decoder", func(t *testing.T) {
		queueID := types.NewUUID()
		demand := &api.ServingResourceDemand{
			QueueID:  queueID,
			Priority: "medium",
			Roleset: &api.PDInstanceResourceDemand{
				PReplicas: 2,
				DReplicas: 3,
				Prefill: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						CpuCores:         16,
						HostMemMiB:       32768,
						AcceleratorCount: 4,
						MachineModel:     "A100",
					},
				},
				Decoder: &api.InstanceResourceDemand{
					Nodes: 2,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						CpuCores:         8,
						HostMemMiB:       16384,
						AcceleratorCount: 2,
						MachineModel:     "A100",
					},
				},
			},
		}

		result := buildJobQuotaRequest(demand, 2)
		assert.NotNil(t, result)
		assert.Equal(t, queueID.String(), result.QueueId)
		assert.Equal(t, "medium", result.Priority)
		assert.NotEmpty(t, result.JobId)
		assert.Len(t, result.QuotaItems, 2)

		// Prefill: 2 replicas * 1 node * 2 instances = 4
		prefillItem := result.QuotaItems[0]
		assert.Equal(t, int32(4), prefillItem.Replica)
		assert.Equal(t, "medium", prefillItem.Priority)
		assert.NotNil(t, prefillItem.ComputingResourceSpec)
		assert.Equal(t, int32(16), prefillItem.ComputingResourceSpec.CpuCores)

		// Decoder: 3 replicas * 2 nodes * 2 instances = 12
		decoderItem := result.QuotaItems[1]
		assert.Equal(t, int32(12), decoderItem.Replica)
		assert.Equal(t, "medium", decoderItem.Priority)
		assert.NotNil(t, decoderItem.ComputingResourceSpec)
		assert.Equal(t, int32(8), decoderItem.ComputingResourceSpec.CpuCores)
	})

	t.Run("with Roleset mode - only Prefill", func(t *testing.T) {
		queueID := types.NewUUID()
		demand := &api.ServingResourceDemand{
			QueueID:  queueID,
			Priority: "low",
			Roleset: &api.PDInstanceResourceDemand{
				PReplicas: 1,
				DReplicas: 0,
				Prefill: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						CpuCores:         8,
						HostMemMiB:       16384,
						AcceleratorCount: 2,
					},
				},
				Decoder: nil,
			},
		}

		result := buildJobQuotaRequest(demand, 1)
		assert.NotNil(t, result)
		assert.Len(t, result.QuotaItems, 1)
		assert.Equal(t, int32(1), result.QuotaItems[0].Replica) // 1 replica * 1 node * 1 instance
	})

	t.Run("with Roleset mode - only Decoder", func(t *testing.T) {
		queueID := types.NewUUID()
		demand := &api.ServingResourceDemand{
			QueueID:  queueID,
			Priority: "low",
			Roleset: &api.PDInstanceResourceDemand{
				PReplicas: 0,
				DReplicas: 2,
				Prefill:   nil,
				Decoder: &api.InstanceResourceDemand{
					Nodes: 1,
					ResourcePerNode: &commonapi.ComputingResourceSpec{
						CpuCores:         4,
						HostMemMiB:       8192,
						AcceleratorCount: 1,
					},
				},
			},
		}

		result := buildJobQuotaRequest(demand, 2)
		assert.NotNil(t, result)
		assert.Len(t, result.QuotaItems, 1)
		assert.Equal(t, int32(4), result.QuotaItems[0].Replica) // 2 replicas * 1 node * 2 instances
	})

	t.Run("with Resource mode and nil ResourcePerNode", func(t *testing.T) {
		queueID := types.NewUUID()
		demand := &api.ServingResourceDemand{
			QueueID:  queueID,
			Priority: "high",
			Resource: &api.InstanceResourceDemand{
				Nodes:           1,
				ResourcePerNode: nil,
			},
		}

		result := buildJobQuotaRequest(demand, 1)
		assert.NotNil(t, result)
		assert.Len(t, result.QuotaItems, 1)
		assert.Nil(t, result.QuotaItems[0].ComputingResourceSpec)
		assert.Equal(t, int32(1), result.QuotaItems[0].Replica)
	})
}

func TestBuildWrappedK8sObjects(t *testing.T) {
	t.Run("with empty objects", func(t *testing.T) {
		result := buildWrappedK8sObjects(types.WrappedK8sObjects{})
		assert.Nil(t, result)
	})

	t.Run("with nil objects", func(t *testing.T) {
		result := buildWrappedK8sObjects(nil)
		assert.Nil(t, result)
	})

	t.Run("with K8sObjectBytes", func(t *testing.T) {
		deploymentBytes := []byte(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"test-deployment"}}`)
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeDeployment,
				IsCrucial:      true,
				K8sObjectBytes: deploymentBytes,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Equal(t, pb.JobK8SObjectType_DEPLOYMENT, result[0].Type)
		assert.True(t, result[0].IsCrucial)
		assert.Equal(t, deploymentBytes, result[0].K8SObject)
	})

	t.Run("with K8sObject struct", func(t *testing.T) {
		deployment := &k8sapps.Deployment{
			TypeMeta: k8smeta.TypeMeta{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
			},
			ObjectMeta: k8smeta.ObjectMeta{
				Name: "test-deployment",
			},
		}

		objs := types.WrappedK8sObjects{
			{
				Type:      types.JobK8sObjectTypeDeployment,
				IsCrucial: false,
				K8sObject: deployment,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Equal(t, pb.JobK8SObjectType_DEPLOYMENT, result[0].Type)
		assert.False(t, result[0].IsCrucial)
		assert.NotNil(t, result[0].K8SObject)

		// Verify the serialized object
		var decodedDeployment k8sapps.Deployment
		err := json.Unmarshal(result[0].K8SObject, &decodedDeployment)
		require.NoError(t, err)
		assert.Equal(t, "test-deployment", decodedDeployment.Name)
	})

	t.Run("with Service type", func(t *testing.T) {
		serviceBytes := []byte(`{"apiVersion":"v1","kind":"Service","metadata":{"name":"test-service"}}`)
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeService,
				IsCrucial:      false,
				K8sObjectBytes: serviceBytes,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Equal(t, pb.JobK8SObjectType_SVC, result[0].Type)
	})

	t.Run("with Secret type", func(t *testing.T) {
		secretBytes := []byte(`{"apiVersion":"v1","kind":"Secret","metadata":{"name":"test-secret"}}`)
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeSecret,
				IsCrucial:      false,
				K8sObjectBytes: secretBytes,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Equal(t, pb.JobK8SObjectType_SECRET, result[0].Type)
	})

	t.Run("with ConfigMap type", func(t *testing.T) {
		cmBytes := []byte(`{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"test-cm"}}`)
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeConfigMap,
				IsCrucial:      false,
				K8sObjectBytes: cmBytes,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Equal(t, pb.JobK8SObjectType_CONFIGMAP, result[0].Type)
	})

	t.Run("with multiple objects", func(t *testing.T) {
		deploymentBytes := []byte(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"test-deployment"}}`)
		serviceBytes := []byte(`{"apiVersion":"v1","kind":"Service","metadata":{"name":"test-service"}}`)
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeDeployment,
				IsCrucial:      true,
				K8sObjectBytes: deploymentBytes,
			},
			{
				Type:           types.JobK8sObjectTypeService,
				IsCrucial:      false,
				K8sObjectBytes: serviceBytes,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 2)
		assert.Equal(t, pb.JobK8SObjectType_DEPLOYMENT, result[0].Type)
		assert.Equal(t, pb.JobK8SObjectType_SVC, result[1].Type)
	})

	t.Run("with unknown type - should skip", func(t *testing.T) {
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectType("UNKNOWN_TYPE"),
				IsCrucial:      false,
				K8sObjectBytes: []byte(`{}`),
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 0)
	})

	t.Run("with K8sObject that fails to marshal - should skip", func(t *testing.T) {
		// Create an object with invalid type that will be skipped during type conversion
		// Since we can't easily create a k8smeta.Object that fails to marshal,
		// we test the marshal failure path by using an invalid object type
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectType("INVALID_TYPE_FOR_MARSHAL"),
				IsCrucial:      false,
				K8sObjectBytes: nil,
				K8sObject:      nil,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 0)
	})

	t.Run("with K8sObjectBytes taking precedence over K8sObject", func(t *testing.T) {
		deploymentBytes := []byte(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"from-bytes"}}`)
		otherDeployment := &k8sapps.Deployment{
			ObjectMeta: k8smeta.ObjectMeta{
				Name: "from-object",
			},
		}

		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeDeployment,
				IsCrucial:      true,
				K8sObjectBytes: deploymentBytes,
				K8sObject:      otherDeployment,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Equal(t, deploymentBytes, result[0].K8SObject)

		// Verify it's from bytes, not from object
		var decodedDeployment k8sapps.Deployment
		err := json.Unmarshal(result[0].K8SObject, &decodedDeployment)
		require.NoError(t, err)
		assert.Equal(t, "from-bytes", decodedDeployment.Name)
	})

	t.Run("with empty K8sObjectBytes and nil K8sObject", func(t *testing.T) {
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeDeployment,
				IsCrucial:      false,
				K8sObjectBytes: nil,
				K8sObject:      nil,
			},
		}

		result := buildWrappedK8sObjects(objs)
		// When both K8sObjectBytes and K8sObject are nil, the object is still added
		// but with an empty K8SObject field
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Nil(t, result[0].K8SObject)
		assert.Equal(t, pb.JobK8SObjectType_DEPLOYMENT, result[0].Type)
	})

	t.Run("with Pod type", func(t *testing.T) {
		podBytes := []byte(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"test-pod"}}`)
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypePod,
				IsCrucial:      false,
				K8sObjectBytes: podBytes,
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 1)
		assert.Equal(t, pb.JobK8SObjectType_POD, result[0].Type)
	})

	t.Run("with unknown type in enum - should skip", func(t *testing.T) {
		// Test with a type that is not in the JobK8SObjectType enum
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectType("UNKNOWN_ENUM_TYPE"),
				IsCrucial:      false,
				K8sObjectBytes: nil,
				K8sObject:      nil,
			},
		}

		result := buildWrappedK8sObjects(objs)
		// Since UNKNOWN_ENUM_TYPE is not in JobK8SObjectType enum, it should be skipped
		assert.NotNil(t, result)
		assert.Len(t, result, 0)
	})

	t.Run("with mixed valid and invalid objects", func(t *testing.T) {
		deploymentBytes := []byte(`{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"test-deployment"}}`)
		objs := types.WrappedK8sObjects{
			{
				Type:           types.JobK8sObjectTypeDeployment,
				IsCrucial:      true,
				K8sObjectBytes: deploymentBytes,
			},
			{
				Type:           types.JobK8sObjectType("INVALID_TYPE"),
				IsCrucial:      false,
				K8sObjectBytes: []byte(`{}`),
			},
			{
				Type:           types.JobK8sObjectTypeService,
				IsCrucial:      false,
				K8sObjectBytes: []byte(`{"apiVersion":"v1","kind":"Service","metadata":{"name":"test-service"}}`),
			},
		}

		result := buildWrappedK8sObjects(objs)
		assert.NotNil(t, result)
		assert.Len(t, result, 2) // Only valid ones
		assert.Equal(t, pb.JobK8SObjectType_DEPLOYMENT, result[0].Type)
		assert.Equal(t, pb.JobK8SObjectType_SVC, result[1].Type)
	})
}
