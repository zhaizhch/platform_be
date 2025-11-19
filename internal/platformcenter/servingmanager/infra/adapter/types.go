// Package adapter provides a k8s objects adapter for ServingTask.
package adapter

import (
	"fmt"
	"math"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
)

const (
	// SingleNodeAdapterName is the adapter name of single node deployment for inference
	SingleNodeAdapterName = types.RuntimeTypeInfer + "-single"
	// MultiNodeAdapterName is the adapter name of multi nodes deployment for inference
	MultiNodeAdapterName = types.RuntimeTypeInfer + "-multi"
	// PDSeparationAdapterName is the adapter name of pd separated deployment for inference
	PDSeparationAdapterName = types.RuntimeTypeInfer + "-xpyd"
)

// 运行时环境变量名 （Launcher脚本需要）
const (
	// 运行时conda的HOME目录
	RuntimeEnvNameCondaHome = "DL_CONDA_HOME"
	// 运行时conda的env名称
	RuntimeEnvNameCondaEnvName = "DL_CONDA_ENV_NAME"
	// 运行时推理后端 （目前默认支持vLLM）
	RuntimeEnvNameInferBackend = "DL_INFER_BACKEND"
	// 运行时POD内的加速卡数量
	RuntimeEnvNameInferNunProcs = "DL_INFER_NPROCS"
	// 运行时推理加速器 （加速卡的vendor）
	RuntimeEnvNameInferAccellerator = "DL_INFER_ACCEL"
	// 运行时推理参数
	RuntimeEnvNameInferParams = "DL_INFER_PARAMS"
)

const (
	// DefaultModelMountPath is the default mount path for model
	DefaultModelMountPath = "/workspace/model"

	// AttrModelMountPath is the attribute name of model mount path
	AttrModelMountPath = "model_mount_path"

	// AttrStoragePath is the attribute name of storage path
	AttrStoragePath = "storage_path"
)

// ServingContext aggregates required data for building k8s objects
// for a serving task. It decouples adapters from direct dependencies.
type ServingContext struct {
	Namespace    string
	ModelStorage *runtime.ModelStorage
	Task         *api.ServingTaskPO
	RuntimeSpec  *runtimemanager.RuntimeSpec

	ResourceMetaMap *types.AcceleratorResourceMap
	InferCenterCfg  *config.InferCenterConfig
	CommonCfg       *config.CommonConfig
}

// GetResourceMeta returns the resource meta for the given machine model.
// If the machine model is empty, then return the first resource meta.
// If not found, then return nil.
func (c *ServingContext) GetResourceMeta(mmodel string) *types.AcceleratorResourceMeta {
	if c.ResourceMetaMap == nil {
		return nil
	}

	if mmodel == "" {
		for _, meta := range *c.ResourceMetaMap {
			return meta
		}
		return nil
	}
	return (*c.ResourceMetaMap)[mmodel]
}

// GetComputingResourceSpec 获取指定角色的计算资源规格
func (c *ServingContext) GetComputingResourceSpec(role string) *commonapi.ComputingResourceSpec {
	if c.Task == nil || c.Task.Resources == nil {
		return nil
	}

	if c.Task.Resources.Resource != nil {
		return c.Task.Resources.Resource.ResourcePerNode
	}

	if c.Task.Resources.Roleset != nil {
		if role == "prefill" {
			return c.Task.Resources.Roleset.Prefill.ResourcePerNode
		}
		if role == "decode" {
			return c.Task.Resources.Roleset.Decoder.ResourcePerNode
		}
	}

	return nil
}

// GetUserEnvs 获取用户环境变量(目前没有按role来设置)
func (c *ServingContext) GetUserEnvs() map[string]string {
	return c.Task.ServingConfig.UserEnvs
}

// GetSharedMemorySize 推测指定角色的共享内存大小
func (c *ServingContext) GetSharedMemorySize(role string) int64 {
	rtRes := c.GetComputingResourceSpec(role)
	if rtRes == nil {
		return 0 // 意味着不添加size限制
	}

	// 内存的一半
	return int64(math.Ceil(float64(rtRes.HostMemMiB/2))) * 1024 * 1024 // MiB to Bytes
}

// ServingTaskBuilder is implemented by each deploy mode.
type ServingTaskBuilder interface {
	// BuildObjects returns all k8s objects needed for this task.
	BuildObjects(ctx *ServingContext) ([]types.WrappedK8sObject, error)
}

// NewBuilder creates a new builder for the given task.
func NewBuilder(
	factory *runtime.FactoryWithAdapter,
	runtimeSpec *runtimemanager.RuntimeSpec,
	resourceMetaMap *types.AcceleratorResourceMap,
	task *api.ServingTaskPO,
) (ServingTaskBuilder, *ServingContext, error) {
	if task == nil {
		return nil, nil, fmt.Errorf("nil task")
	}

	ctx := &ServingContext{
		Task:            task,
		RuntimeSpec:     runtimeSpec,
		ResourceMetaMap: resourceMetaMap,
	}

	// 加载配置
	cfg := config.GetConfig()
	if cfg != nil {
		ctx.InferCenterCfg = &cfg.InferCenter
		ctx.CommonCfg = &cfg.Common
	}

	// 创建模型存储
	ms, err := createModelStorage(task)
	if err != nil {
		return nil, nil, err
	}
	ctx.ModelStorage = ms

	// select adapter by deploy mode
	switch api.ServingDeployMode(task.DeployMode) {
	case api.ServingDeployModeSingleCPU, api.ServingDeployModeSingle:
		return NewSingleNodeBuilder(factory), ctx, nil
	case api.ServingDeployModeMulti:
		return NewMultiNodeBuilder(factory), ctx, nil
	case api.ServingDeployModeXpYdMulti, api.ServingDeployModeXpYdPool:
		return NewPDSeparationBuilder(factory), ctx, nil
	default:
		return nil, nil, fmt.Errorf("unsupported deploy mode: %v", task.DeployMode)
	}
}

// RegisterServingAdapters 注册serving相关的适配器到factory中
func RegisterServingAdapters(factory *runtime.FactoryWithAdapter) {
	factory.RegisterAdapter(SingleNodeAdapterName, NewDeploymentAdapter())
	factory.RegisterAdapter(MultiNodeAdapterName, NewRayClusterAdapter())
	factory.RegisterAdapter(PDSeparationAdapterName, NewStormServiceAdapter())
}
