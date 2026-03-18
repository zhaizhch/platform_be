// Package handler implements the gRPC service for managing training tasks.
package handler

import (
	"context"
	"encoding/base64"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	trainapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager/errorutil"
	project "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbauth "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pbstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/cloudstoragemanager"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbimage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbruntime "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// TrainHandler 处理训练任务相关的业务逻辑
type TrainHandler struct {
	taskMgr        manager.TrainTaskManagerInterface
	metricsHandler *MetricsHandler
	db             *gorm.DB
	factory        *runtime.FactoryWithAdapter

	// 添加需要调用的其他服务的gRPC客户端
	qmClient      pbqm.QuotaManagerServiceClient
	quotaClient   pbquota.QuotaManagerServiceClient
	datasetClient pbdataset.DatasetManagerServiceClient
	imageClient   pbimage.ImageServiceClient
	modelClient   pbmodel.ModelServiceClient
	runtimeClient pbruntime.RuntimeServiceClient
	jmClient      pbjm.JobManagerServiceClient
	authClient    pbauth.AuthServiceClient
	storageClient pbstorage.CloudStorageServiceClient
}

// NewTrainHandler 创建一个新的训练任务处理器实例
func NewTrainHandler(
	taskMgr manager.TrainTaskManagerInterface,
	metricsHandler *MetricsHandler,
	db *gorm.DB,
	qmEndpoint string,
	commonConn *grpc.ClientConn,
	factory *runtime.FactoryWithAdapter,
) (*TrainHandler, error) {
	handler := &TrainHandler{
		taskMgr:        taskMgr,
		metricsHandler: metricsHandler,
		db:             db,
		factory:        factory,
	}
	if err := handler.InitGRPCClients(qmEndpoint, commonConn); err != nil {
		zap.S().Errorf("Failed to initialize gRPC clients: %v", err)
		return nil, err
	}

	return handler, nil
}

// GetJobManagerClient 获取JobManager客户端
func (h *TrainHandler) GetJobManagerClient() pbjm.JobManagerServiceClient {
	return h.jmClient
}

// GetTaskDetail 获取训练任务详情
func (h *TrainHandler) GetTaskDetail(
	ctx context.Context,
	req *pb.QueryTaskRequest,
	jobType trainapi.JobType,
) (*pb.GetTaskDetailResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		jobType,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof(
		"[train-service] user: %d begin to GetTaskDetail : %s ",
		req.GetHeader().GetUser().GetId(),
		req.TrainId,
	)
	// 3，获取指定对象，并检查主属性
	_id := types.MustParseUUID(req.GetTrainId())
	_task, err := h.taskMgr.GetTrainDetail(ctx, _id)
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 3.1 进行鉴权
	checkAuthParams := &api.CheckAuthParams{
		UserID:    _task.UserID,
		ProjectID: _task.ProjectID,
		Header:    req.Header,
	}
	if !internalapi.CheckAllowOperate(checkAuthParams) {
		logger.Errorf("[train-service] params %+v is not allowed to get detail", checkAuthParams)
		return nil, errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}
	// 3.2 获取metrics详情
	metrics, err := h.taskMgr.GetTrainMetrics(ctx, _task.TrainID, 10)
	if err != nil {
		logger.Warnf("get train metrics failed: %v", err)
	}
	var metricsResponse *pb.GetTrainMetricsResponse
	if metrics != nil {
		metricsResponse, err = h.metricsHandler.MetricsDataHandler(metrics,
			types.StatusToString(types.State(_task.TrainStatus)))
		if err != nil {
			logger.Warnf("metrics data handle failed: %v", err)
		}
	}
	logger.Debugf("[train-service] get train origin data : %v", _task)
	// 4，转换DTO并返回
	detail, err := manager.ConvertToPBByTrainDetail(ctx, _task, h.db)
	if err != nil {
		return nil, err
	}
	logger.Infof("[train-service] get train detail success: %v", detail.TrainId)
	return &pb.GetTaskDetailResponse{
		TrainId:     detail.TrainId,
		TrainDetail: detail,
		Metrics:     metricsResponse,
	}, nil
}

// ListTasks 获取任务列表
func (h *TrainHandler) ListTasks(
	ctx context.Context,
	req *pb.ListTasksRequest,
	jobType trainapi.JobType,
) (*pb.ListTasksResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndListPermissions(
		ctx,
		h.db,
		req.Header,
		jobType,
	)
	if err != nil {
		return &pb.ListTasksResponse{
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
	logger.Infof(
		"[train-service] %d begin to ListTasks : %s ",
		req.GetHeader().GetUser().GetId(),
		req.Header.GetTrace().Id,
	)

	// 2. 参数校验
	if err := checkListParams(req, string(jobType)); err != nil {
		logger.Errorf("check list params failed: %v", err)
		return nil, errors.NewRPCError(codes.InvalidParams, err.Error())
	}

	// 3，构建查询参数
	params := manager.BuildListTasksParams(req, checkResult.UserID, jobType, projectIDList)

	logger.Debugf("[train-service] list tasks query params: %v", params)
	// 4，查询任务列表
	tasks, total, err := h.taskMgr.ListTasks(ctx, &params)
	if err != nil {
		tasks = []*entity.TrainDetailEntity{}
		total = 0
	}

	logger.Debugf("[train-service] list tasks origin data: %v", tasks)
	if len(tasks) == 0 {
		logger.Infof("list tasks return empty: %s", req.Header.GetTrace().Id)
		return &pb.ListTasksResponse{
			Paging: &commonpb.PagingInfo{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Total:    0,
			},
			List: []*pb.TrainListResponse{},
		}, nil
	}

	// 5，转换为PB格式并返回
	list := make([]*pb.TrainListResponse, 0, len(tasks))
	orgUnitList := make([]*project.OrgUnit, 0)
	userIDList := make([]int64, 0)
	for _, task := range tasks {
		listEach, userID, orgUnits := manager.ConvertToPBTrainList(task)
		if listEach == nil {
			continue
		}
		list = append(list, listEach)
		orgUnitList = append(orgUnitList, orgUnits...)
		userIDList = append(userIDList, userID)
	}

	// 6 获取各种name 填充list
	list, err = manager.FillAllNames(ctx, h.db, list, userIDList, orgUnitList)
	if err != nil {
		return nil, err
	}

	logger.Infof("list tasks success: %s", req.Header.GetTrace().Id)
	return &pb.ListTasksResponse{
		Paging: &commonpb.PagingInfo{
			Page:     req.Paging.GetPage(),
			PageSize: req.Paging.GetPageSize(),
			Total:    total,
		},
		List: list,
	}, nil
}

// BatchDeleteTask 批量删除任务
func (h *TrainHandler) BatchDeleteTask(
	ctx context.Context,
	req *pb.BatchCancelDeleteRequest,
	jobType trainapi.JobType,
) (*pb.BatchCancelDeleteResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	// 1.1 必须要管理员模式才能进行操作
	if !req.GetHeader().GetContext().GetInManagementMode() {
		return nil, errors.NewRPCError(codes.TrainNotInManagementMode, "you are not allowed to batch cancel tasks")
	}
	// 1.2 需要先获取允许列表 然后进行过滤 前端已经做了类似的事但是API仍然要严格过滤
	checkResult, err := manager.CheckHeaderAndListPermissions(
		ctx,
		h.db,
		req.Header,
		jobType,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	projectIDList := checkResult.ProjectIDList

	logger.Infof("[train-service] %d request to BatchDeleteTask %s: %v", checkResult.UserID, jobType, req.GetTrainIds())
	// 解析训练任务ID列表
	trainIDs := make([]types.UUID, 0, len(req.GetTrainIds()))
	for _, id := range req.GetTrainIds() {
		trainIDs = append(trainIDs, types.MustParseUUID(id))
	}

	// 3，筛选可删除的任务
	allowJobIDs, failedJobIDs, failedReasons, err := h.taskMgr.FilterTasksForDelete(
		ctx,
		trainIDs,
		projectIDList,
	)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnDeletable, "failed to filter tasks for delete: %v", err)
	}

	// 如果所有任务都失败了，直接返回错误
	if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) == 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnDeletable, "task failed to cancel: %s", failedReasons[0])
	} else if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) > 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnDeletable, "all tasks failed to delete")
	}

	// 4. 调用jobManager 进行取消JOB
	resp, err := internalapi.DeleteJobs(ctx, req.GetHeader(), allowJobIDs, h.jmClient)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to delete job: %v", err)
	}
	if resp.GetError() != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnDeleted, "failed to delete job: %v", err)
	}
	logger.Infof("[train-service] tasks %s with IDs %v batcjDeleted successfully", jobType, trainIDs)

	// 5. 调用 manager 删除任务，传递任务实体
	// 批量删除任务（通过更新状态实现软删除）
	go func() {
		ctx := context.Background()
		configMQ := config.GetConfig().RabbitMQ
		// 持续重试直到成功
		for {
			_, err := h.taskMgr.BatchDelete(ctx, allowJobIDs)
			if err != nil {
				logger.Warnf("Failed to delete job, will retry: %v", err)
				time.Sleep(time.Duration(configMQ.RetryTimes) * time.Second) // 短暂延迟避免忙等待
				continue
			}
			break
		}
	}()

	// 将删除失败的任务ID添加到失败列表
	logger.Infof("[train-service] tasks %s with IDs %v batchDeleted successfully", jobType, trainIDs)
	return &pb.BatchCancelDeleteResponse{
		Success:      len(failedJobIDs) == 0,
		FailedJobIds: failedJobIDs,
	}, nil
}

