package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path"
	"strings" // 添加 strings 包导入
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/dataplane"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api/helper"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/adapter"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/fsm"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/repo"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	lru "github.com/hashicorp/golang-lru/v2"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"k8s.io/apimachinery/pkg/util/validation"
)

// ServingTaskMgr 服务服务
type servingTaskMgr struct {
	db *gorm.DB // 需要保留数据库对象，用于开启复杂事务

	taskRepo     repo.ServingTaskRepoInterface     // 在线推理任务管理的数据库访问层
	svcRepo      repo.InferServiceRepoInterface    // 已发布的推理服务管理的数据库访问层
	instanceRepo repo.ServingInstanceRepoInterface // 推理服务实例管理的数据库访问层
	eventRepo    repo.InferServingEventRepoInterface
	client       client.ExternalClient       // 外部服务客户端（用于调用外部服务）
	factory      *runtime.FactoryWithAdapter // 运行时模板工厂
	cfg          *config.Configuration       // 配置信息

	resMetaCache *lru.Cache[string, *types.AcceleratorResourceMeta] // 机型 -> 加速卡资源元信息
}

// NewServingTaskMgr 创建在线推理任务管理器
func NewServingTaskMgr(
	db *gorm.DB,
	client client.ExternalClient,
	factory *runtime.FactoryWithAdapter,
) ServingTaskUsecase {
	return &servingTaskMgr{
		db:           db,
		taskRepo:     repo.NewServingTaskRepo(),
		svcRepo:      repo.NewInferServiceRepo(),
		instanceRepo: repo.NewServingInstanceRepo(),
		eventRepo:    repo.NewInferServingEventRepo(),
		client:       client,
		factory:      factory,
		cfg:          config.GetConfig(),
	}
}

// InitResourceMap 初始化加速卡资源元信息缓存
func (s *servingTaskMgr) InitResourceMap(ctx context.Context) error {
	// 1. 创建cache (后续配置文件调整大小)
	cacheSize := int(api.AcceleratorCacheSize)

	cache, err := lru.New[string, *types.AcceleratorResourceMeta](cacheSize)
	if err != nil {
		return fmt.Errorf("failed to create cache for ResourceMeta: %w", err)
	}

	// 2. 获取QM的资源元信息(所有带加速卡的资源)
	header := util.CreateServiceHeader()
	metaMap, err := s.client.GetAcceleratorResourceMeta(ctx, header, "")
	if err == nil {
		// 添加资源元信息到LRU缓存，不超过缓存大小限制
		addedCount := 0
		for machineModel, meta := range metaMap {
			if addedCount >= cacheSize {
				break // 已达到缓存大小限制，停止添加
			}
			cache.Add(machineModel, meta)
			addedCount++
		}
		zap.S().Infof("initialized resource map with %d machine models", addedCount)
	} else {
		zap.S().Warnf("failed to initialized resource map: %v", err)
	}

	// 缓存到cache中
	s.resMetaCache = cache

	return nil
}

// validateAndComplete 新建或更新在线推理任务时，检查和完善配置。
//
// 两条主链共享子步骤（均可能涉及 custom_backend）：
//   - INFERENCE：preCheckModel → preCheckRuntime（资源/配额 → serving_config 参数 → validateCustomBackend → 选 runtime → validateRuntimeAndPlatformImageRef）→ 配置文件挂载校验
//   - APP：App 专用补全/扩展校验 → 资源 → 配额预检（与 INFERENCE 同）→ validateRuntimeAndPlatformImageRef
//     其中 validateServingConfigParams、validateCustomBackend 在双方与 INFERENCE 对齐，避免 APP 漏检 runtime_params/vllm_params 互斥等。
func (s *servingTaskMgr) validateAndComplete(ctx context.Context, task *api.ServingTaskPO) error {
	taskType := api.ServingTaskType(task.TaskType)

	if taskType.IsApp() {
		// APP 大类：禁止 model_id，要求 custom_backend
		return s.validateAndCompleteApp(ctx, task)
	}

	// INFERENCE 大类（含兼容 0 值）：保持原有逻辑
	return s.validateAndCompleteInference(ctx, task)
}

// validateAndCompleteInference INFERENCE 大类的校验与补全（原有逻辑）
func (s *servingTaskMgr) validateAndCompleteInference(ctx context.Context, task *api.ServingTaskPO) error {
	// 必须先获得模型类型,并填充到task中
	if err := s.preCheckModel(ctx, task); err != nil {
		return err
	}
	// 适配运行时
	if err := s.preCheckRuntime(ctx, task); err != nil {
		return err
	}
	// INFERENCE 场景同样允许使用 custom_backend 的配置文件挂载
	servingConfig := s.ensureServingConfig(task)
	return validateCustomBackendConfigFile(servingConfig)
}

// validateAndCompleteApp APP 大类的校验与补全
//
//nolint:gocyclo // APP 校验步骤多为顺序预检与补全，拆分会打断与 validateAndCompleteInference 的对照阅读
func (s *servingTaskMgr) validateAndCompleteApp(ctx context.Context, task *api.ServingTaskPO) error {
	tt := api.ServingTaskType(task.TaskType)
	servingConfig := s.ensureServingConfig(task)

	if tt.IsGeneralApp() {
		if task.ModelInfo != nil && !task.ModelInfo.IsZero() {
			return api.NewErrValidation("model_id", "model_id is not allowed for general APP task type")
		}
		task.ModelInfo = nil
	}

	if tt.UsesInternalAppControlPlaneRestrictions() {
		if strings.TrimSpace(servingConfig.RuntimeName) == "" {
			return api.NewErrValidation(
				"serving_config.runtime_name",
				"runtime_name is required for internal APP task types (200/210)",
			)
		}
	} else if servingConfig.RuntimeName == "" {
		servingConfig.RuntimeName = api.RuntimeNameAppDefault
	}
	if servingConfig.CustomBackend == nil {
		return api.NewErrValidation(
			"serving_config.custom_backend",
			"custom_backend is required for APP task type",
		)
	}
	if err := validateServingConfigParams(servingConfig); err != nil {
		return err
	}
	if err := s.validateCustomBackend(servingConfig, task.DeployMode, task.TaskType); err != nil {
		return err
	}

	if err := s.resolveAppModelInfoForValidate(ctx, tt, task); err != nil {
		return err
	}

	if servingConfig.CustomBackend.AuthMode == "" {
		servingConfig.CustomBackend.AuthMode = "passthrough"
	}

	if servingConfig.CustomBackend.InferPath == "" {
		servingConfig.CustomBackend.InferPath = "/"
	}

	if api.ServingTaskType(task.TaskType) == api.ServingTaskTypeAppInternalJupyter &&
		servingConfig.CustomBackend.GatewayStripPrefix == nil {
		v := false
		servingConfig.CustomBackend.GatewayStripPrefix = &v
	}

	s.applyAppDedicatedHostname(task)
	normalizeAppBindHostnamePersist(task)

	if err := s.validateAppServingConfigExtensions(ctx, servingConfig, task); err != nil {
		return err
	}

	if err := s.preCheckDeployModeAndResources(task); err != nil {
		return err
	}

	// 与 preCheckRuntime 一致：先 header 与配额预检，再 DB Runtime + 平台镜像 UUID
	header, err := s.mustHeaderFromContext(ctx)
	if err != nil {
		return err
	}
	if err := s.preCheckQuota(ctx, header, task); err != nil {
		return err
	}
	return s.validateRuntimeAndPlatformImageRef(ctx, header, tt, servingConfig)
}

func appServedNameSuffixFromTaskID(task *api.ServingTaskPO) string {
	taskIDStr := task.ID.String()
	if len(taskIDStr) >= 8 {
		return taskIDStr[len(taskIDStr)-8:]
	}
	return taskIDStr
}

func (s *servingTaskMgr) resolveAppModelInfoForValidate(
	ctx context.Context,
	tt api.ServingTaskType,
	task *api.ServingTaskPO,
) error {
	suffix := appServedNameSuffixFromTaskID(task)
	name := "app-" + suffix
	if !tt.UsesInternalAppControlPlaneRestrictions() {
		task.ModelInfo = &api.ModelInfo{ServedName: name}
		return nil
	}
	if task.ModelInfo != nil && !task.ModelInfo.IsZero() {
		return s.preCheckModel(ctx, task)
	}
	task.ModelInfo = &api.ModelInfo{ServedName: name}
	return nil
}

// normalizeAppBindHostnamePersist APP：未显式设置 bind 时持久化为 false（默认不自动分配子域名）。
func normalizeAppBindHostnamePersist(task *api.ServingTaskPO) {
	if task == nil || task.ServingConfig == nil || task.ServingConfig.CustomBackend == nil {
		return
	}
	if !api.ServingTaskType(task.TaskType).IsApp() {
		return
	}
	cb := task.ServingConfig.CustomBackend
	if cb.BindAppDedicatedHostname == nil {
		t := false
		cb.BindAppDedicatedHostname = &t
	}
}

// applyAppDedicatedHostname 根据稳定的服务任务 ID 与 Dataplane.Endpoint 生成 APP 专用 FQDN（写入 AppHostname，对应 proto app_hostname）。
func (s *servingTaskMgr) applyAppDedicatedHostname(task *api.ServingTaskPO) {
	if task == nil || task.ServingConfig == nil || task.ServingConfig.CustomBackend == nil {
		return
	}
	cb := task.ServingConfig.CustomBackend
	if s.cfg == nil || strings.TrimSpace(s.cfg.Common.Dataplane.Endpoint) == "" {
		cb.AppHostname = ""
		return
	}
	bind := false
	if cb.BindAppDedicatedHostname != nil && *cb.BindAppDedicatedHostname {
		bind = true
	}
	if !bind {
		cb.AppHostname = ""
		return
	}
	cb.AppHostname = dataplane.AppDedicatedHostnameFQDN(task.ID, s.cfg.Common.Dataplane.Endpoint)
}

// validateAppServingConfigExtensions 校验 APP custom_backend 扩展项（端口、存储、配置文件、自动生成的访问域名）。
func (s *servingTaskMgr) validateAppServingConfigExtensions(
	ctx context.Context,
	servingConfig *api.ServingConfig,
	task *api.ServingTaskPO,
) error {
	cb := servingConfig.CustomBackend
	if err := validateAppAuthBypassPathPrefixes(cb); err != nil {
		return err
	}
	if err := validateAppEphemeralStorageLimitGiB(cb); err != nil {
		return err
	}
	if err := validateExtraServicePorts(cb); err != nil {
		return err
	}
	if err := s.validateAppMountsAndDatasets(ctx, task, servingConfig); err != nil {
		return err
	}
	if err := validateCustomBackendConfigFile(servingConfig); err != nil {
		return err
	}
	if cb != nil && cb.AppHostname != "" {
		host, err := validateAppHostname(cb.AppHostname)
		if err != nil {
			return err
		}
		cb.AppHostname = host
		otherID, err := s.taskRepo.FindTaskIDByAppHostname(ctx, s.db, host, task.ID)
		if err != nil {
			return err
		}
		if !otherID.IsEmpty() {
			return api.NewErrConflict(
				fmt.Sprintf("app_hostname %q is already used by another serving task", host),
			)
		}
	}
	return nil
}

func validateAppAuthBypassPathPrefixes(cb *api.CustomBackendConfig) error {
	if cb == nil || len(cb.AuthBypassPathPrefixes) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(cb.AuthBypassPathPrefixes))
	normalized := make([]string, 0, len(cb.AuthBypassPathPrefixes))
	for _, raw := range cb.AuthBypassPathPrefixes {
		p := strings.TrimSpace(raw)
		if p == "" {
			return api.NewErrValidation(
				"serving_config.custom_backend.auth_bypass_path_prefixes",
				"path prefix cannot be empty",
			)
		}
		if !strings.HasPrefix(p, "/") {
			return api.NewErrValidation(
				"serving_config.custom_backend.auth_bypass_path_prefixes",
				"path prefix must start with '/'",
			)
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		normalized = append(normalized, p)
	}
	cb.AuthBypassPathPrefixes = normalized
	return nil
}

func validateAppEphemeralStorageLimitGiB(cb *api.CustomBackendConfig) error {
	if cb == nil || cb.EphemeralStorageLimitGiB == 0 {
		return nil
	}
	if cb.EphemeralStorageLimitGiB < 1 || cb.EphemeralStorageLimitGiB > 10 {
		return api.NewErrValidation(
			"serving_config.custom_backend.ephemeral_storage_limit_gib",
			"ephemeral_storage_limit_gib must be in [1, 10] GiB (maps to K8s ephemeral-storage request/limit)",
		)
	}
	return nil
}

// preCheckModel 校验modelID,modelRevision
func (s *servingTaskMgr) preCheckModel(ctx context.Context, task *api.ServingTaskPO) error {
	// 1. 参数校验 - 使用更具体的错误类型
	if task == nil {
		return api.NewErrInternalWithMessage("task cannot be nil")
	}

	if task.ModelInfo == nil {
		return api.NewErrValidation("modelInfo", "model info cannot be nil")
	}

	if task.ModelInfo.ID.IsEmpty() || task.ModelInfo.Revision.IsEmpty() {
		return api.NewErrValidation("modelInfo", "model ID and revision cannot be empty")
	}

	// 2. 客户端校验 - 使用更具体的错误类型
	if s.client == nil {
		return api.NewErrInternalWithMessage("external client not initialized")
	}

	// 3. 获取header - 添加错误处理
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return api.NewErrInternalWithMessage("header not found in context")
	}

	// 4. 查询模型信息 - 直接传递指针，避免不必要的变量
	modelInfo, err := s.client.GetModelAndRevision(ctx, header, &task.ModelInfo.ID, &task.ModelInfo.Revision)
	if err != nil {
		return err
	}

	// 5. 处理 ServedName：从原始字符串中提取最后一个/之后的内容，拼接task UUID
	modelInfo.ServedName = s.processServedName(modelInfo.ServedName, &task.ID)

	// 6. 更新任务模型信息
	task.ModelInfo = modelInfo

	return nil
}

// processServedName 处理 ServedName，提取最后一个/之后的内容并拼接 task UUID
// 生成的字符串将用作 Kubernetes 服务名称，因此需要符合 K8s 命名规范
func (s *servingTaskMgr) processServedName(originalServedName string, taskID *types.UUID) string {
	// 提取最后一个 / 之后的内容
	lastSlashIndex := strings.LastIndex(originalServedName, "/")
	modelName := originalServedName
	if lastSlashIndex >= 0 && lastSlashIndex < len(originalServedName)-1 {
		modelName = originalServedName[lastSlashIndex+1:]
	}

	taskIDStr := taskID.String()
	// K8s 资源名称只能包含小写字母、数字和连字符，且必须以字母或数字开头和结尾
	modelName = util.SanitizeK8sName(modelName, taskIDStr)
	if modelName == taskIDStr {
		// 如果 modelName 是 TaskID，直接加上 m 作为 result
		return "m" + taskIDStr
	}
	// 获取 task UUID 的后8位作为后缀
	taskUUIDStr := taskIDStr
	if len(taskUUIDStr) >= 8 {
		taskUUIDStr = taskIDStr[len(taskIDStr)-8:]
	}
	// aibrix会用它做svc的名称，所以如果 modelName 首字符不是小写字母，则在前面添加 "m"
	if modelName != "" {
		firstChar := modelName[0]
		if !(firstChar >= 'a' && firstChar <= 'z') {
			modelName = "m" + modelName
		}
	}
	// 拼接：modelName-taskUUID
	result := modelName + "-" + taskUUIDStr

	// 确保总长度小于 42 (因为k8s标签是63字符，而且名字是model.aibrix.ai/name)
	maxLength := 42
	if len(result) > maxLength {
		// 如果超长，截断 modelName 部分
		availableLength := maxLength - len(taskUUIDStr) - 1 // -1 是减去连字符
		if availableLength > 0 && len(modelName) > availableLength {
			modelName = modelName[:availableLength]
			result = modelName + "-" + taskUUIDStr
		}
	}

	return result
}

// isSupportedDeployMode 检查部署模式是否在有效范围内
func (s *servingTaskMgr) isSupportedDeployMode(mode int32) bool {
	switch api.ServingDeployMode(mode) {
	case api.ServingDeployModeSingleCPU,
		api.ServingDeployModeSingle,
		api.ServingDeployModeMulti,
		api.ServingDeployModeXpYdPool:
		return true
	default:
		return false
	}
}

// validateRuntime 校验运行时定义是否符合任务类型要求
func (s *servingTaskMgr) validateRuntime(
	ctx context.Context,
	taskType api.ServingTaskType,
	config *api.ServingConfig,
) (*runtimemanager.RuntimeDefinition, error) {
	runtime, err := helper.GetRuntimeByName(ctx, s.db, config.RuntimeName)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to get runtime: %w", api.ErrValidation, err)
	}

	if runtime == nil || runtime.Definition == nil {
		return nil, api.NewErrValidation(
			"runtime",
			fmt.Sprintf("runtime %s not found or definition is nil", config.RuntimeName),
		)
	}

	expectedRuntimeType := types.RuntimeTypeInfer
	expectedRuntimeTypeName := "inference"
	if taskType.IsApp() {
		expectedRuntimeType = types.RuntimeTypeApplication
		expectedRuntimeTypeName = "application"
	}

	if runtime.RuntimeType != expectedRuntimeType {
		return nil, api.NewErrValidation(
			"runtime",
			fmt.Sprintf("runtime %s is not an %s runtime", config.RuntimeName, expectedRuntimeTypeName),
		)
	}

	// 组合校验：根据 runtime_name 与任务大类决定如何校验 image / launcher
	if taskType.IsApp() {
		if err := s.validateAppRuntimeImageAndLauncher(config, runtime); err != nil {
			return nil, err
		}
	} else {
		if err := s.validateRuntimeImageAndLauncher(config, runtime); err != nil {
			return nil, err
		}
	}

	return runtime, nil
}

