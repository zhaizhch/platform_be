package adapter

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"

	"go.uber.org/zap"
	k8sapps "k8s.io/api/apps/v1"
	k8score "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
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
func (a *SingleNodeBuilder) BuildObjects(ctx *ServingContext) ([]domain.WrappedK8sObject, error) {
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

	err = a.fillRuntimeEnv(ctx, &deployment.Spec.Template.Spec.Containers[0])
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime env: %w", err)
	}

	err = a.fillRuntimeResources(ctx, &deployment.Spec.Template.Spec.Containers[0])
	if err != nil {
		return nil, fmt.Errorf("failed to fill runtime resources: %w", err)
	}

	// 填充模型存储
	err = a.fillModelStorage(ctx, &deployment.Spec.Template.Spec.Containers[0])
	if err != nil {
		return nil, fmt.Errorf("failed to fill model storage: %w", err)
	}

	// 添加模型存储 volume 到 pod spec
	if ctx.ModelStorage != nil {
		deployment.Spec.Template.Spec.Volumes = append(
			deployment.Spec.Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(), // 使用 GetVolume() 方法而不是直接访问 ModelVolume 字段
		)
	}

	// Crucial对象构建完毕
	k8sObjs := []domain.WrappedK8sObject{
		{
			Type:      domain.JobK8sObjectTypeDeployment,
			IsCrucial: true,
			K8sObject: deployment,
		},
	}

	// 构建Service
	svc := BuildService(deployment.Namespace, deployment.Name, servedModelName(ctx.Task))
	k8sObjs = append(k8sObjs, domain.WrappedK8sObject{
		Type:      domain.JobK8sObjectTypeService,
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

// fillRuntimeEnv 填充运行时环境变量
func (a *SingleNodeBuilder) fillRuntimeEnv(ctx *ServingContext, c *k8score.Container) error {
	if c == nil || ctx == nil {
		// 如果容器或ServingContext为空，则不填充环境变量
		return nil
	}

	if c.Env == nil {
		c.Env = []k8score.EnvVar{}
	}

	c.Env = append(c.Env,
		k8score.EnvVar{
			Name:  RuntimeEnvNameInferBackend,
			Value: "vllm",
		},
		k8score.EnvVar{
			Name:  RuntimeEnvNameInferNunProcs,
			Value: fmt.Sprintf("%d", ctx.Task.Resources.Resource.ResourcePerNode.AcceleratorCount),
		},
	)

	// 如果资源元数据不为空，则添加加速卡vendor环境变量
	if meta := ctx.GetResourceMeta(""); meta != nil {
		c.Env = append(c.Env, k8score.EnvVar{
			Name:  RuntimeEnvNameInferAccellerator,
			Value: meta.AcceleratorVendor,
		})
	}

	inferParams, err := generateVLLMParams(ctx.Task.ServingConfig)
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

// fillRuntimeResources 构建资源请求和限制
func (a *SingleNodeBuilder) fillRuntimeResources(ctx *ServingContext, c *k8score.Container) error {
	if c == nil || ctx == nil {
		return fmt.Errorf("ServingContext or Container is nil")
	}

	if ctx.Task == nil ||
		ctx.Task.Resources == nil ||
		ctx.Task.Resources.Resource == nil ||
		ctx.Task.Resources.Resource.ResourcePerNode == nil {
		return fmt.Errorf("Task or Resources of Task is nil")
	}

	rtRes := ctx.Task.Resources.Resource.ResourcePerNode

	// 设置基础资源请求和限制
	c.Resources = k8score.ResourceRequirements{
		Requests: k8score.ResourceList{
			k8score.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", rtRes.CPUCores*1000)),
			k8score.ResourceMemory: resource.MustParse(fmt.Sprintf("%dGi", rtRes.HostMemMiB/1024)),
		},
		Limits: k8score.ResourceList{
			k8score.ResourceCPU:    resource.MustParse(fmt.Sprintf("%dm", rtRes.CPUCores*1000)),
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
	}

	return nil
}

// fillModelStorage 填充模型存储配置
func (a *SingleNodeBuilder) fillModelStorage(ctx *ServingContext, c *k8score.Container) error {
	if ctx.ModelStorage == nil {
		return fmt.Errorf("model storage is nil")
	}

	// 添加 volume mount 到容器
	if err := addModelStorage(ctx, c); err != nil {
		return fmt.Errorf("failed to add model storage to container: %w", err)
	}

	return nil
}