// BatchCancelTask 批量取消任务
func (h *TrainHandler) BatchCancelTask(
	ctx context.Context,
	req *pb.BatchCancelDeleteRequest,
	jobType trainapi.JobType,
) (*pb.BatchCancelDeleteResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	// 1.1 必须要管理员模式才能进行操作
	if !req.GetHeader().GetContext().GetInManagementMode() {
		return nil, errors.NewRPCError(codes.TrainNotInManagementMode, "you are not allowed to batch cancel tasks")
	}
	// 1.2 需要先获取允许列表 然后进行过滤 前端已经做了类似的事但是API仍然要严格过滤
	checkResult, err := manager.CheckHeaderAndListPermissions(
		ctx,
		h.db,
		req.Header,
		jobType,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	projectIDList := checkResult.ProjectIDList
	logger.Infof(
		"[train-service] %d begin to BatchCancelTask : %s ",
		req.GetHeader().GetUser().GetId(),
		req.Header.GetTrace().Id,
	)

	// 解析训练任务ID列表
	trainIDs := make([]types.UUID, 0, len(req.GetTrainIds()))
	for _, id := range req.GetTrainIds() {
		trainIDs = append(trainIDs, types.MustParseUUID(id))
	}

	// 3，筛选可取消的任务
	_, failedJobIDs, failedReasons, err := h.taskMgr.FilterTasksForCancel(
		ctx,
		trainIDs,
		projectIDList,
	)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnCancellable, "failed to filter tasks for cancel: %v", err)
	}

	// 如果所有任务都失败了，直接返回错误
	if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) == 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnCancellable, "task failed to cancel: %s", failedReasons[0])
	} else if (len(failedJobIDs) == len(trainIDs)) && (len(trainIDs) > 1) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnCancellable, "all tasks failed to cancel")
	}

	// 4. 调用jobManager 进行取消JOB
	resp, err := internalapi.StopJobs(ctx, req.GetHeader(), trainIDs, h.jmClient)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to cancel job: %v", err)
	}
	if resp.GetError() != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnCancellable, "failed to cancel job: %v", err)
	}
	logger.Infof("[train-service] tasks %s with IDs %v batcjCancelled successfully", jobType, trainIDs)

	return &pb.BatchCancelDeleteResponse{
		Success:      len(failedJobIDs) == 0,
		FailedJobIds: failedJobIDs,
	}, nil
}