// validateAppRuntimeImageAndLauncher 在已加载的 RuntimeDefinition 上联合校验（APP 大类）。
// 非 custom：custom_backend.runtime_image 与 runtime 定义中 image 至少一方非空；启动方式同理（custom 命令/entrypoint 与 runtime.launcher 至少一方）。
// runtime_name 为 custom 时仍只认 custom_backend 中显式镜像与命令（与推理侧 custom 行为一致）。
func (s *servingTaskMgr) validateAppRuntimeImageAndLauncher(
	config *api.ServingConfig,
	runtime *runtimemanager.RuntimeDefinition,
) error {
	if config == nil {
		return api.NewErrValidation("serving_config", "serving config is required for APP")
	}
	if config.RuntimeName == api.RuntimeNameCustom {
		return s.validateCustomRuntimeConfig(config)
	}
	if config.CustomBackend == nil {
		return api.NewErrValidation(
			"serving_config.custom_backend",
			"custom_backend is required for APP task type",
		)
	}
	def := runtime.GetDefinition()
	if def == nil {
		return api.NewErrValidation(
			"runtime",
			fmt.Sprintf("runtime %s has no definition in database", config.RuntimeName),
		)
	}
	cb := config.CustomBackend
	hasImage := strings.TrimSpace(cb.RuntimeImage) != "" || strings.TrimSpace(def.GetImage()) != ""
	if !hasImage {
		return api.NewErrValidation(
			"serving_config",
			"either custom_backend.runtime_image or image in the runtime definition is required for APP (unless runtime_name is 'custom' with an explicit custom_backend image)",
		)
	}
	hasStart := cb.HasCommand() || strings.TrimSpace(def.GetLauncher()) != ""
	if !hasStart {
		return api.NewErrValidation(
			"serving_config",
			"either custom backend user_command/entrypoint or launcher in the runtime definition is required for APP",
		)
	}
	return nil
}

// validateRuntimeImageAndLauncher 校验镜像和启动命令配置
func (s *servingTaskMgr) validateRuntimeImageAndLauncher(
	config *api.ServingConfig,
	runtime *runtimemanager.RuntimeDefinition,
) error {
	if config != nil && config.IsCustomBackend() {
		return s.validateCustomRuntimeConfig(config)
	}
	return s.validatePredefinedRuntimeConfig(config, runtime)
}

// validateCustomRuntimeConfig 校验自定义运行时配置
func (s *servingTaskMgr) validateCustomRuntimeConfig(config *api.ServingConfig) error {
	if config.CustomBackend == nil || config.CustomBackend.RuntimeImage == "" {
		return api.NewErrValidation(
			"serving_config.custom_backend.runtime_image",
			"custom_backend.runtime_image is required when runtime_name is 'custom'",
		)
	}
	if config.CustomBackend == nil || !config.CustomBackend.HasCommand() {
		return api.NewErrValidation(
			"serving_config.custom_backend.command",
			"custom_backend.command is required when runtime_name is 'custom'",
		)
	}
	return nil
}

// validatePredefinedRuntimeConfig 校验预定义运行时配置
func (s *servingTaskMgr) validatePredefinedRuntimeConfig(
	config *api.ServingConfig,
	runtime *runtimemanager.RuntimeDefinition,
) error {
	if runtime.Definition.GetImage() == "" {
		return api.NewErrValidation("runtime", fmt.Sprintf("runtime %s image is empty", config.RuntimeName))
	}
	if runtime.Definition.GetLauncher() == "" {
		return api.NewErrValidation("runtime", fmt.Sprintf("runtime %s launcher is empty", config.RuntimeName))
	}
	return nil
}

// validateRuntimeAndPlatformImageRef 在 DB 中解析 runtime 定义并校验 image/launcher，再校验 custom_backend.runtime_image 若为平台 UUID 是否可用。
// 与 INFERENCE 路径的 preCheckRuntime 末段、APP 路径的 create/update 前校验对齐；无 runtime_name 时跳过（由 autoSelect 等先行填写）。
func (s *servingTaskMgr) validateRuntimeAndPlatformImageRef(
	ctx context.Context,
	header *commonpb.Header,
	taskType api.ServingTaskType,
	servingConfig *api.ServingConfig,
) error {
	if servingConfig == nil || servingConfig.RuntimeName == "" {
		return nil
	}
	if _, err := s.validateRuntime(ctx, taskType, servingConfig); err != nil {
		return err
	}
	return s.validateCustomBackendImageUUID(ctx, header, servingConfig)
}

// preCheckRuntime 校验运行时定义和资源配置的匹配性
func (s *servingTaskMgr) preCheckRuntime(ctx context.Context, task *api.ServingTaskPO) error {
	if task == nil {
		return api.NewErrInternalWithMessage("task cannot be nil")
	}

	if err := s.preCheckDeployModeAndResources(task); err != nil {
		return err
	}

	header, err := s.mustHeaderFromContext(ctx)
	if err != nil {
		return err
	}
	if err := s.preCheckQuota(ctx, header, task); err != nil {
		return err
	}

	servingConfig := s.ensureServingConfig(task)

	if err := validateServingConfigParams(servingConfig); err != nil {
		return err
	}

	// 验证自定义后端配置
	if err := s.validateCustomBackend(servingConfig, task.DeployMode, task.TaskType); err != nil {
		return err
	}

	// 自动选择运行时（如果未指定且不是 custom backend）
	if err := s.autoSelectRuntimeIfNeeded(ctx, header, task); err != nil {
		return err
	}

	// 校验 runtime 定义 + 平台镜像 UUID（与 validateAndCompleteApp 末段相同）
	return s.validateRuntimeAndPlatformImageRef(ctx, header, api.ServingTaskType(task.TaskType), servingConfig)
}

func (s *servingTaskMgr) preCheckDeployModeAndResources(task *api.ServingTaskPO) error {
	// 校验部署模式和资源配置
	if !s.isSupportedDeployMode(task.DeployMode) {
		return api.NewErrValidation("deployMode", fmt.Sprintf("unsupported deploy mode: %d", task.DeployMode))
	}

	// 校验副本数量是否符合部署模式要求
	if err := ValidateReplicasDemand(api.ServingDeployMode(task.DeployMode), BuildCurrentScaleInfo(task)); err != nil {
		return err
	}

	if _, err := ValidateResourceDemand(api.ServingDeployMode(task.DeployMode), task.Resources); err != nil {
		return err
	}

	return nil
}

func (s *servingTaskMgr) mustHeaderFromContext(ctx context.Context) (*commonpb.Header, error) {
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context")
	}
	if s.client == nil {
		return nil, api.NewErrInternalWithMessage("external client not initialized")
	}
	return header, nil
}

func (s *servingTaskMgr) preCheckQuota(ctx context.Context, header *commonpb.Header, task *api.ServingTaskPO) error {
	ok, err := s.client.PreCheckQuota(ctx, header, task.Resources, task.DesiredReplicas)
	if ok {
		return nil
	}
	if errors.Is(err, api.ErrValidation) {
		return err
	}
	return api.NewErrInternal(err)
}

func (s *servingTaskMgr) ensureServingConfig(task *api.ServingTaskPO) *api.ServingConfig {
	if task.ServingConfig == nil {
		task.ServingConfig = &api.ServingConfig{}
	}
	return task.ServingConfig
}

// validateCustomBackendConfigFile 校验 CustomBackend 的配置文件挂载字段（Serving 与 APP 共用）
func validateCustomBackendConfigFile(servingConfig *api.ServingConfig) error {
	if servingConfig == nil || servingConfig.CustomBackend == nil {
		return nil
	}

	hasContent := servingConfig.CustomBackend.ConfigFileContent != ""
	hasMountPath := servingConfig.CustomBackend.ConfigMountPath != ""

	if !hasContent && !hasMountPath {
		// 完全未使用配置文件挂载，直接通过
		return nil
	}

	if !hasContent {
		return api.NewErrValidation(
			"serving_config.custom_backend.config_file_content",
			"config_file_content is required when config_mount_path is provided",
		)
	}
	if !hasMountPath {
		return api.NewErrValidation(
			"serving_config.custom_backend.config_mount_path",
			"config_mount_path is required when config_file_content is provided",
		)
	}
	if !strings.HasPrefix(servingConfig.CustomBackend.ConfigMountPath, "/") {
		return api.NewErrValidation(
			"serving_config.custom_backend.config_mount_path",
			"config_mount_path must be an absolute path starting with '/'",
		)
	}

	return nil
}

// validateExtraServicePorts validates extra service ports for APP tasks.
func validateExtraServicePorts(cb *api.CustomBackendConfig) error {
	if len(cb.ExtraServicePorts) == 0 {
		return nil
	}

	servicePort := cb.GetEffectiveServicePort()
	metricsPort := servicePort
	if cb.MetricsPort > 0 {
		metricsPort = cb.MetricsPort
	}

	reservedNames := map[string]bool{"serve": true, "metrics": true}
	seenNames := make(map[string]bool)
	seenPorts := map[int32]bool{servicePort: true, metricsPort: true}

	for i, ep := range cb.ExtraServicePorts {
		if ep.Name == "" {
			return api.NewErrValidation("serving_config.custom_backend.extra_service_ports",
				fmt.Sprintf("extra_service_ports[%d].name is required", i))
		}
		if reservedNames[ep.Name] {
			return api.NewErrValidation("serving_config.custom_backend.extra_service_ports",
				fmt.Sprintf("extra_service_ports[%d].name '%s' conflicts with reserved port name", i, ep.Name))
		}
		if seenNames[ep.Name] {
			return api.NewErrValidation("serving_config.custom_backend.extra_service_ports",
				fmt.Sprintf("extra_service_ports[%d].name '%s' is duplicated", i, ep.Name))
		}
		seenNames[ep.Name] = true

		if ep.Port <= 0 || ep.Port > 65535 {
			return api.NewErrValidation("serving_config.custom_backend.extra_service_ports",
				fmt.Sprintf("extra_service_ports[%d].port must be between 1 and 65535", i))
		}
		if seenPorts[ep.Port] {
			return api.NewErrValidation(
				"serving_config.custom_backend.extra_service_ports",
				fmt.Sprintf(
					"extra_service_ports[%d].port %d conflicts with service_port or metrics_port or another extra port",
					i,
					ep.Port,
				),
			)
		}
		seenPorts[ep.Port] = true
	}
	return nil
}

// validateAppMountsAndDatasets 校验 dataset_refs、share_dev_mounts；内部 APP 对 dataset_refs 做 DatasetManager 预检。
func (s *servingTaskMgr) validateAppMountsAndDatasets(
	ctx context.Context,
	task *api.ServingTaskPO,
	sc *api.ServingConfig,
) error {
	if sc == nil || sc.CustomBackend == nil {
		return nil
	}
	cb := sc.CustomBackend
	tt := api.ServingTaskType(task.TaskType)
	if tt.IsGeneralApp() {
		for _, d := range sc.DatasetRefs {
			if !d.IsZero() {
				return api.NewErrValidation(
					"serving_config.dataset_refs",
					"dataset_refs are not allowed for general APP task type",
				)
			}
		}
	}
	if err := validateAppDatasetRefs(sc); err != nil {
		return err
	}
	if err := validateAppShareDevMounts(sc, cb); err != nil {
		return err
	}
	if !tt.UsesInternalAppControlPlaneRestrictions() {
		return nil
	}
	var dsRefs []api.DatasetVersionRef
	for i := range sc.DatasetRefs {
		if !sc.DatasetRefs[i].IsZero() {
			dsRefs = append(dsRefs, sc.DatasetRefs[i])
		}
	}
	if len(dsRefs) == 0 {
		return nil
	}
	header, err := s.mustHeaderFromContext(ctx)
	if err != nil {
		return err
	}
	return s.client.PrecheckDatasetVersions(ctx, header, dsRefs)
}

func validateAppDatasetRefs(sc *api.ServingConfig) error {
	if len(sc.DatasetRefs) > api.MaxDatasetRefsPerServingTask {
		return api.NewErrValidation(
			"serving_config.dataset_refs",
			fmt.Sprintf("at most %d dataset_refs allowed", api.MaxDatasetRefsPerServingTask),
		)
	}
	seenRevision := make(map[string]struct{})
	for i := range sc.DatasetRefs {
		d := &sc.DatasetRefs[i]
		if d.IsZero() {
			return api.NewErrValidation(
				"serving_config.dataset_refs",
				fmt.Sprintf("dataset_refs[%d]: id and revision are required", i),
			)
		}
		rev := d.Revision.String()
		if _, ok := seenRevision[rev]; ok {
			return api.NewErrValidation(
				"serving_config.dataset_refs",
				fmt.Sprintf("duplicate dataset revision %s", rev),
			)
		}
		seenRevision[rev] = struct{}{}
	}
	return nil
}

func validateAppShareDevMounts(sc *api.ServingConfig, cb *api.CustomBackendConfig) error {
	if len(cb.ShareDevMounts) > api.MaxShareDevMountsPerServingTask {
		return api.NewErrValidation(
			"serving_config.custom_backend.share_dev_mounts",
			fmt.Sprintf("at most %d share_dev_mounts allowed", api.MaxShareDevMountsPerServingTask),
		)
	}
	reservedPaths := datasetMountPathsReserved(sc)
	seenMountPath := make(map[string]struct{})
	for i := range cb.ShareDevMounts {
		m := &cb.ShareDevMounts[i]
		if err := validateOneShareDevMount(m, i, reservedPaths, seenMountPath); err != nil {
			return err
		}
	}
	if cb.ConfigMountPath != "" {
		if _, ok := seenMountPath[cb.ConfigMountPath]; ok {
			return api.NewErrValidation(
				"serving_config.custom_backend.share_dev_mounts",
				"share_dev mount_path must not equal config_mount_path",
			)
		}
	}
	return nil
}

func datasetMountPathsReserved(sc *api.ServingConfig) map[string]struct{} {
	reserved := make(map[string]struct{})
	for _, d := range sc.DatasetRefs {
		if d.IsZero() {
			continue
		}
		p := path.Join("/", hierarchy.WORKSPACE, hierarchy.JobDatasetsPath, d.Revision.String())
		reserved[p] = struct{}{}
	}
	return reserved
}

func validateOneShareDevMount(
	m *api.ShareDevMount,
	index int,
	reservedPaths, seenMountPath map[string]struct{},
) error {
	if m.MountPath == "" {
		return api.NewErrValidation(
			"serving_config.custom_backend.share_dev_mounts",
			fmt.Sprintf("share_dev_mounts[%d].mount_path is required", index),
		)
	}
	if !strings.HasPrefix(m.MountPath, "/") {
		return api.NewErrValidation(
			"serving_config.custom_backend.share_dev_mounts",
			fmt.Sprintf("share_dev_mounts[%d].mount_path must be an absolute path starting with '/'", index),
		)
	}
	switch m.Scope {
	case "user", "project", "org":
	default:
		return api.NewErrValidation(
			"serving_config.custom_backend.share_dev_mounts",
			fmt.Sprintf("share_dev_mounts[%d].scope must be user, project, or org", index),
		)
	}
	normSub, err := normalizeShareDevSubPath(m.SubPath)
	if err != nil {
		return api.NewErrValidation("serving_config.custom_backend.share_dev_mounts", err.Error())
	}
	m.SubPath = normSub
	if _, ok := reservedPaths[m.MountPath]; ok {
		return api.NewErrValidation(
			"serving_config.custom_backend.share_dev_mounts",
			fmt.Sprintf("share_dev_mounts[%d].mount_path conflicts with a dataset mount path", index),
		)
	}
	if _, ok := seenMountPath[m.MountPath]; ok {
		return api.NewErrValidation(
			"serving_config.custom_backend.share_dev_mounts",
			fmt.Sprintf("duplicate mount_path %s", m.MountPath),
		)
	}
	seenMountPath[m.MountPath] = struct{}{}
	return nil
}

func normalizeShareDevSubPath(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if s == "/" {
		return "", errors.New("sub_path must be empty to mount the full scope root, not a lone \"/\"")
	}
	s = strings.Trim(s, "/")
	for _, part := range strings.Split(s, "/") {
		if part == "" {
			return "", errors.New("sub_path must not contain empty path segments")
		}
		if part == "." || part == ".." {
			return "", errors.New("sub_path must not contain '.' or '..' segments")
		}
	}
	return s, nil
}

