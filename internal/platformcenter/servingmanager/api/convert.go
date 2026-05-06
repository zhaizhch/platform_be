package api

import (
	"time"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pb_common "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
)

// BuildServingConfig convert ServingConfig proto object to domain object
func BuildServingConfig(config *pb.ServingConfig) *ServingConfig {
	if config == nil {
		return &ServingConfig{}
	}

	servingConfig := &ServingConfig{
		RuntimeName:      config.RuntimeName,
		RuntimeFramework: config.RuntimeFramework,
		UserEnvs:         config.UserEnvs,
	}

	applyCustomBackendFromProto(servingConfig, config.CustomBackend)

	// 处理 runtime_params
	if config.RuntimeParams != nil {
		servingConfig.RuntimeParams = config.RuntimeParams.AsMap()
	}

	// 处理 vllm_params（向后兼容）
	if config.VllmParams != nil {
		servingConfig.VllmParams = config.VllmParams.AsMap()
	}

	for _, dr := range config.GetDatasetRefs() {
		if dr == nil {
			continue
		}
		servingConfig.DatasetRefs = append(servingConfig.DatasetRefs, DatasetVersionRef{
			ID:       types.MustParseUUID(dr.Id),
			Revision: types.MustParseUUID(dr.Revision),
		})
	}

	return servingConfig
}

func applyCustomBackendFromProto(out *ServingConfig, cb *pb.CustomBackendConfig) {
	if cb == nil {
		return
	}
	out.CustomBackend = &CustomBackendConfig{
		RuntimeImage:             cb.RuntimeImage,
		Protocol:                 cb.Protocol,
		InferPath:                cb.InferPath,
		ExtraInferPaths:          cb.ExtraInferPaths,
		ServicePort:              cb.ServicePort,
		ReadinessPath:            cb.ReadinessPath,
		StartupTimeoutSec:        cb.StartupTimeoutSec,
		MetricsPort:              cb.MetricsPort,
		MetricsPath:              cb.MetricsPath,
		Annotations:              cb.Annotations,
		ConfigFileContent:        cb.ConfigFileContent,
		ConfigMountPath:          cb.ConfigMountPath,
		AuthMode:                 cb.AuthMode,
		AuthBypassPathPrefixes:   cb.AuthBypassPathPrefixes,
		EphemeralStorageLimitGiB: cb.EphemeralStorageLimitGib,
		HasUI:                    cb.GetHasUi(),
		RunAsRoot:                cb.GetRunAsRoot(),
	}
	if cb.GatewayStripPrefix != nil {
		v := cb.GetGatewayStripPrefix()
		out.CustomBackend.GatewayStripPrefix = &v
	}
	if cb.BindAppDedicatedHostname != nil {
		v := cb.GetBindAppDedicatedHostname()
		out.CustomBackend.BindAppDedicatedHostname = &v
	}
	if cb.ExposeMetrics != nil {
		v := *cb.ExposeMetrics
		out.CustomBackend.ExposeMetrics = &v
	}
	for _, ep := range cb.GetExtraServicePorts() {
		if ep == nil {
			continue
		}
		out.CustomBackend.ExtraServicePorts = append(
			out.CustomBackend.ExtraServicePorts,
			ExtraPort{Name: ep.Name, Port: ep.Port, Protocol: ep.Protocol},
		)
	}
	switch cmd := cb.CommandMode.(type) {
	case *pb.CustomBackendConfig_UserCommand:
		out.CustomBackend.UserCommand = cmd.UserCommand
	case *pb.CustomBackendConfig_Entrypoint:
		if cmd.Entrypoint != nil {
			out.CustomBackend.Entrypoint = &Entrypoint{
				Command: cmd.Entrypoint.Command,
				Args:    cmd.Entrypoint.Args,
			}
		}
	}
	for _, sm := range cb.GetShareDevMounts() {
		if sm == nil {
			continue
		}
		out.CustomBackend.ShareDevMounts = append(out.CustomBackend.ShareDevMounts, ShareDevMount{
			Scope: sm.Scope, SubPath: sm.SubPath, MountPath: sm.MountPath,
		})
	}
}