// DeleteTask 删除单个任务
func (h *TrainHandler) DeleteTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
	jobType trainapi.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		jobType,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof("[train-service] %d begin to DeleteTask : %s ", req.GetHeader().GetUser().GetId(), req.GetTrainId())

	// 3. 获取训练任务实体
	trainEntity, err := h.taskMgr.GetTrainDetailLite(ctx, types.MustParseUUID(req.GetTrainId()))
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 3.0 鉴权
	checkAuthParams := &api.CheckAuthParams{
		UserID:    trainEntity.UserID,
		ProjectID: trainEntity.ProjectID,
		Header:    req.Header,
	}
	if !internalapi.CheckAllowOperate(checkAuthParams) {
		logger.Errorf("[train-service] params %+v is not allowed to delete task", checkAuthParams)
		return nil, errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	// 3.1 检查任务是否在可删除状态
	if !check.IsFinalState(trainEntity.TrainStatus) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnDeletable, "task is not in final state")
	}

	// 4. 调用 jm 取消任务，传递任务实体
	resp, err := internalapi.DeleteJobs(
		ctx,
		req.GetHeader(),
		[]types.UUID{types.MustParseUUID(req.GetTrainId())},
		h.jmClient,
	)
	if err != nil {
		return nil, err
	}
	if resp.GetError() != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnCancellable, "failed to use jmClient to delete job: %v", err)
	}

	// 5. 启动一个 goroutine 在后台持续尝试删除任务直到成功，不阻塞前端响应
	go func() {
		// 创建一个独立的上下文，避免使用请求上下文，因为请求上下文在函数返回后会被取消
		backgroundCtx := context.Background()
		configMQ := config.GetConfig().RabbitMQ
		// 持续重试直到成功
		for {
			err := h.taskMgr.DeleteTrainTask(backgroundCtx, trainEntity)
			if err != nil {
				logger.Warnf("Failed to delete train task, will retry: %v", err)
				time.Sleep(time.Duration(configMQ.RetryTimes) * time.Second) // 短暂延迟避免忙等待
				continue
			}
			break
		}
	}()

	// 立即返回成功响应，不在前端暴露任何错误
	logger.Infof("tasks %s with IDs %v deletion request accepted, processing in background", jobType, req.GetTrainId())
	return &commonpb.SuccessResponse{}, nil
}

