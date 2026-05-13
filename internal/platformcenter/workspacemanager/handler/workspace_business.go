package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	traininternal "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/workspaceutil"
	project "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/datatypes"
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
		if err := types.ValidateHeader(header, true, true, false, false); err != nil {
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
		Envs:                     globalConfig.GetRuntimeConfig().GetEnvs(),
		QueueID:                  types.MustParseUUIDContainEmptyStr(globalConfig.GetRuntimeConfig().GetQueueId()),
		Priority:                 globalConfig.GetRuntimeConfig().GetPriority(),
		EnableAutoFaultTolerance: globalConfig.GetRuntimeConfig().GetEnableAutoFaultTolerance(),
	}

	// 构建存储配置
	storageConfig := entity.WorkspaceStorageConfig{
		WorkDirectory:         globalConfig.GetStorageConfig().GetWorkDirectory(),
		EnablePersonalStorage: globalConfig.GetStorageConfig().GetEnablePersonalStorage(),
	}

	// 构建网络配置
	networkConfig := entity.WorkspaceNetworkConfig{
		ServicePort: globalConfig.GetServicePort(),
	}

	// 构建资源配置
	resourceConfig := entity.ComputingQuotaItemWrapper{
		ComputingQuotaItem:       globalConfig.GetResourceConfig().GetResourceGroups(),
		EphemeralStorageLimitGib: globalConfig.GetResourceConfig().GetEphemeralStorageLimitGib(),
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
		ResourceConfig: resourceConfig,
		NetworkConfig:  networkConfig,
		StorageConfig:  storageConfig,
		RunResult:      runResult,
		TTLHours:       globalConfig.GetTtlHours(),
		Status:         int32(types.Init), // 初始状态为Init
		Version:        1,
	}

	return result
}

