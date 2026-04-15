package handler

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	traininternal "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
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
	config := req.GetConfig()
	if config == nil {
		return errors.NewRPCError(codes.InvalidParams, "config is required")
	}

	// 校验开发环境名称
	if err := offlinejob.CheckJobName(config.GetWorkspaceName()); err != nil {
		return err
	}

	// 校验TTL
	if config.GetTtlHours() <= 0 {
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
	config := req.GetConfig()
	header := req.GetHeader()

	// 构建运行时配置
	runtimeConfig := entity.WorkspaceRuntimeConfig{
		Envs:         config.GetRuntimeConfig().GetEnvs(),
		QueueID:      types.MustParseUUIDContainEmptyStr(config.GetRuntimeConfig().GetQueueId()),
		Priority:     config.GetRuntimeConfig().GetPriority(),
		PostCommands: config.GetRuntimeConfig().GetPostCommands(),
		SaveOutput:   config.GetRuntimeConfig().GetSaveOutput(),
	}

	// 构建存储配置
	storageConfig := entity.WorkspaceStorageConfig{
		WorkDirectory: config.GetStorageConfig().GetWorkDirectory(),
	}
	// 构建运行结果（初始为空）
	runResult := entity.RunResult{}

	result := &entity.WorkspaceJobsEntity{
		WorkspaceID:    workspaceID,
		ServingTaskID:  types.NewUUID(), // 生成关联的serving task ID
		UserID:         userID,
		ProjectID:      types.MustParseUUID(header.GetContext().GetProjectId()),
		OrganizationID: types.MustParseUUID(header.GetContext().GetOrganizationId()),
		WorkspaceName:  config.GetWorkspaceName(),
		Description:    config.GetDescription(),
		EnvType:        config.GetEnvType(),
		DatasetsConfig: convertResourceIdentifiersToAPI(config.GetDatasetsConfig()),
		ModelConfig:    convertResourceIdentifiersToAPI(config.GetModelConfig()),
		ImageConfig:    convertSingleResourceIdentifierToAPI(config.GetImageConfig()),
		RuntimeConfig:  runtimeConfig,
		ResourceConfig: convertResourceConfig(config.GetResourceConfig()),
		StorageConfig:  storageConfig,
		RunResult:      runResult,
		TTLHours:       config.GetTtlHours(),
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
func convertResourceIdentifiersToAPI(configs []*pbcommon.ResourceIdentifier) api.ResourceIdentifiers {
	if len(configs) == 0 {
		return api.ResourceIdentifiers{}
	}

	result := make([]api.ResourceIdentifier, len(configs))
	for i, config := range configs {
		result[i] = convertSingleResourceIdentifierToAPI(config)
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
