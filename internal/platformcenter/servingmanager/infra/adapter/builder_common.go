package adapter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"go.uber.org/zap"
	k8score "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// BuildService builds a service for the serving task.
func BuildService(namespace, name, modelName string) *k8score.Service {
	_, svcName := name, modelName // AIbrix limitation (名字必须和模型一致)
	return &k8score.Service{
		ObjectMeta: k8smeta.ObjectMeta{
			Name:      svcName,
			Namespace: namespace,
			Labels: map[string]string{
				types.ServedModelNameLabel: modelName,
				// 安装时需要增加模型服务通用的 ServiceMonitor 配置
				types.PrometheusDiscoveryLabel: "true",
			},
		},
		Spec: k8score.ServiceSpec{
			Ports: []k8score.ServicePort{
				{
					Name:       "serve",
					Port:       8000,
					Protocol:   k8score.ProtocolTCP,
					TargetPort: intstr.FromInt(8000),
				},
				{
					Name:       "metrics",
					Port:       8080,
					Protocol:   k8score.ProtocolTCP,
					TargetPort: intstr.FromInt(8080),
				},
			},
			Selector: map[string]string{
				types.ServedModelNameLabel: modelName,
			},
			Type: k8score.ServiceTypeClusterIP,
		},
	}
}

// buildCommonParams 构建通用的渲染参数
func buildCommonParams(ctx *ServingContext) (map[string]any, error) {
	if ctx.Task == nil {
		return nil, fmt.Errorf("task is nil")
	}

	params := map[string]any{
		// 基础标识信息
		"model_id":      servedModelName(ctx.Task),
		"serv_id":       ctx.Task.ID.String(),
		"project_id":    ctx.Task.ProjectID.String(),
		"user_id":       fmt.Sprintf("%d", ctx.Task.CreatorID),
		"workload_name": workloadName(ctx),
		"runtime_name":  ctx.Task.ServingConfig.RuntimeName,
		"runtime_image": ctx.RuntimeSpec.Image,
		// 任务纪元
		"task_epoch": fmt.Sprintf("%d", ctx.Task.Epoch),

		// 队列ID
		"queue_id":            ctx.Task.Resources.QueueID.String(),
		"priority_class_name": types.GetPriorityClassName(ctx.Task.Resources.Priority),
	}

	return params, nil
}

// workloadName 生成workload的名称
// 根据task的id和job的uuid固定一个唯一名字，确保scale时名称一致
func workloadName(ctx *ServingContext) string {
	taskIDStr := ctx.Task.ID.String()
	taskIDSuffix := taskIDStr[len(taskIDStr)-8:]

	// 如果JobID存在，使用Task ID和Job ID的后8位组合
	if !ctx.Task.JobID.IsEmpty() {
		jobIDStr := ctx.Task.JobID.String()
		jobIDSuffix := jobIDStr[len(jobIDStr)-8:]
		return fmt.Sprintf("s%s-%s", taskIDSuffix, jobIDSuffix)
	}

	// 如果JobID为空，只使用Task ID（这种情况理论上不应该发生）
	return fmt.Sprintf("s%s", taskIDSuffix)
}

// servedModelName 生成serving model的名称
func servedModelName(task *api.ServingTaskPO) string {
	return task.ModelInfo.ServedName
}

// generateVLLMParams 生成vLLM运行参数的base64编码
func generateVLLMParams(ctx *ServingContext) (string, error) {
	if ctx == nil || ctx.Task == nil || ctx.Task.ServingConfig == nil {
		return "", nil
	}

	sc := ctx.Task.ServingConfig
	vllmParams := sc.VllmParams

	// 如果没有参数，返回空字符串
	if len(vllmParams) == 0 {
		return "", nil
	}

	// 处理JSON字符串值，自动添加单引号（如果还没有）
	processedParams := make(map[string]any, len(vllmParams))
	for key, value := range vllmParams {
		if strValue, ok := value.(string); ok {
			// 检查是否是JSON字符串（以{或[开头）
			if isJSONString(strValue) && !isWrappedWithSingleQuotes(strValue) {
				processedParams[key] = "'" + strValue + "'"
			} else {
				processedParams[key] = value
			}
		} else {
			processedParams[key] = value
		}
	}

	// 将VllmParams包装在{"params": VllmParams}中
	wrappedParams := map[string]any{
		"params": processedParams,
	}

	jsonBytes, err := json.Marshal(wrappedParams)
	if err != nil {
		return "", fmt.Errorf("marshal vLLM Params failed: %w", err)
	}
	return base64.RawStdEncoding.EncodeToString(jsonBytes), nil
}