// buildWorkspaceEntityFromUpdateRequest 从编辑请求构建开发环境实体
// 使用装饰器模式复用 buildWorkspaceEntityFromRequest 方法
func (h *WorkspaceHandler) buildWorkspaceEntityFromUpdateRequest(
	req *pb.UpdateWorkspaceRequest,
	workspaceID types.UUID,
	userID int64,
	originalEntity *entity.WorkspaceJobsEntity,
) *entity.WorkspaceJobsEntity {
	// 将 UpdateWorkspaceRequest 转换为 CreateWorkspaceRequest 格式
	createReq := &pb.CreateWorkspaceRequest{
		Header: req.GetHeader(),
		Config: req.GetConfig(),
	}

	// 过滤掉系统预置的环境变量，不允许用户编辑
	if createReq.Config != nil && createReq.Config.RuntimeConfig != nil {
		userEnvs := createReq.Config.RuntimeConfig.GetEnvs()
		filteredEnvs := filterSystemEnvs(userEnvs)
		createReq.Config.RuntimeConfig.Envs = filteredEnvs
	}

	// 复用 buildWorkspaceEntityFromRequest 方法
	updateEntity := h.buildWorkspaceEntityFromRequest(createReq, workspaceID, userID)

	// 保留原实体的关键字段，避免生成新的 ID 或重置版本号
	updateEntity.ServingTaskID = originalEntity.ServingTaskID
	updateEntity.Version = originalEntity.Version

	updateEntity = updateWorkspaceToStart(updateEntity)

	return updateEntity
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
		Name:            workspaceID.String(),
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

// buildUpdateTaskRequest 从编辑请求构建 Serving Task 更新请求
// 使用装饰器模式复用 buildTaskRequest 方法
func buildUpdateTaskRequest(
	req *pb.UpdateWorkspaceRequest,
	workspaceID types.UUID,
) *pbserving.UpdateServingTaskRequest {
	// 将 UpdateWorkspaceRequest 转换为 CreateWorkspaceRequest 格式
	createReq := &pb.CreateWorkspaceRequest{
		Header: req.GetHeader(),
		Config: req.GetConfig(),
	}

	// 复用 buildTaskRequest 方法
	createTaskRequest := buildTaskRequest(createReq, workspaceID)

	// 将 CreateServingTaskRequest 转换为 UpdateServingTaskRequest
	updateTaskRequest := &pbserving.UpdateServingTaskRequest{
		Header:          createTaskRequest.GetHeader(),
		Id:              workspaceID.String(), // 设置要更新的 serving task ID
		Name:            req.GetWorkspaceId(),
		Description:     &createTaskRequest.Description, // 转为 optional
		DesiredReplicas: createTaskRequest.GetDesiredReplicas(),
		DeployMode:      createTaskRequest.GetDeployMode(),
		ModelId:         createTaskRequest.GetModelId(),
		ModelRev:        createTaskRequest.GetModelRev(),
		Demand:          createTaskRequest.GetDemand(),
		ServingConfig:   createTaskRequest.GetServingConfig(),
	}

	return updateTaskRequest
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
	// 增加默认的环境变量
	userEnvs = buildDefaultUserEnvs(userEnvs, config)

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

	ft := false
	if runtimeConfig != nil {
		ft = runtimeConfig.GetEnableAutoFaultTolerance()
	}

	// 构建 ServingConfig
	servingConfig := &pbserving.ServingConfig{
		RuntimeName:              workspaceutil.ServingRuntimeName,
		RuntimeFramework:         "",
		UserEnvs:                 userEnvs,
		DatasetRefs:              datasetRefs,
		CustomBackend:            customBackend,
		EnableAutoFaultTolerance: ft,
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

	// 构建自定义后端配置，
	customBackend := &pbserving.CustomBackendConfig{
		RuntimeImage:             imageConfig.GetId(),
		Protocol:                 workspaceutil.CustomBackendProtocol,
		InferPath:                workspaceutil.CustomBackendInferPath,
		ServicePort:              req.GetConfig().GetServicePort(),
		StartupTimeoutSec:        workspaceutil.CustomBackendStartupTimeoutSec,
		AuthMode:                 workspaceutil.CustomBackendAuthMode,
		HasUi:                    workspaceutil.CustomBackendHasUI,
		RunAsRoot:                true,
		EphemeralStorageLimitGib: req.GetConfig().GetResourceConfig().GetEphemeralStorageLimitGib(),
		CommandMode: &pbserving.CustomBackendConfig_Entrypoint{
			Entrypoint: &pbserving.Entrypoint{
				Command: []string{workspaceutil.EntrypointCommand},
				Args: workspaceutil.BuildEntrypointArgs(
					workloadID.String(),
					req.GetConfig().GetServicePort(),
				),
			},
		},
		ShareDevMounts: []*pbserving.ShareDevMount{
			// 添加个人实例下存储目录挂载点
			{
				Scope: workspaceutil.ShareDevMountScope,
				// SubPath 为相对 scope 逻辑根的路径，不得以前导 / 开头（Serving CreateServingTaskRequest PGV）
				SubPath: filepath.Join(strings.ToLower(string(types.WorkloadTypeWorkspace)),
					workloadID.String(), hierarchy.JobResultPath),
				MountPath: workspaceutil.ShareDevMountPath,
			},
			// 添加个人项目下共享存储目录挂载点
			{
				Scope:     workspaceutil.ShareDevMountScope,
				SubPath:   "",
				MountPath: req.GetConfig().GetStorageConfig().GetWorkDirectory(),
			},
			// 添加conda环境挂载点
			{
				Scope: workspaceutil.ShareDevMountScope,
				SubPath: filepath.Join(strings.ToLower(string(types.WorkloadTypeWorkspace)),
					workloadID.String(), workspaceutil.CondaEnvMountPath),
				MountPath: workspaceutil.CondaEnvMountPath,
			},
			// 添加conda环境挂载点
			{
				Scope: workspaceutil.ShareDevMountScope,
				SubPath: filepath.Join(strings.ToLower(string(types.WorkloadTypeWorkspace)),
					workloadID.String(), workspaceutil.CondaPkgsMountPath),
				MountPath: workspaceutil.CondaPkgsMountPath,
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
	quotaItem := resourceConfig.GetResourceGroups()
	if quotaItem == nil || quotaItem.GetComputingResourceSpec() == nil {
		return nil, false
	}

	// 构建资源规格
	resourcePerNode := quotaItem.GetComputingResourceSpec()

	// 获取副本数，默认为1
	nodes := int32(1)
	if quotaItem.GetReplica() > 0 {
		nodes = quotaItem.GetReplica()
	}

	isGPU := quotaItem.GetComputingResourceSpec().GetAcceleratorCount() > 0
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
	// 只有为false时，不允许管理权限且覆盖从接口拿到的管理员身份验证
	if !allowManage {
		checkResult.AllowManage = allowManage
	}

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
	status int32,
) *entity.WorkspaceJobsEntity {
	workspaceEntity.Status = status
	workspaceEntity.UpdatedAt = time.Now()

	return workspaceEntity
}

// updateWorkspaceToStart 清空workspace的运行结果
func updateWorkspaceToStart(workspaceEntity *entity.WorkspaceJobsEntity) *entity.WorkspaceJobsEntity {
	workspaceEntity.StartTime = nil
	workspaceEntity.EndTime = nil
	workspaceEntity.RunResult = entity.RunResult{}
	workspaceEntity.Msg = ""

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

// validateDeleteWorkspaceStatus 验证workspace是否可以被删除
// 只有INIT/STOPPED/FAILED状态的workspace才能被删除
func validateDeleteWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity) error {
	status := types.State(workspaceEntity.Status)
	switch status {
	case types.Init, types.Stopped, types.Failed:
		return nil
	default:
		return errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to delete, current status: %s",
			types.StatusToString(status))
	}
}

// validateUpdateWorkspaceStatus 验证workspace是否可以被编辑
// 只有INIT/STOPPED/FAILED状态的workspace才能被编辑
func validateUpdateWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity) error {
	status := types.State(workspaceEntity.Status)
	switch status {
	case types.Init, types.Stopped, types.Failed:
		return nil
	default:
		return errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to update, current status: %s",
			types.StatusToString(status))
	}
}

// validateExtendWorkspaceStatus 验证workspace是否可以被续期
// 仅RUNNING状态都可以进行续期
func validateExtendWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity) error {
	status := types.State(workspaceEntity.Status)
	switch status {
	case types.Running:
		return nil
	default:
		return errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to extend, current status: %s",
			types.StatusToString(status))
	}
}

