package client

import (
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"go.uber.org/zap"
)

// SubmitJobRequest parameters for submitting a serving task
type SubmitJobRequest struct {
	K8sObjects types.WrappedK8sObjects
	Task       *api.ServingTaskPO
}

// buildJobSpec 构建JobSpec
func buildJobSpec(jobReq *SubmitJobRequest) *pb.JobSpec {
	return &pb.JobSpec{
		JobQuotaRequestDetail: buildJobQuotaRequest(jobReq.Task.Resources, jobReq.Task.DesiredReplicas),
		K8SObjects:            buildWrappedK8sObjects(jobReq.K8sObjects),
	}
}

// buildJobMeta 构建JobMeta
func buildJobMeta(jobReq *SubmitJobRequest) *pb.JobMeta {
	if jobReq.Task == nil || jobReq.Task.Resources == nil {
		return &pb.JobMeta{}
	}

	task := jobReq.Task
	meta := &pb.JobMeta{
		WorkloadType:   workloadTypeForServingTask(task),
		WorkloadId:     task.ID.String(),
		Id:             task.JobID.String(),
		Priority:       task.Resources.Priority,
		OwnerId:        task.CreatorID,
		OrganizationId: task.OrganizationID.String(),
		ProjectId:      task.ProjectID.String(),
		QueueId:        task.Resources.QueueID.String(),
		Name:           task.Name,
	}

	var resourceRefs []*pb.VersionedResource
	if task.ModelInfo != nil && !task.ModelInfo.IsZero() {
		resourceRefs = append(resourceRefs, &pb.VersionedResource{
			ResourceId:   task.ModelInfo.ID.String(),
			VersionId:    task.ModelInfo.Revision.String(),
			ResourceType: pb.VersionedResourceType_MODEL,
		})
	}
	if task.ServingConfig != nil {
		for i := range task.ServingConfig.DatasetRefs {
			dr := &task.ServingConfig.DatasetRefs[i]
			if dr.IsZero() {
				continue
			}
			resourceRefs = append(resourceRefs, &pb.VersionedResource{
				ResourceId:   dr.ID.String(),
				VersionId:    dr.Revision.String(),
				ResourceType: pb.VersionedResourceType_DATASET,
			})
		}
	}
	meta.ResourceRefs = resourceRefs

	return meta
}

// workloadTypeForServingTask 将 Serving task_type 映射为 JM 负载类型（推理沿用 INFER，APP 细分为三类）
func workloadTypeForServingTask(task *api.ServingTaskPO) commonpb.WorkloadType {
	if task == nil {
		return commonpb.WorkloadType_INFER
	}
	tt := api.ServingTaskType(task.TaskType)
	switch tt {
	case api.ServingTaskTypeAppInternalDataLabel:
		return commonpb.WorkloadType_APP_LABELSTUDIO
	case api.ServingTaskTypeAppInternalJupyter:
		return commonpb.WorkloadType_APP_WORKSPACE
	default:
		if tt.IsGeneralApp() {
			return commonpb.WorkloadType_APP_GENERAL
		}
		return commonpb.WorkloadType_INFER
	}
}

// buildJobQuotaRequest 构建JobQuotaRequest
func buildJobQuotaRequest(demand *api.ServingResourceDemand, instanceCount int32) *commonpb.JobQuotaRequestDetail {
	if demand == nil {
		return &commonpb.JobQuotaRequestDetail{}
	}

	quotaDetail := &commonpb.JobQuotaRequestDetail{
		QueueId:  demand.QueueID.String(),
		Priority: demand.Priority,
	}

	// 构建配额项列表
	var quotaItems []*commonpb.ComputingQuotaItem

	if demand.Resource != nil {
		// 单实例和Ray集群资源需求模式
		quotaItem := &commonpb.ComputingQuotaItem{
			ComputingResourceSpec: api.ComputingResourceSpecToDTO(demand.Resource.ResourcePerNode),
			Replica:               demand.Resource.Nodes * instanceCount,
			Priority:              demand.Priority,
		}
		quotaItems = append(quotaItems, quotaItem)
	} else if demand.Roleset != nil { // P/D分离模式资源需求
		// Prefill角色
		if demand.Roleset.Prefill != nil {
			prefillItem := &commonpb.ComputingQuotaItem{
				ComputingResourceSpec: api.ComputingResourceSpecToDTO(demand.Roleset.Prefill.ResourcePerNode),
				Replica:               demand.Roleset.PReplicas * demand.Roleset.Prefill.Nodes * instanceCount,
				Priority:              demand.Priority,
			}
			quotaItems = append(quotaItems, prefillItem)
		}

		// Decoder角色
		if demand.Roleset.Decoder != nil {
			decoderItem := &commonpb.ComputingQuotaItem{
				ComputingResourceSpec: api.ComputingResourceSpecToDTO(demand.Roleset.Decoder.ResourcePerNode),
				Replica:               demand.Roleset.DReplicas * demand.Roleset.Decoder.Nodes * instanceCount,
				Priority:              demand.Priority,
			}
			quotaItems = append(quotaItems, decoderItem)
		}
	}

	quotaDetail.QuotaItems = quotaItems
	// FIXME - QM修复后，移除下面的代码
	quotaDetail.JobId = types.NewUUID().String()
	return quotaDetail
}

// buildWrappedK8sObjects 将domain.WrappedK8sObjects转换为protobuf WrappedK8sObject列表
func buildWrappedK8sObjects(objs types.WrappedK8sObjects) []*pb.WrappedK8SObject {
	if len(objs) == 0 {
		return nil
	}

	pbObjs := make([]*pb.WrappedK8SObject, 0, len(objs))
	for _, obj := range objs {
		value, ok := pb.JobK8SObjectType_value[string(obj.Type)]
		if !ok {
			zap.S().Warnf("unknown job k8s object type: %s", obj.Type)
			continue
		}

		// 获取K8S对象的字节数组
		var k8sObjectBytes []byte
		if len(obj.K8sObjectBytes) > 0 {
			// 如果已经有序列化的字节数组，直接使用
			k8sObjectBytes = obj.K8sObjectBytes
		} else if obj.K8sObject != nil {
			// 如果没有字节数组但有K8sObject结构体，则序列化它
			var err error
			k8sObjectBytes, err = json.Marshal(obj.K8sObject)
			if err != nil {
				// 如果序列化失败，跳过这个对象
				zap.S().Warnf("failed to marshal job k8s object: %s", err)
				continue
			}
		}

		pbObjs = append(pbObjs, &pb.WrappedK8SObject{
			Type:      pb.JobK8SObjectType(value),
			IsCrucial: obj.IsCrucial,
			K8SObject: k8sObjectBytes,
		})
	}

	return pbObjs
}
