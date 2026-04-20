package handler

import (
	"context"
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	quotaapi "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	traininternal "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/workspaceutil"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"

	"gorm.io/gorm"
)

// checkHeaderAndCreatePermissions 验证请求头部并检查管理权限
func checkHeaderAndCreatePermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	queueID types.UUID,
	priority string,
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Debugf("request to process : %v", traceID)

	// 查看详情 单独删除/取消 创建 都走该逻辑
	permissionCode := api.PermissionViewProjectMeta

	// 2. 对project/queue 进行鉴权 判断是否可以使用该队列
	queueName, err := traininternal.CheckQueueWithParentID(db,
		types.MustParseUUID(header.GetContext().GetProjectId()),
		queueID)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceFailedWithQueue, "auth service occurs error")
	}

	// 3. 对project/user 进行鉴权
	permission := traininternal.CheckQueuePermission(queueID, priority)
	allowManage, err := traininternal.CheckManagementPermissions(db, header, permissionCode,
		&permission, true)
	if err != nil {
		logger.Errorf("check auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("permission denied or project is frozen for user %d, project %s",
			userID, header.GetContext().GetProjectId())
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied or project is frozen")
	}

	return &api.HeaderAndPermissionCheckResult{
		Context:     ctx,
		Logger:      logger,
		UserID:      userID,
		TraceID:     traceID,
		QueueName:   queueName,
		AllowManage: allowManage,
	}, nil
}

// validateCreateWorkspaceRequest 校验创建开发环境的请求参数
/*
  该校验为入库校验，因当前带有编辑，所以不校验资源/quota等实质性内容，等发起时再详细校验。
*/
func validateCreateWorkspaceRequest(req *pb.CreateWorkspaceRequest) error {
	// 校验请求参数
	globalConfig := req.GetConfig()
	if globalConfig == nil {
		return errors.NewRPCError(codes.InvalidParams, "config is required")
	}

	// 校验开发环境名称
	if err := offlinejob.CheckJobName(globalConfig.GetWorkspaceName()); err != nil {
		return err
	}

	// 校验TTL
	if globalConfig.GetTtlHours() <= 0 {
		return errors.NewRPCError(codes.InvalidParams, "ttl_hours must be greater than 0")
	}

	return nil
}

// buildWorkspaceEntityFromRequest 从请求构建开发环境实体
func (h *WorkspaceHandler) buildWorkspaceEntityFromRequest(
	req *pb.CreateWorkspaceRequest,
	workspaceID types.UUID,
	userID int64,
) *entity.WorkspaceJobsEntity {
	globalConfig := req.GetConfig()
	header := req.GetHeader()

	// 构建运行时配置
	runtimeConfig := entity.WorkspaceRuntimeConfig{
		Envs:         globalConfig.GetRuntimeConfig().GetEnvs(),
		QueueID:      types.MustParseUUIDContainEmptyStr(globalConfig.GetRuntimeConfig().GetQueueId()),
		Priority:     globalConfig.GetRuntimeConfig().GetPriority(),
		PostCommands: globalConfig.GetRuntimeConfig().GetPostCommands(),
		SaveOutput:   globalConfig.GetRuntimeConfig().GetSaveOutput(),
	}

	// 构建存储配置
	storageConfig := entity.WorkspaceStorageConfig{
		WorkDirectory: globalConfig.GetStorageConfig().GetWorkDirectory(),
	}

	// 构建网络配置
	networkConfig := entity.WorkspaceNetworkConfig{
		ServicePort: globalConfig.GetServicePort(),
	}

	// 构建运行结果（初始为空）
	runResult := entity.RunResult{}

	result := &entity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		UserID:         userID,
		ProjectID:      types.MustParseUUID(header.GetContext().GetProjectId()),
		OrganizationID: types.MustParseUUID(header.GetContext().GetOrganizationId()),
		WorkspaceName:  globalConfig.GetWorkspaceName(),
		Description:    globalConfig.GetDescription(),
		EnvType:        globalConfig.GetEnvType(),
		DatasetsConfig: convertResourceIdentifiersToAPI(globalConfig.GetDatasetsConfig()),
		ModelConfig:    convertResourceIdentifiersToAPI(globalConfig.GetModelConfig()),
		ImageConfig:    convertSingleResourceIdentifierToAPI(globalConfig.GetImageConfig()),
		RuntimeConfig:  runtimeConfig,
		ResourceConfig: convertResourceConfig(globalConfig.GetResourceConfig()),
		NetworkConfig:  networkConfig,
		StorageConfig:  storageConfig,
		RunResult:      runResult,
		TTLHours:       globalConfig.GetTtlHours(),
		Status:         int32(types.Init), // 初始状态为Init
		DeployStatus:   0,                 // 初始部署状态
		Version:        1,
	}

	return result
}