// validateStartWorkspaceStatus 验证workspace是否可以被启动
func validateStartWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity) error {
	status := types.State(workspaceEntity.Status)
	switch status {
	case types.Init, types.Stopped, types.Failed:
		return nil
	default:
		return errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to start, current status: %s",
			types.StatusToString(status))
	}
}

// validateStopWorkspaceStatus 验证workspace是否可以被t停止
func validateStopWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity) error {
	status := types.State(workspaceEntity.Status)
	switch status {
	case types.Stopping, types.Running, types.Pending:
		return nil
	default:
		return errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to start, current status: %s",
			types.StatusToString(status))
	}
}

// validateBatchStopWorkspaceStatus 验证workspace是否可以被批量停止
// 只有PENDING/RUNNING/STOPPING状态的workspace才能被批量停止
func validateBatchStopWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity) bool {
	status := types.State(workspaceEntity.Status)

	return status == types.Pending || status == types.Running ||
		status == types.Stopping
}

// batchStopValidationResult 批量停止验证结果
type batchStopValidationResult struct {
	failedIDs              []string
	servingTaskIDs         []string
	servingTaskToWorkspace map[string]types.UUID
}

// validateAndCollectServingTasks 验证workspace并收集有效的serving-task-id
func validateAndCollectServingTasks(
	ctx context.Context,
	workspaceIDs []types.UUID,
	workspaceMap map[types.UUID]*entity.WorkspaceJobsEntity,
) *batchStopValidationResult {
	logger := trace.GetLogger(ctx)
	result := &batchStopValidationResult{
		failedIDs:              make([]string, 0),
		servingTaskIDs:         make([]string, 0),
		servingTaskToWorkspace: make(map[string]types.UUID),
	}

	for _, workspaceID := range workspaceIDs {
		workspaceEntity, exists := workspaceMap[workspaceID]
		if !exists {
			// workspace不存在
			logger.Warnf("[workspace-service] workspace not found: %s", workspaceID.String())
			result.failedIDs = append(result.failedIDs, workspaceID.String())
			continue
		}

		// 验证workspace状态（只有PENDING/RUNNING/STOPPING可以停止）
		if !validateBatchStopWorkspaceStatus(workspaceEntity) {
			logger.Warnf("[workspace-service] workspace status not allowed to stop: %s, status: %s",
				workspaceID.String(), types.StatusToString(types.State(workspaceEntity.Status)))
			result.failedIDs = append(result.failedIDs, workspaceID.String())
			continue
		}

		// 收集有效的serving-task-id
		result.servingTaskIDs = append(result.servingTaskIDs, workspaceEntity.ServingTaskID.String())
		result.servingTaskToWorkspace[workspaceEntity.ServingTaskID.String()] = workspaceID
	}

	return result
}

// handleBatchStopServingError 处理批量停止serving task失败的情况
func handleBatchStopServingError(
	servingTaskIDs []string,
	servingTaskToWorkspace map[string]types.UUID,
	failedIDs []string,
) []string {
	// 如果批量停止失败，将所有待处理的workspace标记为失败
	for _, servingTaskID := range servingTaskIDs {
		if workspaceID, ok := servingTaskToWorkspace[servingTaskID]; ok {
			failedIDs = append(failedIDs, workspaceID.String())
		}
	}
	return failedIDs
}

