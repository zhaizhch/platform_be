package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	k8sapps "k8s.io/api/apps/v1"
)

// SingleNodeBuilder implements ServingTaskBuilder for single-node deployments.
type SingleNodeBuilder struct {
	factory *runtime.FactoryWithAdapter
}

// NewSingleNodeBuilder 创建新的SingleNodeBuilder实例
func NewSingleNodeBuilder(factory *runtime.FactoryWithAdapter) *SingleNodeBuilder {
	return &SingleNodeBuilder{
		factory: factory,
	}
}

// BuildObjects creates all k8s objects needed for a single-node serving task.
func (a *SingleNodeBuilder) BuildObjects(ctx *ServingContext) ([]types.WrappedK8sObject, error) {
	// 构建模板参数
	params, err := a.buildTemplateParams(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to build template params: %w", err)
	}

	// 使用runtime factory生成Deployment
	deploymentObj, err := a.factory.GenerateCR("dl-inference/default", SingleNodeAdapterName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate deployment skeleton from template: %w", err)
	}

	deployment, ok := deploymentObj.(*k8sapps.Deployment)
	if !ok {
		return nil, fmt.Errorf("generated object is not a Deployment")
	}
	// 设置namespace
	deployment.Namespace = ctx.Namespace

	err = addRuntimeEnv(ctx, &deployment.Spec.Template.Spec.Containers[0], "")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime env: %w", err)
	}

	err = addRuntimeResources(ctx, &deployment.Spec.Template.Spec.Containers[0], "")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime resources: %w", err)
	}

	// 设置priorityClassName
	className := types.GetPriorityClassName(ctx.Task.Resources.Priority)
	if className != "" {
		deployment.Spec.Template.Spec.PriorityClassName = className
	}

	// 填充模型存储
	err = addModelStorage(ctx, &deployment.Spec.Template.Spec.Containers[0])
	if err != nil {
		return nil, fmt.Errorf("failed to fill model storage: %w", err)
	}

	// 添加模型存储 volume 到 pod spec
	if ctx.ModelStorage != nil {
		deployment.Spec.Template.Spec.Volumes = append(
			deployment.Spec.Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(),
		)
	}
	// 添加共享内存 volume 到 pod spec
	err = addSharedMemoryVolume(ctx.GetSharedMemorySize(""), &deployment.Spec.Template.Spec)
	if err != nil {
		return nil, fmt.Errorf("failed to add shared memory volume: %w", err)
	}

	// 添加节点亲和性
	if err := addNodeAffinity(ctx, &deployment.Spec.Template.Spec, ""); err != nil {
		return nil, fmt.Errorf("failed to add node affinity: %w", err)
	}

	// 设置实例数量
	deployment.Spec.Replicas = &ctx.Task.DesiredReplicas

	// FIXME: 打印deployment JSON (测试完删除)
	_ = printObjectJSON(deployment, types.JobK8sObjectTypeDeployment)

	// Crucial对象构建完毕
	k8sObjs := []types.WrappedK8sObject{
		{
			Type:      types.JobK8sObjectTypeDeployment,
			IsCrucial: true,
			K8sObject: deployment,
		},
	}

	// Deployment方式的必须创建Service
	svc := BuildService(deployment.Namespace, deployment.Name, servedModelName(ctx.Task))
	k8sObjs = append(k8sObjs, types.WrappedK8sObject{
		Type:      types.JobK8sObjectTypeService,
		IsCrucial: false,
		K8sObject: svc,
	})

	return k8sObjs, nil
}

// buildTemplateParams 构建模板渲染所需的参数
func (a *SingleNodeBuilder) buildTemplateParams(ctx *ServingContext) (map[string]any, error) {
	params, err := buildCommonParams(ctx)
	if err != nil {
		return nil, err
	}

	return params, nil
}
