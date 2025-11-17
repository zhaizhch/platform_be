package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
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
	// 构建模板参数
	params, err := a.buildTemplateParams(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to build template params: %w", err)
	}

	// 使用runtime factory生成StormService
	StormServiceObj, err := a.factory.GenerateCR("dl-inference/xpyd", PDSeparationAdapterName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate StormService skeleton from template: %w", err)
	}

	StormService, ok := StormServiceObj.(*orchestration.StormService)
	if !ok {
		return nil, fmt.Errorf("generated object is not a StormService")
	}
	// 设置namespace
	StormService.Namespace = ctx.Namespace

	// 添加运行时环境变量
	err = addRuntimeEnv(ctx, &StormService.Spec.Template.Spec.Roles[0].Template.Spec.Containers[0], "prefill")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime env: %w", err)
	}
	err = addRuntimeEnv(ctx, &StormService.Spec.Template.Spec.Roles[1].Template.Spec.Containers[0], "decode")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime env: %w", err)
	}

	// 添加资源请求和限制
	err = addRuntimeResources(ctx, &StormService.Spec.Template.Spec.Roles[0].Template.Spec.Containers[0], "prefill")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime resources: %w", err)
	}
	StormService.Spec.Template.Spec.Roles[0].Replicas = &ctx.Task.Resources.Roleset.PReplicas
	err = addRuntimeResources(ctx, &StormService.Spec.Template.Spec.Roles[1].Template.Spec.Containers[0], "decode")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime resources: %w", err)
	}
	StormService.Spec.Template.Spec.Roles[1].Replicas = &ctx.Task.Resources.Roleset.DReplicas

	// 填充模型存储
	if err = addModelStorage(ctx, &StormService.Spec.Template.Spec.Roles[0].Template.Spec.Containers[0]); err != nil {
		return nil, fmt.Errorf("failed to fill model storage: %w", err)
	}
	if err = addModelStorage(ctx, &StormService.Spec.Template.Spec.Roles[1].Template.Spec.Containers[0]); err != nil {
		return nil, fmt.Errorf("failed to fill model storage: %w", err)
	}

	// 添加模型存储 volume 到 pod spec
	if ctx.ModelStorage != nil {
		StormService.Spec.Template.Spec.Roles[0].Template.Spec.Volumes = append(
			StormService.Spec.Template.Spec.Roles[0].Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(),
		)
		StormService.Spec.Template.Spec.Roles[1].Template.Spec.Volumes = append(
			StormService.Spec.Template.Spec.Roles[1].Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(),
		)
	}

	// 添加共享内存 volume 到 roles template spec
	err = addSharedMemoryVolume(ctx.GetSharedMemorySize("prefill"),
		&StormService.Spec.Template.Spec.Roles[0].Template.Spec,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to add shared memory volume in prefill role: %w", err)
	}

	err = addSharedMemoryVolume(ctx.GetSharedMemorySize("decode"),
		&StormService.Spec.Template.Spec.Roles[1].Template.Spec,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to add shared memory volume in decode role: %w", err)
	}

	// 设置实例数量
	StormService.Spec.Replicas = &ctx.Task.DesiredReplicas

	// FIXME: 打印StormService JSON (测试完删除)
	_ = printObjectJSON(StormService, types.JobK8sObjectTypeStormService)

	// Crucial对象构建完毕
	k8sObjs := []types.WrappedK8sObject{
		{
			Type:      types.JobK8sObjectTypeStormService,
			IsCrucial: true,
			K8sObject: StormService,
		},
	}

	// 根据配置决定是否创建Service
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

// buildTemplateParams 构建模板渲染所需的参数
func (a *PDSeparationBuilder) buildTemplateParams(ctx *ServingContext) (map[string]any, error) {
	params, err := buildCommonParams(ctx)
	if err != nil {
		return nil, err
	}

	return params, nil
}