func validateServingConfigParams(config *api.ServingConfig) error {
	// 验证 runtime_params 和 vllm_params 不能同时提供（二选一）
	if config == nil {
		return nil
	}
	hasRuntimeParams := len(config.RuntimeParams) > 0
	hasVllmParams := len(config.VllmParams) > 0
	if hasRuntimeParams && hasVllmParams {
		return api.NewErrValidation(
			"serving_config",
			"runtime_params and vllm_params cannot be provided at the same time, please use runtime_params",
		)
	}
	return nil
}

func (s *servingTaskMgr) autoSelectRuntimeIfNeeded(
	ctx context.Context,
	header *commonpb.Header,
	task *api.ServingTaskPO,
) error {
	if task == nil || task.ServingConfig == nil {
		return api.NewErrInternalWithMessage("serving config is required")
	}
	hasRuntimeName := task.ServingConfig.RuntimeName != ""
	isCustomBackend := task.ServingConfig.IsCustomBackend()
	if isCustomBackend || hasRuntimeName {
		return nil
	}

	machineModels := s.extractMachineModels(task)
	runtimeName, err := s.selectRuntimeByAccelerator(ctx, header, machineModels, task.DeployMode)
	if err != nil {
		return api.NewErrValidation("runtime", fmt.Sprintf("failed to select runtime: %v", err))
	}
	task.ServingConfig.RuntimeName = runtimeName
	return nil
}

func (s *servingTaskMgr) validateCustomBackendImageUUID(
	ctx context.Context,
	header *commonpb.Header,
	config *api.ServingConfig,
) error {
	if config == nil || config.CustomBackend == nil {
		return nil
	}
	rawImage := config.CustomBackend.RuntimeImage
	if rawImage == "" {
		return nil
	}
	imageID, err := types.ParseUUID(rawImage)
	if err != nil {
		// treat as external image reference
		return nil
	}
	_, err = s.client.GetImageFQIN(ctx, header, imageID)
	return err
}

// validateCustomBackend 在「自定义后端 / 预置名对应扩展配置」上校验与部署形态、协议相关的约束。
// 当 runtime_name 为 custom 时，单节点等限制与 validateRuntime/validateAppRuntimeImageAndLauncher 中镜像命令校验一起生效。
// 注：单节点仅对 runtime_name=custom 强制（与 IsCustomBackend 中其它预置名区分）。
func (s *servingTaskMgr) validateCustomBackend(config *api.ServingConfig, deployMode int32, taskType int32) error {
	if !config.IsCustomBackend() {
		return nil
	}

	// 仅显式选「custom」运行时时要求非分布式；app-default 等预置名允许多副本等形态
	if config.RuntimeName == api.RuntimeNameCustom {
		isSingleNode := deployMode == int32(api.ServingDeployModeSingleCPU) ||
			deployMode == int32(api.ServingDeployModeSingle)
		if !isSingleNode {
			return api.NewErrValidation(
				"serving_config",
				"custom backend (runtime_name=custom) is only supported for non-distributed deploy mode (deploy_mode=1 or 2)",
			)
		}
	}

	// 如果协议类型是 custom，必须提供 infer_path
	if config.CustomBackend != nil &&
		config.CustomBackend.GetEffectiveProtocol() == api.ProtocolCustom &&
		len(config.CustomBackend.GetEffectiveInferPaths()) == 0 {
		return api.NewErrValidation(
			"serving_config.custom_backend.infer_path",
			"infer_path is required when protocol is 'custom'",
		)
	}

	if config.CustomBackend != nil && config.CustomBackend.BindAppDedicatedHostname != nil {
		if !api.ServingTaskType(taskType).IsApp() {
			return api.NewErrValidation(
				"serving_config.custom_backend.bind_app_dedicated_hostname",
				"bind_app_dedicated_hostname is only supported for APP task types",
			)
		}
	}

	return nil
}

// selectRuntimeByAccelerator 根据加速卡vendor从配置中选择运行时
func (s *servingTaskMgr) selectRuntimeByAccelerator(
	ctx context.Context,
	header *commonpb.Header,
	machineModels []string,
	deployMode int32,
) (string, error) {
	// 获取配置
	cfg := s.cfg
	if cfg == nil || cfg.InferCenter.Runtime.Definitions == nil {
		return "", fmt.Errorf("infer center config not available")
	}
	// 如果没有机型信息，返回错误
	if len(machineModels) == 0 {
		return "", fmt.Errorf("no machine model found")
	}

	// 获取第一个机型的加速卡vendor（通常所有机型使用相同的加速卡）
	mmodel := machineModels[0]
	meta, err := s.getOrFetchResourceMeta(ctx, header, mmodel)
	if err != nil {
		return "", fmt.Errorf("failed to get resource meta for machine model %s: %w", mmodel, err)
	}
	if meta == nil {
		return "", fmt.Errorf("resource meta not found for machine model %s", mmodel)
	}

	// CPU模式根据defaultArch选择对应的CPU运行时，它会根据operator的架构自动设置
	if deployMode == int32(api.ServingDeployModeSingleCPU) {
		arch := util.FirstNonEmpty(meta.HostArch, cfg.InferCenter.Runtime.DefaultArch, "amd64")
		runtimeKey := "cpu-" + util.NormalizeArch(arch)
		if runtimeName, ok := cfg.InferCenter.Runtime.Definitions[runtimeKey]; ok {
			return runtimeName, nil
		}
		return "", fmt.Errorf("cpu runtime not configured for arch %s", arch)
	}

	// GPU 模式根据加速卡vendor选择对应的运行时
	vendor := meta.AcceleratorVendor
	runtimeName, ok := cfg.InferCenter.Runtime.Definitions[vendor]
	if !ok {
		return "", fmt.Errorf("runtime not configured for vendor %s", vendor)
	}

	return runtimeName, nil
}

// extractMachineModels 从资源配置中提取机型列表
func (s *servingTaskMgr) extractMachineModels(task *api.ServingTaskPO) []string {
	var machineModels []string

	switch api.ServingDeployMode(task.DeployMode) {
	case api.ServingDeployModeSingleCPU:
		if task.Resources != nil && task.Resources.Resource != nil {
			if mmodel := task.Resources.Resource.MachineModel(); mmodel != "" {
				machineModels = append(machineModels, mmodel)
			}
		}
	case api.ServingDeployModeSingle, api.ServingDeployModeMulti:
		if task.Resources != nil && task.Resources.Resource != nil {
			if mmodel := task.Resources.Resource.AcceleratorMachineModel(); mmodel != "" {
				machineModels = append(machineModels, mmodel)
			}
		}
	case api.ServingDeployModeXpYdMulti, api.ServingDeployModeXpYdPool:
		if task.Resources != nil && task.Resources.Roleset != nil {
			if mmodels, err := task.Resources.Roleset.AcceleratorMachineModel(); err == nil {
				machineModels = append(machineModels, mmodels...)
			}
		}
	}

	return machineModels
}

// CreateServingTask 新建在线推理任务
//
// 该函数的主要逻辑如下：
// 1. 执行预校验步骤
//   - 检查模型的有效性。
//   - 检查部署模式的有效性。
//   - 检查资源的有效性。
//   - 检查运行时的有效性。
//
// 2. 调用数据库层插入任务（infer_serving；Inference 类型同时插入 inference_service 影子行）
//
// 参数：
// - ctx context.Context：上下文，用于传递请求的上下文信息（如TraceID）。
// - task *api.ServingTaskPO：待新建的推理任务。
//
// 返回值：
//   - *types.UUID: 新建记录的ID
//   - error：如果操作成功，返回nil；如果发生错误，返回相应的错误
//     ErrValidation/ErrConflict/ErrInternal
func (s *servingTaskMgr) CreateServingTask(ctx context.Context, task *api.ServingTaskPO) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("create serving task: %s", task)

	// 1. 执行预校验步骤
	err := s.validateAndComplete(ctx, task)
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	// 2. 在事务中插入 serving_task；Inference 另写 inference_service 影子行
	err = executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 2.1 插入 serving_task 表
		if err := s.taskRepo.Add(ctx, tx, task); err != nil {
			// 检测repo层返回的约束冲突错误（如任务名称重复）
			if errors.Is(err, repo.ErrConstraintViolation) {
				return api.NewErrConflict(
					fmt.Sprintf("serving task with name '%s' already exists in this project", task.Name),
				)
			}
			return api.NewErrInternal(err)
		}
		logger.Infof("inserted serving task: %v", task.ID)

		// 2.2 APP（3xx）仅持久化 infer_serving，不同步推理服务市场影子行（inference_service）
		if !api.ServingTaskType(task.TaskType).IsApp() {
			service := &api.InferServicePO{
				BaseModel: types.BaseModel{
					ID: task.ID, // 直接使用 serving_task 的 ID 作为主键
				},
				Name:           task.Name,                  // 使用相同的名称
				InferServingID: task.ID,                    // 关联的推理服务ID
				ScopeType:      int32(types.OwnerTypeUser), // 个人级别
				State:          int32(api.InferServiceStateOff),
				OrganizationID: task.OrganizationID, // 创属组织ID
				ProjectID:      task.ProjectID,      // 创属项目ID
				OwnerID:        task.CreatorID,      // 创属者ID
				CreatorID:      task.CreatorID,      // 创建者ID
				Description:    &task.Description,   // 描述信息
				ModelInfo:      task.ModelInfo,
			}

			if err := s.svcRepo.Add(ctx, tx, service); err != nil {
				return api.NewErrInternal(err)
			}
			logger.Infof("inserted inference service: %v", service.ID)
		}

		if err := s.appendInferActionEvent(ctx, tx, task.ID, api.InferServingEventTypeTaskCreated,
			api.InferServingEventSourceAPI,
			map[string]interface{}{"name": task.Name, "task_type": task.TaskType}); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &task.ID, nil
}

// getVisibleProjectsForScope 根据查询范围获取可见项目列表和实体名称映射
func (s *servingTaskMgr) getVisibleProjectsForScope(
	ctx context.Context,
	header *commonpb.Header,
	params *api.ServingTaskQueryParams,
) ([]types.UUID, types.EntityNameMap, error) {
	entityNames, err := getVisibleOrgAndProjects(
		ctx, header, s.client, params.ScopeType,
		params.OrganizationID, params.ProjectID,
	)
	if err != nil {
		return nil, nil, err
	}

	visibleProjects := extractVisibleEntites(entityNames[types.OwnerTypeProject])
	// 管理模式下，把可管理项目列表补充到查询参数中
	if header.Context.InManagementMode && len(visibleProjects) > 0 {
		params.VisibleProjects = visibleProjects
	}

	return visibleProjects, entityNames, nil
}

// collectCreatorIDsFromTasks 从任务列表中收集所有创建者ID
func collectCreatorIDsFromTasks(tasks []*api.ServingTaskInfo) []int64 {
	userIDSet := make(map[int64]struct{})
	for _, st := range tasks {
		userIDSet[st.CreatorID] = struct{}{}
	}

	userIDList := make([]int64, 0, len(userIDSet))
	for userID := range userIDSet {
		userIDList = append(userIDList, userID)
	}
	return userIDList
}

// fillEntityNames 填充任务项的实体名称（组织、项目、创建者）
func fillEntityNames(
	item *ServingTaskListItem,
	entityNames types.EntityNameMap,
	userNames map[int64]string,
	creatorID int64,
) {
	// 填充创建者名字
	if creatorName, exists := userNames[creatorID]; exists && creatorName != "" {
		item.Creator = creatorName
	}

	// 填充组织名字
	if orgName, exists := entityNames.GetEntityName(types.OwnerTypeOrganization, item.OrganizationID); exists {
		item.Organization = orgName
	}

	// 填充项目名字
	if projName, exists := entityNames.GetEntityName(types.OwnerTypeProject, item.ProjectID); exists {
		item.Project = projName
	}
}

// buildServingTaskListItems 构建任务列表项并填充名称
func buildServingTaskListItems(
	tasks []*api.ServingTaskInfo,
	entityNames types.EntityNameMap,
	userNames map[int64]string,
	logger *zap.SugaredLogger,
) []*ServingTaskListItem {
	results := make([]*ServingTaskListItem, 0, len(tasks))
	for _, st := range tasks {
		item, err := servingTaskInfoToSchema(st)
		if err != nil {
			logger.Errorw("ignore invalid ServingTaskInfo from DB", "object", st)
			continue
		}

		fillEntityNames(item, entityNames, userNames, st.CreatorID)
		results = append(results, item)
	}
	return results
}

// ListServingTask 查询推理任务列表，支持分页和多条件过滤，返回任务列表和总数
func (s *servingTaskMgr) ListServingTask(
	ctx context.Context,
	params *api.ServingTaskQueryParams,
) ([]*ServingTaskListItem, int64, error) {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.Context == nil || header.User == nil {
		return nil, 0, api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	// 参数都有保证，仅做防御性校验
	if params == nil {
		return nil, 0, api.NewErrInternalWithMessage("invalid params which is nil")
	}

	logger := trace.GetLogger(ctx)
	logger.Debugf("start fetching visible projects and entity names...")

	// 1. 获取可见组织和项目列表（可用于后面补充名字信息）
	visibleProjects, entityNames, err := s.getVisibleProjectsForScope(ctx, header, params)
	if err != nil {
		return nil, 0, api.NewErrInternal(err)
	}

	// 如果没有任何可见项目，返回空结果
	if len(visibleProjects) == 0 {
		return []*ServingTaskListItem{}, 0, nil
	}

	// 2. 根据过滤条件从数据库获取列表
	logger.Debugf("start fetching serving task list from DB...")
	taskList, total, err := s.taskRepo.List(ctx, s.db, params)
	if err != nil {
		return nil, 0, api.NewErrInternal(err)
	}

	taskCount := len(taskList)
	logger.Infow("fetched serving task list from DB", "total", total, "return", taskCount)
	if taskCount == 0 {
		return nil, 0, nil
	}

	// 3. 获取当前页内的用户ID并调用API获取对应名称
	userIDList := collectCreatorIDsFromTasks(taskList)
	userNames, err := fetchUserNames(ctx, s.client, userIDList)
	if err != nil {
		return nil, 0, err
	}

	// 4. 构建对象并填充名字
	results := buildServingTaskListItems(taskList, entityNames, userNames, logger)
	logger.Debugw("filled names for serving task list", "total", total, "return", len(results))

	return results, total, nil
}

// GetServingTaskPO 获取指定ID的推理任务详情的数据库对象
func (s *servingTaskMgr) GetServingTaskPO(
	ctx context.Context,
	id types.UUID,
) (*api.ServingTaskPO, error) {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context or invalid")
	}

	logger := trace.GetLogger(ctx)
	logger.Debugf("get serving task from DB: %v", id)
	// TODO： 后续实现缓存
	po, err := s.taskRepo.GetWithInstance(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.NewErrNotFound("serving task", id.String())
		}

		return nil, api.NewErrInternal(err)
	}
	if po == nil {
		return nil, api.NewErrNotFound("serving task", id.String())
	}
	logger.Debugf("serving task from DB: %s", po)
	// 需要检查项目是否匹配
	if po.ProjectID.String() != header.GetContext().ProjectId {
		return nil, api.NewErrValidation("project_id", "project_id mismatch")
	}

	// 如果非管理员，需要检查属主
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode && po.CreatorID != header.GetUser().Id {
		// 返回无权限
		logger.Errorf("you are not allowed to get serving task owned by others, management mode: %v", mgmtMode)

		return nil, api.ErrPermissionDenied
	}

	if po.Resources != nil && po.Resources.QueueName != "" {
		po.QueueName = po.Resources.QueueName
	}

	return po, nil
}

// GetBatchServingTaskPO 批量获取指定ID的推理任务数据库对象，支持组织和项目过滤
func (s *servingTaskMgr) GetBatchServingTaskPO(
	ctx context.Context,
	ids []types.UUID,
) ([]*api.ServingTaskPO, error) {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context or invalid")
	}

	logger := trace.GetLogger(ctx)
	logger.Debugf("batch get serving tasks from DB: count=%d", len(ids))

	// 提取组织和项目ID
	orgID, projID, scopeType := types.ExtractScopeTypeFromHeader(header)

	// 调用 repo 层批量查询
	tasks, err := s.taskRepo.GetBatchByIDs(ctx, s.db, ids, orgID, projID)
	if err != nil {
		logger.Errorf("failed to batch query serving tasks: %v", err)
		return nil, api.NewErrInternal(err)
	}
	if len(tasks) == 0 {
		return nil, api.NewErrBatchNotFound(ids, orgID, projID)
	}

	logger.Debugf("batch get serving tasks from DB: found %d tasks", len(tasks))
	filteredTasks := make([]*api.ServingTaskPO, 0, len(tasks))
	mgmtMode := header.GetContext().InManagementMode
	if !mgmtMode {
		// 非管理员模式下，过滤掉非属主的任务
		userID := header.GetUser().Id
		for _, task := range tasks {
			if task.CreatorID == userID {
				filteredTasks = append(filteredTasks, task)
			}
		}
		tasks = filteredTasks
		logger.Debugf("after filtering by owner: found %d tasks", len(tasks))
	} else {
		// 管理员模式下，获取可见项目列表
		entityNames, err := getVisibleOrgAndProjects(
			ctx, header, s.client, scopeType,
			orgID, projID,
		)
		if err != nil {
			logger.Errorf("failed to get visible orgs and projects: %v", err)
			return nil, api.NewErrInternal(err)
		}
		// 直接使用 map 优化查找性能，从 O(n*m) 降低到 O(m)
		visibleProjectsMap := entityNames[types.OwnerTypeProject]
		for _, task := range tasks {
			if _, ok := visibleProjectsMap[task.ProjectID]; ok {
				filteredTasks = append(filteredTasks, task)
			}
		}
		tasks = filteredTasks
	}
	if len(tasks) == 0 {
		return nil, fmt.Errorf("%w: no serving tasks with permission found in scope", api.ErrPermissionDenied)
	}

	// 目前该函数仅用于批量停止和删除，所以不需要设置额外的字段
	return tasks, nil
}

