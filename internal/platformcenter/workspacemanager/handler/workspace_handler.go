// Package handler implements the business logic for workspace management
package handler

import (
	"context"
	stderrors "errors"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/workspaceutil"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbauth "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pbstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/cloudstoragemanager"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbimage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbruntime "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
	pbserving "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/workspacemanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"gorm.io/gorm"
)

// WorkspaceHandler 处理开发环境相关的业务逻辑
type WorkspaceHandler struct {
	workspaceMgr manager.WorkspaceManagerInterface
	db           *gorm.DB
	factory      *runtime.FactoryWithAdapter

	// 添加需要调用的其他服务的gRPC客户端
	qmClient      pbqm.QuotaManagerServiceClient
	quotaClient   pbquota.QuotaManagerServiceClient
	datasetClient pbdataset.DatasetManagerServiceClient
	imageClient   pbimage.ImageServiceClient
	modelClient   pbmodel.ModelServiceClient
	runtimeClient pbruntime.RuntimeServiceClient
	authClient    pbauth.AuthServiceClient
	storageClient pbstorage.CloudStorageServiceClient
	servingClient pbserving.OnlineInferenceServiceClient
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
		datasetClient: grpcClients.DatasetClient,
		imageClient:   grpcClients.ImageClient,
		modelClient:   grpcClients.ModelClient,
		runtimeClient: grpcClients.RuntimeClient,
		quotaClient:   grpcClients.QuotaClient,
		authClient:    grpcClients.AuthClient,
		storageClient: grpcClients.StorageClient,
		qmClient:      grpcClients.QmClient,
		servingClient: grpcClients.ServingClient,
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
		return nil, errors.NewRPCError(codes.WorkspaceExternalServiceError, "create serving task failed")
	}

	// 4.3 保存servingTaskID 每次创建新的app时，都保存最新的servingTaskID
	workspaceEntity.ServingTaskID = types.MustParseUUID(servingTaskResp.GetId())

	// 5. 保存到数据库
	if err := h.workspaceMgr.AddWorkspace(ctx, workspaceEntity); err != nil {
		logger.Errorf("[workspace-service] add workspace failed: %v", err)

		return nil, h.dealManagerError(err)
	}

	logger.Infof("[workspace-service] workspace created successfully with ID: %s", workspaceID.String())

	// 5. 返回成功响应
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

	// 6. 检查workspace状态，只有未部署状态才能启动
	if workspaceEntity.DeployStatus != int32(types.Init) {
		err := errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to start")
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
		return nil, errors.NewRPCError(codes.WorkspaceExternalServiceError, "start serving task failed")
	}

	// 8. 更新workspace状态
	workspaceEntity = updateWorkspaceStatusByResponse(workspaceEntity, resp)
	workspaceEntity = updateWorkspaceStatus(workspaceEntity, int32(types.Pending), int32(types.Unavailable))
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

	// 6. 检查workspace状态，INIT状态不可以停止，其他状态都可以
	if workspaceEntity.DeployStatus == int32(types.Init) {
		err := errors.NewRPCErrorf(
			codes.WorkspaceOperateStatusConflict,
			"[workspace-service] workspace is in a state that is not allowed to stop")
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
		return nil, errors.NewRPCError(codes.WorkspaceExternalServiceError, "stop serving task failed")
	}

	// 8. 更新workspace状态
	workspaceEntity = clearWorkspaceExtraConfig(workspaceEntity)
	workspaceEntity = updateWorkspaceStatus(workspaceEntity, int32(types.Stopping), int32(types.Unavailable))
	if err := h.workspaceMgr.UpdateWorkspace(ctx, workspaceEntity); err != nil {
		logger.Errorf("[workspace-service] update workspace failed: %v", err)
		return nil, h.dealManagerError(err)
	}

	logger.Infof("[workspace-service] workspace stopped successfully with ID: %s", workspaceID.String())
	return &commonpb.SuccessResponse{}, nil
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
