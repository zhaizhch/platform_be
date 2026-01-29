package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	k8sapps "k8s.io/api/apps/v1"
	k8score "k8s.io/api/core/v1"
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
	deployment, err := a.buildDeployment(ctx)
	if err != nil {
		return nil, err
	}

	k8sObjs := []types.WrappedK8sObject{
		{
			Type:      types.JobK8sObjectTypeDeployment,
			IsCrucial: true,
			K8sObject: deployment,
		},
	}

	// 添加 Service 和 HTTPRoute
	if err := a.appendServiceAndRoute(ctx, &k8sObjs); err != nil {
		return nil, err
	}

	return k8sObjs, nil
}

// buildDeployment 构建 Deployment 对象
func (a *SingleNodeBuilder) buildDeployment(ctx *ServingContext) (*k8sapps.Deployment, error) {
	params, err := a.buildTemplateParams(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to build template params: %w", err)
	}

	templatePath := a.selectTemplatePath(ctx)
	deploymentObj, err := a.factory.GenerateCR(templatePath, SingleNodeAdapterName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate deployment skeleton from template: %w", err)
	}

	deployment, ok := deploymentObj.(*k8sapps.Deployment)
	if !ok {
		return nil, fmt.Errorf("generated object is not a Deployment")
	}

	deployment.Namespace = ctx.Namespace

	if err := a.configureDeployment(ctx, deployment); err != nil {
		return nil, err
	}

	_ = printObjectJSON(deployment, types.JobK8sObjectTypeDeployment)
	return deployment, nil
}

// selectTemplatePath 选择模板路径
func (a *SingleNodeBuilder) selectTemplatePath(ctx *ServingContext) string {
	if ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.IsCustomBackend() {
		return "dl-inference/custom"
	}
	return "dl-inference/default"
}

// configureDeployment 配置 Deployment 的各个部分
func (a *SingleNodeBuilder) configureDeployment(ctx *ServingContext, deployment *k8sapps.Deployment) error {
	container := &deployment.Spec.Template.Spec.Containers[0]

	if err := addRuntimeEnv(ctx, container, ""); err != nil {
		return fmt.Errorf("failed to fill runtime env: %w", err)
	}

	if err := addRuntimeResources(ctx, container, ""); err != nil {
		return fmt.Errorf("failed to fill runtime resources: %w", err)
	}

	if err := a.setPriorityClass(ctx, deployment); err != nil {
		return err
	}

	if err := a.configureVolumes(ctx, deployment); err != nil {
		return err
	}

	if err := addNodeAffinity(ctx, &deployment.Spec.Template.Spec, ""); err != nil {
		return fmt.Errorf("failed to add node affinity: %w", err)
	}

	deployment.Spec.Replicas = &ctx.Task.DesiredReplicas
	return nil
}

// setPriorityClass 设置优先级类
func (a *SingleNodeBuilder) setPriorityClass(ctx *ServingContext, deployment *k8sapps.Deployment) error {
	className := types.GetPriorityClassName(ctx.Task.Resources.Priority)
	if className != "" {
		deployment.Spec.Template.Spec.PriorityClassName = className
	}
	return nil
}

// configureVolumes 配置 volumes
func (a *SingleNodeBuilder) configureVolumes(ctx *ServingContext, deployment *k8sapps.Deployment) error {
	container := &deployment.Spec.Template.Spec.Containers[0]

	if err := addModelStorage(ctx, container); err != nil {
		return fmt.Errorf("failed to fill model storage: %w", err)
	}

	if ctx.ModelStorage != nil {
		deployment.Spec.Template.Spec.Volumes = append(
			deployment.Spec.Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(),
		)
	}

	if err := addSharedMemoryVolume(ctx.GetSharedMemorySize(""), &deployment.Spec.Template.Spec); err != nil {
		return fmt.Errorf("failed to add shared memory volume: %w", err)
	}

	if err := addRuntimeVolumes(ctx, &deployment.Spec.Template.Spec, container); err != nil {
		return fmt.Errorf("failed to add runtime volumes: %w", err)
	}

	return nil
}

// appendServiceAndRoute 添加 Service 和 HTTPRoute 到 k8s 对象列表
func (a *SingleNodeBuilder) appendServiceAndRoute(ctx *ServingContext, k8sObjs *[]types.WrappedK8sObject) error {
	// 只判断一次是否是 custom backend
	isCustomBackend := ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.IsCustomBackend()

	// 构建 Service
	var svc *k8score.Service
	if isCustomBackend {
		svc = BuildCustomService(ctx)
	} else {
		svc = BuildService(ctx)
	}
	*k8sObjs = append(*k8sObjs, types.WrappedK8sObject{
		Type:      types.JobK8sObjectTypeService,
		IsCrucial: false,
		K8sObject: svc,
	})

	// 如果是 custom backend，创建 HTTPRoute
	if isCustomBackend {
		httpRoute, err := BuildHTTPRoute(ctx)
		if err != nil {
			return fmt.Errorf("failed to build HTTPRoute: %w", err)
		}
		if httpRoute != nil {
			*k8sObjs = append(*k8sObjs, types.WrappedK8sObject{
				Type:      types.JobK8sObjectTypeHTTPRoute,
				IsCrucial: false,
				K8sObject: httpRoute,
			})
		}
	}

	return nil
}

// buildTemplateParams 构建模板渲染所需的参数
func (a *SingleNodeBuilder) buildTemplateParams(ctx *ServingContext) (map[string]any, error) {
	params, err := buildCommonParams(ctx)
	if err != nil {
		return nil, err
	}

	return params, nil
}