// GetServingTask 获取指定ID的推理任务详情（包括关联名字信息）
func (s *servingTaskMgr) GetServingTask(
	ctx context.Context,
	id types.UUID,
) (*ServingTask, error) {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	po, err := s.GetServingTaskPO(ctx, id)
	if err != nil {
		return nil, err
	}

	task, err := servingTaskToSchema(po)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}
	task.Organization = header.GetContext().OrganizationName
	task.Project = header.GetContext().ProjectName
	names, err := s.client.GetNamesByUserIDs(ctx, []int64{po.CreatorID})
	if err != nil {
		logger := trace.GetLogger(ctx)
		logger.Errorw("failed to get names for user", "user_id", po.CreatorID, "error", err)
		// 忽略获取名字的错误
	}
	if len(names) > 0 {
		task.Creator = names[0]
	}

	return task, nil
}

// DeleteServingTask 删除指定ID的推理任务。
//
// 该函数的主要逻辑如下：
// 1. 在事务中执行以下步骤：
//   - 获取并锁定指定ID的任务记录。
//   - 检查任务状态是否允许删除（仅允许未部署或部署失败的任务被删除）。
//   - 删除与任务关联的资产记录。
//   - 删除任务本身。
//
// 2. 如果任务记录未找到，视为任务已被删除，直接返回成功（幂等性）。
// 3. 如果任务状态不允许删除，返回错误。
// 4. 如果在删除过程中发生任何错误，返回内部错误。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求的上下文信息（如TraceID）。
// - id types.UUID：要删除的推理任务的ID。
//
// 返回值：
// - error：如果操作成功，返回nil；如果发生错误，返回相应的错误(ErrInternal/ErrConflict)。
//
// 注意：
// - 该函数假设上下文中已经包含了TraceID，用于日志记录。
// - 该函数是幂等的，即多次调用删除同一个任务的结果相同。
func (s *servingTaskMgr) DeleteServingTask(ctx context.Context, id types.UUID) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("delete serving task: %v", id)

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定任务
		task, err := s.taskRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层已经做过预先检查, 如果记录未找到，说明任务已经被删除，这是一个成功的状态（幂等性）
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil // 视为成功，直接返回
			}

			return api.NewErrInternal(err)
		}

		// 2. 检查任务状态是否可删除
		taskState := api.ServingTaskState(task.State)
		if taskState != api.ServingTaskStateNotDeployed && taskState != api.ServingTaskStateDeployFailed {
			return api.NewErrNotDeletable("ServingTask", id.String(), taskState.String())
		}

		// 3. 删除关联的资产记录
		logger.Infof("delete associated service asset for serving task: %v", id)
		if err := s.svcRepo.DeleteByServingTask(ctx, tx, id); err != nil {
			return api.NewErrInternal(err)
		}

		// 4. 删除关联的实例记录（如果存在）
		logger.Infof("delete associated runtime instance for serving task: %v", id)

		if err := s.instanceRepo.DeleteByServingID(ctx, tx, id); err != nil {
			return api.NewErrInternal(err)
		}

		if err := s.appendInferActionEvent(ctx, tx, id, api.InferServingEventTypeTaskDeleted,
			api.InferServingEventSourceAPI,
			map[string]interface{}{"name": task.Name}); err != nil {
			return err
		}

		// 5. 删除任务本身
		if err := s.taskRepo.Delete(ctx, tx, task); err != nil {
			return api.NewErrInternal(err)
		}

		logger.Infof("deleted serving task: %v", id)

		return nil // 所有操作成功
	})
}

// DeleteScopedServingTask 批量删除指定范围(scopeType, scopeID)内的推理任务
func (s *servingTaskMgr) DeleteScopedServingTask(ctx context.Context, scopeType int32, scopeID string) error {
	_, _, _ = ctx, scopeType, scopeID // satisfy linter, reserved for future use
	return nil
}

// UpdateServingTask 更新指定ID的推理任务
//
// 该函数的主要逻辑如下：
// 1. 在事务前执行预校验
// 2. 在事务中执行以下步骤：
//   - 获取并锁定指定ID的任务记录。
//   - 检查任务状态是否允许更新（仅允许未部署或部署失败的任务）。
//   - 调用数据库层更新任务。
//
// 3. 如果任务记录未找到，视为任务已被删除，返回失败（404）。
// 4. 如果任务状态不允许，返回错误。
// 5. 如果在编辑过程中发生任何错误，返回内部错误。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求的上下文信息（如TraceID）。
// - id types.UUID：要编辑的推理任务的ID。
// - update *api.ServingTaskPO：要编辑的推理任务。
//
// 返回值：
//   - error：如果操作成功，返回nil；如果发生错误，返回相应的错误
//     ErrValidation/ErrConflict/ErrNotFound/ErrInternal
func (s *servingTaskMgr) UpdateServingTask(ctx context.Context, id types.UUID, update *api.ServingTaskPO) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("update serving task: %v", id)

	err := s.validateAndComplete(ctx, update)
	if err != nil {
		logger.Error(err)

		return err
	}

	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	if update.State == int32(api.ServingTaskStateDeployFailed) && !update.JobID.IsEmpty() {
		// 需要删除对应的job
		err = s.client.StopJob(ctx, header, &update.JobID, &id)
		if err != nil {
			logger.Errorf("failed to delete failed job for serving task: %v", err)
			return err
		}
	}

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 1. 获取并锁定任务
		task, err := s.taskRepo.GetForUpdate(ctx, tx, id)
		if err != nil {
			// 接口层已经做过预先检查, 如果记录未找到，说明任务已经被并发的客户端删除
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return api.ErrNotFound
			}

			return api.NewErrInternal(err)
		}

		// 2. 检查Epoch， 如果变化说明有并发的编辑操作
		if update.Epoch != task.Epoch {
			return api.NewErrEpochChanged("ServingTask", id.String(), task.Epoch)
		}

		update.Epoch++

		// 3. 检查任务状态是否可编辑
		taskState := api.ServingTaskState(task.State)
		if taskState != api.ServingTaskStateNotDeployed && taskState != api.ServingTaskStateDeployFailed {
			return api.NewErrNotUpdatable("ServingTask", id.String(), taskState.String())
		}

		// 4. 执行数据库更新
		update.ID = id
		update.JobID = types.UUID{}
		update.UpdatedAt = time.Now()
		update.State = int32(api.ServingTaskStateNotDeployed)
		update.OngoingStatus = int32(api.ServingOngoingStatusUnknown)
		update.StartedAt = time.Time{}
		update.StoppedAt = time.Time{}
		update.LastReplicas = nil

		if err := s.taskRepo.Update(ctx, tx, update); err != nil {
			// 检测repo层返回的约束冲突错误（如任务名称重复）
			if errors.Is(err, repo.ErrConstraintViolation) {
				return api.NewErrConflict(
					fmt.Sprintf("serving task with name '%s' already exists in this project", update.Name),
				)
			}
			return api.NewErrInternal(err)
		}

		// 5. 同步更新对应的个人推理服务资产（名字、描述、ModelInfo）；APP 无影子 inference_service 行，跳过
		if err := s.syncInferServiceShadowFieldsOnTaskUpdate(ctx, tx, id, update, task, logger); err != nil {
			return err
		}

		// 6. 删除对应的instance记录
		if err := s.instanceRepo.DeleteByServingID(ctx, tx, id); err != nil {
			return api.NewErrInternal(err)
		}

		if err := s.appendInferStateEvent(ctx, tx, id,
			task.State, task.OngoingStatus,
			update.State, update.OngoingStatus,
			task.JobID, update.JobID,
			update.Epoch,
			api.InferServingEventSourceAPI); err != nil {
			return err
		}
		if err := s.appendInferActionEvent(ctx, tx, id, api.InferServingEventTypeTaskUpdated,
			api.InferServingEventSourceAPI,
			map[string]interface{}{"name": update.Name}); err != nil {
			return err
		}

		logger.Infof("updated serving task: %v", id)

		return nil
	})
}

// scaleServingTask 对指定ID的推理任务进行扩缩容
// 目前JM的scale接口需要调用方生成完整的CR对象（包括辅助对象，如service等与scale无关的对象）
func (s *servingTaskMgr) scaleServingTaskToJM(
	ctx context.Context,
	header *commonpb.Header,
	task *api.ServingTaskPO,
) error {
	logger := trace.GetLogger(ctx).With(zap.String("task_id", task.ID.String()))

	// 1. 验证任务状态和运行时配置
	mmodels, runtimeDef, err := s.validateTaskForOperation(task)
	if err != nil {
		logger.Errorf("task validation failed: %v", err)
		return err
	}

	// 2. 获取加速卡资源元信息
	resourceMap, err := s.buildResourceMap(ctx, header, mmodels)
	if err != nil {
		return err
	}

	// 2.1 如果 custom_backend.runtime_image 是平台镜像 UUID，则在提交 JM 前解析为可拉取的 FQIN（不回写 DB）
	submitTask := task
	if fqin, ok, err := s.resolveCustomBackendImageFQIN(ctx, header, task); err != nil {
		return err
	} else if ok {
		submitTask = cloneTaskWithCustomBackendRuntimeImage(task, fqin)
	}

	// 3. 构建K8s对象
	k8sObjects, err := s.buildK8sObjects(runtimeDef, &resourceMap, submitTask)
	if err != nil {
		logger.Errorf("failed to build k8s objects: %v", err)
		return err
	}

	logger.Infof("generated %d k8s objects (workload type: %v)", len(k8sObjects), task.DeployMode)

	// 4. 提交任务到JM (TODO - 后续优化， 需要实现分布式锁取得当前任务对JM的操作权限)
	return s.client.ScaleJob(ctx, header, &client.SubmitJobRequest{
		Task:       submitTask,
		K8sObjects: k8sObjects,
	})
}

// ScaleServingTask 对指定ID的推理任务进行扩缩容
func (s *servingTaskMgr) ScaleServingTask(ctx context.Context, task *api.ServingTaskPO) error {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	logger := trace.GetLogger(ctx).With(zap.String("task_id", task.ID.String()))
	if task.Resources.Resource != nil {
		logger.Infow("starting to scale serving task",
			"desired_replicas", task.DesiredReplicas, "last_replicas", task.LastReplicas.Replicas)
	} else if task.Resources.Roleset != nil {
		logger.Infow("starting to scale serving task", "desired_replicas", task.DesiredReplicas,
			"p_replicas", task.LastReplicas.PReplicas, "d_replicas", task.LastReplicas.DReplicas)
	}

	// 状态已在handler层更新，这里直接发送JM消息
	if err := s.scaleServingTaskToJM(ctx, header, task); err != nil {
		logger.Errorf("failed to scale serving task: %v", err)
		return api.NewErrJMRejected(err)
	}

	logger.Infof("serving task scaling is accepted by job manager")

	logger.Infof("successfully scaled serving task")
	_ = s.appendInferActionEventInNewTx(ctx, task.ID, api.InferServingEventTypeScaleRequested,
		api.InferServingEventSourceAPI,
		map[string]interface{}{"desired_replicas": task.DesiredReplicas})
	return nil
}

// CancelScaleServingTask 取消指定ID推理任务的扩缩容操作
// 目前JM没有canele scale接口，只能通过scale到上一次的配置来实现取消
func (s *servingTaskMgr) CancelScaleServingTask(
	ctx context.Context,
	task *api.ServingTaskPO,
) error {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	logger := trace.GetLogger(ctx).With(zap.String("task_id", task.ID.String()))
	logger.Infof("starting to cancel serving task scaling")

	// 状态已在handler层更新，这里直接发送JM消息
	if err := s.scaleServingTaskToJM(ctx, header, task); err != nil {
		logger.Errorf("failed to scale serving task: %v", err)
		return api.NewErrJMRejected(err)
	}

	logger.Infof("serving task scaling is accepted by job manager")

	logger.Infof("successfully canceled serving task scaling")
	_ = s.appendInferActionEventInNewTx(ctx, task.ID, api.InferServingEventTypeCancelScale,
		api.InferServingEventSourceAPI, nil)
	return nil
}