// prepareWorkspacesForUpdate 根据serving停止结果准备需要更新的workspace列表
func prepareWorkspacesForUpdate(
	batchStopResp *pbcommon.BatchResponse,
	servingTaskToWorkspace map[string]types.UUID,
	workspaceMap map[types.UUID]*entity.WorkspaceJobsEntity,
) ([]*entity.WorkspaceJobsEntity, []string) {
	// 解析成功的 serving-task-id 列表
	successServingTaskIDs := make(map[string]bool)
	for _, id := range batchStopResp.GetSucceededIds() {
		successServingTaskIDs[id] = true
	}

	// 构建需要更新的workspace列表和新的失败列表
	workspacesToUpdate := make([]*entity.WorkspaceJobsEntity, 0)
	newFailedIDs := make([]string, 0)

	for servingTaskID, workspaceID := range servingTaskToWorkspace {
		if successServingTaskIDs[servingTaskID] {
			// 这个 serving task 成功停止，需要更新对应的 workspace
			if workspaceEntity, ok := workspaceMap[workspaceID]; ok {
				workspaceEntity = updateWorkspaceStatus(workspaceEntity, int32(types.Stopping))
				workspacesToUpdate = append(workspacesToUpdate, workspaceEntity)
			}
		} else {
			// 这个 serving task 停止失败，将对应的 workspace 加入失败列表
			newFailedIDs = append(newFailedIDs, workspaceID.String())
		}
	}

	return workspacesToUpdate, newFailedIDs
}

// checkHeaderAndListPermissions 验证请求头部并检查列表权限（用于列表查询）
func checkHeaderAndListPermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
) (*api.HeaderAndPermissionCheckResult, error) {
	// 1. 构建上下文
	ctx, userID, traceID, logger, err := buildPermissionCheckContext(ctx, header, true)
	if err != nil {
		return nil, err
	}
	logger.Debugf("request to list workspaces: %v", traceID)

	// 2. 确定权限码并进行通用鉴权
	permissionCode := getPermissionCode(header)
	projectIDList, err := traininternal.CheckListPermissionsAndGetOrg(db, header, permissionCode)
	if err != nil {
		logger.Errorf("check list permission failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError, "auth service occurs error")
	}
	if len(projectIDList) == 0 {
		logger.Warnf("user %d has no accessible projects", userID)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "no accessible projects")
	}

	return &api.HeaderAndPermissionCheckResult{
		Context:       ctx,
		Logger:        logger,
		UserID:        userID,
		TraceID:       traceID,
		ProjectIDList: projectIDList,
		AllowManage:   header.GetContext().GetInManagementMode(),
	}, nil
}

// BuildListWorkspacesParams 构建开发环境列表查询参数
func BuildListWorkspacesParams(
	req *pb.ListWorkspacesRequest,
	userID int64,
	projectList []types.UUID,
) api.WorkspaceServiceQueryParams {
	// 显式获取并记录 in_management_mode 的值
	inManagementMode := req.GetHeader().GetContext().GetInManagementMode()
	zap.S().Debugf("[BuildListWorkspacesParams] inManagementMode from request: %v", inManagementMode)

	params := api.WorkspaceServiceQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			Paging: types.Paging{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Sort:     req.Paging.GetSort(),
				Order:    req.Paging.GetOrder(),
			},
			Name:        req.GetName(),
			UserID:      userID,
			IsAdmin:     inManagementMode, // 使用显式获取的值
			ProjectList: projectList,
		},
	}

	// 处理环境类型（单个字段，非必填）
	if req.GetEnvType() != "" {
		params.EnvType = []string{req.GetEnvType()}
	} else {
		// 默认值为jupyter
		params.EnvType = []string{workspaceutil.EnvTypeJupyter}
	}

	// 处理组织ID
	if req.Header.Context.OrganizationId != "" {
		params.BaseQueryParams.OrganizationID = types.MustParseUUID(req.Header.Context.OrganizationId)
	}

	// 处理队列ID
	if req.GetQueueId() != "" {
		params.BaseQueryParams.QueueID = types.MustParseUUID(req.GetQueueId())
	}

	// 处理状态列表
	if len(req.Status) > 0 {
		states := make([]int, 0, len(req.Status))
		for _, status := range req.Status {
			// 将状态字符串转换为State枚举值
			if state := types.ParseState(status); state != 0 {
				states = append(states, int(state))
			}
		}
		params.BaseQueryParams.States = states
	}

	// 处理优先级列表
	if len(req.Priority) > 0 {
		params.BaseQueryParams.Priority = req.Priority
	}

	// 处理资源类型列表（多选）
	if len(req.ResourceType) > 0 {
		params.ResourceType = req.ResourceType
	}

	return params
}