// BuildServingResourceDemand convert ServingResourceDemand proto object to domain object
func BuildServingResourceDemand(demand *pb.ServingResourceDemand) *ServingResourceDemand {
	if demand == nil {
		return nil
	}

	_demand := &ServingResourceDemand{
		QueueID:  types.MustParseUUID(demand.QueueId),
		Priority: demand.Priority,
	}

	// 处理 oneof mode 字段
	switch mode := demand.Mode.(type) {
	case *pb.ServingResourceDemand_Resource:
		// 单实例资源需求模式
		if mode.Resource != nil {
			_demand.Resource = buildInstanceResourceDemand(mode.Resource)
		}
	case *pb.ServingResourceDemand_Roleset:
		// P/D分离模式资源需求
		if mode.Roleset != nil {
			_demand.Roleset = buildPDInstanceResourceDemand(mode.Roleset)
		}
	}

	return _demand
}

// buildInstanceResourceDemand convert InstanceResourceDemand proto object to domain object
func buildInstanceResourceDemand(demand *pb.InstanceResourceDemand) *InstanceResourceDemand {
	if demand == nil {
		return nil
	}

	return &InstanceResourceDemand{
		Nodes:           demand.Nodes,
		ResourcePerNode: buildComputingResourceSpec(demand.ResourcePerNode),
	}
}

// buildPDInstanceResourceDemand convert PDInstanceResourceDemand proto object to domain object
func buildPDInstanceResourceDemand(demand *pb.PDInstanceResourceDemand) *PDInstanceResourceDemand {
	if demand == nil {
		return nil
	}

	return &PDInstanceResourceDemand{
		PReplicas: demand.PReplicas,
		Prefill:   buildInstanceResourceDemand(demand.Prefill),
		DReplicas: demand.DReplicas,
		Decoder:   buildInstanceResourceDemand(demand.Decoder),
	}
}

// buildComputingResourceSpec convert ComputingResourceSpec proto object to domain object
func buildComputingResourceSpec(spec *pb_common.ComputingResourceSpec) *commonapi.ComputingResourceSpec {
	if spec == nil {
		return nil
	}

	return &commonapi.ComputingResourceSpec{
		MachineModel:     spec.MachineModel,
		AcceleratorCount: spec.AcceleratorCount,
		CpuCores:         spec.CpuCores,
		HostMemMiB:       spec.HostMemMib,
	}
}

// ComputingResourceSpecToDTO 将内部 ComputingResourceSpec 转换为 protobuf ComputingResourceSpec
func ComputingResourceSpecToDTO(spec *commonapi.ComputingResourceSpec) *pb_common.ComputingResourceSpec {
	if spec == nil {
		return nil
	}
	return &pb_common.ComputingResourceSpec{
		MachineModel:     spec.MachineModel,
		AcceleratorCount: spec.AcceleratorCount,
		CpuCores:         spec.CpuCores,
		HostMemMib:       spec.HostMemMiB,
	}
}

// ToDTO convert ModelInfo object to proto object
func (m *ModelInfo) ToDTO() *pb.ModelInfo {
	info := &pb.ModelInfo{
		Id:         m.ID.String(),
		Revision:   m.Revision.String(),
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
		QueueId:  r.QueueID.String(),
		Priority: r.Priority,
	}

	// 只会有一个不为 nil
	if r.Resource != nil {
		r.setResourceMode(info)
	} else if r.Roleset != nil {
		r.setRolesetMode(info)
	}

	return info
}

// setResourceMode 设置Resource模式的资源需求
func (r *ServingResourceDemand) setResourceMode(info *pb.ServingResourceDemand) {
	info.Mode = &pb.ServingResourceDemand_Resource{
		Resource: &pb.InstanceResourceDemand{
			Nodes: r.Resource.Nodes,
		},
	}

	// 只有当ResourcePerNode不为nil时才设置
	if r.Resource.ResourcePerNode != nil {
		info.GetResource().ResourcePerNode = ComputingResourceSpecToDTO(r.Resource.ResourcePerNode)
	}
}

// setRolesetMode 设置Roleset模式的资源需求
func (r *ServingResourceDemand) setRolesetMode(info *pb.ServingResourceDemand) {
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
			roleset.Prefill.ResourcePerNode = ComputingResourceSpecToDTO(r.Roleset.Prefill.ResourcePerNode)
		}
	}

	if r.Roleset.Decoder != nil {
		roleset.Decoder = &pb.InstanceResourceDemand{
			Nodes: r.Roleset.Decoder.Nodes,
		}
		if r.Roleset.Decoder.ResourcePerNode != nil {
			roleset.Decoder.ResourcePerNode = ComputingResourceSpecToDTO(r.Roleset.Decoder.ResourcePerNode)
		}
	}
}