// buildSubmitBundleForDeployingTask 在任务行已为 deploying 时构建待提交 JM 的 K8s 对象
func (s *servingTaskMgr) buildSubmitBundleForDeployingTask(
	ctx context.Context,
	task *api.ServingTaskPO,
) (
	header *commonpb.Header,
	submitTask *api.ServingTaskPO,
	k8sObjects []types.WrappedK8sObject,
	err error,
) {
	header, _ = types.HeaderFromContext(ctx)
	if header == nil {
		return nil, nil, nil, api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	mmodels, runtimeDef, err := s.validateTaskForOperation(task)
	if err != nil {
		return nil, nil, nil, err
	}
	resourceMap, err := s.buildResourceMap(ctx, header, mmodels)
	if err != nil {
		return nil, nil, nil, err
	}
	customImageFQIN, hasCustomImageFQIN, err := s.resolveCustomBackendImageFQIN(ctx, header, task)
	if err != nil {
		return nil, nil, nil, err
	}
	submitTask = task
	if hasCustomImageFQIN {
		submitTask = cloneTaskWithCustomBackendRuntimeImage(task, customImageFQIN)
	}
	k8sObjects, err = s.buildK8sObjects(runtimeDef, &resourceMap, submitTask)
	if err != nil {
		return nil, nil, nil, err
	}
	return header, submitTask, k8sObjects, nil
}

// submitDeployingSendingJobToJM 任务已为 deploying+sending 时调用 JM；
// - persistTask 用于失败回滚时的 epoch 等（与 submitTask 在镜像克隆时不为同一指针）
func (s *servingTaskMgr) submitDeployingSendingJobToJM(
	ctx context.Context,
	header *commonpb.Header,
	submitTask *api.ServingTaskPO,
	k8sObjects []types.WrappedK8sObject,
	persistTask *api.ServingTaskPO,
) error {
	logger := trace.GetLogger(ctx)
	if submitTask.State != int32(api.ServingTaskStateDeploying) ||
		submitTask.OngoingStatus != int32(api.ServingOngoingStatusSending) {
		logger.Warnf("serving task %v is already deployed, skipping job submission", submitTask.ID)
		return nil
	}
	// 同一个 jobID，JM 幂等；housekeeping / 切换重试时重复调用可接受
	_, err := s.client.SubmitJob(ctx, header, &client.SubmitJobRequest{
		Task:       submitTask,
		K8sObjects: k8sObjects,
	})
	if err != nil {
		logger.Errorf("failed to submit job for serving task %v: %v", submitTask.ID, err)
		rollbackErr := executeInTx(ctx, s.db, func(tx *gorm.DB) error {
			persistTask.JobID = types.UUID{}
			persistTask.StartedAt = time.Time{}
			return s.updateTaskStateInTx(
				ctx,
				tx,
				persistTask,
				api.ServingTaskStateNotDeployed,
				api.ServingOngoingStatusUnknown,
				false,
			)
		})
		if rollbackErr != nil {
			logger.Errorf("failed to rollback task state for serving task %v: %v", submitTask.ID, rollbackErr)
			logger.Infof("serving task %v will be retried by housekeeping later", submitTask.ID)
			// 仍返回 JM 错误：避免调用方（如 StartServingTask）在提交失败时仍返回 Success+JobID
		}
		return api.NewErrJMRejected(err)
	}
	logger.Infof("successfully sent serving task %v deploying to job manager", submitTask.ID)
	return nil
}

// StartServingTask 启动指定的推理任务
func (s *servingTaskMgr) StartServingTask(ctx context.Context, task *api.ServingTaskPO) (types.UUID, error) {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return types.UUID{}, api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	logger := trace.GetLogger(ctx)
	logger.Infof("starting serving task %v", task.ID)

	// 1. 验证任务状态和运行时配置
	mmodels, runtimeDef, err := s.validateTaskForOperation(task)
	if err != nil {
		logger.Errorf("task validation failed for %v: %v", task.ID, err)
		return types.UUID{}, err
	}

	// 2. 获取加速卡资源元信息
	resourceMap, err := s.buildResourceMap(ctx, header, mmodels)
	if err != nil {
		return types.UUID{}, err
	}

	// 2.1 如果 custom_backend.runtime_image 是平台镜像 UUID，则在提交 JM 前解析为可拉取的 FQIN（不回写 DB）
	customImageFQIN, hasCustomImageFQIN, err := s.resolveCustomBackendImageFQIN(ctx, header, task)
	if err != nil {
		return types.UUID{}, err
	}

	// 3 构建K8s对象（用于早期验证模板/资源配置是否可生成）
	buildTask := task
	if hasCustomImageFQIN {
		buildTask = cloneTaskWithCustomBackendRuntimeImage(task, customImageFQIN)
	}
	_, err = s.buildK8sObjects(runtimeDef, &resourceMap, buildTask)
	if err != nil {
		logger.Errorf("failed to build k8s objects for %v: %v", task.ID, err)
		return types.UUID{}, err
	}

	// 4. 提交任务到JM
	// 4.1 更新任务状态并生成jobID
	updatedTask, err := s.updateTaskStateToDeploying(ctx, task)
	if err != nil {
		logger.Errorf("failed to update task state when starting %v: %v", task.ID, err)
		return types.UUID{}, err
	}
	submitTask := updatedTask
	if hasCustomImageFQIN {
		submitTask = cloneTaskWithCustomBackendRuntimeImage(updatedTask, customImageFQIN)
	}
	k8sObjects, err := s.buildK8sObjects(runtimeDef, &resourceMap, submitTask)
	if err != nil {
		logger.Errorf("failed to build k8s objects for %v: %v", updatedTask.ID, err)
		return types.UUID{}, err
	}
	logger.Infof("generated %d k8s objects (workload type: %v)", len(k8sObjects), task.DeployMode)

	if updatedTask.State != int32(api.ServingTaskStateDeploying) ||
		updatedTask.OngoingStatus != int32(api.ServingOngoingStatusSending) {
		logger.Warnf("serving task %v is already deployed, skipping job submission", task.ID)
		return updatedTask.JobID, nil
	}
	if err := s.submitDeployingSendingJobToJM(ctx, header, submitTask, k8sObjects, updatedTask); err != nil {
		return types.UUID{}, err
	}
	return updatedTask.JobID, nil
}

// RetryDeploySubmitForStuckSending 对长时间处于 deploying+sending 的任务重试 SubmitJob（须 ctx 含业务 Header）
func (s *servingTaskMgr) RetryDeploySubmitForStuckSending(ctx context.Context, task *api.ServingTaskPO) error {
	if task == nil {
		return api.NewErrInternalWithMessage("task is nil")
	}
	if task.State != int32(api.ServingTaskStateDeploying) ||
		task.OngoingStatus != int32(api.ServingOngoingStatusSending) ||
		task.JobID.IsEmpty() {
		return nil
	}
	header, submitTask, k8sObjects, err := s.buildSubmitBundleForDeployingTask(ctx, task)
	if err != nil {
		return err
	}
	logger := trace.GetLogger(ctx)
	logger.Infow("housekeeping: retry deploy submit to JM",
		"task_id", task.ID,
		"job_id", task.JobID,
	)
	return s.submitDeployingSendingJobToJM(ctx, header, submitTask, k8sObjects, task)
}

// FindTasksStuckInSending 查询 deploying+sending 或 scaling+sending 且长时间未更新的任务
func (s *servingTaskMgr) FindTasksStuckInSending(
	ctx context.Context,
	minAge time.Duration,
	limit int,
) ([]*api.ServingTaskPO, error) {
	if minAge <= 0 || limit <= 0 {
		return nil, nil
	}
	cutoff := time.Now().Add(-minAge)
	deploying := int32(api.ServingTaskStateDeploying)
	scaling := int32(api.ServingTaskStateScaling)
	sending := int32(api.ServingOngoingStatusSending)

	var tasks []*api.ServingTaskPO
	q := s.db.WithContext(ctx).Model(&api.ServingTaskPO{}).
		Where(
			"((state = ? AND ongoing_status = ?) OR (state = ? AND ongoing_status = ?)) AND updated_at < ?",
			deploying, sending, scaling, sending, cutoff,
		).
		Order("updated_at ASC").
		Limit(limit)
	if err := q.Find(&tasks).Error; err != nil {
		return nil, api.NewErrInternal(err)
	}
	return tasks, nil
}

// resolveCustomBackendImageFQIN resolves platform image UUID to pullable FQIN.
// Returns (fqin, ok, err). ok=false means runtime_image is not a UUID or not set.
func (s *servingTaskMgr) resolveCustomBackendImageFQIN(
	ctx context.Context,
	header *commonpb.Header,
	task *api.ServingTaskPO,
) (string, bool, error) {
	if task == nil || task.ServingConfig == nil || task.ServingConfig.CustomBackend == nil {
		return "", false, nil
	}
	raw := task.ServingConfig.CustomBackend.RuntimeImage
	if raw == "" {
		return "", false, nil
	}
	imageID, err := types.ParseUUID(raw)
	if err != nil {
		return "", false, nil
	}
	if s.client == nil {
		return "", false, api.NewErrInternalWithMessage("external client not initialized")
	}
	fqin, err := s.client.GetImageFQIN(ctx, header, imageID)
	if err != nil {
		return "", true, err
	}
	return fqin, true, nil
}

func cloneTaskWithCustomBackendRuntimeImage(task *api.ServingTaskPO, runtimeImage string) *api.ServingTaskPO {
	if task == nil {
		return nil
	}
	cloned := *task
	if task.ServingConfig == nil {
		return &cloned
	}
	sc := *task.ServingConfig
	cloned.ServingConfig = &sc
	if task.ServingConfig.CustomBackend == nil {
		return &cloned
	}
	cb := *task.ServingConfig.CustomBackend
	cb.RuntimeImage = runtimeImage
	cloned.ServingConfig.CustomBackend = &cb
	return &cloned
}

// buildResourceMap 构建加速卡资源元信息映射
func (s *servingTaskMgr) buildResourceMap(
	ctx context.Context,
	header *commonpb.Header,
	mmodels []string,
) (types.AcceleratorResourceMap, error) {
	resourceMap := types.AcceleratorResourceMap{}

	for _, mmodel := range mmodels {
		meta, err := s.getOrFetchResourceMeta(ctx, header, mmodel)
		if err != nil {
			return nil, err
		}

		// 创建深拷贝避免并发修改
		metaCopy := s.copyResourceMeta(meta)
		resourceMap[mmodel] = metaCopy
	}

	return resourceMap, nil
}

// getOrFetchResourceMeta 从缓存获取或从QM获取资源元信息
func (s *servingTaskMgr) getOrFetchResourceMeta(
	ctx context.Context,
	_ *commonpb.Header,
	mmodel string,
) (*types.AcceleratorResourceMeta, error) {
	// 先从缓存获取
	if meta, ok := s.resMetaCache.Get(mmodel); ok {
		return meta, nil
	}

	// 缓存未命中，从QM获取 (只能使用service token)
	newHeader := &commonpb.Header{
		Token: env.GetServiceTokenWithPrefix(),
		Context: &commonpb.Context{
			InManagementMode: true,
		},
	}
	metaMap, err := s.client.GetAcceleratorResourceMeta(ctx, newHeader, mmodel)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	meta := metaMap[mmodel]
	// 更新缓存
	s.resMetaCache.Add(mmodel, meta)

	return meta, nil
}

// copyResourceMeta 创建资源元信息的深拷贝
func (s *servingTaskMgr) copyResourceMeta(meta *types.AcceleratorResourceMeta) *types.AcceleratorResourceMeta {
	return &types.AcceleratorResourceMeta{
		AcceleratorVendor:       meta.AcceleratorVendor,
		AcceleratorModel:        meta.AcceleratorModel,
		AcceleratorResourceName: meta.AcceleratorResourceName,
		RDMASharedCount:         meta.RDMASharedCount,
		DeviceMemResourceName:   meta.DeviceMemResourceName,
		DeviceMemUnitMiB:        meta.DeviceMemUnitMiB,
	}
}

// buildK8sObjects 构建K8s对象
func (s *servingTaskMgr) buildK8sObjects(
	runtimeDef *runtimemanager.RuntimeDefinition,
	resourceMap *types.AcceleratorResourceMap,
	task *api.ServingTaskPO,
) ([]types.WrappedK8sObject, error) {
	// 创建CR构建器
	builder, adapterCtx, err := adapter.NewBuilder(s.factory, runtimeDef.GetDefinition(), resourceMap, task)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	// 生成K8s对象
	k8sObjects, err := builder.BuildObjects(adapterCtx)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	return k8sObjects, nil
}

// updateTaskStateToDeploying 更新任务状态为部署中，生成jobID并返回更新后的任务
func (s *servingTaskMgr) updateTaskStateToDeploying(
	ctx context.Context,
	task *api.ServingTaskPO,
) (*api.ServingTaskPO, error) {
	var updatedTask *api.ServingTaskPO

	err := executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		logger := trace.GetLogger(ctx)

		// 获取并锁定任务记录（行级别锁）
		existingTask, err := s.taskRepo.GetForUpdate(ctx, tx, task.ID)
		if err != nil {
			return api.NewErrInternal(err)
		}

		if !existingTask.JobID.IsEmpty() &&
			existingTask.State == int32(api.ServingTaskStateDeploying) {
			logger.Infow("task already deploying with jobID, idempotent return",
				"task_id", task.ID,
				"state", existingTask.State,
				"ongoing_status", existingTask.OngoingStatus,
				"existing_job_id", existingTask.JobID)
			updatedTask = existingTask
			return nil
		}

		// 检查Epoch，如果变化说明有并发编辑操作，返回失败(因为前面的校验是基于老数据)
		if existingTask.Epoch != task.Epoch && existingTask.State != task.State {
			logger.Warnw("ignoring task state update due to concurrent operation",
				"task_id", task.ID,
				"current_epoch", existingTask.Epoch,
				"current_state", existingTask.State,
				"request_epoch", task.Epoch,
				"target_state", api.ServingTaskStateDeploying)
			updatedTask = existingTask
			return api.NewErrConflict("task is being edited by other, retry later")
		}

		prevSt := existingTask.State
		prevOg := existingTask.OngoingStatus
		prevJobID := existingTask.JobID

		// 生成新的jobID
		newJobID := types.NewUUID()

		// 更新任务状态和jobId
		existingTask.State = int32(api.ServingTaskStateDeploying)
		existingTask.OngoingStatus = int32(api.ServingOngoingStatusSending)
		existingTask.JobID = newJobID
		existingTask.Epoch++
		existingTask.UpdatedAt = time.Now()
		existingTask.StartedAt = time.Now()
		existingTask.StoppedAt = time.Time{}

		// 保存更新
		if err := s.taskRepo.Update(ctx, tx, existingTask); err != nil {
			return api.NewErrInternal(err)
		}

		updatedTask = existingTask

		logger.Infow("successfully updated task state to deploying",
			"task_id", task.ID,
			"job_id", existingTask.JobID)

		if err := s.appendInferStateEvent(ctx, tx, existingTask.ID,
			prevSt, prevOg,
			existingTask.State, existingTask.OngoingStatus,
			prevJobID, existingTask.JobID,
			existingTask.Epoch,
			api.InferServingEventSourceAPI); err != nil {
			return err
		}
		if err := s.appendInferActionEvent(ctx, tx, existingTask.ID,
			api.InferServingEventTypeStartRequested, api.InferServingEventSourceAPI, nil); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return updatedTask, nil
}

// UpdateTaskStateToScaling 更新任务状态为扩缩容中（仅更新状态，不发送JM）
// 用于在handler层先更新状态到ongoing_status，然后再判断leader
func (s *servingTaskMgr) UpdateTaskStateToScaling(
	ctx context.Context,
	task *api.ServingTaskPO,
	cancel bool,
) error {
	logger := trace.GetLogger(ctx)
	// 需要先校验配额是否合理，如果不合理，则返回错误
	if !cancel {
		header, _ := types.HeaderFromContext(ctx)
		if header == nil {
			return api.NewErrInternalWithMessage("header not found in context")
		}

		ok, err := s.client.PreCheckQuota(ctx, header, task.Resources, task.DesiredReplicas)
		if !ok {
			if errors.Is(err, api.ErrValidation) {
				return err
			}
			return api.NewErrInternal(err)
		}
	}

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		_ = cancel // TODO - 后续优化update性能时需要区分是否cancel
		// 对于扩缩容场景，需要更新Resources字段（包含P/D副本数）
		// 使用UpdateStatus只更新指定字段，优化性能

		// 获取并锁定任务记录
		existingTask, err := s.taskRepo.GetForUpdate(ctx, tx, task.ID)
		if err != nil {
			return api.NewErrInternal(err)
		}

		// 检查Epoch，如果变化说明有并发操作，不更新，等待MQ通知
		if existingTask.Epoch != task.Epoch && existingTask.State != task.State {
			logger.Warnw("ignoring task state update due to concurrent operation",
				"task_id", task.ID,
				"current_epoch", existingTask.Epoch,
				"current_state", existingTask.State,
				"request_epoch", task.Epoch,
				"target_state", api.ServingTaskStateScaling)
			return nil
		}

		// 使用UpdateStatus只更新需要的字段，优化性能
		updates := map[string]interface{}{
			"desired_replicas": task.DesiredReplicas,
			"last_replicas":    task.LastReplicas,
			"resources":        task.Resources, // 更新Resources字段，确保P/D副本数变更被保存
			"state":            int32(api.ServingTaskStateScaling),
			"ongoing_status":   int32(api.ServingOngoingStatusSending),
		}

		if err := s.taskRepo.UpdateStatus(ctx, tx, task.ID, updates); err != nil {
			return api.NewErrInternal(err)
		}

		prevSt := existingTask.State
		prevOg := existingTask.OngoingStatus
		prevJobID := existingTask.JobID
		if err := s.appendInferStateEvent(ctx, tx, task.ID,
			prevSt, prevOg,
			int32(api.ServingTaskStateScaling), int32(api.ServingOngoingStatusSending),
			prevJobID, prevJobID,
			existingTask.Epoch,
			api.InferServingEventSourceAPI); err != nil {
			return err
		}
		evType := api.InferServingEventTypeScaleRequested
		if cancel {
			evType = api.InferServingEventTypeCancelScale
		}
		return s.appendInferActionEvent(ctx, tx, task.ID, evType, api.InferServingEventSourceAPI,
			map[string]interface{}{"desired_replicas": task.DesiredReplicas})
	})
}

// updateTaskStateInTx 在事务中更新状态并写一条状态迁移动账事件
// keepJobID：true=保留库中当前 job_id 不变；
// false=将 job_id 设为 task.JobID（回滚会先把 persistTask.JobID 置空以清空）。勿把 false 理解成“生成新 job_id”。
func (s *servingTaskMgr) updateTaskStateInTx(
	ctx context.Context,
	tx *gorm.DB,
	task *api.ServingTaskPO,
	state api.ServingTaskState,
	ongoingStatus api.ServingOngoingStatus,
	keepJobID bool,
) error {
	logger := trace.GetLogger(ctx)

	// 获取并锁定任务记录
	existingTask, err := s.taskRepo.GetForUpdate(ctx, tx, task.ID)
	if err != nil {
		return api.NewErrInternal(err)
	}

	// 检查Epoch，如果变化说明有并发操作，不更新，等待MQ通知
	if existingTask.Epoch != task.Epoch && existingTask.State != task.State {
		logger.Warnw("ignoring task state update due to concurrent operation",
			"task_id", task.ID,
			"current_epoch", existingTask.Epoch,
			"current_state", existingTask.State,
			"request_epoch", task.Epoch,
			"target_state", state)
		return nil
	}

	prevSt := existingTask.State
	prevOg := existingTask.OngoingStatus
	prevJobID := existingTask.JobID

	// 更新任务状态和 job_id
	existingTask.DesiredReplicas = task.DesiredReplicas
	existingTask.LastReplicas = task.LastReplicas
	existingTask.State = int32(state)
	// keepJobID=true 保留库中 job_id；false 时写入 task.JobID（回滚时为空）。错误实现曾在此生成新 UUID，造成 not_deployed 仍带 job_id，后续 Start 跳过 SubmitJob 却 200。
	if !keepJobID {
		existingTask.JobID = task.JobID
	}
	existingTask.OngoingStatus = int32(ongoingStatus)
	existingTask.Epoch++
	existingTask.UpdatedAt = time.Now()

	// 保存更新 (TODO - 后续优化只改动部分字段)
	if err := s.taskRepo.Update(ctx, tx, existingTask); err != nil {
		return api.NewErrInternal(err)
	}

	return s.appendInferStateEvent(ctx, tx, existingTask.ID,
		prevSt, prevOg,
		existingTask.State, existingTask.OngoingStatus,
		prevJobID, existingTask.JobID,
		existingTask.Epoch,
		api.InferServingEventSourceAPI)
}

