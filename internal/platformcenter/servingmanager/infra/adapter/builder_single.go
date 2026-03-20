package adapter

import (
	"fmt"
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	k8sapps "k8s.io/api/apps/v1"
	k8score "k8s.io/api/core/v1"
	k8smeta "k8s.io/apimachinery/pkg/apis/meta/v1"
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

	// 添加 ConfigMap 并给 Deployment 配置 Volume 挂载
	a.appendConfigMapAndVolume(ctx, &k8sObjs, deployment)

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
	taskType := api.ServingTaskType(ctx.Task.TaskType)
	// APP 大类使用独立的应用模板目录
	if taskType.IsApp() {
		return "application/default"
	}
	// INFERENCE：根据是否使用了 custom_backend 选择模板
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

	// 仅 INFERENCE 类型需要模型存储（APP 类型 ModelStorage 为 nil）
	if ctx.ModelStorage != nil {
		if err := addModelStorage(ctx, container); err != nil {
			return fmt.Errorf("failed to fill model storage: %w", err)
		}
		deployment.Spec.Template.Spec.Volumes = append(
			deployment.Spec.Template.Spec.Volumes,
			ctx.ModelStorage.GetVolume(),
		)
	}

	// APP 持久存储
	if ctx.Task.ServingConfig != nil && ctx.Task.ServingConfig.CustomBackend != nil &&
		ctx.Task.ServingConfig.CustomBackend.EnableStorage {
		vol, mount, err := buildAppStorageVolumeAndMount(ctx)
		if err != nil {
			return fmt.Errorf("failed to build app storage volume: %w", err)
		}
		if vol != nil && mount != nil {
			deployment.Spec.Template.Spec.Volumes = append(deployment.Spec.Template.Spec.Volumes, *vol)
			container.VolumeMounts = append(container.VolumeMounts, *mount)
		}
	}

	if ctx.RequestsAccelerator("") {
		if err := addSharedMemoryVolume(ctx.GetSharedMemorySize(""), &deployment.Spec.Template.Spec); err != nil {
			return fmt.Errorf("failed to add shared memory volume: %w", err)
		}
	}

	if api.ServingTaskType(ctx.Task.TaskType).IsApp() {
		applyAppTmpVolumeDefaultSizeLimit(&deployment.Spec.Template.Spec)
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

	// 如果是 custom backend，创建 HTTPRoute（APP 自定义域名时可能多条）
	if isCustomBackend {
		httpRoutes, err := BuildHTTPRoute(ctx)
		if err != nil {
			return fmt.Errorf("failed to build HTTPRoute: %w", err)
		}
		for _, httpRoute := range httpRoutes {
			if httpRoute == nil {
				continue
			}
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

// appendConfigMapAndVolume 添加 ConfigMap 并给 Deployment 配置 Volume 挂载
func (a *SingleNodeBuilder) appendConfigMapAndVolume(
	ctx *ServingContext, k8sObjs *[]types.WrappedK8sObject, deployment *k8sapps.Deployment,
) {
	config := ctx.Task.ServingConfig
	if config == nil || config.CustomBackend == nil {
		return
	}
	content := config.CustomBackend.ConfigFileContent
	mountPath := config.CustomBackend.ConfigMountPath
	if content == "" || mountPath == "" {
		return
	}

	// 从 mountPath 中解析出目录名和文件名
	fileName := filepath.Base(mountPath)

	configMapName := deployment.Name + "-cfg"

	// 1. 生成 ConfigMap
	cm := &k8score.ConfigMap{
		TypeMeta: k8smeta.TypeMeta{
			APIVersion: "v1",
			Kind:       "ConfigMap",
		},
		ObjectMeta: k8smeta.ObjectMeta{
			Name:      configMapName,
			Namespace: ctx.Namespace,
			Labels:    deployment.Labels,
		},
		Data: map[string]string{
			fileName: content,
		},
	}

	*k8sObjs = append(*k8sObjs, types.WrappedK8sObject{
		Type:      types.JobK8sObjectTypeConfigMap,
		IsCrucial: false,
		K8sObject: cm,
	})

	// 2. 将 ConfigMap 挂载到 Deployment 的容器中
	volName := "app-config-vol"
	deployment.Spec.Template.Spec.Volumes = append(deployment.Spec.Template.Spec.Volumes, k8score.Volume{
		Name: volName,
		VolumeSource: k8score.VolumeSource{
			ConfigMap: &k8score.ConfigMapVolumeSource{
				LocalObjectReference: k8score.LocalObjectReference{Name: configMapName},
			},
		},
	})

	if len(deployment.Spec.Template.Spec.Containers) > 0 {
		container := &deployment.Spec.Template.Spec.Containers[0]
		container.VolumeMounts = append(container.VolumeMounts, k8score.VolumeMount{
			Name:      volName,
			MountPath: mountPath,
			SubPath:   fileName,
			ReadOnly:  true,
		})
	}
}