// CancelTask 取消单个任务
func (h *TrainHandler) CancelTask(
	ctx context.Context,
	req *pb.QueryTaskRequest,
	jobType trainapi.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		jobType,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof("[train-service] %d begin to CancelTask : %s ", req.GetHeader().GetUser().GetId(), req.GetTrainId())

	// 3. 获取训练任务实体
	trainEntity, err := h.taskMgr.GetTrainDetailLite(ctx, types.MustParseUUID(req.GetTrainId()))
	if err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 3.0 鉴权
	checkAuthParams := &api.CheckAuthParams{
		UserID:    trainEntity.UserID,
		ProjectID: trainEntity.ProjectID,
		Header:    req.Header,
	}
	if !internalapi.CheckAllowOperate(checkAuthParams) {
		logger.Errorf("[train-service] params %+v is not allowed to cancel task", checkAuthParams)
		return nil, errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}
	// 3.1 检查任务是否在可取消状态
	if check.IsFinalState(trainEntity.TrainStatus) || trainEntity.TrainStatus == int32(types.Canceling) {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnCancellable, "task is in final state or canceling")
	}

	// 4. 调用 manager 取消任务，传递任务实体
	resp, err := internalapi.StopJobs(
		ctx,
		req.GetHeader(),
		[]types.UUID{types.MustParseUUID(req.GetTrainId())},
		h.jmClient,
	)
	if err != nil {
		return nil, err
	}
	if resp.GetError() != nil {
		return nil, errors.NewRPCErrorf(codes.TrainTaskUnCancellable, "failed to use jmClient to cancel job: %v", err)
	}

	return &commonpb.SuccessResponse{}, nil
}