// ToDTO convert ServingConfig object to proto object.
// taskType 用于 APP 场景下补全 bind_app_dedicated_hostname（库内为 nil 时对外为 false）；非 APP 不传该字段。
func (sc *ServingConfig) ToDTO(taskType ServingTaskType) *pb.ServingConfig {
	info := &pb.ServingConfig{
		RuntimeName:      sc.RuntimeName,
		RuntimeFramework: sc.RuntimeFramework,
		UserEnvs:         sc.UserEnvs,
	}

	// 处理自定义后端配置
	if sc.CustomBackend != nil {
		cbConfig := &pb.CustomBackendConfig{
			RuntimeImage:             sc.CustomBackend.RuntimeImage,
			Protocol:                 sc.CustomBackend.Protocol,
			InferPath:                sc.CustomBackend.InferPath,
			ExtraInferPaths:          sc.CustomBackend.ExtraInferPaths,
			ServicePort:              sc.CustomBackend.ServicePort,
			ReadinessPath:            sc.CustomBackend.ReadinessPath,
			StartupTimeoutSec:        sc.CustomBackend.StartupTimeoutSec,
			MetricsPort:              sc.CustomBackend.MetricsPort,
			MetricsPath:              sc.CustomBackend.MetricsPath,
			Annotations:              sc.CustomBackend.Annotations,
			ConfigFileContent:        sc.CustomBackend.ConfigFileContent,
			ConfigMountPath:          sc.CustomBackend.ConfigMountPath,
			AuthMode:                 sc.CustomBackend.AuthMode,
			AuthBypassPathPrefixes:   sc.CustomBackend.AuthBypassPathPrefixes,
			AppHostname:              sc.CustomBackend.AppHostname,
			EphemeralStorageLimitGib: sc.CustomBackend.EphemeralStorageLimitGiB,
			HasUi:                    sc.CustomBackend.HasUI,
			RunAsRoot:                sc.CustomBackend.RunAsRoot,
		}
		if sc.CustomBackend.GatewayStripPrefix != nil {
			v := *sc.CustomBackend.GatewayStripPrefix
			cbConfig.GatewayStripPrefix = &v
		}
		switch {
		case sc.CustomBackend.BindAppDedicatedHostname != nil:
			v := *sc.CustomBackend.BindAppDedicatedHostname
			cbConfig.BindAppDedicatedHostname = &v
		case taskType.IsApp():
			t := false
			cbConfig.BindAppDedicatedHostname = &t
		}
		if sc.CustomBackend.ExposeMetrics != nil {
			v := *sc.CustomBackend.ExposeMetrics
			cbConfig.ExposeMetrics = &v
		}
		for i := range sc.CustomBackend.ExtraServicePorts {
			ep := sc.CustomBackend.ExtraServicePorts[i]
			cbConfig.ExtraServicePorts = append(cbConfig.ExtraServicePorts, &pb.ExtraPort{
				Name:     ep.Name,
				Port:     ep.Port,
				Protocol: ep.Protocol,
			})
		}
		for i := range sc.CustomBackend.ShareDevMounts {
			sm := sc.CustomBackend.ShareDevMounts[i]
			cbConfig.ShareDevMounts = append(cbConfig.ShareDevMounts, &pb.ShareDevMount{
				Scope:     sm.Scope,
				SubPath:   sm.SubPath,
				MountPath: sm.MountPath,
			})
		}
		if sc.CustomBackend.UserCommand != "" {
			cbConfig.CommandMode = &pb.CustomBackendConfig_UserCommand{
				UserCommand: sc.CustomBackend.UserCommand,
			}
		} else if sc.CustomBackend.Entrypoint != nil {
			cbConfig.CommandMode = &pb.CustomBackendConfig_Entrypoint{
				Entrypoint: &pb.Entrypoint{
					Command: sc.CustomBackend.Entrypoint.Command,
					Args:    sc.CustomBackend.Entrypoint.Args,
				},
			}
		}
		info.CustomBackend = cbConfig
	}

	// 处理 runtime_params
	if len(sc.RuntimeParams) > 0 {
		runtimeParams, err := structpb.NewStruct(sc.RuntimeParams)
		if err != nil {
			zap.S().Errorf("error converting RuntimeParams to structpb.Struct: %v", err)
		} else {
			info.RuntimeParams = runtimeParams
		}
	}
	// 处理 vllm_params（向后兼容）
	if len(sc.VllmParams) > 0 {
		vllmParams, err := structpb.NewStruct(sc.VllmParams)
		if err != nil {
			zap.S().Errorf("error converting VllmParams to structpb.Struct: %v", err)
		} else {
			info.VllmParams = vllmParams
		}
	}

	for i := range sc.DatasetRefs {
		dr := sc.DatasetRefs[i]
		info.DatasetRefs = append(info.DatasetRefs, &pb.DatasetVersionRef{
			Id:       dr.ID.String(),
			Revision: dr.Revision.String(),
		})
	}

	return info
}

