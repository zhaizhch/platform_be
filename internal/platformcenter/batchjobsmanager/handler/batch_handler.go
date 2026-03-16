// Package handler 处理批处理任务的业务逻辑
package handler

import (
	"context"
	"encoding/base64"
	stderrors "errors"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	offlinejob "gitlab.bjuci.io/platform-be/internal/common/offlinejob/crd"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	project "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"
	pbstorage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/cloudstoragemanager"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pbimage "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	pbjm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbmodel "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
	pbquota "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbruntime "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// BatchHandler 批处理任务处理器
type BatchHandler struct {
	batchManager manager.BatchJobsManagerInterface
	db           *gorm.DB
	factory      *runtime.FactoryWithAdapter

	// 添加需要调用的其他服务的gRPC客户端
	qmClient      pbqm.QuotaManagerServiceClient
	quotaClient   pbquota.QuotaManagerServiceClient
	datasetClient pbdataset.DatasetManagerServiceClient
	imageClient   pbimage.ImageServiceClient
	modelClient   pbmodel.ModelServiceClient
	runtimeClient pbruntime.RuntimeServiceClient
	jmClient      pbjm.JobManagerServiceClient
	storageClient pbstorage.CloudStorageServiceClient
}

// GetBatchJobsManager 返回批处理任务管理器接口
func (h *BatchHandler) GetBatchJobsManager() manager.BatchJobsManagerInterface {
	return h.batchManager
}

// GetJobManagerClient 返回任务管理器gRPC客户端
func (h *BatchHandler) GetJobManagerClient() pbjm.JobManagerServiceClient {
	return h.jmClient
}

// NewBatchHandler 创建批处理任务处理器实例
func NewBatchHandler(batchManager manager.BatchJobsManagerInterface,
	db *gorm.DB,
	qmEndpoint string,
	commonConn *grpc.ClientConn,
	factory *runtime.FactoryWithAdapter,
) (*BatchHandler, error) {
	batchHandler := &BatchHandler{
		batchManager: batchManager,
		db:           db,
		factory:      factory,
	}

	if err := batchHandler.InitGRPCClients(qmEndpoint, commonConn); err != nil {
		return nil, errors.NewRPCError(codes.CreateServiceError, err.Error())
	}
	return batchHandler, nil
}

// GetBatchJobDetail 获取批处理任务详情
func (h *BatchHandler) GetBatchJobDetail(
	ctx context.Context,
	req *pb.BatchJobDetailRequest,
) (*pb.BatchJobDetailResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof(
		"[batch-service] user: %d begin to GetTaskDetail : %s ",
		req.GetHeader().GetUser().GetId(),
		req.JobId,
	)

	// 3，获取指定对象，并检查属主
	_jobID := types.MustParseUUID(req.GetJobId())
	_task, err := h.batchManager.GetBatchJobDetail(ctx, _jobID)
	if err != nil {
		zap.S().Errorf("get batch job detail failed: %v", err)

		return nil, dealManagerError(err)
	}

	// 3.1 鉴权
	checkAuthParams := &api.CheckAuthParams{
		UserID:    _task.UserID,
		ProjectID: _task.ProjectID,
		Header:    req.Header,
	}
	if !internalapi.CheckAllowOperate(checkAuthParams) {
		logger.Errorf("[train-service] params %+v is not allowed to get detail", checkAuthParams)
		return nil, errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	// 4，转换DTO并返回
	detail, err := h.convertToPBBatchJobDetail(ctx, _task, h.db)
	if err != nil {
		return nil, err
	}

	logger.Infof("[batch-service] get batch job detail success: %v", detail.JobId)

	return detail, nil
}

// ListBatchJobs 获取批处理任务列表
func (h *BatchHandler) ListBatchJobs(
	ctx context.Context,
	req *pb.ListBatchJobsRequest,
) (*pb.ListBatchJobsResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	checkResult, err := CheckHeaderAndListPermissions(
		ctx,
		h.db,
		req.Header,
		req.GetJobType(),
	)
	if err != nil {
		paging := &commonpb.PagingInfo{
			Page:     req.Paging.Page,
			PageSize: req.Paging.PageSize,
			Total:    0,
		}

		return &pb.ListBatchJobsResponse{
			Paging:  paging,
			JobList: nil,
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
	if err := checkListParams(req); err != nil {
		logger.Errorf("check list params failed: %v", err)
		return nil, errors.NewRPCError(codes.InvalidParams, err.Error())
	}

	// 3，构建查询参数
	params := h.buildListBatchJobsParams(req, req.GetHeader().GetUser().GetId(), projectIDList)
	logger.Debugf("[batch-service] list batch jobs query params: %v", params)

	// 4，查询任务列表
	tasks, total, err := h.batchManager.ListBatchJobs(ctx, &params)
	if err != nil {
		tasks = []*entity.BatchJobsEntity{}
		total = 0
	}

	logger.Debugf("[batch-service] list batch jobs , total: %d", total)
	if len(tasks) == 0 {
		logger.Infof("list tasks return empty: %s", req.Header.GetTrace().Id)
		return &pb.ListBatchJobsResponse{
			Paging: &commonpb.PagingInfo{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
				Total:    0,
			},
			JobList: []*pb.BatchJobListResponse{},
		}, nil
	}

	// 5，转换为响应对象
	list := make([]*pb.BatchJobListResponse, 0, len(tasks))
	orgUnitList := make([]*project.OrgUnit, 0)
	userIDList := make([]int64, 0)
	for _, task := range tasks {
		listEach, userID, orgUnits := h.convertToPBBatchJobList(task)
		if listEach == nil {
			continue
		}
		list = append(list, listEach)
		orgUnitList = append(orgUnitList, orgUnits...)
		userIDList = append(userIDList, userID)
	}
	// 填充name
	list, err = FillAllNames(ctx, h.db, list, userIDList, orgUnitList)
	if err != nil {
		return nil, err
	}

	logger.Infof("list tasks success: %s", req.Header.GetTrace().Id)

	// 6，构建分页信息
	paging := &commonpb.PagingInfo{
		Page:     req.Paging.Page,
		PageSize: req.Paging.PageSize,
		Total:    total,
	}

	return &pb.ListBatchJobsResponse{
		Paging:  paging,
		JobList: list,
	}, nil
}

// DeleteBatchJob 删除批处理任务
func (h *BatchHandler) DeleteBatchJob(
	ctx context.Context,
	req *pb.DealBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof("[batch-service] %d begin to DeleteTask : %s ", req.GetHeader().GetUser().GetId(), req.GetJobId())

	// 3 状态检查
	batchJob, err := h.batchManager.GetBatchJobDetailLite(ctx, types.MustParseUUID(req.GetJobId()))
	if err != nil {
		zap.S().Errorf("get batch job detail failed: %v", err)
		return nil, dealManagerError(err)
	}

	// 3.1 鉴权
	checkAuthParams := &api.CheckAuthParams{
		UserID:    batchJob.UserID,
		ProjectID: batchJob.ProjectID,
		Header:    req.Header,
	}
	if !internalapi.CheckAllowOperate(checkAuthParams) {
		logger.Errorf("[batch-service] params %+v is not allowed to get detail", checkAuthParams)
		return nil, errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	if !check.IsFinalState(batchJob.Status) {
		zap.S().Warnf("batch job is not in final state: %v", req.GetJobId())
		return nil, errors.NewRPCErrorf(codes.BatchJobStatusConflict, "batch job is not in final state")
	}

	// 4. 调用 manager 取消任务，传递任务实体
	resp, err := internalapi.DeleteJobs(
		ctx,
		req.GetHeader(),
		[]types.UUID{types.MustParseUUID(batchJob.JobID.String())},
		h.jmClient,
	)
	if err != nil {
		return nil, err
	}
	if resp.GetError() != nil {
		return nil, errors.NewRPCErrorf(codes.BatchJobExternalServiceError,
			"failed to use jmClient to delete job: %v", err)
	}

	// 5. 调用 manager 删除任务
	go func() {
		ctx := context.Background()
		configMQ := config.GetConfig().RabbitMQ
		// 持续重试直到成功
		for {
			err = h.batchManager.DeleteBatchJob(ctx, batchJob)
			if err != nil {
				zap.S().Errorf("delete batch job failed: %v", err)
				time.Sleep(time.Duration(configMQ.RetryTimes) * time.Second) // 短暂延迟避免忙等待
				continue
			}
			break
		}
	}()

	return &commonpb.SuccessResponse{}, nil
}

// CancelBatchJob 取消批处理任务
func (h *BatchHandler) CancelBatchJob(
	ctx context.Context,
	req *pb.DealBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof("[batch-service] %d begin to CancelTask : %s ", req.GetHeader().GetUser().GetId(), req.GetJobId())

	// 3 状态检查
	batchJob, err := h.batchManager.GetBatchJobDetailLite(ctx, types.MustParseUUID(req.GetJobId()))
	if err != nil {
		zap.S().Errorf("[batch-service] get batch job detail failed: %v", err)

		return nil, dealManagerError(err)
	}
	// 3.1 鉴权
	checkAuthParams := &api.CheckAuthParams{
		UserID:    batchJob.UserID,
		ProjectID: batchJob.ProjectID,
		Header:    req.Header,
	}
	if !internalapi.CheckAllowOperate(checkAuthParams) {
		logger.Errorf("[batch-service] params %+v is not allowed to cancel task", checkAuthParams)
		return nil, errors.NewRPCError(codes.PermissionDenied, "permission denied")
	}

	if check.IsFinalState(batchJob.Status) || batchJob.Status == int32(types.Canceling) {
		zap.S().Warnf("[batch-service] batch job is in final state: %v or canceling ", req.GetJobId())
		return nil, errors.NewRPCErrorf(codes.BatchJobStatusConflict, "batch job is in final state")
	}

	// 4. 调用 jm manager 取消任务
	resp, err := internalapi.StopJobs(
		ctx,
		req.GetHeader(),
		types.MustParseUUIDList([]string{req.GetJobId()}),
		h.jmClient,
	)
	if err != nil {
		zap.S().Errorf("[batch-service] cancel batch job failed: %v", err)
		return nil, err
	}
	if resp.GetError().GetMessage() != "" {
		zap.S().Errorf("[batch-service] cancel batch job failed: %v", resp.GetError().GetMessage())
		return nil, errors.NewRPCErrorf(
			codes.BatchJobExternalServiceError,
			"cancel batch job failed: %v",
			resp.GetError().GetMessage(),
		)
	}
	logger.Infof("[batch-service] cancel batch job success: %s", req.Header.GetTrace().Id)

	return &commonpb.SuccessResponse{}, nil
}

// BatchDeleteBatchJob 批量删除批处理任务
func (h *BatchHandler) BatchDeleteBatchJob(
	ctx context.Context,
	req *pb.BatchDealBatchJobRequest,
) (*pb.BatchDealBatchJobResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	// 1.1 必须要管理员模式才能进行操作
	if !req.GetHeader().GetContext().GetInManagementMode() {
		return nil, errors.NewRPCError(codes.TrainNotInManagementMode, "you are not allowed to batch cancel tasks")
	}
	// 1.2 需要先获取允许列表 然后进行过滤 前端已经做了类似的事但是API仍然要严格过滤
	checkResult, err := CheckHeaderAndListPermissions(
		ctx,
		h.db,
		req.Header,
		req.GetJobType(),
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	projectIDList := checkResult.ProjectIDList

	logger.Infof(
		"[batch-service] %d request to BatchDeleteTask %s: %v",
		checkResult.UserID,
		req.GetJobType(),
		req.GetJobIds(),
	)
	// 解析批处理任务ID列表
	jobIDs := make([]types.UUID, len(req.GetJobIds()))
	for i, id := range req.GetJobIds() {
		jobIDs[i] = types.MustParseUUID(id)
	}

	// 3，批量获取任务对象
	tasks, err := h.batchManager.BatchGetJobsLite(ctx, jobIDs)
	if err != nil {
		return nil, err
	}

	// 4. 检查用户ID是否匹配及权限，并收集验证失败的任务ID
	failedJobIDs, validTasks := h.validateBatchJobsForDeletion(tasks, projectIDList)
	// 获取validTasks的jobID组成数组
	validJobIDs := make([]types.UUID, len(validTasks))
	for i, task := range validTasks {
		validJobIDs[i] = task.JobID
	}

	// 5.1 调用 manager 取消任务，传递任务实体
	resp, err := internalapi.DeleteJobs(
		ctx,
		req.GetHeader(),
		validJobIDs,
		h.jmClient,
	)
	if err != nil {
		return nil, err
	}
	if resp.GetError() != nil {
		return nil, errors.NewRPCErrorf(codes.BatchJobExternalServiceError,
			"failed to use jmClient to delete job: %v", err)
	}

	if len(validTasks) > 0 {
		// 5.2. 调用 manager 批量删除任务
		go func() {
			ctx := context.Background()
			configMQ := config.GetConfig().RabbitMQ
			// 持续重试直到成功
			for {
				_, err := h.batchManager.BatchDeleteBatchJobs(ctx, validTasks)
				if err != nil {
					logger.Warnf("Failed to delete job, will retry: %v", err)
					time.Sleep(time.Duration(configMQ.RetryTimes) * time.Second) // 短暂延迟避免忙等待
					continue
				}
				break
			}
		}()
	}

	// 6. 构建响应，即使部分失败也算成功
	if len(failedJobIDs) > 0 {
		zap.S().Warnf("some jobs failed to delete: %v", failedJobIDs)
	}

	return &pb.BatchDealBatchJobResponse{
		Success:      true,
		FailedJobIds: failedJobIDs,
	}, nil
}

// BatchCancelBatchJob 批量取消批处理任务
func (h *BatchHandler) BatchCancelBatchJob(
	ctx context.Context,
	req *pb.BatchDealBatchJobRequest,
) (*pb.BatchDealBatchJobResponse, error) {
	// 1. 校验并解析请求对象，同时进行权限验证
	// 1.1 必须要管理员模式才能进行操作
	if !req.GetHeader().GetContext().GetInManagementMode() {
		return nil, errors.NewRPCError(codes.TrainNotInManagementMode, "you are not allowed to batch cancel tasks")
	}
	// 1.2 需要先获取允许列表 然后进行过滤 前端已经做了类似的事但是API仍然要严格过滤
	checkResult, err := CheckHeaderAndListPermissions(
		ctx,
		h.db,
		req.Header,
		req.GetJobType(),
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	projectIDList := checkResult.ProjectIDList
	logger.Infof(
		"[batch-service] %d begin to BatchCancelTask : %s ",
		req.GetHeader().GetUser().GetId(),
		req.GetJobIds(),
	)

	// 解析批处理任务ID列表
	jobIDs := make([]types.UUID, len(req.GetJobIds()))
	for i, id := range req.GetJobIds() {
		jobIDs[i] = types.MustParseUUID(id)
	}

	// 3，批量获取任务对象
	tasks, err := h.batchManager.BatchGetJobsLite(ctx, jobIDs)
	if err != nil {
		return nil, err
	}

	// 4. 检查任务状态及权限
	failedJobIDs, validTasks := h.validateBatchJobsForCancellation(tasks, projectIDList)

	// 5. 调用jobManager 进行取消JOB
	if len(validTasks) > 0 {
		validIDs := make([]types.UUID, len(validTasks))
		for i, task := range validTasks {
			validIDs[i] = task.JobID
		}
		resp, err := internalapi.StopJobs(ctx, req.GetHeader(), validIDs, h.jmClient)
		if err != nil {
			zap.S().Errorf("[batch-service] cancel batch job failed: %v", err)
			return nil, err
		}
		if resp.GetError() != nil {
			zap.S().Errorf("[batch-service] cancel batch job failed: %v", resp.GetError().GetMessage())
			return nil, errors.NewRPCErrorf(codes.UnknownInternalError, "failed to cancel job: %v", err)
		}
	}

	// 6. 构建响应，即使部分失败也算成功
	if len(failedJobIDs) > 0 {
		zap.S().Warnf("some jobs failed to cancel: %v", failedJobIDs)
	}

	return &pb.BatchDealBatchJobResponse{
		Success:      true,
		FailedJobIds: failedJobIDs,
	}, nil
}

// CreateBatchJob 创建批处理任务
func (h *BatchHandler) CreateBatchJob(
	ctx context.Context,
	req *pb.CreateBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象，同时进行权限验证
	checkResult, err := CheckHeaderAndCreatePermissions(
		ctx,
		h.db,
		req.Header,
		types.MustParseUUID(req.GetRuntimeConfig().GetQueueId()),
		req.GetJobType(),
		req.GetRuntimeConfig().GetPriority(),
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
	if err := checkBatchJobParameters(req); err != nil {
		return nil, err
	}
	// 3 调用外部接口 确认模型/数据集/项目状态/quota可用性/runtime
	jobID := types.NewUUID()
	batchJobEntity := buildEntityFromRequest(req, jobID)
	batchJobEntity.JobID = jobID
	batchJobEntity, err = h.checkExternalResource(ctx, req, batchJobEntity)
	if err != nil {
		zap.S().Errorf("check train resource failed: %v", err)
		return nil, err
	}
	batchJobEntity.RunResult.Location = offlinejob.BuildOutputLocation(req.GetHeader(),
		strings.ToLower(string(types.WorkloadTypeBatchInfer)),
		batchJobEntity.JobID.String())
	// 3.1.2 生成存储token
	if req.GetTrainCodeConfig().GetCodeSource() == types.CodeSourceList[1] {
		resp, err := h.storageClient.GetToken(ctx,
			&pbstorage.GetTokenRequest{
				Header: req.GetHeader(),
			})
		if err != nil {
			return nil, errors.NewRPCErrorf(codes.TrainExternalServiceError, "failed to get personal storage: %v", err)
		}
		batchJobEntity.RunResult.StorageTokenInfo.ID = base64.StdEncoding.EncodeToString([]byte(resp.GetAccessKeyId()))
		batchJobEntity.RunResult.StorageTokenInfo.TaskAPIKey = base64.StdEncoding.EncodeToString(
			[]byte(resp.GetSecretAccessKey()))
		logger.Infof("[batch-job-service] generate storage secret successfully: %v",
			batchJobEntity.RunResult.StorageTokenInfo)
	}
	// 3.2 获取vendor
	machineModel, err := internalapi.GetPhysicalMachineModel(
		ctx,
		req.GetResourceConfig()[(string(kubeflowv1.PyTorchJobReplicaTypeWorker))].GetComputingResourceSpec().
			GetMachineModel(),
		h.quotaClient,
	)
	if err != nil {
		logger.Errorf("[train-service] get gpu vendor failed: %v", err)
		return nil, err
	}

	// 4 构建实体 落盘init状态
	// 4.1 组装yaml
	crd, secret, err := BuildBatchJobCR(req, batchJobEntity, h.factory, machineModel)
	if err != nil {
		zap.S().Errorf("build batch job cr failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", req.GetJobType(), err)
	}
	// 构建RunResultConfig
	batchJobEntity.RunResult.Yaml, _ = util.ConvertToJSON(crd)
	zap.S().Debugf(" yaml : %+v", batchJobEntity.RunResult.Yaml)

	zap.S().Debugf("[batch-service] %s with job %v created ", req.GetJobType(), batchJobEntity)
	// 4.2 进行落盘入库
	if err := h.batchManager.AddBatchJob(ctx, batchJobEntity); err != nil {
		zap.S().Errorf("create train task failed: %v", err)
		return nil, dealManagerError(err)
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.CreateTrainingJob(ctx, req, batchJobEntity, h.jmClient, secret,
		commonpb.WorkloadType_BATCH_INFER); err != nil {
		zap.S().Errorf("submit job failed: %v", err)
		// 6 返回成功
		batchJobEntity.Status = int32(types.Failed)
		if err := h.batchManager.UpdateBatchJob(ctx, batchJobEntity); err != nil {
			zap.S().Errorf("update batch job failed: %v", err)
			return nil, dealManagerError(err)
		}
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", req.GetJobType(), err)
	}
	zap.S().Infof("task %s with ID %v created successfully", req.GetJobType(), jobID)

	return &commonpb.SuccessResponse{
		Id: jobID.String(),
	}, nil
}

// checkExternalResource
// 包括模型、数据集、镜像、配额
func (h *BatchHandler) checkExternalResource(
	ctx context.Context,
	req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity,
) (*entity.BatchJobsEntity, error) {
	if !req.GetIsExpertMode() {
		return h.checkExternalResourceInLowCodeMode(ctx, req, batchJob)
	}

	// 镜像
	imageResponse, err := internalapi.CheckImageStatus(ctx, req.GetHeader(), req.GetImageConfig(), h.imageClient)
	if err != nil {
		zap.S().Errorf("check image status failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.BatchJobExternalServiceError, "failed to check image status: %v", err)
	}
	batchJob.RunResult.RuntimeInfo = api.RuntimeImage{
		ID:       req.GetImageConfig().GetId(),
		Name:     req.GetImageConfig().GetName(),
		Image:    imageResponse.Fqin,
		Launcher: req.GetTrainCodeConfig().GetLaunchCmd(),
	}

	// 检查公共资源（配额等）
	return h.checkCommonResources(ctx, req, batchJob)
}

// checkExternalResourceInLowCodeMode 低代码模式时进行该检查
func (h *BatchHandler) checkExternalResourceInLowCodeMode(
	ctx context.Context,
	req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity,
) (*entity.BatchJobsEntity, error) {
	// 获取vendor 不支持天数
	machineModel, err := internalapi.GetPhysicalMachineModel(
		ctx,
		req.GetResourceConfig()[(string(kubeflowv1.PyTorchJobReplicaTypeWorker))].GetComputingResourceSpec().
			GetMachineModel(),
		h.quotaClient,
	)
	if err != nil {
		zap.S().Errorf("[train-service] get gpu vendor failed: %v", err)
		return nil, err
	}

	if machineModel.GetResourceDetail().GetVendor() == types.AccelVendorIluvatar {
		return nil, errors.NewRPCErrorf(codes.InvalidParams, "invalid GPU type, change another queue")
	}

	// runtime获取
	runtimeResp, err := internalapi.GetRuntime(
		ctx,
		req.GetHeader(),
		req.GetResourceConfig()[string(kubeflowv1.PyTorchJobReplicaTypeWorker)],
		machineModel.GetResourceDetail().GetVendor(), string(types.WorkloadTypeBatchInfer),
		h.runtimeClient,
	)
	if err != nil {
		return nil, err
	}
	// 通过runtimeResp构建entity.runResult.runtime
	batchJob.RunResult.RuntimeInfo = api.RuntimeImage{
		ID:        runtimeResp.GetId(),
		Name:      runtimeResp.GetName(),
		Image:     runtimeResp.GetDefinition().GetImage(),
		Launcher:  runtimeResp.GetDefinition().GetLauncher(),
		Envs:      runtimeResp.GetDefinition().Envs,
		CondaEnv:  runtimeResp.GetDefinition().GetCondaEnvname(),
		CondaHome: runtimeResp.GetDefinition().GetCondaHome(),
	}
	// 设置镜像名
	batchJob.ImageConfig.Name = runtimeResp.GetName()
	// 其他字段
	batchJob.JobCode.CodeSource = types.CodeSourceList[2]
	batchJob.JobCode.LaunchCmd = batchJob.RunResult.RuntimeInfo.Launcher
	zap.S().Infof("[train-service] get runtime successfully: %v", batchJob.RunResult.RuntimeInfo)

	// 检查公共资源（配额等）
	return h.checkCommonResources(ctx, req, batchJob)
}

// checkCommonResources 检查公共资源，如配额等
func (h *BatchHandler) checkCommonResources(
	ctx context.Context,
	req *pb.CreateBatchJobRequest,
	batchJob *entity.BatchJobsEntity,
) (*entity.BatchJobsEntity, error) {
	// 资源详情
	modelResponse, err := internalapi.CheckModelStatus(ctx, req.GetHeader(), req.GetModelConfig(), h.modelClient)
	if err != nil {
		zap.S().Errorf("check model status failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.BatchJobExternalServiceError, "failed to check model status: %v", err)
	}
	modelArray := make([]api.ModelRevision, len(req.GetModelConfig()))
	for i, model := range modelResponse.GetRevisionInfos() {
		modelArray[i] = api.ModelRevision{
			ModelID:     model.GetModelId(),
			SourceName:  model.GetSourceName(),
			State:       model.GetState(),
			StoragePath: model.GetFileMountPath(),
		}
	}
	batchJob.RunResult.ModelRevisions = modelArray

	// 数据集
	if len(req.GetDatasetsConfig()) > 0 {
		datasetResponse, err := internalapi.CheckDatasetStatus(
			ctx,
			req.GetHeader(),
			req.GetDatasetsConfig(),
			h.datasetClient,
		)
		if err != nil {
			zap.S().Errorf("check dataset status failed: %v", err)
			return nil, errors.NewRPCErrorf(codes.BatchJobExternalServiceError,
				"failed to check dataset status: %v", err)
		}
		array := make([]api.DatasetVersion, len(req.GetDatasetsConfig()))
		for i, dataset := range datasetResponse.GetVersionsBasic() {
			array[i] = api.DatasetVersion{
				DatasetID:   dataset.GetDatasetId(),
				StoragePath: dataset.GetStoragePath(),
				VersionID:   dataset.GetId(),
			}
		}
		batchJob.RunResult.DatasetVersionInfo = array
	}

	// 将 req.GetRuntimeConfig().GetResourceGroups()这个map的value转换成[]*commonpb.ComputingQuotaItem
	resourceGroups := make([]*commonpb.ComputingQuotaItem, 0, len(req.GetResourceConfig()))
	for _, item := range req.GetResourceConfig() {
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
		zap.S().Errorf("check quota failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.QuotaNotEnough, "failed to check quota :%v", err)
	}

	if !resp.GetPass() {
		zap.S().Errorf("check quota failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.QuotaNotEnough, "%s", "quota not enough"+resp.GetMessage())
	}

	return batchJob, nil
}

// dealManagerError 处理manager返回的错误
func dealManagerError(err error) error {
	var errorCode codes.ErrorCode
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		errorCode = codes.BatchJobNotFound
	case stderrors.Is(err, api.ErrAlreadyExists):
		errorCode = codes.BatchJobAlreadyExists
	default:
		errorCode = codes.BatchJobDBInternalError
	}

	return errors.NewRPCErrorf(errorCode, "failed to get batch job: %v", err)
}

// InitGRPCClients 初始化所有gRPC客户端
func (h *BatchHandler) InitGRPCClients(qmEndpoint string, commonConn *grpc.ClientConn) error {
	// 初始化dataset manager gRPC客户端
	if commonConn == nil {
		return errors.NewRPCErrorf(codes.CreateServiceError, "common gRPC connection is nil")
	}
	h.datasetClient = pbdataset.NewDatasetManagerServiceClient(commonConn)
	h.imageClient = pbimage.NewImageServiceClient(commonConn)
	h.modelClient = pbmodel.NewModelServiceClient(commonConn)
	h.runtimeClient = pbruntime.NewRuntimeServiceClient(commonConn)
	h.jmClient = pbjm.NewJobManagerServiceClient(commonConn)
	h.quotaClient = pbquota.NewQuotaManagerServiceClient(commonConn)
	h.storageClient = pbstorage.NewCloudStorageServiceClient(commonConn)

	// 初始化quota manager gRPC客户端
	quotaConn, err := grpc.NewClient(
		qmEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Errorf("quota service connect err: %v ", err)
		return errors.NewRPCErrorf(codes.CreateServiceError, "quota service connection is nil")
	}
	h.qmClient = pbqm.NewQuotaManagerServiceClient(quotaConn)

	return nil
}