// CreateFineTuneTask 创建微调任务
func (h *TrainHandler) CreateFineTuneTask(
	ctx context.Context,
	req *pb.CreateFinetunesTaskRequest,
	jobType trainapi.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndCreatePermissions(
		ctx,
		h.db,
		req.Header,
		types.MustParseUUID(req.GetRuntimeConfig().GetQueueId()),
		jobType, req.GetRuntimeConfig().GetPriority(),
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof(
		"[train-service] %d begin to CreateFineTuneTask : %s ",
		req.GetHeader().GetUser().GetId(),
		req.GetHeader().GetTrace().Id,
	)

	// 2 进行参数检查
	if err := CheckFineTuneParameters(req); err != nil {
		logger.Errorf("[train-service] check train param failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainParamError, "failed to create %s: %v", jobType, err)
	}
	// 3 调用外部接口 确认模型，数据集，quota可用性 调用runtime 调用获取secret
	trainID := types.NewUUID()
	trainEntity := manager.BuildEntityFromFineTuneRequest(req)
	trainEntity.TrainID = trainID
	if trainEntity, err = h.CheckFineTuneResource(ctx, req, trainEntity); err != nil {
		logger.Errorf("[train-service] check train resource failed: %v", err)
		return nil, err
	}
	// 3.1 生成secret
	resp, err := internalapi.GenerateSecret(ctx, trainID.String(), h.authClient)
	if err != nil {
		return nil, err
	}
	trainEntity.TrainResults.TaskKeyInfo.ID = resp.GetId()
	trainEntity.TrainResults.TaskKeyInfo.TaskAPIKey = resp.GetTaskApiKey()
	trainEntity.Token = resp.GetTaskApiKey()
	logger.Infof("[train-service] generate secret successfully: %v", trainEntity.TrainResults.TaskKeyInfo)

	// 3.2 获取vendor
	machineModel, err := internalapi.GetPhysicalMachineModel(
		ctx,
		req.GetRuntimeConfig().GetResourceGroups()[(string(kubeflowv1.PyTorchJobReplicaTypeWorker))].GetComputingResourceSpec().
			GetMachineModel(),
		h.quotaClient,
	)
	if err != nil {
		logger.Errorf("[train-service] get gpu vendor failed: %v", err)
		return nil, err
	}
	// 3.3 查询runtime
	runtimeResp, err := internalapi.GetRuntime(
		ctx,
		req.GetHeader(),
		req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)],
		machineModel.GetResourceDetail().GetVendor(), string(types.WorkloadTypeTrainingFT),
		h.runtimeClient,
	)
	if err != nil {
		return nil, err
	}
	// 通过runtimeResp构建entity.runResult.runtime
	trainEntity.TrainResults.RuntimeInfo = api.RuntimeImage{
		ID:        runtimeResp.GetId(),
		Name:      runtimeResp.GetName(),
		Image:     runtimeResp.GetDefinition().GetImage(),
		Launcher:  runtimeResp.GetDefinition().GetLauncher(),
		Envs:      runtimeResp.GetDefinition().Envs,
		CondaEnv:  runtimeResp.GetDefinition().GetCondaEnvname(),
		CondaHome: runtimeResp.GetDefinition().GetCondaHome(),
	}
	trainEntity.TrainResults.Location = crd.BuildOutputLocation(req.GetHeader(),
		strings.ToLower(string(types.WorkloadTypeTrainingFT)), trainID.String()) + crd.Sep + types.ParamOutputSuffix

	// 4 构建实体 落盘Pending状态
	// 4.1 组装yaml
	pytorchJob, secret, err := buildFineTuneJobCR(req, trainEntity, h.factory, machineModel)
	if err != nil {
		logger.Errorf("[train-service] build fine tune job cr failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	logger.Debugf("generate job crd : %+v", pytorchJob)
	trainEntity.TrainResults.Yaml, _ = util.ConvertToJSON(pytorchJob)

	// 4.2 进行落盘入库
	if err := h.taskMgr.AddTrainTask(ctx, trainEntity); err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.CreateFineTuneJob(ctx, req, trainEntity, h.jmClient, secret); err != nil {
		logger.Errorf("[train-service] submit job failed: %v", err)
		// 6 返回失败
		trainEntity.TrainStatus = int32(types.Failed)
		if err := h.taskMgr.UpdateTrainTask(ctx, trainEntity); err != nil {
			return nil, errorutil.HandleDBError(err, string(jobType))
		}
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	logger.Infof("[train-service] task %s with ID %v created successfully", jobType, trainID)

	return &commonpb.SuccessResponse{
		Id: trainID.String(),
	}, nil
}

// CreateTrainTask 创建训练任务
func (h *TrainHandler) CreateTrainTask(
	ctx context.Context,
	req *pb.CreateTrainingsTaskRequest,
	jobType trainapi.JobType,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndCreatePermissions(
		ctx,
		h.db,
		req.Header,
		types.MustParseUUID(req.GetRuntimeConfig().GetQueueId()),
		jobType, req.GetRuntimeConfig().GetPriority(),
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof(
		"[train-service] %d begin to CreateTrainTask : %s ",
		req.GetHeader().GetUser().GetId(),
		req.GetHeader().GetTrace().Id,
	)

	// 2 进行参数检查
	if err := CheckTrainParameters(req); err != nil {
		logger.Errorf("[train-service] check train param failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainParamError, " [train-service] failed to create train: %v", err)
	}
	// 3 调用外部接口 确认模型，数据集 镜像，quota可用性 调用获取secret
	trainID := types.NewUUID()
	trainEntity := manager.BuildEntityFromTrainRequest(req)
	trainEntity.TrainID = trainID
	trainEntity, err = h.CheckTrainResource(ctx, req, trainEntity)
	if err != nil {
		logger.Errorf("[train-service] check train resource failed: %v", err)
		return nil, err
	}
	trainEntity.TrainResults.Location = crd.BuildOutputLocation(req.GetHeader(),
		strings.ToLower(string(types.WorkloadTypeTraining)), trainID.String()) + crd.Sep + types.ParamOutputSuffix

	// 3.1.1 生成secret
	resp, err := internalapi.GenerateSecret(ctx, trainID.String(), h.authClient)
	if err != nil {
		return nil, err
	}
	trainEntity.TrainResults.TaskKeyInfo.ID = resp.GetId()
	trainEntity.TrainResults.TaskKeyInfo.TaskAPIKey = resp.GetTaskApiKey()
	logger.Infof("[train-service] generate secret successfully: %v", trainEntity.TrainResults.TaskKeyInfo)
	// 3.1.2 生成存储token
	if req.GetTrainCode().GetCodeSource() == types.CodeSourceList[1] {
		resp, err := h.storageClient.GetToken(ctx,
			&pbstorage.GetTokenRequest{
				Header: req.GetHeader(),
			})
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "failed to get personal storage: %v", err)
		}
		trainEntity.TrainResults.StorageTokenInfo.ID = base64.StdEncoding.EncodeToString([]byte(resp.GetAccessKeyId()))
		trainEntity.TrainResults.StorageTokenInfo.TaskAPIKey = base64.StdEncoding.EncodeToString(
			[]byte(resp.GetSecretAccessKey()))
		logger.Infof("[train-service] generate storage secret successfully: %v",
			trainEntity.TrainResults.StorageTokenInfo)
	}

	// 3.2 获取vendor
	machineModel, err := internalapi.GetPhysicalMachineModel(
		ctx,
		req.GetRuntimeConfig().GetResourceGroups()[(string(kubeflowv1.PyTorchJobReplicaTypeWorker))].GetComputingResourceSpec().
			GetMachineModel(),
		h.quotaClient,
	)
	if err != nil {
		logger.Errorf("[train-service] get gpu vendor failed: %v", err)
		return nil, err
	}
	// 4 构建实体 落盘init状态
	// 4.1 组装yaml
	job, secret, err := BuildTrainJobCR(req, trainEntity, h.factory, machineModel)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}
	logger.Debugf("generate job crd : %+v", job)
	trainEntity.TrainResults.Yaml, _ = util.ConvertToJSON(job)
	logger.Debugf("[train-service] task yaml %+v", trainEntity.TrainResults.Yaml)

	// 4.2 进行落盘入库
	if err := h.taskMgr.AddTrainTask(ctx, trainEntity); err != nil {
		return nil, errorutil.HandleDBError(err, string(jobType))
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.CreateTrainingJob(ctx, req, trainEntity, h.jmClient, secret); err != nil {
		logger.Errorf("[train-service] submit job failed: %v", err)
		// 6 返回失败
		trainEntity.TrainStatus = int32(types.Failed)
		if err := h.taskMgr.UpdateTrainTask(ctx, trainEntity); err != nil {
			return nil, errorutil.HandleDBError(err, string(jobType))
		}
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", jobType, err)
	}

	logger.Infof("[train-service] task %s with ID %v created successfully", jobType, trainID)

	return &commonpb.SuccessResponse{
		Id: trainID.String(),
	}, nil
}

// CheckFineTuneResource 检查微调涉及资源是否可用
// 包括模型、数据集、配额
func (h *TrainHandler) CheckFineTuneResource(
	ctx context.Context,
	req *pb.CreateFinetunesTaskRequest,
	trainEntity *entity.TrainDetailEntity,
) (*entity.TrainDetailEntity, error) {
	// 模型
	models := []*commonpb.ResourceIdentifier{req.GetModel()}
	modelResponse, err := internalapi.CheckModelStatus(ctx, req.GetHeader(), models, h.modelClient)
	if err != nil {
		zap.S().Errorf("check model status failed: %v", err)
		return nil, err
	}
	trainEntity.TrainResults.ModelRevisions = make([]api.ModelRevision, 1)
	trainEntity.TrainResults.ModelRevisions[0] = api.ModelRevision{
		ModelID:     modelResponse.GetRevisionInfos()[0].ModelId,
		SourceName:  modelResponse.GetRevisionInfos()[0].SourceName,
		State:       modelResponse.GetRevisionInfos()[0].State,
		StoragePath: modelResponse.GetRevisionInfos()[0].FileMountPath,
	}
	zap.S().Infof("[train-service] model status check pass: %s", trainEntity.TrainID)

	// 数据集
	datasetResponse, err := internalapi.CheckDatasetStatus(
		ctx,
		req.GetHeader(),
		req.GetTrainDatasets().GetDatasets(),
		h.datasetClient,
	)
	if err != nil {
		return nil, err
	}
	array := make([]api.DatasetVersion, len(req.GetTrainDatasets().GetDatasets()))
	for i, dataset := range datasetResponse.GetVersionsBasic() {
		array[i] = api.DatasetVersion{
			DatasetID:   dataset.GetDatasetId(),
			StoragePath: dataset.GetStoragePath(),
			VersionID:   dataset.GetId(),
		}
	}
	trainEntity.TrainResults.DatasetVersionInfo = array
	zap.S().Infof("[train-service] dataset status check pass: %s", trainEntity.TrainID)

	// quota
	resp, err := internalapi.PreCheckQuota(
		ctx,
		req.GetHeader(),
		req.GetRuntimeConfig().QueueId,
		req.GetRuntimeConfig().Priority,
		[]*commonpb.ComputingQuotaItem{
			req.GetRuntimeConfig().GetResourceGroups()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)],
		},
		h.qmClient,
	)
	if err != nil {
		zap.S().Errorf("pre check quota failed: %v", err)
		return nil, err
	}

	if !resp.GetPass() {
		zap.S().Errorf("pre check quota failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.QuotaNotEnough, "%s", "quota not enough")
	}
	zap.S().Infof("[train-service] quota check pass: %s", trainEntity.TrainID)

	return trainEntity, nil
}

// CheckTrainResource 检查训练涉及资源是否可用
// 包括模型、数据集、镜像、配额
func (h *TrainHandler) CheckTrainResource(
	ctx context.Context,
	req *pb.CreateTrainingsTaskRequest,
	trainEntity *entity.TrainDetailEntity,
) (*entity.TrainDetailEntity, error) {
	// 模型
	if req.GetModel() != nil && len(req.GetModel()) > 0 {
		modelResponse, err := internalapi.CheckModelStatus(ctx, req.GetHeader(), req.GetModel(), h.modelClient)
		if err != nil {
			zap.S().Errorf("check model status failed: %v", err)
			return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "failed to check model status: %v", err)
		}
		modelArray := make([]api.ModelRevision, len(req.GetModel()))
		for i, model := range modelResponse.GetRevisionInfos() {
			modelArray[i] = api.ModelRevision{
				ModelID:     model.GetModelId(),
				SourceName:  model.GetSourceName(),
				State:       model.GetState(),
				StoragePath: model.GetFileMountPath(),
			}
		}
		trainEntity.TrainResults.ModelRevisions = modelArray
	}
	// 数据集
	if req.GetTrainDatasets() != nil && len(req.GetTrainDatasets().GetDatasets()) > 0 {
		datasetResponse, err := internalapi.CheckDatasetStatus(
			ctx,
			req.GetHeader(),
			req.GetTrainDatasets().GetDatasets(),
			h.datasetClient,
		)
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "failed to check dataset status: %v", err)
		}
		array := make([]api.DatasetVersion, len(req.GetTrainDatasets().GetDatasets()))
		for i, dataset := range datasetResponse.GetVersionsBasic() {
			array[i] = api.DatasetVersion{
				DatasetID:   dataset.GetDatasetId(),
				StoragePath: dataset.GetStoragePath(),
				VersionID:   dataset.GetId(),
			}
		}
		trainEntity.TrainResults.DatasetVersionInfo = array
	}

	// 镜像
	imageResponse, err := internalapi.CheckImageStatus(ctx, req.GetHeader(), req.GetImage(), h.imageClient)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.BatchJobExternalServiceError, "failed to check image status: %v", err)
	}
	imageType := imageResponse.GetType()
	// 初始化Envs map以防止nil map panic
	if trainEntity.TrainResults.RuntimeInfo.Envs == nil {
		trainEntity.TrainResults.RuntimeInfo.Envs = make(map[string]string)
	}
	trainEntity.TrainResults.RuntimeInfo.Envs[types.ImageType] = imageType

	// 保留原有RuntimeInfo中的Envs字段，只更新必要的字段
	runtimeInfo := trainEntity.TrainResults.RuntimeInfo
	runtimeInfo.ID = req.GetImage().GetId()
	runtimeInfo.Name = req.GetImage().GetName()
	runtimeInfo.Image = imageResponse.Fqin
	runtimeInfo.Launcher = req.GetTrainCode().GetLaunchCmd()
	trainEntity.TrainResults.RuntimeInfo = runtimeInfo
	// 将 req.GetRuntimeConfig().GetResourceGroups()这个map的value转换成[]*commonPb.ComputingQuotaItem
	resourceGroups := make([]*commonpb.ComputingQuotaItem, 0, len(req.GetRuntimeConfig().GetResourceGroups()))
	for _, item := range req.GetRuntimeConfig().GetResourceGroups() {
		resourceGroups = append(resourceGroups, item)
	}

	// quota
	resp, err := internalapi.PreCheckQuota(ctx,
		req.GetHeader(),
		req.GetRuntimeConfig().QueueId,
		req.GetRuntimeConfig().Priority,
		resourceGroups,
		h.qmClient)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.QuotaNotEnough, "failed to check quota: %v", err)
	}
	if !resp.GetPass() {
		return nil, errors.NewRPCErrorf(codes.QuotaNotEnough, "%s", "quota not enough")
	}

	return trainEntity, nil
}