// ToDTO convert ServingInstancePO object to proto object
func (s *ServingInstancePO) ToDTO() *pb.ServingInstanceInfo {
	if s == nil {
		return nil
	}

	info := &pb.ServingInstanceInfo{
		Id:                    s.ID.String(),
		InferServingId:        s.InferServingID.String(),
		Name:                  s.Name,
		ActualReplicas:        s.ActualReplicas,
		ActualPrefillReplicas: s.ActualPrefillReplicas,
		ActualDecoderReplicas: s.ActualDecoderReplicas,
		InstanceState:         s.InstanceState,
		HealthStatus:          s.HealthStatus,
		StateReason:           s.StateReason,
		EndpointUrl:           s.EndpointURL,
		CreatedAt:             s.CreatedAt.Format(time.RFC3339),
		UpdatedAt:             s.UpdatedAt.Format(time.RFC3339),
	}
	if !s.StartedAt.IsZero() {
		info.StartedAt = s.StartedAt.Format(time.RFC3339)
	}

	// 只有当LastHealthCheck不为零值时才设置
	if !s.LastHealthCheck.IsZero() {
		info.LastHealthCheck = s.LastHealthCheck.Format(time.RFC3339)
	}

	// 处理JSONB字段转换为protobuf.Struct
	if s.RuntimeInfo != nil {
		// RuntimeInfo 现在是 map[string]any 类型，可以直接使用
		if runtimeStruct, err := structpb.NewStruct(map[string]any(*s.RuntimeInfo)); err == nil {
			info.RuntimeInfo = runtimeStruct
		}
	}

	if s.Metrics != nil {
		if metricsStruct, err := structpb.NewStruct(map[string]any{
			"qps":            s.Metrics.QPS,
			"latency_p50":    s.Metrics.LatencyP50,
			"latency_p90":    s.Metrics.LatencyP90,
			"latency_p99":    s.Metrics.LatencyP99,
			"throughput":     s.Metrics.Throughput,
			"tokens_per_sec": s.Metrics.TokensPerSec,
		}); err == nil {
			info.Metrics = metricsStruct
		}
	}

	if s.InternalEndpoints != nil {
		if endpointsStruct, err := structpb.NewStruct(map[string]any{
			"health_check": s.InternalEndpoints.HealthCheck,
			"metrics":      s.InternalEndpoints.Metrics,
			"management":   s.InternalEndpoints.Management,
			"service":      s.InternalEndpoints.Service,
		}); err == nil {
			info.InternalEndpoints = endpointsStruct
		}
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
		State:           s.State,
		DesiredReplicas: s.DesiredReplicas,
		CreatedAt:       s.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       s.UpdatedAt.Format(time.RFC3339),
		DeployMode:      s.DeployMode,
		OngoingStatus:   s.OngoingStatus,
		QueueId:         s.QueueID.String(),
		Priority:        s.Priority,
		HealthStatus:    s.HealthStatus,
		JobId:           s.JobID.String(),
		EndpointUrl:     s.EndpointURL,
		TaskType:        s.TaskType, // 任务类型（范围编码）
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
	if s.QueueName != "" {
		taskInfo.QueueName = s.QueueName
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
		Task:        taskInfo,
		Epoch:       s.Epoch,
		Description: s.Description,
	}

	// 只有当Resources不为nil时才设置Demand
	if s.Resources != nil {
		task.Demand = s.Resources.ToDTO()
	}

	// 只有当ServingConfig不为nil时才设置ServingConfig
	if s.ServingConfig != nil {
		task.ServingConfig = s.ServingConfig.ToDTO(ServingTaskType(s.TaskType))
	}

	// 只有当LastReplicas不为nil时才设置LastReplicas
	if s.LastReplicas != nil {
		task.LastReplicas = s.LastReplicas.ToDTO()
	}

	// 只有当RuntimeInstance不为nil时才设置RuntimeInstance
	if s.RuntimeInstance != nil {
		task.RuntimeInstance = s.RuntimeInstance.ToDTO()
	}

	return task
}