// ConvertToPBWorkspaceList 将workspace实体转换为PB列表项
func ConvertToPBWorkspaceList(
	workspaceEntity *entity.WorkspaceJobsEntity,
) (*pb.WorkspaceListItem, int64, []*project.OrgUnit) {
	if workspaceEntity == nil {
		return nil, -1, nil
	}

	// 简单字段映射
	listItem := &pb.WorkspaceListItem{
		Id:                       workspaceEntity.ID,
		CreatedAt:                timestamppb.New(workspaceEntity.CreatedAt),
		UserId:                   workspaceEntity.UserID,
		ProjectId:                workspaceEntity.ProjectID.String(),
		OrganizationId:           workspaceEntity.OrganizationID.String(),
		WorkspaceId:              workspaceEntity.WorkspaceID.String(),
		Name:                     workspaceEntity.WorkspaceName,
		EnvType:                  workspaceEntity.EnvType,
		Status:                   types.StatusToString(types.State(workspaceEntity.Status)),
		TtlHours:                 workspaceEntity.TTLHours,
		Msg:                      workspaceEntity.Msg,
		EnableAutoFaultTolerance: workspaceEntity.RuntimeConfig.EnableAutoFaultTolerance,
	}

	// 添加可能存在的serving_task_id
	if !workspaceEntity.ServingTaskID.IsEmpty() {
		listItem.ServingTaskId = workspaceEntity.ServingTaskID.String()
	}

	// 添加可能存在的job_id,在extra_config中
	listItem.JobId = extractJobIDFromExtraConfig(workspaceEntity.ExtraConfig, workspaceutil.ExtraConfigJobID)
	// 设置需要排除的路径列表
	listItem.ExcludePaths = []string{
		workspaceutil.ShareDevMountPath,
		workspaceEntity.StorageConfig.WorkDirectory,
	}

	// 处理启动时间
	if workspaceEntity.StartTime != nil {
		listItem.StartTime = timestamppb.New(*workspaceEntity.StartTime)
	}

	// 处理镜像信息
	if workspaceEntity.ImageConfig.ID != "" {
		listItem.ImageId = workspaceEntity.ImageConfig.ID
		listItem.ImageName = workspaceEntity.ImageConfig.Name
	}

	// 处理运行时配置
	if workspaceEntity.RuntimeConfig.QueueID.String() != "" {
		listItem.QueueId = workspaceEntity.RuntimeConfig.QueueID.String()
		listItem.Priority = workspaceEntity.RuntimeConfig.Priority
	}

	// 处理访问URL（从OutputLinks中获取第一个）
	if len(workspaceEntity.RunResult.OutputLinks) > 0 {
		listItem.AccessUrl = workspaceEntity.RunResult.OutputLinks[0]
	}

	// 处理资源类型（根据资源配置判断）
	if workspaceEntity.ResourceConfig.ComputingQuotaItem != nil &&
		workspaceEntity.ResourceConfig.ComputingQuotaItem.ComputingResourceSpec != nil {
		listItem.ResourceType = workspaceEntity.ResourceConfig.ComputingQuotaItem.ComputingResourceSpec.MachineModel
	}

	// 合并三个append操作为一个
	queryArray := []*project.OrgUnit{
		{
			ID:   workspaceEntity.ProjectID,
			Type: types.ProjectLevel,
		},
		{
			ID:   workspaceEntity.OrganizationID,
			Type: types.OrganizationLevel,
		},
	}

	// 添加队列ID
	if workspaceEntity.RuntimeConfig.QueueID.String() != "" {
		queryArray = append(queryArray, &project.OrgUnit{
			ID:   workspaceEntity.RuntimeConfig.QueueID,
			Type: types.QueueLevel,
		})
	}

	return listItem, workspaceEntity.UserID, queryArray
}