// isJSONString 检查字符串是否看起来像JSON（以{或[开头，以}或]结尾）
func isJSONString(s string) bool {
	if s == "" {
		return false
	}
	s = strings.TrimSpace(s)
	return (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"))
}

// isWrappedWithSingleQuotes 检查字符串是否已经用单引号括起来
func isWrappedWithSingleQuotes(s string) bool {
	if len(s) < 2 {
		return false
	}
	return strings.HasPrefix(s, "'") && strings.HasSuffix(s, "'")
}

// setContainerResource 设置容器的资源请求和限制
func setContainerResource(c *k8score.Container, resourceName k8score.ResourceName, value string) {
	c.Resources.Requests[resourceName] = resource.MustParse(value)
	c.Resources.Limits[resourceName] = resource.MustParse(value)
}

// addAcceleratorResources 添加加速器资源请求和限制
func addAcceleratorResources(
	c *k8score.Container,
	rtRes *commonapi.ComputingResourceSpec,
	resourceMeta *types.AcceleratorResourceMeta,
) {
	switch resourceMeta.AcceleratorVendor {
	case types.AccelVendorNvidia:
		gpuResource := k8score.ResourceName(resourceMeta.AcceleratorResourceName)
		setContainerResource(c, gpuResource, fmt.Sprintf("%d", rtRes.AcceleratorCount))

	case types.AccelVendorIluvatar:
		gpuCoreResource := k8score.ResourceName(resourceMeta.AcceleratorResourceName)

		if resourceMeta.DeviceMemUnitMiB == 0 || resourceMeta.DeviceMemResourceName == "" {
			// 没有vGPU显存配置，非vGPU模式
			setContainerResource(c, gpuCoreResource, fmt.Sprintf("%d", rtRes.AcceleratorCount))
		} else {
			// 有vGPU显存配置，设置核心和显存资源
			// iluvatar.ai/BI-V150.vCore: 100
			// iluvatar.ai/BI-V150.vMem: 128
			setContainerResource(c, gpuCoreResource, fmt.Sprintf("%d", rtRes.AcceleratorCount*100))

			gpuVMemResource := k8score.ResourceName(resourceMeta.DeviceMemResourceName)
			setContainerResource(c, gpuVMemResource,
				fmt.Sprintf("%d", rtRes.AcceleratorCount*resourceMeta.DeviceMemUnitMiB),
			)
		}
	}
}

// addRDMAResources 添加RDMA资源请求和限制
func addRDMAResources(
	c *k8score.Container,
	resourceMeta *types.AcceleratorResourceMeta,
	rdmaCfg *config.CommonRDMAConfig,
) {
	// 添加RDMA资源，资源名和单位从config中获取
	if resourceMeta.RDMASharedCount > 0 && rdmaCfg != nil && rdmaCfg.Resource != "" {
		rdmaResource := k8score.ResourceName(rdmaCfg.Resource)
		rdmaUnit := rdmaCfg.Unit
		if rdmaUnit <= 0 {
			rdmaUnit = 1 // 默认单位为1
		}
		rdmaCount := resourceMeta.RDMASharedCount * rdmaUnit
		setContainerResource(c, rdmaResource, fmt.Sprintf("%d", rdmaCount))
		// NCCL_IB_HCA 的配置， 目前无法从机型表获取，所以目前是自动探测，用户可以在UI指定env变量来配置
	}
}

// createModelStorage 创建模型存储
func createModelStorage(task *api.ServingTaskPO) (*runtime.ModelStorage, error) {
	if task.ModelInfo == nil || task.ModelInfo.Attributes == nil {
		return nil, fmt.Errorf("model info or model info attributes is nil")
	}

	// 获取存储路径
	storagePath, ok := task.ModelInfo.Attributes[AttrStoragePath]
	if !ok {
		return nil, fmt.Errorf("storage_path not found in model attributes")
	}

	// 获取挂载路径，如果没有则使用默认值
	mountPath, ok := task.ModelInfo.Attributes[AttrModelMountPath]
	if !ok {
		mountPath = DefaultModelMountPath
	}

	ms, err := runtime.NewModelStorage(task.ModelInfo.ServedName, storagePath, mountPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create model storage: %w", err)
	}
	return &ms, nil
}

// addModelStorage 添加模型存储到容器
func addModelStorage(ctx *ServingContext, c *k8score.Container) error {
	if ctx.ModelStorage == nil {
		return fmt.Errorf("model storage is nil")
	}

	// 添加 volume mount
	c.VolumeMounts = append(c.VolumeMounts, ctx.ModelStorage.GetVolumeMount())

	return nil
}

// addSharedMemoryVolume 添加共享内存到容器
func addSharedMemoryVolume(sharedMemorySize int64, pdSpec *k8score.PodSpec) error {
	if pdSpec == nil || len(pdSpec.Containers) == 0 || len(pdSpec.Volumes) == 0 {
		return fmt.Errorf("pod spec is nil or invalid volumes/containers")
	}

	emptyDir := &k8score.EmptyDirVolumeSource{
		Medium: k8score.StorageMediumMemory,
	}
	if sharedMemorySize > 0 {
		emptyDir.SizeLimit = resource.NewQuantity(
			sharedMemorySize,
			resource.BinarySI,
		)
	}

	volume := k8score.Volume{
		Name: types.SharedMemoryVolumeName,
		VolumeSource: k8score.VolumeSource{
			EmptyDir: emptyDir,
		},
	}

	volumeMount := k8score.VolumeMount{
		Name:      types.SharedMemoryVolumeName,
		MountPath: types.SharedMemoryMountPath,
	}
	// 添加共享内存到容器
	pdSpec.Volumes = append(pdSpec.Volumes, volume)
	pdSpec.Containers[0].VolumeMounts = append(pdSpec.Containers[0].VolumeMounts, volumeMount)

	return nil
}

// addRuntimeEnv 添加运行时环境变量
func addRuntimeEnv(ctx *ServingContext, c *k8score.Container, role string) error {
	if c == nil || ctx == nil {
		return fmt.Errorf("ServingContext or Container is nil")
	}

	if c.Env == nil {
		c.Env = []k8score.EnvVar{}
	}

	// 先添加用户环境变量
	if userEnvs := ctx.GetUserEnvs(); userEnvs != nil {
		for key, value := range userEnvs {
			c.Env = append(c.Env, k8score.EnvVar{
				Name:  key,
				Value: value,
			})
		}
	}

	c.Env = append(c.Env,
		k8score.EnvVar{
			Name:  RuntimeEnvNameInferBackend,
			Value: "vllm",
		},
	)
	if ctx.GetComputingResourceSpec(role) != nil && ctx.GetComputingResourceSpec(role).AcceleratorCount > 0 {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameInferNunProcs,
			Value: fmt.Sprintf("%d", ctx.GetComputingResourceSpec(role).AcceleratorCount),
		})
	}

	// 如果资源元数据不为空，则添加加速卡vendor环境变量
	if meta := ctx.GetResourceMeta(""); meta != nil {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameInferAccellerator,
			Value: meta.AcceleratorVendor,
		})
	}

	inferParams, err := generateVLLMParams(ctx)
	if err != nil {
		zap.S().Errorf("failed to generate vLLM params: %w", err)
		return err
	}

	if inferParams != "" {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameInferParams,
			Value: inferParams,
		})
	}

	if ctx.RuntimeSpec != nil {
		if ctx.RuntimeSpec.CondaHome != "" {
			c.Env = append(c.Env, k8score.EnvVar{
				Name:  RuntimeEnvNameCondaHome,
				Value: ctx.RuntimeSpec.CondaHome,
			})
		}
		if ctx.RuntimeSpec.CondaEnvname != "" {
			c.Env = append(c.Env, k8score.EnvVar{
				Name:  RuntimeEnvNameCondaEnvName,
				Value: ctx.RuntimeSpec.CondaEnvname,
			})
		}
	}

	return nil
}

