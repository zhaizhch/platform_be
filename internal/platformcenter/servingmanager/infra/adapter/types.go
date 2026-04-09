package adapter

import (
	"fmt"
	"math"
	"strings"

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

// CustomAnnotationPrefix 自定义注解前缀
const CustomAnnotationPrefix = "custom.bjuci.io/"

// Prometheus annotations 用于 ServiceMonitor relabeling
const (
	// AnnotationPrometheusPort Prometheus metrics 端口
	AnnotationPrometheusPort = "prometheus.io/port"
	// AnnotationPrometheusPath Prometheus metrics 路径
	AnnotationPrometheusPath = "prometheus.io/path"
	// AnnotationPrometheusScheme Prometheus metrics scheme (http/https)
	AnnotationPrometheusScheme = "prometheus.io/scheme"
)

// 默认服务配置常量
const (
	// DefaultServicePort 默认服务端口
	DefaultServicePort = 8000
	// DefaultMetricsPath 默认 Metrics 路径
	DefaultMetricsPath = "/metrics"
	// DefaultHealthPath 默认健康检查路径
	DefaultHealthPath = "/health"
	// DefaultStartupTimeoutSec 默认启动超时时间（秒）
	DefaultStartupTimeoutSec = 300
	// DefaultGatewayInferPathPrefix 默认推理网关路径前缀
	DefaultGatewayInferPathPrefix = "/serving"
	// DefaultGatewayAppPathPrefix 默认应用网关路径前缀
	DefaultGatewayAppPathPrefix = "/apps"
)

// AppGatewayHTTPPathPrefix 返回 APP 在网关上的路径前缀（与 HTTPRoute 匹配前缀一致，不含业务 infer 后缀）。
func AppGatewayHTTPPathPrefix(taskType int32, taskID string) string {
	t := api.ServingTaskType(taskType)
	if !t.IsApp() {
		return ""
	}
	if seg := t.AppGatewayKindSegment(); seg != "" {
		return fmt.Sprintf("%s/%s/%s", DefaultGatewayAppPathPrefix, seg, taskID)
	}
	return fmt.Sprintf("%s/%s", DefaultGatewayAppPathPrefix, taskID)
}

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

	// 缓存运行时配置，避免重复计算
	runtimeConfig *RuntimeConfigResult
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

// RequestsAccelerator 该角色计算规格是否申请至少一张加速卡（无 GPU 时不应挂载 /dev/shm）。
func (c *ServingContext) RequestsAccelerator(role string) bool {
	rtRes := c.GetComputingResourceSpec(role)
	return rtRes != nil && rtRes.AcceleratorCount > 0
}

// RuntimeConfigResult 运行时配置解析结果
type RuntimeConfigResult struct {
	Image       string   // 容器镜像
	Command     []string // K8s container.command
	Args        []string // K8s container.args
	UserCommand string   // Launcher 模式下的用户命令（APP 可直接映射到 sh -c args）
	IsLauncher  bool     // 是否使用 Launcher 模式
}

// GetRuntimeConfig 获取运行时配置（带缓存，避免重复计算）
func (c *ServingContext) GetRuntimeConfig() *RuntimeConfigResult {
	if c.runtimeConfig == nil {
		c.runtimeConfig = c.resolveRuntimeConfig()
	}
	return c.runtimeConfig
}

// resolveRuntimeConfig 根据配置决定使用哪个镜像、启动命令和参数
// 支持两种模式：
//  1. Launcher 模式：若有 runtime launcher（如 dlserv.sh）则只设 Command；仅非 APP 会注入 DL_USER_CMD。
//     APP 且无 launcher 时则 Command=/bin/sh -c、Args=user_command，与模板一致。
//  2. Entrypoint 模式：直接使用 K8s 的 command/args，绕过 launcher
func (c *ServingContext) resolveRuntimeConfig() *RuntimeConfigResult {
	result := &RuntimeConfigResult{
		Image:      "",
		IsLauncher: true, // 默认使用 Launcher 模式
	}

	// 如果 RuntimeSpec 存在，使用其配置
	if c.RuntimeSpec != nil {
		result.Image = c.RuntimeSpec.Image
		// 默认使用 runtime definition 中的 launcher
		if c.RuntimeSpec.Launcher != "" {
			result.Command = []string{c.RuntimeSpec.Launcher}
		}
	}

	// 如果指定了 RuntimeImage，覆盖镜像
	if c.Task.ServingConfig != nil && c.Task.ServingConfig.CustomBackend != nil &&
		c.Task.ServingConfig.CustomBackend.RuntimeImage != "" {
		result.Image = c.Task.ServingConfig.CustomBackend.RuntimeImage
	}

	// 处理自定义后端的启动配置
	if c.Task.ServingConfig != nil && c.Task.ServingConfig.CustomBackend != nil {
		cb := c.Task.ServingConfig.CustomBackend

		if cb.IsEntrypointMode() {
			// Entrypoint 模式：直接使用 K8s command/args
			result.IsLauncher = false
			result.Command = cb.Entrypoint.Command
			result.Args = cb.Entrypoint.Args
		} else if cb.IsLauncherMode() {
			// Launcher 模式：用户命令通过环境变量传递
			result.IsLauncher = true
			result.UserCommand = cb.UserCommand
		}
		// 注意：如果既不是 Entrypoint 模式也不是 Launcher 模式，保持默认的 IsLauncher=true
		// 但 UserCommand 为空，所以不会注入 DL_USER_CMD
	}

	// APP 模板：无 runtime launcher（Command 未设置）且为 launcher 模式并有 user_command 时，
	// 使用 container_command=[/bin/sh,-c]、container_args=[脚本]，与 application/default.yaml 一致，不依赖 $DL_USER_CMD 展开。
	if c.Task != nil && api.ServingTaskType(c.Task.TaskType).IsApp() && result.IsLauncher &&
		strings.TrimSpace(result.UserCommand) != "" && len(result.Command) == 0 {
		result.Command = []string{"/bin/sh", "-c"}
		result.Args = []string{result.UserCommand}
	}

	return result
}

// ServingTaskBuilder is implemented by each deploy mode.
type ServingTaskBuilder interface {
	// BuildObjects returns all k8s objects needed for this task.
	BuildObjects(ctx *ServingContext) ([]types.WrappedK8sObject, error)
}

func needsServingModelStorage(task *api.ServingTaskPO) bool {
	if task == nil || task.ModelInfo == nil {
		return false
	}
	tt := api.ServingTaskType(task.TaskType)
	if tt.IsInference() {
		return true
	}
	return tt.UsesInternalAppControlPlaneRestrictions() && !task.ModelInfo.IsZero()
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
		// 从 CommonConfig 中设置 Namespace
		if ctx.CommonCfg != nil && ctx.CommonCfg.Dataplane.Namespace != "" {
			ctx.Namespace = ctx.CommonCfg.Dataplane.Namespace
		}
	}

	// 创建模型存储：INFERENCE；或内部 APP 且绑定了真实 model（id+revision）
	if needsServingModelStorage(task) {
		ms, err := createModelStorage(task)
		if err != nil {
			return nil, nil, err
		}
		ctx.ModelStorage = ms
	}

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