// FillAllNames 填充所有名称字段
func FillAllNames(ctx context.Context,
	db *gorm.DB,
	list []*pb.WorkspaceListItem,
	userIDList []int64,
	orgList []*project.OrgUnit,
) ([]*pb.WorkspaceListItem, error) {
	names, err := traininternal.GetNamesByUserIDs(ctx, db, userIDList)
	if err != nil {
		zap.S().Errorf("[WorkspaceList] failed to get user name: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.WorkspaceExternalServiceError,
			"%s",
			"auth service occurs error:"+err.Error(),
		)
	}

	otherNamesMap, err := traininternal.GetNamesByTypeIDs(ctx, db, orgList)
	if err != nil {
		zap.S().Errorf("[WorkspaceList] failed to get other names: %v", err)
		return nil, errors.NewRPCErrorf(
			codes.WorkspaceExternalServiceError,
			"%s",
			"auth service occurs error:"+err.Error(),
		)
	}

	for i, item := range list {
		if item.UserId != 0 {
			list[i].UserName = names[item.UserId]
		}
		if item.ProjectId != "" {
			list[i].ProjectName = otherNamesMap[item.ProjectId].Name
		}
		if item.OrganizationId != "" {
			list[i].OrganizationName = otherNamesMap[item.OrganizationId].Name
		}
		if item.QueueId != "" {
			list[i].QueueName = otherNamesMap[item.QueueId].Name
		}
	}

	return list, nil
}

// ConvertToPBWorkspaceDetail 将workspace实体转换为PB详情对象
func ConvertToPBWorkspaceDetail(
	workspaceEntity *entity.WorkspaceJobsEntity,
) (*pb.WorkspaceDetail, int64, []*project.OrgUnit) {
	if workspaceEntity == nil {
		return nil, -1, nil
	}

	// 构建基础字段
	workspaceDetail := &pb.WorkspaceDetail{
		Id:             workspaceEntity.ID,
		CreatedAt:      timestamppb.New(workspaceEntity.CreatedAt),
		UpdatedAt:      timestamppb.New(workspaceEntity.UpdatedAt),
		WorkspaceId:    workspaceEntity.WorkspaceID.String(),
		ServingTaskId:  workspaceEntity.ServingTaskID.String(),
		UserId:         workspaceEntity.UserID,
		ProjectId:      workspaceEntity.ProjectID.String(),
		OrganizationId: workspaceEntity.OrganizationID.String(),
		Name:           workspaceEntity.WorkspaceName,
		Description:    workspaceEntity.Description,
		EnvType:        workspaceEntity.EnvType,
		TtlHours:       workspaceEntity.TTLHours,
		Status:         types.StatusToString(types.State(workspaceEntity.Status)),
		Msg:            workspaceEntity.Msg,
	}

	// 处理启动时间
	if workspaceEntity.StartTime != nil {
		workspaceDetail.StartTime = timestamppb.New(*workspaceEntity.StartTime)
	}

	// 处理结束时间
	if workspaceEntity.EndTime != nil {
		workspaceDetail.EndTime = timestamppb.New(*workspaceEntity.EndTime)
	}

	// 处理运行时配置
	workspaceDetail.RuntimeConfig = convertRuntimeConfigToPB(&workspaceEntity.RuntimeConfig)

	// 处理资源配置
	if workspaceEntity.ResourceConfig.ComputingQuotaItem != nil {
		workspaceDetail.ResourceConfig = &pb.WorkspaceResourceConfig{
			ResourceGroups:           workspaceEntity.ResourceConfig.ComputingQuotaItem,
			EphemeralStorageLimitGib: workspaceEntity.ResourceConfig.EphemeralStorageLimitGib,
		}
	}

	// 处理镜像配置
	workspaceDetail.ImageConfig = convertAPIResourceIdentifierToPB(workspaceEntity.ImageConfig)

	// 处理数据集配置
	workspaceDetail.DatasetsConfig = convertAPIResourceIdentifiersToPB(workspaceEntity.DatasetsConfig)

	// 处理模型配置
	workspaceDetail.ModelConfig = convertAPIResourceIdentifiersToPB(workspaceEntity.ModelConfig)

	// 处理存储配置
	workspaceDetail.StorageConfig = convertStorageConfigToPB(workspaceEntity.StorageConfig)

	// 处理服务端口
	workspaceDetail.ServicePort = strconv.Itoa(int(workspaceEntity.NetworkConfig.ServicePort))

	// 构建组织单元列表用于后续名称填充
	queryArray := []*project.OrgUnit{
		{
			ID:   workspaceEntity.ProjectID,
			Type: types.ProjectLevel,
		},
		{
			ID:   workspaceEntity.OrganizationID,
			Type: types.OrganizationLevel,
		},
	}

	// 添加队列ID
	if workspaceEntity.RuntimeConfig.QueueID.String() != "" {
		queryArray = append(queryArray, &project.OrgUnit{
			ID:   workspaceEntity.RuntimeConfig.QueueID,
			Type: types.QueueLevel,
		})
	}

	// 添加可能存在的job_id,在extra_config中
	workspaceDetail.JobId = extractJobIDFromExtraConfig(workspaceEntity.ExtraConfig, workspaceutil.ExtraConfigJobID)

	return workspaceDetail, workspaceEntity.UserID, queryArray
}