// addRuntimeResources 添加资源请求和限制
func addRuntimeResources(ctx *ServingContext, c *k8score.Container, role string) error {
	if c == nil || ctx == nil {
		return fmt.Errorf("ServingContext or Container is nil")
	}

	rtRes := ctx.GetComputingResourceSpec(role)
	if rtRes == nil {
		return fmt.Errorf("ComputingResourceSpec of role '%s' is nil", role)
	}

	// 设置基础资源请求和限制
	c.Resources = k8score.ResourceRequirements{
		Requests: k8score.ResourceList{
			k8score.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", rtRes.CpuCores*1000)),
			k8score.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", rtRes.HostMemMiB/1024)),
		},
		Limits: k8score.ResourceList{
			k8score.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", rtRes.CpuCores*1000)),
			k8score.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", rtRes.HostMemMiB/1024)),
		},
	}

	// 如果有GPU资源，添加GPU请求和限制
	if rtRes.AcceleratorCount > 0 {
		meta := ctx.GetResourceMeta("")
		if meta == nil {
			return fmt.Errorf("ResourceMeta is nil when AcceleratorCount > 0")
		}
		addAcceleratorResources(c, rtRes, meta)
		// 添加RDMA资源
		if ctx.CommonCfg != nil {
			addRDMAResources(c, meta, &ctx.CommonCfg.RDMA)
		}
	}

	return nil
}

