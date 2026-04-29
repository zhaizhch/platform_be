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
	// 1. 先补齐 kv-transfer-config（见 ServingConfig.RuntimeParams / VllmParams）
	if err := a.ensureKVTransferConfig(ctx); err != nil {
		return nil, fmt.Errorf("failed to ensure kv-transfer-config: %w", err)
	}

	// 2. 构建模板参数并生成StormService骨架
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

	// 3. 配置prefill角色
	prefillRole := &StormService.Spec.Template.Spec.Roles[0]
	prefillContainer := &prefillRole.Template.Spec.Containers[0]
	if err := a.configureRole(ctx, prefillContainer, &prefillRole.Template, "prefill"); err != nil {
		return nil, fmt.Errorf("failed to configure prefill role: %w", err)
	}
	prefillRole.Replicas = &ctx.Task.Resources.Roleset.PReplicas

	// 4. 配置 decode 角色
	decodeRole := &StormService.Spec.Template.Spec.Roles[1]
	decodeContainer := &decodeRole.Template.Spec.Containers[0]
	if err := a.configureRole(ctx, decodeContainer, &decodeRole.Template, "decode"); err != nil {
		return nil, fmt.Errorf("failed to configure decode role: %w", err)
	}
	decodeRole.Replicas = &ctx.Task.Resources.Roleset.DReplicas

	// 5. 设置 StormService 实例数量
	StormService.Spec.Replicas = &ctx.Task.DesiredReplicas

	// 6. 构建 K8s 对象列表
	k8sObjs := []types.WrappedK8sObject{
		{
			Type:      types.JobK8sObjectTypeStormService,
			IsCrucial: true,
			K8sObject: StormService,
		},
	}

	// 7. 创建 Service（PD 分离模式必须创建 Service 以支持 ServiceMonitor 监控）
	svc := BuildService(ctx)
	k8sObjs = append(k8sObjs, types.WrappedK8sObject{
		Type:      types.JobK8sObjectTypeService,
		IsCrucial: false, // Service 不是关键对象，创建失败不影响任务
		K8sObject: svc,
	})

	return k8sObjs, nil
}

// configureRole 配置单个角色的容器和Pod规格
func (a *PDSeparationBuilder) configureRole(
	ctx *ServingContext,
	container *k8score.Container,
	template *k8score.PodTemplateSpec,
	role string,
) error {
	podSpec := &template.Spec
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
	if err := addNodeAffinity(ctx, template, role); err != nil {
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

// ensureKVTransferConfig 确保 PD 分离模式下有 kv-transfer-config（与 generateVLLMParams 的参数源一致）。
func (a *PDSeparationBuilder) ensureKVTransferConfig(ctx *ServingContext) error {
	if ctx == nil || ctx.Task == nil {
		return fmt.Errorf("invalid context or task")
	}

	if ctx.Task.ServingConfig == nil {
		ctx.Task.ServingConfig = &api.ServingConfig{}
	}

	sc := ctx.Task.ServingConfig
	// generateVLLMParams：非空 RuntimeParams 时只读 RuntimeParams，否则读 VllmParams
	var params map[string]any
	if len(sc.RuntimeParams) > 0 {
		params = sc.RuntimeParams
	} else {
		if sc.VllmParams == nil {
			sc.VllmParams = make(map[string]any)
		}
		params = sc.VllmParams
	}

	kvConfigJSON := `{"kv_connector":"NixlConnector","kv_role":"kv_both"}`

	if pf, ok := params["prefill"].(map[string]any); ok {
		if df, ok := params["decode"].(map[string]any); ok {
			ensureKVTransferConfigInMap(pf, kvConfigJSON)
			ensureKVTransferConfigInMap(df, kvConfigJSON)
			return nil
		}
	}

	ensureKVTransferConfigInMap(params, kvConfigJSON)
	return nil
}

func ensureKVTransferConfigInMap(m map[string]any, kvConfigJSON string) {
	if m == nil {
		return
	}
	if _, exists := m["kv-transfer-config"]; exists {
		return
	}
	m["kv-transfer-config"] = kvConfigJSON
}
