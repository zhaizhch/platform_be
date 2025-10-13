// Package handler 处理批量任务的业务逻辑
package handler

import (
	"context"
	"encoding/json"
	stderrors "errors"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/data"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/infra/external"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/manager"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/batchmanager"

	"go.uber.org/zap"
)

// BatchHandler 批量任务处理器
type BatchHandler struct {
	batchManager manager.BatchJobsManagerInterface
}

// NewBatchHandler 创建批量任务处理器实例
func NewBatchHandler(batchManager manager.BatchJobsManagerInterface) *BatchHandler {
	return &BatchHandler{
		batchManager: batchManager,
	}
}

// GetBatchJobDetail 获取批量任务详情
func (h *BatchHandler) GetBatchJobDetail(
	ctx context.Context,
	req *pb.BatchJobDetailRequest,
) (*pb.BatchJobDetailResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Debugf("request to get batch job: %v", req.GetJobId())

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	_jobID := types.MustParseUUID(req.GetJobId())
	zap.S().Infof("starting to get batch job: %v", _jobID)

	// 3，获取指定对象，并检查属主
	_task, err := h.batchManager.GetBatchJobDetail(ctx, _jobID)
	if err != nil {
		zap.S().Errorf("get batch job detail failed: %v", err)

		return nil, dealManagerError(err)
	}

	// 4，检查是否为管理员模式
	if !req.Header.Context.InManagementMode {
		if req.Header.User.Id != _task.UserID {
			zap.S().Warnf("user does not have permission to get batch job: %v", req.GetJobId())
			return nil, errors.NewRPCErrorf(codes.PermissionDenied, "you are not the owner of this batch job")
		}
	}

	// 5，转换DTO并返回
	detail := h.convertToPBBatchJobDetail(_task)
	return detail, nil
}