// addNodeAffinity 添加节点硬亲和性到Pod规格
// 如果配置启用，则添加requiredDuringSchedulingIgnoredDuringExecution规则
// 限制Pod必须调度到带有指定标签的节点上
// 如果启用了node affinity，会自动添加machine.bjuci.io/model标签，值为机型名称
func addNodeAffinity(ctx *ServingContext, podSpec *k8score.PodSpec, role string) error {
	if podSpec == nil {
		return fmt.Errorf("pod spec is nil")
	}

	// 检查配置是否存在且启用
	if ctx.CommonCfg == nil || !ctx.CommonCfg.NodeAffinity.Enabled {
		return nil
	}

	// 收集所有需要添加的标签
	labels := make(map[string]string)

	// 1. 先添加配置中的标签（如果配置文件中提供了labels字段）
	// 注意：如果配置文件中没有提供labels字段，Labels可能为nil，这是安全的
	if ctx.CommonCfg.NodeAffinity.Labels != nil {
		for key, value := range ctx.CommonCfg.NodeAffinity.Labels {
			labels[key] = value
		}
	}

	// 2. 自动添加machine.bjuci.io/model标签（如果启用了node affinity且机型名称存在）
	// 即使配置文件中没有提供labels，只要机型名称存在，也会添加此标签
	machineModel := getMachineModel(ctx, role)
	if machineModel != "" {
		labels[types.MachineModelLabel] = machineModel
	}

	// 如果没有标签（既没有配置标签，也没有机型名称），则不添加亲和性
	if len(labels) == 0 {
		return nil
	}

	// 构建节点选择器要求
	matchExpressions := make([]k8score.NodeSelectorRequirement, 0, len(labels))
	for key, value := range labels {
		matchExpressions = append(matchExpressions, k8score.NodeSelectorRequirement{
			Key:      key,
			Operator: k8score.NodeSelectorOpIn,
			Values:   []string{value},
		})
	}

	// 如果podSpec.Affinity为nil，需要初始化
	if podSpec.Affinity == nil {
		podSpec.Affinity = &k8score.Affinity{}
	}

	// 如果NodeAffinity为nil，需要初始化
	if podSpec.Affinity.NodeAffinity == nil {
		podSpec.Affinity.NodeAffinity = &k8score.NodeAffinity{}
	}

	// 添加硬亲和性规则（requiredDuringSchedulingIgnoredDuringExecution）
	podSpec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution = &k8score.NodeSelector{
		NodeSelectorTerms: []k8score.NodeSelectorTerm{
			{
				MatchExpressions: matchExpressions,
			},
		},
	}

	return nil
}

// getMachineModel 根据role获取机型名称
func getMachineModel(ctx *ServingContext, role string) string {
	if ctx.Task == nil || ctx.Task.Resources == nil {
		return ""
	}

	// 单实例模式
	if ctx.Task.Resources.Resource != nil {
		return ctx.Task.Resources.Resource.AcceleratorMachineModel()
	}

	// PD分离模式
	if ctx.Task.Resources.Roleset != nil {
		if role == "prefill" && ctx.Task.Resources.Roleset.Prefill != nil {
			return ctx.Task.Resources.Roleset.Prefill.AcceleratorMachineModel()
		}
		if role == "decode" && ctx.Task.Resources.Roleset.Decoder != nil {
			return ctx.Task.Resources.Roleset.Decoder.AcceleratorMachineModel()
		}
	}

	return ""
}

// printObjectJSON 打印任意对象的JSON格式用于调试
func printObjectJSON(obj interface{}, objectType string) error {
	jsonBytes, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal %s to JSON: %w", objectType, err)
	}

	zap.S().Debugf("=== %s JSON Debug ===\n%s", objectType, string(jsonBytes))
	return nil
}