// convertResourceConfig 转换资源配置
func convertResourceConfig(
	config *pb.WorkspaceResourceConfig,
) api.ResourceConfig {
	if config == nil {
		return api.ResourceConfig{}
	}

	resourceConfig := make(api.ResourceConfig)
	for key, value := range config.GetResourceGroups() {
		resourceConfig[key] = value
	}

	return resourceConfig
}

// convertResourceIdentifiersToAPI 将 ResourceIdentifier 列表从 proto 转换为 api 格式
func convertResourceIdentifiersToAPI(resources []*pbcommon.ResourceIdentifier) api.ResourceIdentifiers {
	if len(resources) == 0 {
		return api.ResourceIdentifiers{}
	}

	result := make([]api.ResourceIdentifier, len(resources))
	for i, resource := range resources {
		result[i] = convertSingleResourceIdentifierToAPI(resource)
	}

	return result
}

// convertSingleResourceIdentifierToAPI 转换单个 ResourceIdentifier
func convertSingleResourceIdentifierToAPI(config *pbcommon.ResourceIdentifier) api.ResourceIdentifier {
	if config == nil {
		return api.ResourceIdentifier{}
	}

	return api.ResourceIdentifier{
		ID:   config.GetId(),
		Name: config.GetName(),
		Rev:  config.GetRev(),
	}
}

// buildTaskRequest 从开发环境请求构建 Serving Task 创建请求
func buildTaskRequest(req *pb.CreateWorkspaceRequest,
	workspaceID types.UUID,
) *pbserving.CreateServingTaskRequest {
	detail := req.GetConfig()
	header := req.GetHeader()
	runtimeConfig := detail.GetRuntimeConfig()
	resourceConfig := detail.GetResourceConfig()

	// 构建 ServingConfig
	servingConfig := buildServingConfig(detail, runtimeConfig, req, workspaceID)

	// 构建资源需求
	demand, isGPU := buildServingResourceDemand(runtimeConfig, resourceConfig)
	deployMode := workspaceutil.DeployModeNonDistributed
	if isGPU {
		deployMode = workspaceutil.DeployModeNonDistributedWithGPU
	}

	// 提取模型信息（如果用户配置了模型）
	var modelID, modelRev string
	modelConfigs := detail.GetModelConfig()
	if len(modelConfigs) > 0 {
		// 取第一个模型配置
		firstModel := modelConfigs[0]
		modelID = firstModel.GetId()
		modelRev = firstModel.GetRev()
	}

	// 构建任务请求
	taskRequest := &pbserving.CreateServingTaskRequest{
		Header:          header,
		Name:            detail.GetWorkspaceName(),
		Description:     detail.GetDescription(),
		DesiredReplicas: workspaceutil.DefaultDesiredReplicas, // 开发环境默认为单副本
		DeployMode:      deployMode,                           // DeployMode: 1 表示非分布式模式 (CPU/GPU), 2 表示非分布式模式 (GPU)
		Demand:          demand,
		ServingConfig:   servingConfig,
		TaskType:        workspaceutil.TaskTypeApp, // APP 类型（开发环境属于 APP）
		ModelId:         modelID,
		ModelRev:        modelRev,
	}

	return taskRequest
}

// buildServingConfig 构建 ServingConfig
func buildServingConfig(
	config *pb.WorkspaceConfig,
	runtimeConfig *pb.WorkspaceRuntimeConfig,
	req *pb.CreateWorkspaceRequest,
	workspaceID types.UUID,
) *pbserving.ServingConfig {
	// 构建用户环境变量
	userEnvs := runtimeConfig.GetEnvs()
	if userEnvs == nil {
		userEnvs = make(map[string]string)
	}

	// 构建数据集引用（如果用户配置了数据集）
	var datasetRefs []*pbserving.DatasetVersionRef
	datasetsConfig := config.GetDatasetsConfig()
	if len(datasetsConfig) > 0 {
		// 取第一个数据集配置
		firstDataset := datasetsConfig[0]
		datasetRefs = append(datasetRefs, &pbserving.DatasetVersionRef{
			Id:       firstDataset.GetId(),
			Revision: firstDataset.GetRev(),
		})
	}

	// 构建自定义后端配置
	customBackend := buildCustomBackendConfig(config.GetImageConfig(), req, workspaceID)

	// 构建 ServingConfig
	servingConfig := &pbserving.ServingConfig{
		RuntimeName:      workspaceutil.ServingRuntimeName,
		RuntimeFramework: "",
		UserEnvs:         userEnvs,
		DatasetRefs:      datasetRefs,
		CustomBackend:    customBackend,
	}

	return servingConfig
}

