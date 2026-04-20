package handler

import (
	"context"
	"path/filepath"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	quotaapi "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	traininternal "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/workspaceutil"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// buildPermissionCheckContext 构建权限检查上下文（提取公共逻辑）
func buildPermissionCheckContext(
	ctx context.Context,
	header *pbcommon.Header,
	validateHeader bool,
) (context.Context, int64, string, *zap.SugaredLogger, error) {
	// 校验请求头部
	if validateHeader {
		if err := types.ValidateHeader(header, true, true, false, true); err != nil {
			return ctx, 0, "", nil, errors.NewRPCErrorf(codes.InvalidParams, "invalid header params")
		}
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	return ctx, userID, traceID, logger, nil
}

// getPermissionCode 根据管理模式获取权限码
func getPermissionCode(header *pbcommon.Header) api.PlatformPermission {
	permissionCode := api.PermissionViewProjectMeta
	if header.GetContext().GetInManagementMode() {
		permissionCode = api.PermissionViewUserTask
	}
	return permissionCode
}

// checkHeaderAndCreatePermissions 验证请求头部并检查管理权限
func checkHeaderAndCreatePermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	queueID types.UUID,
	priority string,
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 构建上下文
	ctx, userID, traceID, logger, err := buildPermissionCheckContext(ctx, header, true)
	if err != nil {
		return nil, err
	}
	logger.Debugf("request to process: %v", traceID)

	// 2. 对project/queue 进行鉴权 判断是否可以使用该队列
	queueName, err := traininternal.CheckQueueWithParentID(db,
		types.MustParseUUID(header.GetContext().GetProjectId()),
		queueID)
	if err != nil {
		logger.Errorf("check queue auth failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceFailedWithQueue, "auth service occurs error")
	}

	// 3. 对project/user 进行鉴权
	permissionCode := api.PermissionViewProjectMeta
	permission := traininternal.CheckQueuePermission(queueID, priority)
	allowManage, err := traininternal.CheckManagementPermissions(db, header, permissionCode,
		&permission, true)
	if err != nil {
		logger.Errorf("check management permission failed: %v", err)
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

// checkHeaderAndManagementPermissions 验证请求头部并检查管理权限（用于启动/停止/删除/登陆等操作）
func checkHeaderAndManagementPermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 构建上下文
	ctx, userID, traceID, logger, err := buildPermissionCheckContext(ctx, header, true)
	if err != nil {
		return nil, err
	}
	logger.Debugf("request to process workspace operation: %v", traceID)

	// 2. 确定权限码并进行通用鉴权
	permissionCode := getPermissionCode(header)
	allowManage, err := traininternal.CheckManagementPermissions(db, header, permissionCode,
		nil, false)
	if err != nil {
		logger.Errorf("check management permission failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError, "auth service occurs error")
	}
	if !allowManage {
		logger.Errorf("permission denied or project is frozen for user %d", userID)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "permission denied or project is frozen")
	}

	return &api.HeaderAndPermissionCheckResult{
		Context:     ctx,
		Logger:      logger,
		UserID:      userID,
		TraceID:     traceID,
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

// validateWorkspaceOwnership 验证workspace的所有权（项目和用户）
func validateWorkspaceOwnership(
	workspaceEntity *entity.WorkspaceJobsEntity,
	projID types.UUID,
	checkResult *api.HeaderAndPermissionCheckResult,
) error {
	// 管理员可以执行该操作workspace
	if checkResult.AllowManage {
		return nil
	}
	// workspace所属项目及用户必须与当前用户一致
	if workspaceEntity.ProjectID != projID {
		return errors.NewRPCError(codes.WorkspaceInvalidParams,
			"[workspace-service] workspace does not belong to the specified project")
	}
	if workspaceEntity.UserID != checkResult.UserID {
		return errors.NewRPCError(codes.WorkspaceInvalidParams,
			"[workspace-service] workspace does not belong to the specified user")
	}

	return nil
}

// prepareWorkspaceOperation 准备工作空间操作的公共逻辑
// 返回: context, logger, workspaceID, workspaceEntity, error
func (h *WorkspaceHandler) prepareWorkspaceOperation(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
	operationName string,
	allowManage bool,
) (context.Context, *zap.SugaredLogger, types.UUID, *entity.WorkspaceJobsEntity, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	checkResult, err := checkHeaderAndManagementPermissions(ctx, h.db, req.Header)
	if err != nil {
		return ctx, nil, types.UUID{}, nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	checkResult.AllowManage = allowManage

	logger.Infof(
		"[workspace-service] user: %d begin to %s: %s",
		req.GetHeader().GetUser().GetId(),
		operationName,
		req.GetHeader().GetTrace().GetId(),
	)

	// 2. 解析workspace ID
	workspaceID := types.MustParseUUID(req.WorkspaceId)

	// 3. 获取workspace信息
	workspaceEntity, err := h.workspaceMgr.GetWorkspaceLite(ctx, workspaceID)
	if err != nil {
		logger.Errorf("[workspace-service] get workspace failed: %v", err)
		return ctx, logger, workspaceID, nil, h.dealManagerError(err)
	}

	// 4. 验证workspace属于当前项目及用户
	projID := types.MustParseUUID(req.Header.GetContext().GetProjectId())
	if err := validateWorkspaceOwnership(workspaceEntity, projID, checkResult); err != nil {
		logger.Error(err)
		return ctx, logger, workspaceID, nil, err
	}

	return ctx, logger, workspaceID, workspaceEntity, nil
}

// validateServingTaskExists 验证workspace是否有关联的serving task
func validateServingTaskExists(workspaceEntity *entity.WorkspaceJobsEntity) error {
	if workspaceEntity.ServingTaskID.IsEmpty() {
		return errors.NewRPCError(codes.WorkspaceInvalidParams,
			"[workspace-service] workspace has no associated serving task")
	}

	return nil
}

// updateWorkspaceStatus 更新workspace状态
func updateWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity,
	deployStatus int32, status int32,
) *entity.WorkspaceJobsEntity {
	workspaceEntity.DeployStatus = deployStatus
	workspaceEntity.Status = status
	workspaceEntity.UpdatedAt = time.Now()

	return workspaceEntity
}

// updateWorkspaceStatusByResponse 根据响应更新workspace状态
func updateWorkspaceStatusByResponse(workspaceEntity *entity.WorkspaceJobsEntity,
	resp *pbcommon.SuccessResponse,
) *entity.WorkspaceJobsEntity {
	if resp == nil || resp.GetId() == "" {
		return workspaceEntity
	}
	// 将job_id以key-value形式存入ExtraConfig
	extraConfig := map[string]string{
		workspaceutil.ExtraConfigJobID: resp.GetId(),
	}
	if jsonBytes, err := util.ConvertToJSON(extraConfig); err == nil {
		workspaceEntity.ExtraConfig = jsonBytes
	}

	return workspaceEntity
}

// clearWorkspaceJobID 清除workspace ExtraConfig中的job_id
func clearWorkspaceExtraConfig(workspaceEntity *entity.WorkspaceJobsEntity) *entity.WorkspaceJobsEntity {
	workspaceEntity.ExtraConfig = nil

	return workspaceEntity
}