// StopServingTask 停止指定的推理任务
func (s *servingTaskMgr) StopServingTask(ctx context.Context, task *api.ServingTaskPO) error {
	// 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil {
		return api.NewErrInternalWithMessage("header not found in context or invalid")
	}
	logger := trace.GetLogger(ctx)
	logger.Infof("stopping serving task %v", task.ID)

	// 1. 调用JM接口取消任务
	err := s.client.StopJob(
		ctx,
		header,
		&task.JobID,
		&task.ID,
	)
	if err != nil {
		logger.Errorf("failed to stop job for %v: %v", task.ID, err)
		return api.NewErrJMRejected(err)
	}

	// 2. 更新任务状态为停止中 (先用数据库行级锁)
	err = executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		// 获取并锁定任务记录
		existingTask, err := s.taskRepo.GetForUpdate(ctx, tx, task.ID)
		if err != nil {
			return api.NewErrInternal(err)
		}

		// 检查Epoch， 如果变化说明有并发操作，不更新，等待MQ通知
		if existingTask.Epoch != task.Epoch && existingTask.State != task.State {
			logger.Warnw("ignoring task state update due to concurrent operation",
				"task_id", task.ID,
				"current_epoch", existingTask.Epoch,
				"current_state", existingTask.State,
				"request_epoch", task.Epoch,
				"target_state", api.ServingTaskStateStopping)
		} else {
			prevSt := existingTask.State
			prevOg := existingTask.OngoingStatus
			prevJobID := existingTask.JobID
			// 更新任务状态和jobId
			existingTask.State = int32(api.ServingTaskStateStopping)
			existingTask.OngoingStatus = int32(api.ServingOngoingStatusInProgress)
			existingTask.Epoch++

			// 保存更新 （后续优化只改动部分字段）
			if err := s.taskRepo.Update(ctx, tx, existingTask); err != nil {
				return api.NewErrInternal(err)
			}
			if err := s.appendInferStateEvent(ctx, tx, existingTask.ID,
				prevSt, prevOg,
				existingTask.State, existingTask.OngoingStatus,
				prevJobID, existingTask.JobID,
				existingTask.Epoch,
				api.InferServingEventSourceAPI); err != nil {
				return err
			}
			if err := s.appendInferActionEvent(ctx, tx, existingTask.ID,
				api.InferServingEventTypeStopRequested, api.InferServingEventSourceAPI, nil); err != nil {
				return err
			}
		}

		return nil
	})
	// 如果写盘失败，既然已经停止了任务，就不进行回滚，返回不同的错误码，等待MQ消息
	if err != nil {
		logger.Errorf("failed to update task state when stopping %v: %v", task.ID, err)
		return fmt.Errorf("%w", api.ErrCommitAfterJM)
	}

	logger.Infof("successfully stopping serving task %v", task.ID)
	return nil
}

// PublishServingTask 发布指定ID的推理任务为服务
func (s *servingTaskMgr) PublishServingTask(
	ctx context.Context,
	id types.UUID,
	param *api.ServingTaskPublishParams,
) (*types.UUID, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("publish serving task: %v with params: %+v", id, param)

	// 1. 从 context 中获取 header
	header, _ := types.HeaderFromContext(ctx)
	if header == nil || header.GetContext() == nil || header.GetUser() == nil {
		return nil, api.NewErrInternalWithMessage("header not found in context or invalid")
	}

	// 2. 先获取任务信息
	task, err := s.taskRepo.GetWithInstance(ctx, s.db, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound
		}

		return nil, api.NewErrInternal(err)
	}

	// 3. 检查项目ID是否匹配
	if task.ProjectID.String() != header.GetContext().ProjectId {
		return nil, api.NewErrValidation("project_id", "project_id mismatch")
	}

	// 4. 检查权限：需要检查属主
	if task.CreatorID != header.GetUser().Id {
		logger.Errorf(
			"you are not allowed to publish serving task owned by others, task creator: %d, current user: %d",
			task.CreatorID,
			header.GetUser().Id,
		)
		return nil, api.ErrPermissionDenied
	}

	// 5. APP 任务不进入推理服务市场发布流（应用市场后续单独设计）
	if api.ServingTaskType(task.TaskType).IsApp() {
		return nil, api.NewErrValidation(
			"task_type",
			"APP tasks cannot be published to inference service marketplace",
		)
	}

	// 6. 检查任务状态是否可发布
	taskState := api.ServingTaskState(task.State)
	if taskState != api.ServingTaskStateDeployed {
		return nil, fmt.Errorf(
			"serving task must be in deployed state, current state: %s: %w",
			taskState.String(),
			api.ErrConflict,
		)
	}

	// 7. 检查是否有运行时实例信息
	if task.RuntimeInstance == nil {
		return nil, fmt.Errorf("serving task must have runtime instance information: %w", api.ErrConflict)
	}

	// 8. 构建 InferServicePO 对象
	servicePO := &api.InferServicePO{
		BaseModel: types.BaseModel{
			ID: types.NewUUID(),
		},
		Name:           param.Name,
		InferServingID: id,
		ScopeType:      int32(param.ScopeType),
		State:          int32(api.InferServiceStateOn),
		OrganizationID: param.OrganizationID, // 创属组织ID
		ProjectID:      param.ProjectID,      // 创属项目ID
		CreatorID:      task.CreatorID,
		Description:    &param.Description,
		ModelInfo:      task.ModelInfo,
	}

	// 9. 插入发布记录并写审计事件（同一事务）
	var outID *types.UUID
	if pubErr := executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := s.svcRepo.Add(ctx, tx, servicePO); err != nil {
			if errors.Is(err, repo.ErrConstraintViolation) {
				return api.NewErrConflict(
					"publishing failed: task already published to this scope or service name already exists",
				)
			}
			return api.NewErrInternal(err)
		}
		if err := s.appendInferActionEvent(ctx, tx, id, api.InferServingEventTypePublish,
			api.InferServingEventSourceAPI,
			map[string]interface{}{"service_name": param.Name, "scope_type": param.ScopeType}); err != nil {
			return err
		}
		outID = &servicePO.ID
		return nil
	}); pubErr != nil {
		return nil, pubErr
	}

	logger.Infof("published serving task %v as service %v", id, servicePO.ID)

	return outID, nil
}

// validateTaskForOperation 验证任务是否可以操作（启动、扩缩容）, 返回运行时配置
func (s *servingTaskMgr) validateTaskForOperation(
	task *api.ServingTaskPO,
) ([]string, *runtimemanager.RuntimeDefinition, error) {
	if task == nil {
		return nil, nil, api.NewErrInternalWithMessage("task cannot be nil")
	}

	// 检查必要配置
	if task.ServingConfig == nil {
		// 只有改数据库才可能出现这种情况, 所以是5xx错误
		return nil, nil, api.NewErrInternalWithMessage("serving config is required")
	}

	if task.Resources == nil {
		// 只有改数据库才可能出现这种情况, 所以是5xx错误
		return nil, nil, api.NewErrInternalWithMessage("resource configuration is required")
	}

	// 如果使用了加速卡， 还需要获取加速卡资源元信息
	mmodels := []string{}
	switch api.ServingDeployMode(task.DeployMode) {
	case api.ServingDeployModeSingle, api.ServingDeployModeMulti:
		mmodel := task.Resources.Resource.AcceleratorMachineModel()
		if mmodel == "" {
			return nil, nil, api.NewErrInternalWithMessage("not accelerator configured in resource demand")
		}
		mmodels = append(mmodels, mmodel)

	case api.ServingDeployModeXpYdPool:
		_mmodels, err := task.Resources.Roleset.AcceleratorMachineModel()
		if err != nil {
			return nil, nil, api.NewErrInternal(err)
		}
		mmodels = append(mmodels, _mmodels...)
	case api.ServingDeployModeSingleCPU:
		// 单CPU模式不需要获取加速卡型号
		_ = mmodels
	default:
		return nil, nil, fmt.Errorf("%w: unsupported deploy mode: %v", api.ErrInternal, task.DeployMode)
	}

	// 验证运行时配置 (目前这里是查数据库，新起一个context)
	rt, err := s.validateRuntime(context.Background(), api.ServingTaskType(task.TaskType), task.ServingConfig)
	if err != nil {
		return nil, nil, err
	}

	return mmodels, rt, nil
}

// ReportScopedServingTasks 统计指定范围内的推理任务数量
func (s *servingTaskMgr) ReportScopedServingTasks(
	ctx context.Context,
	param *api.ServingTaskReportParams,
) (map[string]int64, error) {
	if param == nil {
		return nil, api.NewErrInternalWithMessage("nil report params")
	}

	stats, err := s.taskRepo.ReportCountsByState(ctx, s.db, param)
	if err != nil {
		return nil, api.NewErrInternal(err)
	}

	return stats, nil
}

// ExecuteTaskStateChange 执行任务状态变更逻辑
func (s *servingTaskMgr) ExecuteTaskStateChange(
	ctx context.Context,
	event *commonpb.JobEvent,
	currentState string,
) (string, *pbjm.JobStatus, error) {
	zap.S().Infow("Executing task state change",
		"jobId", event.JobId,
		"workloadId", event.WorkloadId,
		"jobState", event.GetJobState().String(),
		"currentState", currentState,
	)

	// 特殊处理DELETE、STOPPING、STOPPED事件：这些事件来得很快，不需要查询JM，直接设置状态
	jobState := event.GetJobState()
	if jobState == commonpb.JobState_DELETED ||
		jobState == commonpb.JobState_STOPPING ||
		jobState == commonpb.JobState_STOPPED {
		zap.S().Infow("Handling termination kind of event, skipping JM query",
			"jobId", event.JobId,
			"workloadId", event.WorkloadId,
			"jobState", jobState.String(),
		)

		// 对于这些事件，直接使用状态推断函数，不传入JobStatus
		newState, err := fsm.InferNewStateFromJobStatus(currentState, jobState, nil)
		if err != nil {
			return "", nil, api.NewErrInternal(err)
		}

		// 返回一个空的JobStatus，因为这些事件不需要JobStatus信息
		return newState, nil, nil
	}

	header := util.CreateServiceHeader()
	jobID := types.MustParseUUID(event.JobId) // 这里不会失败，因为已经检查过ID的合法性
	job, err := s.client.GetJob(ctx, header, &jobID)
	if err != nil {
		return "", nil, api.NewErrInternal(err)
	}
	// 如果获取的job为nil，则返回错误
	if job == nil || job.Status == nil {
		return "", nil, api.NewErrInternalWithMessage("failed to get job from JM")
	}

	// 使用状态推断函数根据当前状态、JobState和JobStatus推断新状态
	newState, err := fsm.InferNewStateFromJobStatus(currentState, event.GetJobState(), job.Status)
	if err != nil {
		return "", nil, api.NewErrInternal(err)
	}

	return newState, job.Status, nil
}

// getParallelParamsFromDemand 从ResourceDemand获取tensor-parallel-size和pipeline-parallel-size
func (s *servingTaskMgr) getParallelParamsFromDemand(
	demand *api.ServingResourceDemand,
) *parallelParams {
	result := &parallelParams{}

	if demand == nil {
		return result
	}

	if demand.Resource != nil {
		// 单实例资源需求模式
		s.extractInstanceParams(
			demand.Resource,
			&result.tensorParallelSize,
			&result.pipelineParallelSize,
		)
		return result
	}

	if demand.Roleset != nil {
		// P/D分离模式
		result.isPDSeparated = true
		s.extractInstanceParams(
			demand.Roleset.Prefill,
			&result.prefillTensorParallelSize,
			&result.prefillPipelineParallelSize,
		)
		s.extractInstanceParams(
			demand.Roleset.Decoder,
			&result.decoderTensorParallelSize,
			&result.decoderPipelineParallelSize,
		)
	}

	return result
}

// extractInstanceParams 从InstanceResourceDemand中提取并行参数（通用函数）
func (s *servingTaskMgr) extractInstanceParams(
	demand *api.InstanceResourceDemand,
	tensorParallelSize, pipelineParallelSize *int32,
) {
	if demand == nil {
		return
	}
	if demand.ResourcePerNode != nil {
		*tensorParallelSize = demand.ResourcePerNode.AcceleratorCount
	}
	*pipelineParallelSize = demand.Nodes
}

// buildRuntimeInfoFromTask 从taskPO的ServingConfig和ResourceDemand构建RuntimeInfo，并设置默认值
func (s *servingTaskMgr) buildRuntimeInfoFromTask(taskPO *api.ServingTaskPO) *api.RuntimeParams {
	if api.ServingTaskType(taskPO.TaskType).IsApp() {
		return nil
	}
	// 自定义后端：使用 runtime 嵌套结构，与非自定义后端保持一致
	if taskPO.ServingConfig != nil && taskPO.ServingConfig.IsCustomBackend() {
		innerParams := api.RuntimeParams{}
		if len(taskPO.ServingConfig.RuntimeParams) > 0 {
			maps.Copy(innerParams, taskPO.ServingConfig.RuntimeParams)
		}
		runtimeInfo := api.RuntimeParams{
			"runtime":  innerParams,
			"protocol": s.getTaskProtocol(taskPO),
		}
		return &runtimeInfo
	}

	// 非自定义后端：构建标准 vLLM 结构
	defaultParams := api.RuntimeParams{
		"trust_remote_code": true,
		"uvicorn-log-level": "warning",
	}

	params := s.getParallelParamsFromDemand(taskPO.Resources)

	var runtimeInfo *api.RuntimeParams
	if params.isPDSeparated {
		// PD分离模式：构建 prefill 和 decode 两个部分
		runtimeInfo = s.buildPDSeparatedRuntimeInfo(defaultParams, params)
	} else {
		// 单实例模式：构建 runtime 部分
		runtimeInfo = s.buildSingleInstanceRuntimeInfo(defaultParams, params)
	}

	// 应用运行时参数（runtime_params 和 vllm_params 二选一）
	// 优先使用 runtime_params（新方式），否则使用 vllm_params（向后兼容）
	hasRuntimeParams := taskPO.ServingConfig != nil && len(taskPO.ServingConfig.RuntimeParams) > 0
	if hasRuntimeParams {
		runtimeInfo = s.applyRuntimeParams(runtimeInfo, taskPO)
	} else {
		runtimeInfo = s.applyVllmParams(runtimeInfo, taskPO)
	}

	return runtimeInfo
}

// buildPDSeparatedRuntimeInfo 构建PD分离模式的RuntimeInfo
func (s *servingTaskMgr) buildPDSeparatedRuntimeInfo(
	defaultParams api.RuntimeParams,
	params *parallelParams,
) *api.RuntimeParams {
	runtimeInfo := api.RuntimeParams{}

	// 构建 prefill 和 decode 部分
	runtimeInfo["prefill"] = s.buildRuntimeParamsWithParallel(
		defaultParams,
		params.prefillTensorParallelSize,
		params.prefillPipelineParallelSize,
	)
	runtimeInfo["decode"] = s.buildRuntimeParamsWithParallel(
		defaultParams,
		params.decoderTensorParallelSize,
		params.decoderPipelineParallelSize,
	)

	return &runtimeInfo
}

// buildSingleInstanceRuntimeInfo 构建单实例模式的RuntimeInfo
func (s *servingTaskMgr) buildSingleInstanceRuntimeInfo(
	defaultParams api.RuntimeParams,
	params *parallelParams,
) *api.RuntimeParams {
	runtimeParams := s.buildRuntimeParamsWithParallel(
		defaultParams,
		params.tensorParallelSize,
		params.pipelineParallelSize,
	)
	runtimeInfo := api.RuntimeParams{
		"runtime": runtimeParams,
	}
	return &runtimeInfo
}

// buildRuntimeParamsWithParallel 构建包含并行参数的RuntimeParams
func (s *servingTaskMgr) buildRuntimeParamsWithParallel(
	defaultParams api.RuntimeParams,
	tensorParallelSize, pipelineParallelSize int32,
) api.RuntimeParams {
	params := make(api.RuntimeParams)
	maps.Copy(params, defaultParams)
	if tensorParallelSize > 0 {
		params["tensor-parallel-size"] = tensorParallelSize
	}
	if pipelineParallelSize > 0 {
		params["pipeline-parallel-size"] = pipelineParallelSize
	}
	return params
}

// applyVllmParams 应用VllmParams到RuntimeInfo，在PD分离模式下同时覆盖prefill和decode
func (s *servingTaskMgr) applyVllmParams(
	runtimeInfo *api.RuntimeParams,
	taskPO *api.ServingTaskPO,
) *api.RuntimeParams {
	if taskPO == nil || taskPO.ServingConfig == nil || len(taskPO.ServingConfig.VllmParams) == 0 {
		return runtimeInfo
	}

	vllmParams := taskPO.ServingConfig.VllmParams

	// 检查是否为PD分离模式（包含prefill和decode键）
	if s.applyVllmParamsToPDSeparated(runtimeInfo, vllmParams) {
		return runtimeInfo
	}

	// 单实例模式：覆盖runtime部分
	if s.applyVllmParamsToSingleInstance(runtimeInfo, vllmParams) {
		return runtimeInfo
	}

	// 如果没有嵌套结构，直接覆盖顶层
	maps.Copy(*runtimeInfo, vllmParams)

	return runtimeInfo
}

// applyRuntimeParams 应用 RuntimeParams 到 RuntimeInfo
// 仅在提供了 runtime_name 时使用，用于框架特定的参数配置
// 支持 vllm, xinference, sglang 等不同框架
func (s *servingTaskMgr) applyRuntimeParams(
	runtimeInfo *api.RuntimeParams,
	taskPO *api.ServingTaskPO,
) *api.RuntimeParams {
	if taskPO == nil || taskPO.ServingConfig == nil {
		return runtimeInfo
	}

	// 只有在提供了 runtime_name 时才应用 runtime_params
	if taskPO.ServingConfig.RuntimeName == "" {
		return runtimeInfo
	}

	userParams := taskPO.ServingConfig.RuntimeParams
	if len(userParams) == 0 {
		return runtimeInfo
	}

	// 复用 applyVllmParams 的逻辑（因为结构相同）
	// 检查是否为PD分离模式（包含prefill和decode键）
	if s.applyVllmParamsToPDSeparated(runtimeInfo, userParams) {
		return runtimeInfo
	}

	// 单实例模式：覆盖runtime部分
	if s.applyVllmParamsToSingleInstance(runtimeInfo, userParams) {
		return runtimeInfo
	}

	// 如果没有嵌套结构，直接覆盖顶层
	maps.Copy(*runtimeInfo, userParams)

	return runtimeInfo
}

