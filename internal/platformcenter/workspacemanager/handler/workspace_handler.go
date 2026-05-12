// Package handler implements the business logic for workspace management
package handler

import (
	"context"
	stderrors "errors"
	"net/url"
	"path/filepath"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/hierarchy"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	quotaapi "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/workspaceutil"
	project "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbauth "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pbcloudstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/cloudstoragemanager"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbimage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbruntime "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
	pbstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/storagemanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// WorkspaceHandler 处理开发环境相关的业务逻辑
type WorkspaceHandler struct {
	workspaceMgr manager.WorkspaceManagerInterface
	db           *gorm.DB
	factory      *runtime.FactoryWithAdapter

	// 添加需要调用的其他服务的gRPC客户端
	qmClient           pbqm.QuotaManagerServiceClient
	quotaClient        pbquota.QuotaManagerServiceClient
	datasetClient      pbdataset.DatasetManagerServiceClient
	imageClient        pbimage.ImageServiceClient
	modelClient        pbmodel.ModelServiceClient
	runtimeClient      pbruntime.RuntimeServiceClient
	authClient         pbauth.AuthServiceClient
	cloudStorageClient pbcloudstorage.CloudStorageServiceClient
	servingClient      pbserving.OnlineInferenceServiceClient
	storageClient      pbstorage.StorageManagerServiceClient
}

// NewWorkspaceHandler 创建一个新的开发环境处理器实例
func NewWorkspaceHandler(
	workspaceMgr manager.WorkspaceManagerInterface,
	db *gorm.DB,
	grpcClients *traininternalapi.GRPCClients,
	factory *runtime.FactoryWithAdapter,
) (*WorkspaceHandler, error) {
	handler := &WorkspaceHandler{
		workspaceMgr: workspaceMgr,
		factory:      factory,
		db:           db,
		// 直接赋值所有客户端
		datasetClient:      grpcClients.DatasetClient,
		imageClient:        grpcClients.ImageClient,
		modelClient:        grpcClients.ModelClient,
		runtimeClient:      grpcClients.RuntimeClient,
		quotaClient:        grpcClients.QuotaClient,
		authClient:         grpcClients.AuthClient,
		cloudStorageClient: grpcClients.CloudStorageClient,
		qmClient:           grpcClients.QmClient,
		servingClient:      grpcClients.ServingClient,
		storageClient:      grpcClients.StorageClient,
	}

	return handler, nil
}

// CreateWorkspace 创建开发环境
/*
 1. 校验并解析请求对象，同时进行权限验证
 2. 参数校验
 3. 构建实体对象
 4. 保存到数据库：部署状态：init；可用状态：不可用
*/
func (h *WorkspaceHandler) CreateWorkspace(
	ctx context.Context,
	req *pb.CreateWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	checkResult, err := checkHeaderAndCreatePermissions(ctx, h.db, req.Header,
		types.MustParseUUID(req.GetConfig().GetRuntimeConfig().GetQueueId()),
		req.GetConfig().GetRuntimeConfig().GetPriority())
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof(
		"[workspace-service] user: %d begin to CreateWorkspace: %s",
		req.GetHeader().GetUser().GetId(),
		req.GetHeader().GetTrace().GetId(),
	)

	// 2. 参数校验
	if err := validateCreateWorkspaceRequest(req); err != nil {
		logger.Errorf("[workspace-service] validate request failed: %v", err)
		return nil, errors.NewRPCError(codes.WorkspaceInvalidParams, err.Error())
	}

	// 3. 构建实体对象
	workspaceID := types.NewUUID()
	workspaceEntity := h.buildWorkspaceEntityFromRequest(req, workspaceID, checkResult.UserID)

	// 4.调用ServingManager进行app创建
	// 4.1 构建ServingTaskRequest
	servingTaskReq := buildTaskRequest(req, workspaceID)
	if servingTaskReq == nil {
		logger.Errorf("[workspace-service] build task request failed: %v", err)
		return nil, errors.NewRPCError(codes.WorkspaceInvalidParams, "build task request failed")
	}

	// 4.2 调用ServingManager进行app创建
	servingTaskResp, err := h.servingClient.CreateServingTask(ctx, servingTaskReq)
	if err != nil {
		logger.Errorf("[workspace-service] create serving task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
			"create serving task failed: %v", err)
	}

	// 4.3 保存servingTaskID 每次创建新的app时，都保存最新的servingTaskID
	workspaceEntity.ServingTaskID = types.MustParseUUID(servingTaskResp.GetId())

	// 5. 保存到数据库
	if err := h.workspaceMgr.AddWorkspace(ctx, workspaceEntity); err != nil {
		logger.Errorf("[workspace-service] add workspace failed: %v", err)
		// 如果失败，则调用ServingManager进行app删除，只删除一次就好，后续可以failover
		_, err := h.servingClient.DeleteServingTask(ctx, &pbserving.InferenceResourceOpRequest{
			Header: req.GetHeader(),
			Id:     workspaceEntity.ServingTaskID.String(),
		})
		if err != nil {
			logger.Errorf("[workspace-service] delete serving task failed: %v", err)
		}
		return nil, h.dealManagerError(err)
	}

	logger.Infof("[workspace-service] workspace created successfully with ID: %s", workspaceID.String())

	// 6. 返回成功响应
	return &commonpb.SuccessResponse{
		Id: workspaceID.String(),
	}, nil
}

// StartWorkspace 启动开发环境
/*
 1. 校验并解析请求对象，同时进行权限验证
 2. 获取workspace信息
 3. 调用ServingManager启动对应的serving task
 4. 更新workspace状态
*/
func (h *WorkspaceHandler) StartWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	// 1-5. 准备工作空间操作（权限验证、获取workspace、验证所有权）
	ctx, logger, workspaceID, workspaceEntity, err := h.prepareWorkspaceOperation(ctx,
		req, workspaceutil.OperationStartWorkspace, false)
	if err != nil {
		return nil, err
	}

	// 6. 检查workspace状态
	if err := validateStartWorkspaceStatus(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 7. 调用ServingManager启动serving task
	startReq := &pbserving.InferenceResourceOpRequest{
		Header: req.GetHeader(),
		Id:     workspaceEntity.ServingTaskID.String(),
	}
	resp, err := h.servingClient.StartServingTask(ctx, startReq)
	if err != nil {
		logger.Errorf("[workspace-service] start serving task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
			"start serving task failed: %v", err)
	}

	logger.Infof("[workspace-service] start serving task successfully with ID: %v", resp)
	// 8. 更新workspace状态
	workspaceEntity = updateWorkspaceStatusByResponse(workspaceEntity, resp)
	logger.Infof("[workspace-service] update serving task successfully with ID: %v", workspaceEntity)
	workspaceEntity = updateWorkspaceStatus(workspaceEntity, int32(types.Pending))
	workspaceEntity = updateWorkspaceToStart(workspaceEntity)
	if err := h.workspaceMgr.UpdateWorkspace(ctx, workspaceEntity); err != nil {
		logger.Errorf("[workspace-service] update workspace failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	logger.Infof("[workspace-service] workspace started successfully with ID: %s", workspaceID.String())
	return &commonpb.SuccessResponse{}, nil
}

// StopWorkspace 停止开发环境
/*
 1. 校验并解析请求对象，同时进行权限验证
 2. 获取workspace信息
 3. 调用ServingManager停止对应的serving task
*/
func (h *WorkspaceHandler) StopWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	// 1-5. 准备工作空间操作（权限验证、获取workspace、验证所有权）
	ctx, logger, workspaceID, workspaceEntity, err := h.prepareWorkspaceOperation(ctx,
		req, workspaceutil.OperationStopWorkspace, true)
	if err != nil {
		return nil, err
	}

	// 6. 检查workspace状态
	if err := validateStopWorkspaceStatus(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 7. 调用ServingManager停止serving task
	stopReq := &pbserving.InferenceResourceOpRequest{
		Header: req.GetHeader(),
		Id:     workspaceEntity.ServingTaskID.String(),
	}
	_, err = h.servingClient.StopServingTask(ctx, stopReq)
	if err != nil {
		logger.Errorf("[workspace-service] stop serving task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
			"stop serving task failed: %v", err)
	}

	logger.Infof("[workspace-service] workspace stopped successfully with ID: %s", workspaceID.String())
	return &commonpb.SuccessResponse{}, nil
}

// DeleteWorkspace 删除开发环境
/*
 1. 校验并解析请求对象，同时进行权限验证（管理员不能操作）
 2. 获取workspace信息
 3. 验证workspace状态（只有INIT/STOPPED/FAILED可以删除）
 4. 更新workspace状态为stopping/unavailable
 5. 调用ServingManager删除对应的serving task
 6. 从数据库中删除workspace记录
*/
func (h *WorkspaceHandler) DeleteWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	// 1-5. 准备工作空间操作（权限验证、获取workspace、验证所有权）
	// 注意：删除操作不允许管理员执行，仅限本人/本项目及工程
	ctx, logger, workspaceID, workspaceEntity, err := h.prepareWorkspaceOperation(ctx,
		req, workspaceutil.OperationDeleteWorkspace, false)
	if err != nil {
		return nil, err
	}

	// 6. 验证workspace是否有关联的serving task
	if err := validateServingTaskExists(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 7. 检查workspace状态，只有INIT/STOPPED/FAILED状态才能删除
	if err := validateDeleteWorkspaceStatus(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 8. 调用ServingManager删除serving task
	deleteReq := &pbserving.InferenceResourceOpRequest{
		Header: req.GetHeader(),
		Id:     workspaceEntity.ServingTaskID.String(),
	}
	_, err = h.servingClient.DeleteServingTask(ctx, deleteReq)
	if err != nil {
		// 只要不是返回404，则返回错误
		if !errors.IsError(err, codes.ServingTaskNotFound) {
			logger.Errorf("[workspace-service] delete serving task failed: %v", err)
			return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
				"delete serving task failed: %v", err)
		}
	}

	// 9. 删除workspace涉及的存储
	commonConfig := config.GetConfig().Common
	path := filepath.Join(crd.Sep, commonConfig.SharefsRoot, hierarchy.DEVELOPMENT,
		hierarchy.GenerateDirectoryPath(quotaapi.StorageQuotaTypeDevelopment,
			req.GetHeader().GetContext().GetOrganizationId(),
			req.GetHeader().GetContext().GetProjectId(),
			req.GetHeader().GetUser().GetId()),
		strings.ToLower(string(types.WorkloadTypeWorkspace)),
		workspaceID.String())
	logger.Infof("[workspace-service] delete workspace storage path: %s", path)
	deletePathRequest := &pbstorage.RemoveDirectoryAsyncRequest{
		Header: req.GetHeader(),
		Path:   path,
	}
	_, err = h.storageClient.RemoveDirectoryAsync(ctx, deletePathRequest)
	if err != nil {
		logger.Errorf("[workspace-service] delete workspace storage failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
			"delete workspace storage failed: %v", err)
	}

	// 10. 软删除workspace记录
	if err := h.workspaceMgr.DeleteWorkspace(ctx, workspaceEntity); err != nil {
		logger.Errorf("[workspace-service] update workspace status failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	logger.Infof("[workspace-service] workspace deleted successfully with ID: %s", workspaceID.String())
	return &commonpb.SuccessResponse{}, nil
}

// UpdateWorkspace 编辑开发环境
/*
 1. 校验并解析请求对象，同时进行权限验证（管理员不能操作）
 2. 获取workspace信息
 3. 验证workspace状态（只有INIT/STOPPED/FAILED可以编辑）
 4. 合并更新配置到现有workspace实体
 5. 调用ServingManager更新对应的serving task
 6. 更新数据库中的workspace记录
*/
func (h *WorkspaceHandler) UpdateWorkspace(
	ctx context.Context,
	req *pb.UpdateWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	// 1-5. 准备工作空间操作（权限验证、获取workspace、验证所有权）
	// 注意：编辑操作不允许管理员执行，仅限本人/本项目及工程
	queryReq := &pb.QueryWorkspaceRequest{
		Header:      req.GetHeader(),
		WorkspaceId: req.GetWorkspaceId(),
	}
	ctx, logger, workspaceID, workspaceEntity, err := h.prepareWorkspaceOperation(ctx,
		queryReq, workspaceutil.OperationUpdateWorkspace, false)
	if err != nil {
		return nil, err
	}

	// 6 检查workspace状态，只有INIT/STOPPED/FAILED状态才能编辑
	if err := validateUpdateWorkspaceStatus(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 7. 合并更新配置到现有workspace实体
	updatedEntity := h.buildWorkspaceEntityFromUpdateRequest(req, workspaceID,
		req.GetHeader().GetUser().GetId(), workspaceEntity)
	updatedEntity = updateWorkspaceStatus(updatedEntity, int32(types.Init))

	// 8 调用ServingManager进行app创建
	// 构建ServingTaskRequest
	servingTaskReq := buildUpdateTaskRequest(req, workspaceEntity.ServingTaskID)
	if servingTaskReq == nil {
		logger.Errorf("[workspace-service] build task request failed: %v", err)
		return nil, errors.NewRPCError(codes.WorkspaceInvalidParams, "build task request failed")
	}

	// 9. 调用ServingManager更新serving task
	_, err = h.servingClient.UpdateServingTask(ctx, servingTaskReq)
	if err != nil {
		logger.Errorf("[workspace-service] update serving task failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
			"update serving task failed: %v", err)
	}

	// 10. 更新数据库中的workspace记录
	if err := h.workspaceMgr.UpdateWorkspace(ctx, updatedEntity); err != nil {
		logger.Errorf("[workspace-service] update workspace failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	logger.Infof("[workspace-service] workspace updated successfully with ID: %s", workspaceID.String())
	return &commonpb.SuccessResponse{}, nil
}

// ExtendWorkspaceLease 续期开发环境（延长TTL）
/*
 1. 校验并解析请求对象，同时进行权限验证（管理员不能操作）
 2. 获取workspace信息
 3. 验证workspace状态（除了DELETING状态都可以续期）
 4. 校验TTL参数（必须>0且<=336小时）
 5. 更新TTLHours字段为新的值
*/
func (h *WorkspaceHandler) ExtendWorkspaceLease(
	ctx context.Context,
	req *pb.ExtendWorkspaceRequest,
) (*commonpb.SuccessResponse, error) {
	// 1-5. 准备工作空间操作（权限验证、获取workspace、验证所有权）
	// 注意：续期操作不允许管理员执行，仅限本人/本项目及工程
	queryReq := &pb.QueryWorkspaceRequest{
		Header:      req.GetHeader(),
		WorkspaceId: req.GetWorkspaceId(),
	}
	ctx, logger, workspaceID, workspaceEntity, err := h.prepareWorkspaceOperation(ctx,
		queryReq, workspaceutil.OperationExtendWorkspace, false)
	if err != nil {
		return nil, err
	}

	// 6. 检查workspace状态，仅RUNNING状态都可以续期
	if err := validateExtendWorkspaceStatus(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 7. 更新TTLHours字段为新的值
	workspaceEntity.TTLHours = req.GetTtlHours()
	if err := h.workspaceMgr.UpdateWorkspace(ctx, workspaceEntity); err != nil {
		logger.Errorf("[workspace-service] update workspace TTL failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	logger.Infof("[workspace-service] workspace extended successfully with ID: %s, new TTL: %d hours",
		workspaceID.String(), workspaceEntity.TTLHours)
	return &commonpb.SuccessResponse{}, nil
}

// BatchStopWorkspace 批量停止开发环境
/*
 1. 校验并解析请求对象，同时进行权限验证（仅管理员能操作）
 2. 批量获取workspace信息
 3. 验证每个workspace的状态（只有PENDING/RUNNING/STOPPING可以停止）
 4. 收集有效的serving-task-id，调用ServingManager的BatchStopServingTask接口
 5. 根据BatchStopServingTask返回的成功ID，批量更新workspace状态
 6. 返回最终的批量操作结果
*/
func (h *WorkspaceHandler) BatchStopWorkspace(
	ctx context.Context,
	req *pb.BatchWorkspaceRequest,
) (*pb.BatchWorkspaceResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证（仅管理员能操作）
	if !req.GetHeader().GetContext().GetInManagementMode() {
		return nil, errors.NewRPCError(codes.PermissionDenied,
			"[workspace-service] batch stop workspace is only allowed for administrators")
	}

	checkResult, err := checkHeaderAndManagementPermissions(ctx, h.db, req.Header)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof(
		"[workspace-service] admin user: %d begin to BatchStopWorkspace: count=%d",
		req.GetHeader().GetUser().GetId(),
		len(req.GetWorkspaceIds()),
	)

	// 2. 解析workspace ID列表
	workspaceIDs := make([]types.UUID, len(req.GetWorkspaceIds()))
	for i, idStr := range req.GetWorkspaceIds() {
		workspaceIDs[i] = types.MustParseUUID(idStr)
	}

	// 3. 批量获取workspace信息
	workspaces, err := h.workspaceMgr.BatchGetLite(ctx, workspaceIDs)
	if err != nil {
		logger.Errorf("[workspace-service] batch get workspaces failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	// 构建workspace映射（workspaceID -> workspaceEntity）
	workspaceMap := make(map[types.UUID]*entity.WorkspaceJobsEntity, len(workspaces))
	for _, ws := range workspaces {
		workspaceMap[ws.WorkspaceID] = ws
	}

	// 4. 验证并收集有效的serving-task-id
	validationResult := validateAndCollectServingTasks(ctx, workspaceIDs, workspaceMap)
	failedIDs := validationResult.failedIDs
	servingTaskIDs := validationResult.servingTaskIDs
	servingTaskToWorkspace := validationResult.servingTaskToWorkspace

	// 如果没有有效的serving task，直接返回
	if len(servingTaskIDs) == 0 {
		logger.Warn("[workspace-service] no valid workspaces to stop")
		return &pb.BatchWorkspaceResponse{
			Success:            false,
			FailedWorkspaceIds: failedIDs,
		}, nil
	}

	// 5. 调用ServingManager的BatchStopServingTask接口
	batchStopReq := &pbserving.BatchStopServingTaskRequest{
		Header: req.GetHeader(),
		Ids:    servingTaskIDs,
	}
	batchStopResp, err := h.servingClient.BatchStopServingTask(ctx, batchStopReq)
	if err != nil {
		logger.Errorf("[workspace-service] batch stop serving tasks failed: %v", err)
		failedIDs = handleBatchStopServingError(servingTaskIDs, servingTaskToWorkspace, failedIDs)
		return &pb.BatchWorkspaceResponse{
			Success:            false,
			FailedWorkspaceIds: failedIDs,
		}, nil
	}

	// 6. 根据BatchStopServingTask返回的结果，准备需要更新的workspace列表
	workspacesToUpdate, newFailedIDs := prepareWorkspacesForUpdate(
		batchStopResp, servingTaskToWorkspace, workspaceMap)
	failedIDs = append(failedIDs, newFailedIDs...)

	// 7. 批量更新workspace状态
	var batchUpdateFailedIDs []string
	if len(workspacesToUpdate) > 0 {
		batchUpdateFailedIDs, err = h.workspaceMgr.BatchUpdateWorkspaces(ctx,
			workspacesToUpdate, int32(types.Unavailable))
		if err != nil {
			logger.Errorf("[workspace-service] batch update workspaces failed: %v", err)
			// 如果批量更新失败，将所有待更新的workspace标记为失败
			for _, ws := range workspacesToUpdate {
				failedIDs = append(failedIDs, ws.WorkspaceID.String())
			}
		} else if len(batchUpdateFailedIDs) > 0 {
			// 部分更新失败
			logger.Warnf("[workspace-service] batch update workspaces partially failed: %v", batchUpdateFailedIDs)
			failedIDs = append(failedIDs, batchUpdateFailedIDs...)
		}
	}

	// 8. 构造最终响应
	successCount := len(workspacesToUpdate) - len(batchUpdateFailedIDs)
	response := &pb.BatchWorkspaceResponse{
		Success:            true,
		FailedWorkspaceIds: failedIDs,
	}

	logger.Infof(
		"[workspace-service] batch stop workspace completed: success=%d, failure=%d",
		successCount,
		len(failedIDs),
	)

	return response, nil
}

// ListWorkspaces 获取开发环境列表
func (h *WorkspaceHandler) ListWorkspaces(
	ctx context.Context,
	req *pb.ListWorkspacesRequest,
) (*pb.ListWorkspacesResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	checkResult, err := checkHeaderAndListPermissions(
		ctx,
		h.db,
		req.Header,
	)
	if err != nil {
		zap.S().Errorf("[workspace-service] list workspaces failed: %v", err)
		return &pb.ListWorkspacesResponse{
			Paging: &commonpb.PagingInfo{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Total:    0,
			},
			List: nil,
		}, nil
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	projectIDList := checkResult.ProjectIDList
	// 记录 header 中的 in_management_mode 值
	logger.Infof("[workspace-service] ListWorkspaces request - inManagementMode: %v, userID: %d, traceID: %s",
		req.GetHeader().GetContext().GetInManagementMode(),
		req.GetHeader().GetUser().GetId(),
		req.Header.GetTrace().Id)

	// 2. 构建查询参数
	params := BuildListWorkspacesParams(req, checkResult.UserID, projectIDList)
	logger.Infof("[workspace-service] list workspaces query params: isAdmin=%v, userID=%d, projectCount=%d",
		params.BaseQueryParams.IsAdmin, params.BaseQueryParams.UserID, len(params.BaseQueryParams.ProjectList))

	// 3. 查询开发环境列表
	workspaces, total, err := h.workspaceMgr.ListWorkspaces(ctx, &params)
	if err != nil {
		workspaces = []*entity.WorkspaceJobsEntity{}
		total = 0
	}
	// 如果没有数据，直接返回
	if len(workspaces) == 0 {
		logger.Infof("list workspaces return empty: %s", req.Header.GetTrace().Id)
		return &pb.ListWorkspacesResponse{
			Paging: &commonpb.PagingInfo{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Total:    0,
			},
			List: []*pb.WorkspaceListItem{},
		}, nil
	}

	// 4. 转换为PB格式
	list := make([]*pb.WorkspaceListItem, 0, len(workspaces))
	orgUnitList := make([]*project.OrgUnit, 0)
	userIDList := make([]int64, 0)
	for _, workspace := range workspaces {
		listEach, userID, orgUnits := ConvertToPBWorkspaceList(workspace)
		if listEach == nil {
			continue
		}
		list = append(list, listEach)
		orgUnitList = append(orgUnitList, orgUnits...)
		userIDList = append(userIDList, userID)
	}

	// 5. 获取各种name 填充list
	list, err = FillAllNames(ctx, h.db, list, userIDList, orgUnitList)
	if err != nil {
		return nil, err
	}

	logger.Infof("list workspaces success: %s", req.Header.GetTrace().Id)
	return &pb.ListWorkspacesResponse{
		Paging: &commonpb.PagingInfo{
			Page:     req.Paging.GetPage(),
			PageSize: req.Paging.GetPageSize(),
			Total:    total,
		},
		List: list,
	}, nil
}

// GetWorkspace 获取开发环境详情
/*
 1. 校验并解析请求对象，同时进行权限验证（管理员可以操作）
 2. 获取workspace详细信息
 3. 进行鉴权检查
 4. 转换为PB格式并填充名称字段
 5. 返回详情响应
*/
func (h *WorkspaceHandler) GetWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*pb.GetWorkspaceDetailResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	checkResult, err := checkHeaderAndManagementPermissions(ctx, h.db, req.Header)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof(
		"[workspace-service] user: %d begin to GetWorkspace: %s",
		req.GetHeader().GetUser().GetId(),
		req.GetHeader().GetTrace().GetId(),
	)

	// 2. 解析workspace ID
	workspaceID := types.MustParseUUID(req.WorkspaceId)

	// 3. 获取workspace详细信息
	workspaceEntity, err := h.workspaceMgr.GetWorkspaceDetail(ctx, workspaceID)
	if err != nil {
		logger.Errorf("[workspace-service] get workspace detail failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	// 4. 进行鉴权检查
	checkAuthParams := &api.CheckAuthParams{
		UserID:    workspaceEntity.UserID,
		ProjectID: workspaceEntity.ProjectID,
		Header:    req.Header,
	}
	if !traininternalapi.CheckAllowOperate(checkAuthParams) {
		logger.Errorf("[workspace-service] params %+v is not allowed to get workspace detail", checkAuthParams)
		return nil, errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	// 5. 转换为PB格式并填充名称字段
	workspaceDetail, userID, orgUnits := ConvertToPBWorkspaceDetail(workspaceEntity)
	if workspaceDetail == nil {
		logger.Errorf("[workspace-service] convert workspace to PB failed")
		return nil, errors.NewRPCError(codes.WorkspaceDBInternalError, "convert workspace detail failed")
	}

	// 6. 填充用户名、项目名、组织名等
	userIDList := []int64{userID}
	list := []*pb.WorkspaceListItem{{}} // 临时构造用于FillAllNames
	if userID > 0 {
		list[0].UserId = userID
	}
	if workspaceEntity.ProjectID.String() != "" {
		list[0].ProjectId = workspaceEntity.ProjectID.String()
	}
	if workspaceEntity.OrganizationID.String() != "" {
		list[0].OrganizationId = workspaceEntity.OrganizationID.String()
	}
	if workspaceEntity.RuntimeConfig.QueueID.String() != "" {
		list[0].QueueId = workspaceEntity.RuntimeConfig.QueueID.String()
	}

	filledList, err := FillAllNames(ctx, h.db, list, userIDList, orgUnits)
	if err != nil {
		logger.Warnf("[workspace-service] fill names failed: %v", err)
		// 填充名称失败不影响主流程，继续返回
	} else if len(filledList) > 0 {
		workspaceDetail.UserName = filledList[0].UserName
		workspaceDetail.ProjectName = filledList[0].ProjectName
		workspaceDetail.OrganizationName = filledList[0].OrganizationName
		workspaceDetail.QueueName = filledList[0].QueueName
	}

	logger.Infof("[workspace-service] get workspace detail success: %s", workspaceID.String())
	return &pb.GetWorkspaceDetailResponse{
		WorkspaceId:     workspaceID.String(),
		WorkspaceDetail: workspaceDetail,
		ServingTaskId:   workspaceEntity.ServingTaskID.String(),
	}, nil
}

// GetWorkspaceStats 获取开发环境统计信息
/*
 1. 校验并解析请求对象，同时进行权限验证
 2. 检查是否为管理员，如果是则返回权限错误
 3. 构建查询参数
 4. 调用manager层获取统计数据
 5. 返回统计结果
*/
func (h *WorkspaceHandler) GetWorkspaceStats(
	ctx context.Context,
	req *pb.GetWorkspaceStatsRequest,
) (*pb.GetWorkspaceStatsResponse, error) {
	// 1. 校验请求头部
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Infof("[workspace-service] user: %d begin to GetWorkspaceStats: %s", userID, traceID)

	// 2. 检查权限：管理员无权限调用此接口
	if req.Header.GetContext() != nil && req.Header.GetContext().GetInManagementMode() {
		logger.Warnf("[workspace-service] admin user %d is not allowed to get workspace stats", userID)
		return nil, errors.NewRPCErrorf(codes.PermissionDenied, "管理员无权限调用此接口，请使用普通用户身份")
	}

	// 3. 构建查询参数
	queryParams := &api.WorkspaceServiceQueryParams{
		BaseQueryParams: api.BaseQueryParams{
			UserID:         userID,
			OrganizationID: types.MustParseUUIDContainEmptyStr(req.Header.GetContext().GetOrganizationId()),
			ProjectList:    []types.UUID{},
			IsAdmin:        false, // 普通用户
		},
	}

	// 如果header中有project_id，添加到project列表中
	if req.Header.GetContext().GetProjectId() != "" {
		queryParams.BaseQueryParams.ProjectList = append(queryParams.BaseQueryParams.ProjectList,
			types.MustParseUUID(req.Header.GetContext().GetProjectId()))
	}

	// 4. 调用manager层获取统计数据
	stats, err := h.workspaceMgr.GetStats(ctx, queryParams)
	if err != nil {
		logger.Errorf("[workspace-service] get workspace stats failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	// 5. 返回统计结果（如果stats为nil则使用0值，方便前端处理）
	if stats == nil {
		stats = &api.WorkspaceStats{}
	}

	logger.Infof("[workspace-service] workspace stats retrieved successfully: "+
		"total=%d, running=%d, pending=%d, init=%d, stopped=%d, other=%d",
		stats.Total, stats.Running, stats.Pending, stats.Init, stats.Stopped, stats.Other)

	// 使用指针类型，确保 0 值也会被序列化到响应中
	return &pb.GetWorkspaceStatsResponse{
		Total:   &stats.Total,
		Running: &stats.Running,
		Pending: &stats.Pending,
		Init:    &stats.Init,
		Stopped: &stats.Stopped,
		Other:   &stats.Other,
	}, nil
}

// LoginWorkspace Web登录开发环境
/*
 1. 校验并解析请求对象，同时进行权限验证（管理员不能操作）
 2. 获取workspace信息
 3. 调用ServingClient的detail接口获取base_url
 4. 使用base_url + /lab?token= + workspace_id访问，获取cookie
 5. 构造返回：redirect_url和cookie
*/
func (h *WorkspaceHandler) LoginWorkspace(
	ctx context.Context,
	req *pb.QueryWorkspaceRequest,
) (*pb.LoginWorkspaceResponse, error) {
	// 1-5. 准备工作空间操作（权限验证、获取workspace、验证所有权）
	// 注意：Web登录操作不允许管理员执行，仅限本人/本项目及工程
	ctx, logger, workspaceID, workspaceEntity, err := h.prepareWorkspaceOperation(ctx,
		req, workspaceutil.OperationWebLoginWorkspace, false)
	if err != nil {
		return nil, err
	}

	// 6. 验证workspace是否有关联的serving task
	if err := validateServingTaskExists(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 7. 检查workspace状态，只有RUNNING状态才能登录
	if err := validateWebLoginWorkspaceStatus(workspaceEntity); err != nil {
		logger.Error(err)
		return nil, err
	}

	// 8. 调用ServingClient的detail接口获取base_url
	detailReq := &pbserving.InferenceResourceOpRequest{
		Header: req.GetHeader(),
		Id:     workspaceEntity.ServingTaskID.String(),
	}
	detailResp, err := h.servingClient.GetServingTask(ctx, detailReq)
	if err != nil {
		logger.Errorf("[workspace-service] get serving task detail failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
			"get serving task detail failed: %v", err)
	}

	// 9.解析各种url
	// 9.1 用户使用的url：从endpoint_url": "https://dev.bjuci.com.cn/apps/jupyter/019dd1e5-734d-7bc7-a47b-94a5b154ec4a/"
	// 解析出 host
	externalURL := detailResp.GetRuntimeInstance().GetEndpointUrl()
	parsedExternalURL, err := url.Parse(externalURL)
	if err != nil {
		return nil, errors.NewRPCError(codes.WorkspaceInvalidParams, "invalid external URL format")
	}
	host := parsedExternalURL.Scheme + "://" + parsedExternalURL.Host

	// 9.2 获取base_url（从InternalEndpoints中提取service字段）
	internalEndpoints := detailResp.GetRuntimeInstance().GetInternalEndpoints()
	if internalEndpoints == nil {
		return nil, errors.NewRPCError(codes.WorkspaceInvalidParams, "internal endpoints is empty")
	}
	// 从 structpb.Struct 中提取 service 字段
	serviceField := internalEndpoints.GetFields()["service"]
	if serviceField == nil || serviceField.GetStringValue() == "" {
		return nil, errors.NewRPCError(codes.WorkspaceInvalidParams, "service endpoint is empty")
	}
	baseURL := serviceField.GetStringValue()

	// 10. 构造登录URL并获取cookie
	loginURL := baseURL + workspaceutil.JupyterLabLoginURI + workspaceID.String()
	cookie, err := h.getCookieFromLoginURL(ctx, loginURL, host)
	if err != nil {
		logger.Errorf("[workspace-service] get cookie from login URL failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.WorkspaceExternalServiceError,
			"get cookie from login URL failed: %v", err)
	}

	// 11. 构造返回
	redirectURL := externalURL + workspaceutil.JupyterLabSuffix + workspaceutil.ShareDevMountPath
	logger.Infof("[workspace-service] web login workspace success: %s", workspaceID.String())
	return &pb.LoginWorkspaceResponse{
		RedirectUrl: redirectURL,
		Cookie:      cookie,
	}, nil
}

// dealManagerError 处理manager返回的错误
func (h *WorkspaceHandler) dealManagerError(err error) error {
	var errorCode codes.ErrorCode
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		errorCode = codes.WorkspaceNotFound
	case stderrors.Is(err, api.ErrAlreadyExists):
		errorCode = codes.WorkspaceAlreadyExists
	default:
		errorCode = codes.WorkspaceDBInternalError
	}

	return errors.NewRPCErrorf(errorCode, "failed to get workspace: %v", err)
}
