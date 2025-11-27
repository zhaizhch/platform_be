package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
	k8score "k8s.io/api/core/v1"
)

// PDSeparationBuilder implements ServingTaskBuilder for prefill/decoder separated deployments.
type PDSeparationBuilder struct {
	factory *runtime.FactoryWithAdapter
}

// NewPDSeparationBuilder 创建新的PDSeparationBuilder实例
func NewPDSeparationBuilder(factory *runtime.FactoryWithAdapter) *PDSeparationBuilder {
	return &PDSeparationBuilder{
		factory: factory,
	}
}

// BuildObjects creates all k8s objects needed for a P/D separated serving task.
func (a *PDSeparationBuilder) BuildObjects(ctx *ServingContext) ([]types.WrappedK8sObject, error) {
	// 1. 构建模板参数并生成StormService骨架
	params, err := a.buildTemplateParams(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to build template params: %w", err)
	}

	StormServiceObj, err := a.factory.GenerateCR("dl-inference/xpyd", PDSeparationAdapterName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate StormService skeleton from template: %w", err)
	}

	StormService, ok := StormServiceObj.(*orchestration.StormService)
	if !ok {
		return nil, fmt.Errorf("generated object is not a StormService")
	}
	StormService.Namespace = ctx.Namespace

	// 2. 为PD分离模式自动添加kv-transfer-config（如果未设置）
	if err := a.ensureKVTransferConfig(ctx); err != nil {
		return nil, fmt.Errorf("failed to ensure kv-transfer-config: %w", err)
	}

	// 3. 配置prefill角色
	prefillRole := &StormService.Spec.Template.Spec.Roles[0]
	prefillContainer := &prefillRole.Template.Spec.Containers[0]
	if err := a.configureRole(ctx, prefillContainer, &prefillRole.Template.Spec, "prefill"); err != nil {
		return nil, fmt.Errorf("failed to configure prefill role: %w", err)
	}
	prefillRole.Replicas = &ctx.Task.Resources.Roleset.PReplicas

	// 4. 配置decode角色
	decodeRole := &StormService.Spec.Template.Spec.Roles[1]
	decodeContainer := &decodeRole.Template.Spec.Containers[0]
	if err := a.configureRole(ctx, decodeContainer, &decodeRole.Template.Spec, "decode"); err != nil {
		return nil, fmt.Errorf("failed to configure decode role: %w", err)
	}
	decodeRole.Replicas = &ctx.Task.Resources.Roleset.DReplicas

	// 5. 设置StormService实例数量
	StormService.Spec.Replicas = &ctx.Task.DesiredReplicas

	// 6. 构建K8s对象列表
	k8sObjs := []types.WrappedK8sObject{
		{
			Type:      types.JobK8sObjectTypeStormService,
			IsCrucial: true,
			K8sObject: StormService,
		},
	}

	// 7. 根据配置决定是否创建Service
	if ctx.InferCenterCfg != nil && ctx.InferCenterCfg.Runtime.GenService {
		svc := BuildService(StormService.Namespace, StormService.Name, servedModelName(ctx.Task))
		k8sObjs = append(k8sObjs, types.WrappedK8sObject{
			Type:      types.JobK8sObjectTypeService,
			IsCrucial: false,
			K8sObject: svc,
		})
	}

	return k8sObjs, nil
}

// configureRole 配置单个角色的容器和Pod规格
func (a *PDSeparationBuilder) configureRole(
	ctx *ServingContext,
	container *k8score.Container,
	podSpec *k8score.PodSpec,
	role string,
) error {
	// 添加运行时环境变量
	if err := addRuntimeEnv(ctx, container, role); err != nil {
		return fmt.Errorf("failed to add runtime env: %w", err)
	}

	// 添加资源请求和限制
	if err := addRuntimeResources(ctx, container, role); err != nil {
		return fmt.Errorf("failed to add runtime resources: %w", err)
	}

	// 设置priorityClassName
	className := types.GetPriorityClassName(ctx.Task.Resources.Priority)
	if className != "" {
		podSpec.PriorityClassName = className
	}

	// 填充模型存储
	if err := addModelStorage(ctx, container); err != nil {
		return fmt.Errorf("failed to add model storage: %w", err)
	}

	// 添加模型存储volume到pod spec
	if ctx.ModelStorage != nil {
		podSpec.Volumes = append(podSpec.Volumes, ctx.ModelStorage.GetVolume())
	}

	// 添加共享内存volume
	if err := addSharedMemoryVolume(ctx.GetSharedMemorySize(role), podSpec); err != nil {
		return fmt.Errorf("failed to add shared memory volume: %w", err)
	}

	// 添加节点亲和性
	if err := addNodeAffinity(ctx, podSpec, role); err != nil {
		return fmt.Errorf("failed to add node affinity: %w", err)
	}

	return nil
}

// buildTemplateParams 构建模板渲染所需的参数
func (a *PDSeparationBuilder) buildTemplateParams(ctx *ServingContext) (map[string]any, error) {
	params, err := buildCommonParams(ctx)
	if err != nil {
		return nil, err
	}

	return params, nil
}

// ensureKVTransferConfig 确保PD分离模式下有kv-transfer-config配置
func (a *PDSeparationBuilder) ensureKVTransferConfig(ctx *ServingContext) error {
	if ctx == nil || ctx.Task == nil {
		return fmt.Errorf("invalid context or task")
	}

	if ctx.Task.ServingConfig == nil {
		ctx.Task.ServingConfig = &api.ServingConfig{}
	}

	if ctx.Task.ServingConfig.VllmParams == nil {
		ctx.Task.ServingConfig.VllmParams = make(map[string]any)
	}

	// 检查是否已有kv-transfer-config
	if _, exists := ctx.Task.ServingConfig.VllmParams["kv-transfer-config"]; !exists {
		// 设置为JSON对象的字符串表示（generateVLLMParams会自动添加单引号）
		kvConfigJSON := `{"kv_connector":"NixlConnector","kv_role":"kv_both"}`
		ctx.Task.ServingConfig.VllmParams["kv-transfer-config"] = kvConfigJSON
	}

	return nil
}
