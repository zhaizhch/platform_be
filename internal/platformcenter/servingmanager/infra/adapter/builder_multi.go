package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	orchestration "github.com/vllm-project/aibrix/api/orchestration/v1alpha1"
	"go.uber.org/zap"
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
	// 构建模板参数
	params, err := a.buildTemplateParams(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to build template params: %w", err)
	}

	// 使用runtime factory生成RayCluster
	RayClusterObj, err := a.factory.GenerateCR("dl-inference/distributed", MultiNodeAdapterName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to generate RayClusterFleet skeleton from template: %w", err)
	}

	RayCluster, ok := RayClusterObj.(*orchestration.RayClusterFleet)
	if !ok {
		return nil, fmt.Errorf("generated object is not a RayClusterFleet")
	}
	// 设置namespace
	RayCluster.Namespace = ctx.Namespace

	// 添加运行时环境变量
	err = addRuntimeEnv(ctx, &RayCluster.Spec.Template.Spec.HeadGroupSpec.Template.Spec.Containers[0], "")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime env: %w", err)
	}
	err = addRuntimeEnv(ctx, &RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Template.Spec.Containers[0], "")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime env: %w", err)
	}

	// 添加资源请求和限制
	err = addRuntimeResources(ctx, &RayCluster.Spec.Template.Spec.HeadGroupSpec.Template.Spec.Containers[0], "")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime resources: %w", err)
	}
	err = addRuntimeResources(ctx, &RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Template.Spec.Containers[0], "")
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime resources: %w", err)
	}
	// 设置每个实例的nodes数量（header默认占一个， 所以worker应该是总副本数-1）
	workerReplicas := ctx.Task.Resources.Resource.Nodes - 1
	RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Replicas = &workerReplicas

	// 填充模型存储
	err = addModelStorage(ctx, &RayCluster.Spec.Template.Spec.HeadGroupSpec.Template.Spec.Containers[0])
	if err != nil {
		return nil, fmt.Errorf("failed to fill model storage: %w", err)
	}
	err = addModelStorage(ctx, &RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Template.Spec.Containers[0])
	if err != nil {
		return nil, fmt.Errorf("failed to fill model storage: %w", err)
	}

	// 添加模型存储 volume 到 pod spec
	if ctx.ModelStorage != nil {
		RayCluster.Spec.Template.Spec.HeadGroupSpec.Template.Spec.Volumes = append(
			RayCluster.Spec.Template.Spec.HeadGroupSpec.Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(),
		)
		RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Template.Spec.Volumes = append(
			RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(),
		)
	}

	// 添加共享内存 volume 到 pod spec
	err = addSharedMemoryVolume(ctx.GetSharedMemorySize(""),
		&RayCluster.Spec.Template.Spec.HeadGroupSpec.Template.Spec,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to add shared memory volume in head group: %w", err)
	}
	err = addSharedMemoryVolume(ctx.GetSharedMemorySize(""),
		&RayCluster.Spec.Template.Spec.WorkerGroupSpecs[0].Template.Spec,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to add shared memory volume in worker group: %w", err)
	}

	// 设置实例数量
	RayCluster.Spec.Replicas = &ctx.Task.DesiredReplicas

	// FIXME: 打印RayCluster JSON (测试完删除)
	_ = printObjectJSON(RayCluster, types.JobK8sObjectTypeRayClusterFleet)

	// Crucial对象构建完毕
	k8sObjs := []types.WrappedK8sObject{
		{
			Type:      types.JobK8sObjectTypeRayClusterFleet,
			IsCrucial: true,
			K8sObject: RayCluster,
		},
	}

	// 构建Service
	svc := BuildService(RayCluster.Namespace, RayCluster.Name, servedModelName(ctx.Task))
	k8sObjs = append(k8sObjs, types.WrappedK8sObject{
		Type:      types.JobK8sObjectTypeService,
		IsCrucial: false,
		K8sObject: svc,
	})

	// 打印Service对象
	if err := printObjectJSON(svc, "Service"); err != nil {
		zap.S().Errorf("Failed to print service JSON: %v", err)
	}

	return k8sObjs, nil
}

// buildTemplateParams 构建模板渲染所需的参数
func (a *MultiNodeBuilder) buildTemplateParams(ctx *ServingContext) (map[string]any, error) {
	params, err := buildCommonParams(ctx)
	if err != nil {
		return nil, err
	}

	return params, nil
}