// InitGRPCClients 初始化所有gRPC客户端
func (h *TrainHandler) InitGRPCClients(qmEndpoint string, commonConn *grpc.ClientConn) error {
	// 初始化dataset manager gRPC客户端
	if commonConn == nil {
		zap.S().Errorf("all external service connect err: %v", commonConn)
		return errors.NewRPCErrorf(codes.CreateServiceError, "common service connection is nil")
	}
	h.datasetClient = pbdataset.NewDatasetManagerServiceClient(commonConn)
	h.imageClient = pbimage.NewImageServiceClient(commonConn)
	h.modelClient = pbmodel.NewModelServiceClient(commonConn)
	h.runtimeClient = pbruntime.NewRuntimeServiceClient(commonConn)
	h.jmClient = pbjm.NewJobManagerServiceClient(commonConn)
	h.quotaClient = pbquota.NewQuotaManagerServiceClient(commonConn)
	h.authClient = pbauth.NewAuthServiceClient(commonConn)
	h.storageClient = pbstorage.NewCloudStorageServiceClient(commonConn)

	// 初始化quota manager gRPC客户端
	quotaConn, err := grpc.NewClient(
		qmEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Errorf("quota service connect err: %v, endPoint: %v", err, qmEndpoint)
		return errors.NewRPCErrorf(codes.CreateServiceError, "quota service connection is nil")
	}
	h.qmClient = pbqm.NewQuotaManagerServiceClient(quotaConn)

	return nil
}
