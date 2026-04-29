package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
	k8score "k8s.io/api/core/v1"
)

// MultiNodeBuilder implements ServingTaskBuilder for multi-node RayClusters.
type MultiNodeBuilder struct {
	factory *runtime.FactoryWithAdapter
}

// NewMultiNodeBuilder 创建新的MultiNodeBuilder实例
func NewMultiNodeBuilder(factory *runtime.FactoryWithAdapter) *MultiNodeBuilder {
	return &MultiNodeBuilder{
		factory: factory,
	}
}

// BuildObjects creates all k8s objects needed for a multi-node serving task.
func (a *MultiNodeBuilder) BuildObjects(ctx *ServingContext) ([]types.WrappedK8sObject, error) {
	// 1. 构建模板参数并生成RayCluster骨架
	params, err := a.buildTemplateParams(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to build template params: %w", err)
	}

	RayClusterObj, err := a.factory.GenerateCR("dl-inference/distributed", MultiNodeAdapterName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate RayClusterFleet skeleton from template: %w", err)
	}

	RayCluster, ok := RayClusterObj.(*orchestration.RayClusterFleet)
	if !ok {
		return nil, fmt.Errorf("generated object is not a RayClusterFleet")
	}
	RayCluster.Namespace = ctx.Namespace

	// 如果用户自定义了ray版本，则从Task的UserEnv中DL_RAY_VERSION中获得
	if ctx.Task.ServingConfig != nil && len(ctx.Task.ServingConfig.UserEnvs) > 0 {
		if version, ok := ctx.Task.ServingConfig.UserEnvs["DL_RAY_VERSION"]; ok {
			RayCluster.Spec.Template.Spec.RayVersion = version
		}
	}

	// 2. 配置HeadGroup
	if err := a.configureGroup(ctx, &RayCluster.Spec.Template.Spec.HeadGroupSpec.Template, "head"); err != nil {
		return nil, fmt.Errorf("failed to configure head group: %w", err)
	}

	// 3. 配置WorkerGroup
	if err := a.configureGroup(ctx, &RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Template, "worker"); err != nil {
		return nil, fmt.Errorf("failed to configure worker group: %w", err)
	}

	// 4. 设置worker副本数（header默认占一个，所以worker应该是总副本数-1）
	workerReplicas := ctx.Task.Resources.Resource.Nodes - 1
	RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Replicas = &workerReplicas
	RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].MinReplicas = &workerReplicas
	RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].MaxReplicas = &workerReplicas

	// 设置priorityClassName（已经在template里设置了，这里不需要再设置）

	// 5. 设置实例数量
	RayCluster.Spec.Replicas = &ctx.Task.DesiredReplicas

	// FIXME: 打印RayCluster JSON (测试完删除)
	_ = printObjectJSON(RayCluster, types.JobK8sObjectTypeRayClusterFleet)

	// 6. 构建K8s对象列表
	k8sObjs := []types.WrappedK8sObject{
		{
			Type:      types.JobK8sObjectTypeRayClusterFleet,
			IsCrucial: true,
			K8sObject: RayCluster,
		},
	}

	// 7. 分布式的也需要创建Service，仅包括ray.io/node-type=head的节点
	svc := BuildService(ctx)
	svc.Spec.Selector["ray.io/node-type"] = "head"
	k8sObjs = append(k8sObjs, types.WrappedK8sObject{
		Type:      types.JobK8sObjectTypeService,
		IsCrucial: false,
		K8sObject: svc,
	})

	return k8sObjs, nil
}

// configureGroup 配置单个组的容器和Pod规格
func (a *MultiNodeBuilder) configureGroup(
	ctx *ServingContext,
	template *k8score.PodTemplateSpec,
	group string,
) error {
	podSpec := &template.Spec
	if len(podSpec.Containers) == 0 {
		return fmt.Errorf("pod spec has no containers")
	}
	container := &podSpec.Containers[0]

	// 添加运行时环境变量
	if err := addRuntimeEnv(ctx, container, group); err != nil {
		return fmt.Errorf("failed to add runtime env: %w", err)
	}

	// 添加资源请求和限制
	if err := addRuntimeResources(ctx, container, group); err != nil {
		return fmt.Errorf("failed to add runtime resources: %w", err)
	}

	// 填充模型存储
	if err := addModelStorage(ctx, container); err != nil {
		return fmt.Errorf("failed to add model storage: %w", err)
	}

	// 添加模型存储volume到pod spec
	if ctx.ModelStorage != nil {
		podSpec.Volumes = append(podSpec.Volumes, ctx.ModelStorage.GetVolume())
	}

	// 仅申请 GPU 时挂载 /dev/shm（CPU 推理无需 dshm）
	if ctx.RequestsAccelerator(group) {
		if err := addSharedMemoryVolume(ctx.GetSharedMemorySize(group), podSpec); err != nil {
			return fmt.Errorf("failed to add shared memory volume: %w", err)
		}
	}

	// 添加节点亲和性
	if err := addNodeAffinity(ctx, template, group); err != nil {
		return fmt.Errorf("failed to add node affinity: %w", err)
	}

	return nil
}

// buildTemplateParams 构建模板渲染所需的参数
func (a *MultiNodeBuilder) buildTemplateParams(ctx *ServingContext) (map[string]any, error) {
	params, err := buildCommonParams(ctx)
	if err != nil {
		return nil, err
	}

	return params, nil
}