// applyVllmParamsToPDSeparated 在PD分离模式下应用VllmParams到prefill和decode
func (s *servingTaskMgr) applyVllmParamsToPDSeparated(
	runtimeInfo *api.RuntimeParams,
	vllmParams api.RuntimeParams,
) bool {
	// 检查是否同时包含prefill和decode键
	if !s.applyVllmParamsToKey(runtimeInfo, "prefill", vllmParams) {
		return false
	}
	if !s.applyVllmParamsToKey(runtimeInfo, "decode", vllmParams) {
		return false
	}
	return true
}

// applyVllmParamsToSingleInstance 在单实例模式下应用VllmParams到runtime
func (s *servingTaskMgr) applyVllmParamsToSingleInstance(
	runtimeInfo *api.RuntimeParams,
	vllmParams api.RuntimeParams,
) bool {
	return s.applyVllmParamsToKey(runtimeInfo, "runtime", vllmParams)
}

// applyVllmParamsToKey 将VllmParams应用到指定键的RuntimeParams（通用函数）
func (s *servingTaskMgr) applyVllmParamsToKey(
	runtimeInfo *api.RuntimeParams,
	key string,
	vllmParams api.RuntimeParams,
) bool {
	val, hasKey := (*runtimeInfo)[key]
	if !hasKey {
		return false
	}

	params, ok := val.(api.RuntimeParams)
	if !ok {
		return false
	}

	maps.Copy(params, vllmParams)
	(*runtimeInfo)[key] = params
	return true
}

// buildInstanceEndpointURL 构建实例的 EndpointURL
// 根据是否使用自定义 backend 以及协议类型，动态构建访问端点 URL
func (s *servingTaskMgr) buildInstanceEndpointURL(task *api.ServingTaskPO) string {
	if task == nil || s.cfg == nil {
		return ""
	}
	base := strings.TrimRight(strings.TrimSpace(s.cfg.Common.Dataplane.Endpoint), "/")
	prefix := s.cfg.Common.Dataplane.InferURLPrefix
	if task.ServingConfig == nil || task.ServingConfig.CustomBackend == nil {
		return fmt.Sprintf("%s%s/%s", base, prefix, "v1")
	}
	cb := task.ServingConfig.CustomBackend
	if api.ServingTaskType(task.TaskType).IsApp() {
		return s.buildAppInstanceEndpointURL(task, base, cb)
	}
	svcName := ""
	if task.ModelInfo != nil {
		svcName = task.ModelInfo.ServedName
	}
	primaryPath := cb.GetPrimaryInferPath()
	if primaryPath == "" {
		return fmt.Sprintf("%s%s/%s", base, prefix, "v1")
	}
	primaryPath = strings.ReplaceAll(primaryPath, "{model-id}", svcName)
	primaryPath = adapter.ReplaceGatewayPathPlaceholder(primaryPath, task.ID.String())
	return fmt.Sprintf("%s%s/%s%s", base, prefix, svcName, primaryPath)
}

// buildAppInstanceEndpointURL APP：优先 app_hostname，否则平台入口 + /apps/<task_id> + 业务路径（与 Gateway HTTPRoute 一致）
func (s *servingTaskMgr) buildAppInstanceEndpointURL(
	task *api.ServingTaskPO,
	base string,
	cb *api.CustomBackendConfig,
) string {
	primaryPath := cb.GetPrimaryInferPath()
	if primaryPath == "" {
		primaryPath = "/"
	}
	processed := adapter.ReplaceGatewayPathPlaceholder(primaryPath, task.ID.String())
	if processed == "" {
		processed = "/"
	}
	if !strings.HasPrefix(processed, "/") {
		processed = "/" + processed
	}
	if host := strings.TrimSpace(cb.AppHostname); host != "" {
		scheme := "https"
		if u, err := url.Parse(s.cfg.Common.Dataplane.Endpoint); err == nil && u.Scheme != "" {
			scheme = u.Scheme
		}
		return (&url.URL{Scheme: scheme, Host: host, Path: processed}).String()
	}
	appPrefix := adapter.AppGatewayHTTPPathPrefix(task.TaskType, task.ID.String())
	if processed == "/" {
		return base + appPrefix + "/"
	}
	return base + appPrefix + processed
}

// getTaskProtocol 获取任务的推理协议
func (s *servingTaskMgr) getTaskProtocol(task *api.ServingTaskPO) string {
	if task.ServingConfig != nil && task.ServingConfig.CustomBackend != nil {
		if task.ServingConfig.CustomBackend.Protocol != "" {
			return task.ServingConfig.CustomBackend.Protocol
		}
	}
	return "openai" // 默认协议
}

// buildInstanceInternalEndpoints 写入 internal_endpoints.service（servicename.namespace:port，集群内访问）
func (s *servingTaskMgr) buildInstanceInternalEndpoints(taskPO *api.ServingTaskPO) *api.InternalEndpoints {
	if s.cfg == nil {
		return nil
	}
	ns := s.cfg.Common.Dataplane.Namespace
	addr := adapter.K8sClusterServiceHostPort(taskPO, ns)
	if addr == "" {
		return nil
	}
	return &api.InternalEndpoints{Service: addr}
}

// createInstanceFromTask 从taskPO创建instance，包含从taskPO获取的额外信息
func (s *servingTaskMgr) createInstanceFromTask(
	ctx context.Context,
	tx *gorm.DB,
	taskPO *api.ServingTaskPO,
	jobStatus *pbjm.JobStatus,
) error {
	if taskPO == nil {
		return api.NewErrInternalWithMessage("taskPO is nil")
	}

	instance := &api.ServingInstancePO{
		InferServingID: taskPO.ID,
		Name:           taskPO.ModelInfo.ServedName, // 从taskPO获取实例名称
	}

	// 从taskPO的ServingConfig和ResourceDemand获取RuntimeInfo，并设置默认值
	instance.RuntimeInfo = s.buildRuntimeInfoFromTask(taskPO)
	instance.InternalEndpoints = s.buildInstanceInternalEndpoints(taskPO)

	// 如果有JobStatus，填充相关字段
	if jobStatus != nil {
		instance.ActualReplicas = jobStatus.ReadyReplicas
		instance.InstanceState = jobStatus.State.String()
		instance.StateReason = jobStatus.StateReason
		if jobStatus.StartedAt != nil {
			instance.StartedAt = jobStatus.StartedAt.AsTime()
		}
	}

	// APP 无 Prometheus 指标路径时，部署完成即可根据就绪副本数写入健康状态（与 K8s 就绪回调规则一致）
	if jobStatus != nil && api.ServingTaskType(taskPO.TaskType).IsApp() {
		instance.HealthStatus = servingHealthStatusFromReplicaCounts(jobStatus.ReadyReplicas, taskPO.DesiredReplicas)
		instance.LastHealthCheck = time.Now()
	}

	// 设置 EndpointURL（根据自定义 backend 配置动态构建）
	instance.EndpointURL = s.buildInstanceEndpointURL(taskPO)

	return s.instanceRepo.Add(ctx, tx, instance)
}

// handleInstanceForStateChange 根据状态变更处理instance的创建和更新
func (s *servingTaskMgr) handleInstanceForStateChange(
	ctx context.Context,
	tx *gorm.DB,
	params *api.PostProcessTaskStateChangeParams,
) error {
	if params == nil || params.TaskID.IsEmpty() {
		return api.NewErrInternalWithMessage("nil input params or task id is empty")
	}

	// 部署失败：仍保留实例行时清理健康字段，避免展示过期健康状态
	if params.State == api.ServingTaskStateDeployFailed {
		if err := s.resetInstanceHealthStatusToUnknown(ctx, tx, params.TaskID); err != nil {
			return fmt.Errorf("failed to reset instance health status: %w", err)
		}
		return nil
	}

	if params.State == api.ServingTaskStateDeployed || params.State == api.ServingTaskStateScaling {
		return s.handleInstanceForDeployedOrScalingState(ctx, tx, params)
	}

	return nil
}

// handleInstanceForDeployedOrScalingState 已部署 / 扩缩容：更新或创建 infer_serving_instances
func (s *servingTaskMgr) handleInstanceForDeployedOrScalingState(
	ctx context.Context,
	tx *gorm.DB,
	params *api.PostProcessTaskStateChangeParams,
) error {
	taskPO, err := s.taskRepo.Get(ctx, tx, params.TaskID)
	if err != nil {
		return fmt.Errorf("failed to get task: %w", err)
	}

	if params.JobStatus == nil {
		return s.createInstanceFromTask(ctx, tx, taskPO, nil)
	}

	instanceUpdates := map[string]interface{}{
		"actual_replicas": params.JobStatus.ReadyReplicas,
		"instance_state":  params.JobStatus.State.String(),
		"state_reason":    params.JobStatus.StateMessage,
		"updated_at":      time.Now(),
	}
	var newAppHealth int32
	var prevAppHealth int32
	trackAppHealth := api.ServingTaskType(taskPO.TaskType).IsApp()
	if trackAppHealth {
		prevAppHealth = int32(api.ServingHealthStatusUnknown)
		if inst, ierr := s.instanceRepo.GetByServingID(ctx, tx, params.TaskID); ierr == nil {
			prevAppHealth = inst.HealthStatus
		} else if !errors.Is(ierr, gorm.ErrRecordNotFound) {
			return fmt.Errorf("failed to get instance for health: %w", ierr)
		}
		newAppHealth = servingHealthStatusFromReplicaCounts(
			params.JobStatus.ReadyReplicas,
			taskPO.DesiredReplicas,
		)
		instanceUpdates["health_status"] = newAppHealth
		instanceUpdates["last_health_check"] = time.Now()
	}

	result := tx.WithContext(ctx).
		Model(&api.ServingInstancePO{}).
		Where("infer_serving_id = ?", params.TaskID).
		Updates(instanceUpdates)

	if result.Error != nil {
		return fmt.Errorf("failed to update instance status: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return s.createInstanceFromTask(ctx, tx, taskPO, params.JobStatus)
	}
	if trackAppHealth {
		if err := s.appendInferHealthChangeStateEvent(ctx, tx, taskPO, prevAppHealth, newAppHealth, api.InferServingEventSourceMQHandler); err != nil {
			return err
		}
	}
	return nil
}

// resetInstanceHealthStatusToUnknown 将实例健康状态重置为未知并清空上次探测时间（未部署前由删除实例行承担语义）
func (s *servingTaskMgr) resetInstanceHealthStatusToUnknown(
	ctx context.Context,
	tx *gorm.DB,
	servingID types.UUID,
) error {
	if servingID.IsEmpty() {
		return nil
	}
	updates := map[string]interface{}{
		"health_status":     int32(api.ServingHealthStatusUnknown),
		"last_health_check": gorm.Expr("NULL"),
	}
	return s.instanceRepo.UpdateStatus(ctx, tx, servingID, updates)
}

// syncInferServiceShadowFieldsOnTaskUpdate 在非 APP 任务上同步 inference_service 影子行的名称/描述等；APP 无影子行。
func (s *servingTaskMgr) syncInferServiceShadowFieldsOnTaskUpdate(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
	update *api.ServingTaskPO,
	task *api.ServingTaskPO,
	logger *zap.SugaredLogger,
) error {
	if api.ServingTaskType(task.TaskType).IsApp() {
		return nil
	}
	updates := map[string]interface{}{
		"name":        update.Name,
		"description": update.Description,
		"model_info":  update.ModelInfo,
	}
	if err := s.svcRepo.UpdateFields(ctx, tx, id, updates); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Warnf("inference service not found for task %v, skipping service update", id)
			return nil
		}
		return api.NewErrInternal(err)
	}
	logger.Infof("updated inference service (name, description, modelInfo): %v", id)
	return nil
}

// applyInferServicePostProcessForStateChange 在任务状态变更后更新市场表或（APP）仅清理 instance。
func (s *servingTaskMgr) applyInferServicePostProcessForStateChange(
	ctx context.Context,
	tx *gorm.DB,
	params *api.PostProcessTaskStateChangeParams,
	newState api.ServingTaskState,
	isApp bool,
) error {
	if isApp {
		if newState != api.ServingTaskStateNotDeployed {
			return nil
		}
		if err := s.instanceRepo.DeleteByServingID(ctx, tx, params.TaskID); err != nil {
			return fmt.Errorf("failed to delete instance: %w", err)
		}
		return nil
	}
	return s.syncInferServiceMarketStateAfterTaskTransition(ctx, tx, params.TaskID, newState)
}

// syncInferServiceMarketStateAfterTaskTransition 在 Inference 任务上根据新状态更新 inference_service 并清理 instance。
func (s *servingTaskMgr) syncInferServiceMarketStateAfterTaskTransition(
	ctx context.Context,
	tx *gorm.DB,
	taskID types.UUID,
	newState api.ServingTaskState,
) error {
	switch newState {
	case api.ServingTaskStateDeployed, api.ServingTaskStateScaling:
		if err := s.svcRepo.UpdateStateByTaskID(ctx, tx, taskID, api.InferServiceStateOn); err != nil {
			return fmt.Errorf("failed to update inference service state to On: %w", err)
		}
	case api.ServingTaskStateNotDeployed:
		zap.S().Infow("Updating inference service state to Off and deleting instance", "taskId", taskID)
		if err := s.svcRepo.UpdateStateByTaskID(ctx, tx, taskID, api.InferServiceStateOff); err != nil {
			return fmt.Errorf("failed to update inference service state to Off: %w", err)
		}
		if err := s.instanceRepo.DeleteByServingID(ctx, tx, taskID); err != nil {
			return fmt.Errorf("failed to delete instance: %w", err)
		}
	}
	return nil
}

// PostProcessTaskStateChange 执行任务状态变更后置处理
func (s *servingTaskMgr) PostProcessTaskStateChange(
	ctx context.Context,
	params *api.PostProcessTaskStateChangeParams,
) error {
	zap.S().Infow("Post-processing task state change",
		"taskId", params.TaskID,
		"jobId", params.JobID,
		"newState", params.State,
		"ongoing", params.Ongoing,
	)

	// 1. 直接使用解析后的状态
	newState := params.State
	newOngoingStatus := params.Ongoing

	// 2. 准备task表的更新数据
	taskUpdates := map[string]interface{}{
		"state":          int32(newState),
		"ongoing_status": int32(newOngoingStatus),
	}

	if params.JobStatus != nil {
		// 正常情况：有JobStatus
		taskUpdates["job_id"] = params.JobID
	}

	// 3. 如果任务状态变为NotDeployed，清理job_id
	if newState == api.ServingTaskStateNotDeployed {
		taskUpdates["job_id"] = nil
		taskUpdates["last_replicas"] = nil
		taskUpdates["stopped_at"] = time.Now()
		taskUpdates["started_at"] = nil
	}

	if newState != api.ServingTaskStateScaling {
		// 确保清理掉
		taskUpdates["last_replicas"] = nil
	}

	taskHead, err := s.taskRepo.Get(ctx, s.db, params.TaskID)
	if err != nil {
		return fmt.Errorf("failed to load serving task for post-process: %w", err)
	}
	isApp := api.ServingTaskType(taskHead.TaskType).IsApp()

	// 4. 使用事务同时更新多个表
	return s.db.Transaction(func(tx *gorm.DB) error {
		// 更新task状态
		if err := s.taskRepo.UpdateStatus(ctx, tx, params.TaskID, taskUpdates); err != nil {
			return fmt.Errorf("failed to update task status: %w", err)
		}

		if err := s.applyInferServicePostProcessForStateChange(ctx, tx, params, newState, isApp); err != nil {
			return err
		}

		// 根据任务状态处理instance
		if err := s.handleInstanceForStateChange(ctx, tx, params); err != nil {
			return err
		}

		var newJob types.UUID
		if newState == api.ServingTaskStateNotDeployed {
			newJob = types.UUID{}
		} else if params.JobID != "" {
			newJob = types.MustParseUUID(params.JobID)
		} else {
			newJob = taskHead.JobID
		}
		return s.appendInferStateEvent(ctx, tx, params.TaskID,
			taskHead.State, taskHead.OngoingStatus,
			int32(newState), int32(newOngoingStatus),
			taskHead.JobID, newJob,
			taskHead.Epoch,
			api.InferServingEventSourceMQHandler)
	})
}