// convertRuntimeConfigToPB 转换运行时配置
func convertRuntimeConfigToPB(runtimeConfig *entity.WorkspaceRuntimeConfig) *pb.WorkspaceRuntimeConfig {
	if runtimeConfig == nil {
		return &pb.WorkspaceRuntimeConfig{}
	}

	// 过滤掉系统预置的环境变量，不返回给用户
	filteredEnvs := filterSystemEnvs(runtimeConfig.Envs)

	result := &pb.WorkspaceRuntimeConfig{
		Envs:                     filteredEnvs,
		Priority:                 runtimeConfig.Priority,
		EnableAutoFaultTolerance: runtimeConfig.EnableAutoFaultTolerance,
	}

	if runtimeConfig.QueueID.String() != "" {
		result.QueueId = runtimeConfig.QueueID.String()
	}

	return result
}

// convertAPIResourceIdentifierToPB 转换单个资源标识符
func convertAPIResourceIdentifierToPB(resource api.ResourceIdentifier) *pbcommon.ResourceIdentifier {
	if resource.ID == "" && resource.Name == "" && resource.Rev == "" {
		return nil
	}

	return &pbcommon.ResourceIdentifier{
		Id:   resource.ID,
		Name: resource.Name,
		Rev:  resource.Rev,
	}
}

// convertAPIResourceIdentifiersToPB 转换资源标识符列表
func convertAPIResourceIdentifiersToPB(resources api.ResourceIdentifiers) []*pbcommon.ResourceIdentifier {
	if len(resources) == 0 {
		return nil
	}

	result := make([]*pbcommon.ResourceIdentifier, len(resources))
	for i, resource := range resources {
		result[i] = convertAPIResourceIdentifierToPB(resource)
	}

	return result
}

// convertStorageConfigToPB 转换存储配置
func convertStorageConfigToPB(storageConfig entity.WorkspaceStorageConfig) *pb.WorkspaceStorageConfig {
	if storageConfig.WorkDirectory == "" {
		return nil
	}

	return &pb.WorkspaceStorageConfig{
		WorkDirectory:         storageConfig.WorkDirectory,
		EnablePersonalStorage: storageConfig.EnablePersonalStorage,
	}
}

// parseExtraConfig 解析 ExtraConfig JSON
func parseExtraConfig(extraConfig datatypes.JSON) (map[string]interface{}, error) {
	if extraConfig == nil || len(extraConfig) == 0 {
		return nil, nil
	}

	var configMap map[string]interface{}
	if err := json.Unmarshal(extraConfig, &configMap); err != nil {
		return nil, err
	}

	return configMap, nil
}

// extractJobIDFromExtraConfig 从 ExtraConfig 中提取指定 key 的值
func extractJobIDFromExtraConfig(extraConfig datatypes.JSON, key string) string {
	configMap, err := parseExtraConfig(extraConfig)
	if err != nil || configMap == nil {
		return ""
	}

	// 提取指定 key 的值
	if value, exists := configMap[key]; exists {
		if valueStr, ok := value.(string); ok {
			return valueStr
		}
	}

	return ""
}

// validateWebLoginWorkspaceStatus 验证workspace是否可以被Web登录
// 只有RUNNING状态的workspace才能被Web登录
func validateWebLoginWorkspaceStatus(workspaceEntity *entity.WorkspaceJobsEntity) error {
	status := types.State(workspaceEntity.Status)
	switch status {
	case types.Running:
		return nil
	default:
		return errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to web login, current status: %s",
			types.StatusToString(status))
	}
}

// getCookieFromLoginURL 从登录URL获取cookie
func (h *WorkspaceHandler) getCookieFromLoginURL(ctx context.Context,
	loginURL string,
	host string,
) (string, error) {
	logger := trace.GetLogger(ctx)

	// 检查并添加协议前缀（如果没有的话）
	if !strings.HasPrefix(loginURL, "http://") && !strings.HasPrefix(loginURL, "https://") {
		loginURL = "http://" + loginURL
	}
	logger.Infof("[workspace-service] requesting login URL: %s", loginURL)

	// 执行请求，带重试机制
	const maxRetries = 3
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		cookie, err := h.doGetCookieRequest(ctx, loginURL, host)
		if err == nil {
			return cookie, nil
		}
		lastErr = err

		// 如果不是最后一次尝试，等待后重试（指数退避）
		if i < maxRetries-1 {
			retryDelay := time.Duration(1<<uint(i)) * time.Second // 1s, 2s, 4s...
			logger.Infof("[workspace-service] retrying in %v...", retryDelay)
			select {
			case <-ctx.Done():
				return "", fmt.Errorf("context cancelled during retry: %w", ctx.Err())
			case <-time.After(retryDelay):
				// 继续重试
			}
		}
	}

	return "", fmt.Errorf("failed to get resp after %d attempts: %w", maxRetries, lastErr)
}