// buildCustomBackendConfig 构建自定义后端配置
func buildCustomBackendConfig(
	imageConfig *pbcommon.ResourceIdentifier,
	req *pb.CreateWorkspaceRequest,
	workloadID types.UUID,
) *pbserving.CustomBackendConfig {
	if imageConfig == nil {
		return nil
	}

	// 获取请求头
	header := req.GetHeader()
	// 获取通用配置
	commonConfig := config.GetConfig().Common

	// 构建自定义后端配置，
	customBackend := &pbserving.CustomBackendConfig{
		RuntimeImage:      imageConfig.GetId(),
		Protocol:          workspaceutil.CustomBackendProtocol,
		InferPath:         workspaceutil.CustomBackendInferPath,
		ServicePort:       req.GetConfig().GetServicePort(),
		StartupTimeoutSec: workspaceutil.CustomBackendStartupTimeoutSec,
		AuthMode:          workspaceutil.CustomBackendAuthMode,
		HasUi:             workspaceutil.CustomBackendHasUI,
		CommandMode: &pbserving.CustomBackendConfig_Entrypoint{
			Entrypoint: &pbserving.Entrypoint{
				Command: []string{workspaceutil.EntrypointCommand},
				Args:    workspaceutil.EntrypointArgs,
			},
		},
		ShareDevMounts: []*pbserving.ShareDevMount{
			{
				Scope: workspaceutil.ShareDevMountScope,
				SubPath: filepath.Join(crd.Sep, commonConfig.SharefsRoot, hierarchy.DEVELOPMENT,
					hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopment,
						header.GetContext().GetOrganizationId(),
						header.GetContext().GetProjectId(),
						header.User.GetId()),
					string(types.WorkloadTypeWorkspace), workloadID.String(), hierarchy.JobResultPath),
				MountPath: workspaceutil.ShareDevMountPath,
			},
		},
	}

	return customBackend
}

// buildServingResourceDemand 构建服务资源需求
func buildServingResourceDemand(
	runtimeConfig *pb.WorkspaceRuntimeConfig,
	resourceConfig *pb.WorkspaceResourceConfig,
) (*pbserving.ServingResourceDemand, bool) {
	if runtimeConfig == nil || resourceConfig == nil {
		return nil, false
	}

	// 从 resourceConfig 中提取资源规格
	// resourceConfig.ResourceGroups 是 map[string]*common.ComputingQuotaItem
	resourceGroups := resourceConfig.GetResourceGroups()
	if len(resourceGroups) == 0 {
		return nil, false
	}

	// 提取第一个资源组的配置（开发环境通常只有一个资源组）
	var firstQuotaItem *pbcommon.ComputingQuotaItem
	for _, quotaItem := range resourceGroups {
		firstQuotaItem = quotaItem
		break
	}

	if firstQuotaItem == nil || firstQuotaItem.GetComputingResourceSpec() == nil {
		return nil, false
	}

	// 构建资源规格
	resourcePerNode := firstQuotaItem.GetComputingResourceSpec()

	// 获取副本数，默认为1
	nodes := int32(1)
	if firstQuotaItem.GetReplica() > 0 {
		nodes = firstQuotaItem.GetReplica()
	}

	isGPU := firstQuotaItem.GetComputingResourceSpec().GetAcceleratorCount() > 0
	demand := &pbserving.ServingResourceDemand{
		QueueId:  runtimeConfig.GetQueueId(),
		Priority: runtimeConfig.GetPriority(),
		Mode: &pbserving.ServingResourceDemand_Resource{
			Resource: &pbserving.InstanceResourceDemand{
				Nodes:           nodes,
				ResourcePerNode: resourcePerNode,
			},
		},
	}

	return demand, isGPU
}