// ListBatchJobs 获取批量任务列表
func (h *BatchHandler) ListBatchJobs(
	ctx context.Context,
	req *pb.ListBatchJobsRequest,
) (*pb.ListBatchJobsResponse, error) {
	// 1, 解析请求对象，获得项目ID
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	zap.S().Debugf("request to list batch jobs")

	// 2，对project进行鉴权 判断是否是管理员模式 如是获取projectList 如不是直接按照userID查询
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	projectList, err := external.GetAdminUserInfo(ctx)
	if err != nil {
		zap.S().Errorf("get user info failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.GetTrainDetailFailed, "failed to get user info: %v", err)
	}

	// 3，构建查询参数
	params := h.buildListBatchJobsParams(req, userID, projectList)

	// 4，查询任务列表
	tasks, total, err := h.batchManager.ListBatchJobs(ctx, &params)
	if err != nil {
		zap.S().Errorf("list batch jobs failed: %v", err)
		return nil, dealManagerError(err)
	}

	// 5，转换为响应对象
	jobList := make([]*pb.BatchJobListResponse, 0, len(tasks))
	for _, task := range tasks {
		jobList = append(jobList, h.convertToPBBatchJobList(task))
	}

	// 6，构建分页信息
	paging := &commonpb.PagingInfo{
		Page:     req.Paging.Page,
		PageSize: req.Paging.PageSize,
		Total:    total,
	}

	return &pb.ListBatchJobsResponse{
		Paging:  paging,
		JobList: jobList,
	}, nil
}

// DeleteBatchJob 删除批量任务
func (h *BatchHandler) DeleteBatchJob(
	ctx context.Context,
	req *pb.DealBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	zap.S().Debugf("request to delete batch jobs: %v", req.GetJobId())

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	// 3 状态检查
	batchJob, err := h.batchManager.GetBatchJobDetailLite(ctx, types.MustParseUUID(req.GetJobId()))
	if err != nil {
		zap.S().Errorf("get batch job detail failed: %v", err)
		return nil, dealManagerError(err)
	}

	if !h.isBatchJobInFinalState(batchJob.Status) {
		zap.S().Warnf("batch job is not in final state: %v", req.GetJobId())
		return nil, errors.NewRPCErrorf(codes.BatchJobStatusConflict, "batch job is not in final state")
	}

	// 4. 调用 manager 批量删除任务
	err = h.batchManager.DeleteBatchJob(ctx, batchJob)
	if err != nil {
		zap.S().Errorf("delete batch job failed: %v", err)
		return nil, dealManagerError(err)
	}

	return &commonpb.SuccessResponse{}, nil
}

// CancelBatchJob 取消批量任务
func (h *BatchHandler) CancelBatchJob(
	ctx context.Context,
	req *pb.DealBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	zap.S().Debugf("request to cancel batch jobs: %v", req.GetJobId())

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	// 3 状态检查
	batchJob, err := h.batchManager.GetBatchJobDetailLite(ctx, types.MustParseUUID(req.GetJobId()))
	if err != nil {
		zap.S().Errorf("get batch job detail failed: %v", err)

		return nil, dealManagerError(err)
	}

	if h.isBatchJobInFinalState(batchJob.Status) || batchJob.Status == int32(types.Canceling) {
		zap.S().Warnf("batch job is in final state: %v or canceling ", req.GetJobId())
		return nil, errors.NewRPCErrorf(codes.BatchJobStatusConflict, "batch job is in final state")
	}

	// 4. 调用 manager 批量删除任务
	batchJob.Status = int32(types.Canceling)
	err = h.batchManager.UpdateBatchJob(ctx, batchJob)
	if err != nil {
		zap.S().Errorf("cancel batch job failed: %v", err)
		return nil, dealManagerError(err)
	}

	return &commonpb.SuccessResponse{}, nil
}

// BatchDeleteBatchJob 批量删除批量任务
func (h *BatchHandler) BatchDeleteBatchJob(
	ctx context.Context,
	req *pb.BatchDealBatchJobRequest,
) (*pb.BatchDealBatchJobResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	zap.S().Debugf("request to delete batch jobs: %v", req.GetJobIds())

	// 2，对project进行通用鉴权
	permissions, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	jobIDs := make([]types.UUID, len(req.GetJobIds()))
	for i, id := range req.GetJobIds() {
		jobIDs[i] = types.MustParseUUID(id)
	}

	// 3，批量获取任务对象
	tasks, err := h.getBatchJobDetails(ctx, jobIDs)
	if err != nil {
		return nil, err
	}

	// 4，检查是否为管理员模式并验证权限
	if err := h.checkBatchJobPermissions(req, tasks); err != nil {
		return nil, err
	}

	// 5. 检查用户ID是否匹配及权限，并收集验证失败的任务ID
	failedJobIDs, validTasks := h.validateBatchJobsForDeletion(tasks, userID, permissions)

	// 6. 调用 manager 批量删除任务
	var deleteFailedJobIDs []string
	if len(validTasks) > 0 {
		var err error
		deleteFailedJobIDs, err = h.batchManager.BatchDeleteBatchJobs(ctx, validTasks)
		if err != nil {
			zap.S().Errorf("batch delete jobs failed: %v", err)
			return nil, dealManagerError(err)
		}
	}

	// 7. 构建响应，即使部分失败也算成功
	allFailedJobIDs := make([]string, 0, len(failedJobIDs)+len(deleteFailedJobIDs))
	allFailedJobIDs = append(allFailedJobIDs, failedJobIDs...)
	allFailedJobIDs = append(allFailedJobIDs, deleteFailedJobIDs...)
	if len(allFailedJobIDs) > 0 {
		zap.S().Warnf("some jobs failed to delete: %v", allFailedJobIDs)
	}

	return &pb.BatchDealBatchJobResponse{
		Success:      true,
		FailedJobIds: allFailedJobIDs,
	}, nil
}

// getBatchJobDetails 批量获取任务对象
func (h *BatchHandler) getBatchJobDetails(ctx context.Context, jobIDs []types.UUID) ([]*entity.BatchJobsEntity, error) {
	tasks := make([]*entity.BatchJobsEntity, 0, len(jobIDs))
	for _, jobID := range jobIDs {
		task, err := h.batchManager.GetBatchJobDetailLite(ctx, jobID)
		if err != nil {
			// 处理错误并直接返回错误信息
			zap.S().Errorf("get batch job detail failed: %v", err)
			return nil, dealManagerError(err)
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}

// checkBatchJobPermissions 检查是否为管理员模式并验证权限
func (h *BatchHandler) checkBatchJobPermissions(req *pb.BatchDealBatchJobRequest,
	tasks []*entity.BatchJobsEntity,
) error {
	if !req.Header.Context.InManagementMode {
		for _, task := range tasks {
			if req.Header.User.Id != task.UserID {
				zap.S().Warnf("user does not have permission to get batch job: %v", task.JobID)
				return errors.NewRPCErrorf(
					codes.PermissionDenied,
					"you are not the owner of batch job: %v",
					task.JobID,
				)
			}
		}
	}
	return nil
}

// validateBatchJobsForDeletion 检查用户ID是否匹配及权限，并收集验证失败的任务ID
func (h *BatchHandler) validateBatchJobsForDeletion(
	tasks []*entity.BatchJobsEntity,
	userID int64,
	permissions []string,
) ([]string, []*entity.BatchJobsEntity) {
	failedJobIDs := make([]string, 0)
	validTasks := make([]*entity.BatchJobsEntity, 0, len(tasks))

	for _, task := range tasks {
		isFailed := false

		if task.UserID != userID {
			// 用户ID不匹配，检查权限数组
			if len(permissions) > 0 {
				zap.S().
					Warnf("user does not have permission to cancel this task. user ID: %v, task owner ID: %v", userID, task.UserID)
				failedJobIDs = append(failedJobIDs, task.JobID.String())
				isFailed = true
			}
			// 如果permissions为空，则允许继续执行（说明有权限）
			zap.S().
				Debugf("user ID not match but permissions array is empty, allowing cancel operation. user ID: %v, task owner ID: %v", userID, task.UserID)
		}

		// 检查任务状态，仅允许删除处于终态的任务
		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if !isFailed && !h.isBatchJobInFinalState(task.Status) {
			zap.S().Errorf("task is not in final state, cannot delete. current status: %v", task.Status)
			failedJobIDs = append(failedJobIDs, task.JobID.String())
			isFailed = true
		}

		// 如果没有失败，则添加到有效任务列表中
		if !isFailed {
			validTasks = append(validTasks, task)
		}
	}

	return failedJobIDs, validTasks
}

// BatchCancelBatchJob 批量取消批量任务
func (h *BatchHandler) BatchCancelBatchJob(
	ctx context.Context,
	req *pb.BatchDealBatchJobRequest,
) (*pb.BatchDealBatchJobResponse, error) {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	zap.S().Debugf("request to cancel batch jobs: %v", req.GetJobIds())

	// 2，对project进行通用鉴权
	permissions, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return nil, err
	}

	jobIDs := make([]types.UUID, len(req.GetJobIds()))
	for i, id := range req.GetJobIds() {
		jobIDs[i] = types.MustParseUUID(id)
	}

	// 3，批量获取任务对象
	tasks, err := h.getBatchJobDetails(ctx, jobIDs)
	if err != nil {
		return nil, dealManagerError(err)
	}

	// 4. 检查任务状态及权限
	failedJobIDs, validTasks := h.validateBatchJobsForCancellation(req, tasks, userID, permissions)

	// 5. 调用jobManager 进行取消JOB
	if len(validTasks) > 0 {
		if err := h.cancelBatchJobs(ctx, validTasks); err != nil {
			return nil, err
		}

		// 5.2 调用 manager 批量更新任务状态为取消状态（5）
		failedJobIDs, err = h.batchManager.BatchUpdateBatchJobs(ctx, validTasks, int32(types.Canceling))
		if err != nil {
			zap.S().Errorf("batch cancel jobs failed: %v", err)
			return nil, dealManagerError(err)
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

// validateBatchJobsForCancellation 检查任务状态及权限
func (h *BatchHandler) validateBatchJobsForCancellation(
	req *pb.BatchDealBatchJobRequest,
	tasks []*entity.BatchJobsEntity,
	userID int64,
	permissions []string,
) ([]string, []*entity.BatchJobsEntity) {
	failedJobIDs := make([]string, 0)
	validTasks := make([]*entity.BatchJobsEntity, 0, len(tasks))

	for _, task := range tasks {
		isFailed := false

		// 检查是否为管理员模式并验证权限
		if !req.Header.Context.InManagementMode {
			if req.Header.User.Id != task.UserID {
				zap.S().Warnf("user does not have permission to get batch job: %v", task.JobID)
				failedJobIDs = append(failedJobIDs, task.JobID.String())
				isFailed = true
			}
		}

		// 检查用户ID是否匹配以及权限 如果用户ID匹配，则一定有权限修改 如果用户ID不匹配，需要检查是否具有特殊权限
		if !isFailed && task.UserID != userID {
			hasCancelPermission := h.checkCancelPermission(permissions)
			if !hasCancelPermission {
				zap.S().
					Warnf("user does not have permission to cancel this task. user ID: %v, task owner ID: %v", userID, task.UserID)
				failedJobIDs = append(failedJobIDs, task.JobID.String())
				isFailed = true
			}

			// 如果permissions为空或者具有取消权限，则允许继续
			zap.S().Debugf("user has permission to cancel task. user ID: %v, task owner ID: %v", userID, task.UserID)
		}

		// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
		if !isFailed && (h.isBatchJobInFinalState(task.Status) || task.Status == int32(types.Canceling)) {
			zap.S().Warnf("task is in final state, cannot cancel. current status: %v", task.Status)
			failedJobIDs = append(failedJobIDs, task.JobID.String())
			isFailed = true
		}

		// 如果没有失败，则添加到有效任务列表中
		if !isFailed {
			validTasks = append(validTasks, task)
		}
	}

	return failedJobIDs, validTasks
}

// cancelBatchJobs 调用jobManager进行取消JOB
func (h *BatchHandler) cancelBatchJobs(ctx context.Context, validTasks []*entity.BatchJobsEntity) error {
	validJobIDs := make([]types.UUID, len(validTasks))
	for i, task := range validTasks {
		validJobIDs[i] = task.JobID
	}

	if err := external.CancelJob(ctx, validJobIDs); err != nil {
		zap.S().Errorf("cancel jobs failed: %v", err)
		return errors.NewRPCErrorf(codes.TrainTaskNotCancellable, "failed to cancel jobs: %v", err)
	}

	// 记录更新失败的任务
	zap.S().Infof("batch job cancelled successfully, count: %d", len(validTasks))
	for _, task := range validTasks {
		zap.S().Infof("batch job with ID %v cancelled successfully", task.JobID)
	}

	return nil
}

// CreateBatchJob 创建批量任务
func (h *BatchHandler) CreateBatchJob(
	ctx context.Context,
	req *pb.CreateBatchJobRequest,
) (*commonpb.SuccessResponse, error) {
	// 1 进行头部校验及权限检查
	if err := checkHeaderAndPermission(ctx, req.Header); err != nil {
		return nil, err
	}

	// 2 进行参数检查
	if err := checkBatchJobParameters(req); err != nil {
		return nil, err
	}
	// 3 调用外部接口 确认模型/数据集/项目状态/quota可用性/runtime
	jobID := types.NewUUID()
	if err := checkExternalResource(ctx); err != nil {
		zap.S().Errorf("check train resource failed: %v", err)
		return nil, err
	}
	// 4 构建实体 落盘init状态
	batchJobEntity := buildEntityFromRequest(req, jobID)
	// 4.1 组装yaml
	batchJob, err := BuildBatchJobCR(req, batchJobEntity)
	if err != nil {
		zap.S().Errorf("build fine tune job cr failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", req.GetJobType(), err)
	}
	batchJobEntity.RunResultConfig.Yaml, _ = util.ConvertToJSON(batchJob)
	batchJobEntity.RunResult, _ = util.ConvertToJSON(batchJobEntity.RunResultConfig)
	// 4.2 进行落盘入库
	if err := h.batchManager.AddBatchJob(ctx, batchJobEntity); err != nil {
		zap.S().Errorf("create train task failed: %v", err)
		return nil, dealManagerError(err)
	}
	// 5 调用JM创建任务 如成功 更新状态为Start
	if _, err := external.SubmitJob(ctx); err != nil {
		zap.S().Errorf("submit job failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateTrainTaskFailed, "failed to create %s: %v", req.GetJobType(), err)
	}
	// 6 返回成功
	zap.S().Infof("task %s with ID %v created successfully", req.GetJobType(), jobID)
	batchJobEntity.Status = int32(types.Pending)
	if err := h.batchManager.UpdateBatchJob(ctx, batchJobEntity); err != nil {
		zap.S().Errorf("update train task failed: %v", err)
		return nil, dealManagerError(err)
	}

	return &commonpb.SuccessResponse{}, nil
}

// convertToPBBatchJobDetail 转换BatchJobsEntity为BatchJobDetailResponse
func (h *BatchHandler) convertToPBBatchJobDetail(job *entity.BatchJobsEntity) *pb.BatchJobDetailResponse {
	startTime := ""
	if job.StartTime != nil {
		startTime = job.StartTime.String()
	}

	endTime := ""
	if job.EndTime != nil {
		endTime = job.EndTime.String()
	}

	// 解析JSON字段
	pathConfig := &pb.PathConfig{}
	_ = json.Unmarshal(job.PathConfig, pathConfig)

	datasetsConfig := make([]*pb.ResourceIdentifier, 0)
	_ = json.Unmarshal(job.DatasetsConfig, &datasetsConfig)

	modelConfigs := make([]*pb.ResourceIdentifier, 0)
	_ = json.Unmarshal(job.ModelConfig, &modelConfigs)

	imageConfig := &pb.ResourceIdentifier{}
	_ = json.Unmarshal(job.ImageConfig, imageConfig)

	runtimeConfig := &pb.RuntimeConfig{}
	_ = json.Unmarshal(job.RuntimeConfig, runtimeConfig)

	resourceConfig := make(map[string]*commonpb.ComputingQuotaItem)
	_ = json.Unmarshal(job.ResourceConfig, &resourceConfig)

	return &pb.BatchJobDetailResponse{
		CreatedAt:        job.CreatedAt.String(),
		UpdatedAt:        job.UpdatedAt.String(),
		StartTime:        startTime,
		EndTime:          endTime,
		UserId:           job.UserID,
		UserName:         "", // 数据库中没有该字段
		JobId:            job.JobID.String(),
		ProjectId:        job.ProjectID.String(),
		ProjectName:      "", // 数据库中没有该字段
		OrganizationId:   job.OrganizationID.String(),
		OrganizationName: "", // 数据库中没有该字段
		JobName:          job.JobName,
		Description:      job.Description,
		JobType:          job.JobType,
		PathConfig:       pathConfig,
		DatasetsConfig:   datasetsConfig,
		ModelConfig:      modelConfigs,
		ImageConfig:      imageConfig,
		RuntimeConfig:    runtimeConfig,
		ResourceConfig:   resourceConfig,
		Status:           types.StatusToString(types.State(job.Status)),
		Msg:              job.Msg,
		QueueId:          "", // 数据库中没有该字段
		QueueName:        "", // 数据库中没有该字段
	}
}

// buildListBatchJobsParams 构建查询参数
func (h *BatchHandler) buildListBatchJobsParams(
	req *pb.ListBatchJobsRequest,
	userID int64,
	projectList []types.UUID,
) data.BatchJobListQueryParams {
	params := data.BatchJobListQueryParams{
		BaseQueryParams: data.BaseQueryParams{
			Paging: types.Paging{
				Page:     req.Paging.GetPage(),
				PageSize: req.Paging.GetPageSize(),
			},
			UserID: userID,
			Name:   req.GetJobName(),
		},
		JobType: data.BatchJobsType(req.GetJobType()),
	}

	// 处理状态列表
	if len(req.GetStatus()) > 0 {
		states := make([]int, 0, len(req.GetStatus()))
		for _, status := range req.GetStatus() {
			states = append(states, int(types.ParseState(status)))
		}
		params.BaseQueryParams.States = states
	}

	// 处理项目列表
	if len(projectList) > 0 {
		params.ProjectList = projectList
	}

	return params
}

// convertToPBBatchJobList 转换BatchJobsEntity为BatchJobListResponse
func (h *BatchHandler) convertToPBBatchJobList(job *entity.BatchJobsEntity) *pb.BatchJobListResponse {
	startTime := ""
	if job.StartTime != nil {
		startTime = job.StartTime.String()
	}

	endTime := ""
	if job.EndTime != nil {
		endTime = job.EndTime.String()
	}

	return &pb.BatchJobListResponse{
		CreatedAt:        job.CreatedAt.String(),
		UpdatedAt:        job.UpdatedAt.String(),
		StartTime:        startTime,
		EndTime:          endTime,
		UserId:           job.UserID,
		JobId:            job.JobID.String(),
		UserName:         "", // 数据库中没有该字段
		ProjectId:        job.ProjectID.String(),
		ProjectName:      "", // 数据库中没有该字段
		OrganizationId:   job.OrganizationID.String(),
		OrganizationName: "", // 数据库中没有该字段
		JobName:          job.JobName,
		JobType:          job.JobType,
		Status:           types.StatusToString(types.State(job.Status)),
		QueueId:          "", // 数据库中没有该字段
		QueueName:        "", // 数据库中没有该字段
	}
}

// isBatchJobInFinalState 检查任务是否处于终态
func (h *BatchHandler) isBatchJobInFinalState(status int32) bool {
	// 终态定义：Succeeded 成功, Failed 失败, Canceled 已取消
	// 这里需要根据实际的状态定义来实现
	// 暂时假设 3: Succeeded, 4: Failed, 5: Canceled
	return status == 3 || status == 4 || status == 5
}

// checkCancelPermission 检查是否有取消权限
func (h *BatchHandler) checkCancelPermission(permissions []string) bool {
	// 检查权限数组中是否包含任务取消权限
	for _, perm := range permissions {
		if perm == "batch_job_cancel" || perm == "admin" || perm == "task_cancel" {
			return true
		}
	}
	return false
}

// checkHeaderAndPermission 检查请求头和权限
func checkHeaderAndPermission(ctx context.Context, header *commonpb.Header) error {
	// 1, 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(header, true, true, false, true); err != nil {
		return err
	}

	userID, _, _, traceID := types.GetHeaderInfo(header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	// 2，对project进行通用鉴权
	_, err := external.CheckAuth(ctx)
	if err != nil {
		zap.S().Errorf("check auth failed: %v", err)
		return err
	}

	return nil
}

// buildEntityFromRequest 构建BatchJobsEntity
func buildEntityFromRequest(req *pb.CreateBatchJobRequest, jobID types.UUID) *entity.BatchJobsEntity {
	result := entity.BatchJobsEntity{
		JobID:          jobID,
		UserID:         req.GetHeader().GetUser().GetId(),
		ProjectID:      types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetProjectId()),
		OrganizationID: types.MustParseUUIDContainEmptyStr(req.GetHeader().GetContext().GetOrganizationId()),
		JobName:        req.GetJobName(),
		Description:    req.GetDescription(),
		JobType:        req.JobType,
		Status:         int32(types.Init),
		Version:        1,
	}
	// json格式相关字段转换
	if pathConfig, err := util.ConvertToJSON(req.GetPathConfig()); err == nil {
		result.PathConfig = pathConfig
	}
	if datasetsConfig, err := util.ConvertToJSON(req.GetDatasetsConfig()); err == nil {
		result.DatasetsConfig = datasetsConfig
	}
	if modelConfigs, err := util.ConvertToJSON(req.GetModelConfig()); err == nil {
		result.ModelConfig = modelConfigs
	}
	if imageConfig, err := util.ConvertToJSON(req.GetImageConfig()); err == nil {
		result.ImageConfig = imageConfig
	}
	if runtimeConfig, err := util.ConvertToJSON(req.GetRuntimeConfig()); err == nil {
		result.RuntimeConfig = runtimeConfig
	}
	if resourceConfig, err := util.ConvertToJSON(req.GetResourceConfig()); err == nil {
		result.ResourceConfig = resourceConfig
	}

	return &result
}

// dealManagerError 处理manager返回的错误
func dealManagerError(err error) error {
	var errorCode codes.ErrorCode
	switch {
	case stderrors.Is(err, api.ErrNotFound):
		errorCode = codes.BatchJobNotFound
	default:
		errorCode = codes.BatchJobDBInternalError
	}

	return errors.NewRPCErrorf(errorCode, "failed to get batch job: %v", err)
}