// doGetCookieRequest 执行单次HTTP请求获取cookie
func (h *WorkspaceHandler) doGetCookieRequest(ctx context.Context,
	loginURL, host string,
) (string, error) {
	logger := trace.GetLogger(ctx)

	// 创建HTTP请求
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginURL, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// 设置Host头（从 externalURL 解析出的 host，如 https://dev.bjuci.com.cn）
	if host != "" {
		// 从 host URL 中提取 hostname（去掉协议）
		parsedHost, parseErr := url.Parse(host)
		if parseErr == nil && parsedHost.Host != "" {
			req.Host = parsedHost.Host
		}
	}

	// 执行请求
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			// 不自动跟随重定向，我们需要获取重定向响应中的Set-Cookie头
			return http.ErrUseLastResponse
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		logger.Warnf("[workspace-service] failed to execute HTTP request: %v", err)
		return "", fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			logger.Warnf("[workspace-service] failed to close response body: %v", err)
		}
	}()

	// 获取所有Set-Cookie头（可能有多个cookie）
	setCookieHeaders := resp.Header.Values("Set-Cookie")
	if len(setCookieHeaders) == 0 {
		logger.Warnf("[workspace-service] no Set-Cookie header in response from: %s", loginURL)
		return "", nil
	}

	// 将所有cookie用分号+空格连接
	resultCookie := strings.Join(setCookieHeaders, "; ")

	return resultCookie, nil
}

// filterSystemEnvs 过滤掉系统预置的环境变量
// 这些环境变量是系统自动添加的，不应该允许用户编辑
func filterSystemEnvs(envs map[string]string) map[string]string {
	if envs == nil {
		return make(map[string]string)
	}

	// 定义系统预置的环境变量列表
	systemEnvKeys := map[string]bool{
		workspaceutil.EnvWorkspacePersonalStoragePath: true,
		workspaceutil.EnvWorkspaceModelPath:           true,
		workspaceutil.EnvWorkspaceDatasetPath:         true,
		workspaceutil.EnvWorkspaceSharedStoragePath:   true,
	}

	// 过滤掉系统环境变量
	filteredEnvs := make(map[string]string)
	for key, value := range envs {
		if !systemEnvKeys[key] {
			filteredEnvs[key] = value
		}
	}

	return filteredEnvs
}

// buildDefaultUserEnvs 构建默认的用户环境变量
// 包括：
// 1. 个人存储路径（ShareDevMountPath）
// 2. 模型路径（如果配置了模型）
// 3. 数据集路径（如果配置了数据集）
func buildDefaultUserEnvs(
	userEnvs map[string]string,
	config *pb.WorkspaceConfig,
) map[string]string {
	if userEnvs == nil {
		userEnvs = make(map[string]string)
	}

	// 1. 设置个人存储路径环境变量
	// 1.1 个人存储挂载路径为 ShareDevMountPath，例如 /home/workspaces/
	userEnvs[workspaceutil.EnvWorkspacePersonalStoragePath] = workspaceutil.ShareDevMountPath

	// 1.2 个人共享存储挂载路径为 ShareDevMountPath，例如 /home/share
	userEnvs[workspaceutil.EnvWorkspaceSharedStoragePath] = config.GetStorageConfig().GetWorkDirectory()

	// 2. 如果配置了模型，设置模型路径环境变量
	modelConfigs := config.GetModelConfig()
	if len(modelConfigs) > 0 {
		// 取第一个模型配置，使用其 ID 作为 subpath
		// 模型挂载路径格式：/workspace/model
		modelPath := filepath.Join(types.ModelWorkspacePath, "")
		userEnvs[workspaceutil.EnvWorkspaceModelPath] = modelPath
	}

	// 3. 如果配置了数据集，设置数据集路径环境变量
	datasetsConfig := config.GetDatasetsConfig()
	if len(datasetsConfig) > 0 {
		// 取第一个数据集配置，使用其 ID 作为 subpath
		firstDataset := datasetsConfig[0]
		// 数据集挂载路径格式：/workspace/datasets/<dataset_id>
		datasetPath := filepath.Join(types.DatasetsWorkspacePath, firstDataset.GetId())
		userEnvs[workspaceutil.EnvWorkspaceDatasetPath] = datasetPath
	}

	return userEnvs
}
