package api

import (
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	pb_common "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
)

// toComputingResourceSpecDTO 将内部 ComputingResourceSpec 转换为 protobuf ComputingResourceSpec
func toComputingResourceSpecDTO(spec *commonapi.ComputingResourceSpec) *pb_common.ComputingResourceSpec {
	if spec == nil {
		return nil
	}
	return &pb_common.ComputingResourceSpec{
		MachineModel:     spec.MachineModel,
		AcceleratorCount: spec.AcceleratorCount,
		CpuCores:         spec.CPUCores,
		HostMemMib:       spec.HostMemMiB,
	}
}

// ToDTO convert ModelInfo object to proto object
func (m *ModelInfo) ToDTO() *pb.ModelInfo {
	info := &pb.ModelInfo{
		Id:         m.ID,
		Revision:   m.Revision,
		Type:       m.Type,
		ServedName: m.ServedName,
		Attributes: m.Attributes,
	}
	return info
}

// ToDTO convert ServingScaleInfo object to proto object
func (s *ServingScaleInfo) ToDTO() *pb.ServingScaleInfo {
	info := &pb.ServingScaleInfo{
		Replicas:     s.Replicas,
		PReplicas:    s.PReplicas,
		DReplicas:    s.DReplicas,
		MinReplicas:  s.MinReplicas,
		MinPReplicas: s.MinPReplicas,
		MinDReplicas: s.MinDReplicas,
	}
	return info
}

// ToDTO convert ServingResourceDemand object to proto object
func (r *ServingResourceDemand) ToDTO() *pb.ServingResourceDemand {
	info := &pb.ServingResourceDemand{
		QueueId:  r.QueueID,
		Priority: r.Priority,
	}

	// 只会有一个不为 nil
	if r.Resource != nil {
		info.Mode = &pb.ServingResourceDemand_Resource{
			Resource: &pb.InstanceResourceDemand{
				Nodes: r.Resource.Nodes,
			},
		}
		if r.Resource.ResourcePerNode != nil {
			info.GetResource().ResourcePerNode = toComputingResourceSpecDTO(r.Resource.ResourcePerNode)
		}
	} else if r.Roleset != nil {
		info.Mode = &pb.ServingResourceDemand_Roleset{
			Roleset: &pb.PDInstanceResourceDemand{
				PReplicas: r.Roleset.PReplicas,
				DReplicas: r.Roleset.DReplicas,
			},
		}

		roleset := info.GetRoleset()
		if r.Roleset.Prefill != nil {
			roleset.Prefill = &pb.InstanceResourceDemand{
				Nodes: r.Roleset.Prefill.Nodes,
			}
			if r.Roleset.Prefill.ResourcePerNode != nil {
				roleset.Prefill.ResourcePerNode = toComputingResourceSpecDTO(r.Roleset.Prefill.ResourcePerNode)
			}
		}

		if r.Roleset.Decoder != nil {
			roleset.Decoder = &pb.InstanceResourceDemand{
				Nodes: r.Roleset.Decoder.Nodes,
			}
			if r.Roleset.Decoder.ResourcePerNode != nil {
				roleset.Decoder.ResourcePerNode = toComputingResourceSpecDTO(r.Roleset.Decoder.ResourcePerNode)
			}
		}
	}

	return info
}

// ToDTO convert ServingConfig object to proto object
func (sc *ServingConfig) ToDTO() *pb.ServingConfig {
	info := &pb.ServingConfig{
		RuntimeName:  sc.RuntimeName,
		RuntimeImage: sc.RuntimeImage,
		UserLauncher: sc.UserLauncher,
		UserArgs:     sc.UserArgs,
		UserEnvs:     sc.UserEnvs,
	}

	// 处理VllmParams，将map[string]any转换为protobuf的Struct
	if len(sc.VllmParams) > 0 {
		vllmParams, err := structpb.NewStruct(sc.VllmParams)
		if err != nil {
			zap.S().Errorf("error converting VllmParams to structpb.Struct: %v", err)
		} else {
			info.VllmParams = vllmParams
		}
	}

	return info
}

// ToDTO convert DataplaneInfo object to proto object
func (dp *DataplaneInfo) ToDTO() *pb.DataplaneInfo {
	if dp == nil {
		return nil
	}

	info := &pb.DataplaneInfo{
		Endpoint: dp.Endpoint,
		Status:   dp.Status,
	}

	return info
}

// ToDTO convert ServingTaskInfo object to proto object
func (s *ServingTaskInfo) ToDTO() *pb.ServingTaskInfo {
	taskInfo := &pb.ServingTaskInfo{
		Id:              s.ID.String(),
		Name:            s.Name,
		Version:         s.Version,
		OrganizationId:  s.OrganizationID.String(),
		ProjectId:       s.ProjectID.String(),
		UserId:          s.CreatorID,
		State:           int32(s.State),
		DesiredReplicas: int32(s.DesiredReplicas),
		CreatedAt:       s.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       s.UpdatedAt.Format(time.RFC3339),
		DeployMode:      int32(s.DeployMode),
		OngoingStatus:   int32(s.OngoingStatus),
	}
	if !s.StartedAt.IsZero() {
		taskInfo.StartedAt = s.StartedAt.Format(time.RFC3339)
	}
	if !s.StoppedAt.IsZero() {
		taskInfo.StoppedAt = s.StoppedAt.Format(time.RFC3339)
	}
	if s.ModelInfo != nil {
		taskInfo.Model = s.ModelInfo.ToDTO()
	}
	return taskInfo
}

// ToDTO convert ServingTaskPO object to proto object
func (s *ServingTaskPO) ToDTO() *pb.ServingTask {
	taskInfo := s.ServingTaskInfo.ToDTO()
	if taskInfo == nil {
		return nil
	}

	task := &pb.ServingTask{
		Task:  taskInfo,
		Epoch: s.Epoch,
	}
	if s.Resources != nil {
		task.Demand = s.Resources.ToDTO()
	}
	if s.ServiceConfig != nil {
		task.ServiceConfig = s.ServiceConfig.ToDTO()
	}
	if s.DataPlaneInfo != nil {
		task.DataplaneInfo = s.DataPlaneInfo.ToDTO()
	}
	if s.LastReplicas != nil {
		task.LastReplicas = s.LastReplicas.ToDTO()
	}

	return task
}