// HandleJobReplicasChanged 处理任务副本数变更事件
func (s *servingTaskMgr) HandleJobReplicasChanged(ctx context.Context, event *commonpb.JobEvent) error {
	logger := trace.GetLogger(ctx)
	// TODO - 后续等JM实现P/D分离的通知
	logger.Infow(
		"Handling job replicas changed",
		"jobId",
		event.JobId,
		"workloadId",
		event.WorkloadId,
		"readyReplicas",
		event.GetReadyReplicas(),
	)

	// 将workloadID转换为UUID
	servingID := types.MustParseUUID(event.WorkloadId)
	// 获取ready replicas数量
	readyReplicas := event.GetReadyReplicas()

	// MQ 若对同一 workload 不保证严格顺序，或出现重复消费，**后处理到的旧消息**可能把 actual_replicas/健康态回滚
	// （例如已收到 ready=4 后又处理 ready=2）。
	// 长期修复：按 event.published_at 单调接受或做分区/单消费者顺序；缩容时 ready 会合法下降，此时不宜仅靠数值判断，故仅打日志提示排查。
	if prev, err := s.instanceRepo.GetByServingID(ctx, s.db, servingID); err == nil && prev != nil {
		if readyReplicas < prev.ActualReplicas {
			logger.Warnw("replica event ready count decreased vs DB (possible out-of-order MQ, or scale-in)",
				"servingId", servingID,
				"incomingReady", readyReplicas,
				"storedActualReplicas", prev.ActualReplicas,
				"publishedAt", event.GetPublishedAt(),
			)
		}
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logger.Debugw("skip replica vs DB compare: no instance row or query error", "servingId", servingID, "err", err)
	}

	// 更新instance的actual_replicas
	updates := map[string]interface{}{
		"actual_replicas": readyReplicas,
	}

	err := s.instanceRepo.UpdateStatus(ctx, s.db, servingID, updates)
	if err != nil {
		logger.Errorw("Failed to update instance actual replicas",
			"servingId", servingID, "readyReplicas", readyReplicas, "error", err)
		return fmt.Errorf("failed to update instance actual replicas: %w", err)
	}

	logger.Infow("Successfully updated instance actual replicas",
		"servingId", servingID, "actualReplicas", readyReplicas)

	// 尝试获取任务，如果是APP类型则继续更新健康状态
	task, err := s.taskRepo.Get(ctx, s.db, servingID)
	if err != nil {
		logger.Warnw("Failed to get serving task for K8s readiness health update",
			"servingId", servingID, "error", err)
		return nil // 忽略错误，不阻断主流程
	}

	if task != nil && api.ServingTaskType(task.TaskType).IsApp() {
		// 使用本函数已按 workload 查出的 task 更新
		err = s.UpdateHealthByK8sReadiness(ctx, task, readyReplicas)
		if err != nil {
			logger.Warnw("Failed to UpdateHealthByK8sReadiness",
				"servingId", servingID, "jobId", event.JobId, "error", err)
			return nil // 忽略错误
		}
	}

	return nil
}

// GetTasksForRecover 获取所有数据库中的推理任务，用于恢复流程，可以指定ID列表或只查询有JobID的任务
func (s *servingTaskMgr) GetTasksForRecover(
	ctx context.Context,
	arg *api.ServingTaskRecoverQuery,
) ([]*api.ServingTaskPO, error) {
	logger := trace.GetLogger(ctx)
	var tasks []*api.ServingTaskPO
	db := s.db.WithContext(ctx)

	// 如果只查询有JobID的任务，则直接查询
	if arg.OnlyWithJobID {
		logger.Info("[recover] Fetching tasks with JobID from database")
		if err := db.Where("job_id IS NOT NULL").Find(&tasks).Error; err != nil {
			logger.Errorw("Failed to get tasks with JobID from database", "error", err)
			return nil, api.NewErrInternal(err)
		}
		return tasks, nil
	}

	if len(arg.IDs) > 0 {
		logger.Debugw("fetching serving tasks by IDs", "count", len(arg.IDs))
		if err := db.Where("id IN ?", arg.IDs).Find(&tasks).Error; err != nil {
			return nil, api.NewErrInternal(err)
		}
		return tasks, nil
	}

	// 默认返回空
	return []*api.ServingTaskPO{}, nil
}

// ClearJobForTasks 清理任务的JobID和状态为未部署，并清理实例记录
func (s *servingTaskMgr) ClearJobForTasks(ctx context.Context, tasks map[string]*api.ServingTaskPO) error {
	logger := trace.GetLogger(ctx)
	logger.Infow("[recover] Clearing JobID for tasks", "count", len(tasks))

	return executeInTx(ctx, s.db, func(tx *gorm.DB) error {
		for taskIDStr, task := range tasks {
			// 解析taskID字符串为UUID
			taskID, err := types.ParseUUID(taskIDStr)
			if err != nil {
				logger.Errorw("[recover] Failed to parse task ID", "taskID", taskIDStr, "error", err)
				return fmt.Errorf("failed to parse task ID %s: %w", taskIDStr, err)
			}

			// 1. 清理job id，更新状态为未部署
			updates := map[string]interface{}{
				"job_id":         nil,
				"state":          api.ServingTaskStateNotDeployed,
				"ongoing_status": api.ServingOngoingStatusUnknown,
				"started_at":     nil,
				"stopped_at":     nil,
				"last_replicas":  nil,
			}
			prevSt := task.State
			prevOg := task.OngoingStatus
			prevJobID := task.JobID
			if err := s.taskRepo.UpdateStatus(ctx, tx, taskID, updates); err != nil {
				logger.Errorw("[recover] Failed to update task status", "taskID", taskID, "error", err)
				return fmt.Errorf("failed to update task status for %s: %w", taskID, err)
			}
			if err := s.appendInferStateEvent(ctx, tx, taskID,
				prevSt, prevOg,
				int32(api.ServingTaskStateNotDeployed), int32(api.ServingOngoingStatusUnknown),
				prevJobID, types.UUID{},
				task.Epoch,
				api.InferServingEventSourceRecover); err != nil {
				return err
			}

			// 2. 清理instance记录
			if err := s.instanceRepo.DeleteByServingID(ctx, tx, taskID); err != nil {
				logger.Errorw("[recover] Failed to delete instances", "taskID", taskID, "error", err)
				return fmt.Errorf("failed to delete instances for %s: %w", taskID, err)
			}

			logger.Debugw("[recover] Cleared job and instances for task", "taskID", taskID, "taskName", task.Name)
		}
		return nil
	})
}

// appCustomBackendExposeMetrics 是否与 builder 中 shouldExposeMetrics 一致地开启 /metrics 抓取
func appCustomBackendExposeMetrics(task *api.ServingTaskPO) bool {
	if task == nil || task.ServingConfig == nil || task.ServingConfig.CustomBackend == nil {
		return false
	}
	em := task.ServingConfig.CustomBackend.ExposeMetrics
	return em != nil && *em
}

// UpdateInstanceHealthStatus 更新推理任务实例的健康状态
// 根据健康和不健康实例的数量，以及期望副本数，计算并更新整体健康状态
func (s *servingTaskMgr) UpdateInstanceHealthStatus(
	ctx context.Context,
	servingID types.UUID,
	healthInfo *api.WorkloadHealthInfo,
) error {
	logger := trace.GetLogger(ctx)

	// 查询 infer_serving 表获取期望副本数
	task, err := s.taskRepo.Get(ctx, s.db, servingID)
	if err != nil {
		logger.Errorw("Failed to get serving task for desired_replicas",
			"servingID", servingID,
			"error", err,
		)
		return fmt.Errorf("failed to get serving task: %w", err)
	}

	if task.JobID.String() != healthInfo.JobID {
		logger.Warnw("JobID mismatch, ignore health status update",
			"servingID", servingID,
			"taskJobID", task.JobID,
			"healthJobID", healthInfo.JobID,
		)
		return nil
	}

	// APP 默认不暴露 /metrics 时，健康以 JM/K8s 就绪副本（UpdateHealthByK8sReadiness、状态机）为准。
	// HealthPoller 的 up 按时间序列聚合并与 desired_replicas（Pod 数）比较，多容器或 scrape 不全时易长期为「降级」。
	if api.ServingTaskType(task.TaskType).IsApp() && !appCustomBackendExposeMetrics(task) {
		logger.Debugw("APP without expose_metrics: skip Prometheus-based health",
			"servingID", servingID,
		)
		return nil
	}

	desiredReplicas := int(task.DesiredReplicas)
	if desiredReplicas <= 0 {
		logger.Warnw("Invalid desired_replicas, ignore health status update",
			"servingID", servingID,
			"desiredReplicas", task.DesiredReplicas,
			"state", task.State,
		)
		return nil
	}
	// 需要获取PD分离模式下的实际副本数
	if task.Resources != nil && task.Resources.Roleset != nil {
		actualReplicas := task.Resources.Roleset.PReplicas + task.Resources.Roleset.DReplicas
		desiredReplicas = int(actualReplicas) * desiredReplicas
	}

	// 根据健康实例数量和期望副本数确定整体健康状态
	// 规则：
	// - 如果没有任何实例：未知 (0)
	// - 如果健康实例数 >= 期望副本数，且所有 role 都有健康实例：健康 (1)
	// - 如果健康实例数 < 期望副本数 或 有不健康实例：
	//   - 如果所有 role 的 HealthyCount > 0：降级 (3)
	//   - 如果某个 role 的 HealthyCount = 0：不健康 (2)
	totalInstances := healthInfo.HealthyCount + healthInfo.UnhealthyCount
	if totalInstances == 0 {
		return s.updateHealthStatusToDB(
			ctx,
			logger,
			servingID,
			int32(api.ServingHealthStatusUnknown),
			healthInfo,
			desiredReplicas,
		)
	}

	// 检查所有 role 是否都有健康实例
	allRolesHealthy := s.checkAllRolesHealthy(healthInfo.ContainerHealth)

	// 确定健康状态
	healthStatus := s.determineHealthStatus(healthInfo, desiredReplicas, allRolesHealthy)

	return s.updateHealthStatusToDB(ctx, logger, servingID, healthStatus, healthInfo, desiredReplicas)
}

// determineHealthStatus 根据健康实例数量和 role 状态确定健康状态
func (s *servingTaskMgr) determineHealthStatus(
	healthInfo *api.WorkloadHealthInfo,
	desiredReplicas int,
	allRolesHealthy bool,
) int32 {
	// 默认状态为不健康
	healthStatus := int32(api.ServingHealthStatusUnhealthy)

	// 健康实例数达到或超过期望副本数
	if healthInfo.HealthyCount >= desiredReplicas {
		if allRolesHealthy {
			healthStatus = int32(api.ServingHealthStatusHealthy)
		}
		// 如果某个 role 没有健康实例，保持不健康状态
	} else if healthInfo.HealthyCount > 0 && allRolesHealthy {
		// 所有 role 都有健康实例，但总数不足，视为降级
		healthStatus = int32(api.ServingHealthStatusDegraded)
	}

	return healthStatus
}

// updateHealthStatusToDB 更新健康状态到数据库
func (s *servingTaskMgr) updateHealthStatusToDB(
	ctx context.Context,
	logger *zap.SugaredLogger,
	servingID types.UUID,
	healthStatus int32,
	healthInfo *api.WorkloadHealthInfo,
	desiredReplicas int,
) error {
	updates := map[string]interface{}{
		"health_status":     healthStatus,
		"last_health_check": time.Now(),
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inst, ierr := s.instanceRepo.GetByServingID(ctx, tx, servingID)
		if ierr != nil {
			if errors.Is(ierr, gorm.ErrRecordNotFound) {
				return s.instanceRepo.UpdateStatus(ctx, tx, servingID, updates)
			}
			return ierr
		}
		prevHealth := inst.HealthStatus
		if err := s.instanceRepo.UpdateStatus(ctx, tx, servingID, updates); err != nil {
			return err
		}
		task, err := s.taskRepo.Get(ctx, tx, servingID)
		if err != nil {
			return err
		}
		return s.appendInferHealthChangeStateEvent(
			ctx,
			tx,
			task,
			prevHealth,
			healthStatus,
			api.InferServingEventSourceHealthPoller,
		)
	})
	if err != nil {
		logger.Errorw("Failed to update instance health status",
			"servingID", servingID,
			"healthStatus", healthStatus,
			"healthyCount", healthInfo.HealthyCount,
			"unhealthyCount", healthInfo.UnhealthyCount,
			"desiredReplicas", desiredReplicas,
			"jobID", healthInfo.JobID,
			"error", err,
		)
		return fmt.Errorf("failed to update instance health status: %w", err)
	}

	logger.Debugw("Updated instance health status",
		"servingID", servingID,
		"healthStatus", healthStatus,
		"healthyCount", healthInfo.HealthyCount,
		"unhealthyCount", healthInfo.UnhealthyCount,
		"desiredReplicas", desiredReplicas,
		"jobID", healthInfo.JobID,
		"containerHealth", healthInfo.ContainerHealth,
	)

	return nil
}

// checkAllRolesHealthy 检查所有 role（容器）是否都有健康实例
// 如果 ContainerHealth 为空，返回 true（表示没有 role 需要检查）
// 如果所有 role 的 HealthyCount > 0，返回 true
// 如果任何一个 role 的 HealthyCount = 0，返回 false
func (s *servingTaskMgr) checkAllRolesHealthy(containerHealth map[string]*api.ContainerHealthInfo) bool {
	if len(containerHealth) == 0 {
		// 如果没有容器健康信息，认为所有 role 都健康（可能是单容器模式）
		return true
	}

	// 检查每个 role 是否都有健康实例
	for _, containerInfo := range containerHealth {
		if containerInfo.HealthyCount == 0 {
			// 如果某个 role 的健康实例数为 0，返回 false
			return false
		}
	}

	return true
}

// servingHealthStatusFromReplicaCounts 与 UpdateHealthByK8sReadiness（K8s 就绪副本）规则一致：
// desired<=0 或 ready==0 为不健康；0<ready<desired 为降级；否则健康。
func servingHealthStatusFromReplicaCounts(readyReplicas, desiredReplicas int32) int32 {
	if desiredReplicas <= 0 || readyReplicas == 0 {
		return int32(api.ServingHealthStatusUnhealthy)
	}
	if readyReplicas < desiredReplicas {
		return int32(api.ServingHealthStatusDegraded)
	}
	return int32(api.ServingHealthStatusHealthy)
}

// UpdateHealthByK8sReadiness 根据JM上报的 K8s readyReplicas 写实例健康态（与 servingHealthStatusFromReplicaCounts 规则一致）
// 须传入已按 serving id 解析的 task：若改用 job_id 字符串再查，可能与 MQ/DB 中 job_id 格式不一致导致查不到行并静默不更新。
func (s *servingTaskMgr) UpdateHealthByK8sReadiness(
	ctx context.Context,
	task *api.ServingTaskPO,
	readyReplicas int32,
) error {
	logger := trace.GetLogger(ctx)
	if task == nil {
		return nil
	}

	if !api.ServingTaskType(task.TaskType).IsApp() {
		logger.Debugw("Task is not an APP type, ignore k8s readiness callback",
			"servingID", task.ID,
			"taskType", task.TaskType,
		)
		return nil
	}

	healthStatus := servingHealthStatusFromReplicaCounts(readyReplicas, task.DesiredReplicas)
	updates := map[string]interface{}{
		"health_status":     healthStatus,
		"last_health_check": time.Now(),
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		inst, ierr := s.instanceRepo.GetByServingID(ctx, tx, task.ID)
		if ierr != nil {
			if errors.Is(ierr, gorm.ErrRecordNotFound) {
				return s.instanceRepo.UpdateStatus(ctx, tx, task.ID, updates)
			}
			return ierr
		}
		prevHealth := inst.HealthStatus
		if err := s.instanceRepo.UpdateStatus(ctx, tx, task.ID, updates); err != nil {
			return err
		}
		taskSnap, err := s.taskRepo.Get(ctx, tx, task.ID)
		if err != nil {
			return err
		}
		return s.appendInferHealthChangeStateEvent(
			ctx,
			tx,
			taskSnap,
			prevHealth,
			healthStatus,
			api.InferServingEventSourceMQHandler,
		)
	})
	if err != nil {
		logger.Errorw("Failed to update instance health status by K8s Readiness",
			"servingID", task.ID,
			"healthStatus", healthStatus,
			"readyReplicas", readyReplicas,
			"desiredReplicas", task.DesiredReplicas,
			"jobID", task.JobID,
			"error", err,
		)
		return fmt.Errorf("failed to update instance health status: %w", err)
	}

	logger.Infow("APP health status from JM readyReplicas (K8s)",
		"servingID", task.ID,
		"jobID", task.JobID,
		"readyReplicas", readyReplicas,
		"desiredReplicas", task.DesiredReplicas,
		"healthStatus", healthStatus,
	)
	return nil
}

// validateAppHostname 校验 APP 专用访问主机名：使用 Kubernetes apimachinery 的 DNS1123 子域规则
// （小写 RFC 1123、总长 ≤253、段内字符集与段长限制）；不做 trim/lower。
// 额外约束：至少两段标签；禁止尾随点（与 IsFullyQualifiedDomainName 的尾随点语义区分）。
func validateAppHostname(h string) (string, error) {
	const fld = "serving_config.custom_backend.app_hostname"
	if h == "" {
		return "", nil
	}
	if strings.HasSuffix(h, ".") {
		return "", api.NewErrValidation(fld, "app_hostname must not end with a dot")
	}
	if errs := validation.IsDNS1123Subdomain(h); len(errs) > 0 {
		return "", api.NewErrValidation(fld, strings.Join(errs, ", "))
	}
	if len(strings.Split(h, ".")) < 2 {
		return "", api.NewErrValidation(
			fld,
			fmt.Sprintf("app_hostname %q must have at least two dot-separated labels", h),
		)
	}
	return h, nil
}
