package client

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbq "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
)

// GetAcceleratorResourceMeta 获取加速卡资源元信息
func (c *realExternalClient) GetAcceleratorResourceMeta(
	ctx context.Context,
	h *common.Header,
	machineModel string,
) (map[string]*types.AcceleratorResourceMeta, error) {
	// 通过platformConn获取QuotaManager客户端
	if c.platformConn == nil {
		return nil, fmt.Errorf("platform connection is not available")
	}

	qmClient := pbcenter.NewQuotaManagerServiceClient(c.platformConn)

	// 调用ListPhysicalMachineModel获取物理机器型号信息
	req := &pbcenter.ListPhysicalMachineModelRequest{
		Header:       h,
		MachineModel: machineModel,
		Paging: &common.PagingRequest{
			Page:     0,
			PageSize: api.AcceleratorCacheSize, // cache大小
		},
	}

	logger := trace.GetLogger(ctx)
	logger.Debugw("[QuotaManager] list physical machine model", "machineModel", machineModel)
	resp, err := qmClient.ListPhysicalMachineModel(ctx, req)
	if err != nil {
		logger.Errorw("[QuotaManager] failed to list physical machine model", "error", err)
		return nil, err
	}

	// 转换返回结果到机型meta信息格式 （因为要提供arch, 需要包含非GPU机型信息）
	result := make(map[string]*types.AcceleratorResourceMeta)
	for _, item := range resp.Items {
		if item.ResourceDetail != nil && item.ResourceDetail.ResourceSpec != nil {
			resourceMeta := &types.AcceleratorResourceMeta{
				AcceleratorModel:        item.AcceleratorModel,
				AcceleratorResourceName: item.ResourceDetail.AcceleratorResourceName,
				DeviceMemResourceName:   item.ResourceDetail.DeviceMemResourceName,
				RDMASharedCount:         item.ResourceDetail.RdmaSharedCount,
				DeviceMemUnitMiB:        int32(item.ResourceDetail.DeviceMemUnitMib), //nolint:gosec // 单设备显存大小
				AcceleratorVendor:       item.ResourceDetail.Vendor,
				HostArch:                item.ResourceDetail.Arch,
			}

			result[item.ResourceDetail.ResourceSpec.MachineModel] = resourceMeta
		}
	}

	return result, nil
}

// PreCheckQuota 预检查计算资源配置的有效性
//
// 通过调用 QuotaManager 服务的预校验在线推理服务的计算资源要求是否合理。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - project *types.UUID：项目ID，为空时检查组织级别权限
//
// 返回值：
// - bool：是否通过预检查
// - error：内部错误
func (c *realExternalClient) PreCheckQuota(
	ctx context.Context,
	h *common.Header,
	demand *api.ServingResourceDemand,
	instanceCount int32,
) (bool, error) {
	logger := trace.GetLogger(ctx)
	// 获取QM客户端
	qmClient, err := c.getQMClient()
	if err != nil {
		logger.Errorw("[QuotaManager] failed to get QM client for quota pre-checking", "error", err)
		return false, err
	}

	// 使用QM客户端调用预检查
	req := &pbq.PreCheckQuotaRequest{
		Header:         h,
		JobQuotaDetail: buildJobQuotaRequest(demand, instanceCount),
	}
	resp, err := qmClient.PreCheckJobQuota(ctx, req)
	if err != nil {
		logger.Errorw("[QuotaManager] failed to pre-check job quota", "error", err)
		return false, err
	}

	if resp == nil {
		err = api.NewErrInternalWithMessage("response is nil")
		logger.Errorw("[QuotaManager] failed to pre-check job quota", "error", err)
		return false, err
	}

	// 检查预检查结果
	if !resp.Pass {
		logger.Errorw("[QuotaManager] quota pre-check failed", "message", resp.Message)
		return false, api.NewErrValidation("quota", resp.Message)
	}

	logger.Debugw("[QuotaManager] quota pre-check passed", "message", resp.Message)
	return true, nil
}

// SubmitJob 转换任务对象并提交给调度器
//
// 通过调用 JobManager 服务提交在线推理服务的任务，并返回任务ID。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - jobReq *pb.CreateJobRequest：任务详细配置
//
// 返回值：
// - *types.UUID：任务ID
// - error：如果任务创建成功则返回 nil；如果无权限或创建失败则返回相应错误
func (c *realExternalClient) SubmitJob(
	ctx context.Context,
	h *common.Header,
	jobReq *SubmitJobRequest,
) (*types.UUID, error) {
	// 获取JobManager客户端
	jmClient, err := c.getJMClient()
	if err != nil {
		return nil, fmt.Errorf("failed to get JobManager client: %w", err)
	}

	req := &pb.CreateJobRequest{
		Header:   h,
		Spec:     buildJobSpec(jobReq),
		Metadata: buildJobMeta(jobReq),
	}

	logger := trace.GetLogger(ctx)
	logger.Debugw("[JobManager] creating job", "workload_id", req.Metadata.WorkloadId, "job_id", req.Metadata.Id)

	resp, err := jmClient.CreateJob(ctx, req)
	if err != nil {
		logger.Errorw("[JobManager] failed to create job", "error", err)
		return nil, err
	}
	if resp.Id != jobReq.Task.JobID.String() {
		logger.Errorw("[JobManager] job ID mismatch", "expected", jobReq.Task.JobID.String(), "actual", resp.Id)
		return nil, fmt.Errorf("received job ID mismatch")
	}

	logger.Infow("[JobManager] job created successfully", "job_id", resp.Id)
	return &jobReq.Task.JobID, nil
}

// StopJobs 停止任务
//
// 通过调用 JobManager 服务停止任务，并返回任务ID。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - jobReq *pb.StopJobsRequest：任务详细配置
//
// 返回值：
// - *common.BatchResponse：批量操作结果
// - error：如果操作失败则返回相应错误
func (c *realExternalClient) StopJobs(ctx context.Context, jobReq *pb.StopJobsRequest) (*common.BatchResponse, error) {
	// 获取JM客户端
	logger := trace.GetLogger(ctx)
	jmClient, err := c.getJMClient()
	if err != nil {
		logger.Errorw("[JobManager] failed to get JM client for job stop", "error", err)
		return nil, err
	}

	// 使用JM客户端调用停止任务
	logger.Debugw("[JobManager] stopping job", "job_id", jobReq.Ids)

	_, err = jmClient.StopJobs(ctx, jobReq)
	if err != nil {
		logger.Errorw("[JobManager] failed to stop job", "job_id", jobReq.Ids, "error", err)
		return nil, err
	}

	logger.Infow("[JobManager] job stopped successfully", "job_id", jobReq.Ids)
	return nil, nil
}

// ScaleJob 扩缩容任务
//
// 通过调用 JobManager 服务扩缩容任务。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - jobReq *pb.ScaleJobRequest：扩缩容请求配置
//
// 返回值：
// - *common.SuccessResponse：操作结果
// - error：如果操作失败则返回相应错误
func (c *realExternalClient) ScaleJob(
	ctx context.Context,
	h *common.Header,
	jobReq *SubmitJobRequest,
) error {
	if jobReq == nil || jobReq.Task == nil || jobReq.Task.JobID.IsEmpty() {
		return api.ErrInvalidData
	}

	// 获取JobManager客户端
	jmClient, err := c.getJMClient()
	if err != nil {
		return fmt.Errorf("failed to get JobManager client: %w", err)
	}

	jobID := jobReq.Task.JobID
	req := &pb.ScaleJobRequest{
		Header: h,
		Id:     jobID.String(),
		Spec:   buildJobSpec(jobReq),
	}

	logger := trace.GetLogger(ctx)
	logger.Debugw("[JobManager] scaling job", "job_id", jobID.String())

	_, err = jmClient.ScaleJob(ctx, req)
	if err != nil {
		logger.Errorw("[JobManager] failed to scale job", "job_id", jobID.String(), "error", err)
		return err
	}

	logger.Infow("[JobManager] job scaled successfully", "job_id", jobID.String())
	return nil
}

// GetJob 获取任务
//
// 通过调用 JobManager 服务获取任务信息。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - jobReq *pb.GetJobRequest：获取任务请求配置
//
// 返回值：
// - *pb.GetJobResponse：操作结果
// - error：如果操作失败则返回相应错误
func (c *realExternalClient) GetJob(
	ctx context.Context,
	h *common.Header,
	jobID *types.UUID,
) (*pb.Job, error) {
	// 获取JobManager客户端
	jmClient, err := c.getJMClient()
	if err != nil {
		return nil, fmt.Errorf("failed to get JobManager client: %w", err)
	}

	req := &pb.GetJobRequest{
		Header: h,
		Id:     jobID.String(),
	}

	logger := trace.GetLogger(ctx)
	logger.Debugw("[JobManager] getting job", "job_id", jobID.String())

	jobResp, err := jmClient.GetJob(ctx, req)
	if err != nil {
		logger.Errorw("[JobManager] failed to get job", "job_id", jobID.String(), "error", err)
		return nil, err
	}

	return jobResp.Job, nil
}

// StopJob 停止任务并且删除
//
// 通过调用 JobManager 服务停止任务，并返回任务ID。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - jobReq *pb.StopJobsRequest：任务详细配置
//
// 返回值：
// - *common.BatchResponse：批量操作结果
// - error：如果操作失败则返回相应错误
func (c *realExternalClient) StopJob(
	ctx context.Context,
	h *common.Header,
	jobID *types.UUID,
	taskID *types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugw("[JobManager] stopping job", "job_id", jobID.String(), "task_id", taskID.String())

	// 使用force模式， 不用先stop job
	_, err := c.DeleteJobs(ctx, h, []types.UUID{*taskID}, true)
	if err != nil {
		logger.Errorw("[JobManager] failed to stop job", "job_id", jobID.String(), "error", err)
		return err
	}

	logger.Infow("[JobManager] job stopped successfully", "job_id", jobID.String())
	return nil
}

// DeleteJobs 删除任务
//
// 通过调用 JobManager 服务删除任务。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - workloadIDs []types.UUID：负载ID列表
// - forced bool：是否强制删除
//
// 返回值：
// - error：如果操作失败则返回相应错误
func (c *realExternalClient) DeleteJobs(
	ctx context.Context,
	h *common.Header,
	workloadIDs []types.UUID,
	forced bool,
) (*common.BatchResponse, error) {
	// 获取JM客户端
	logger := trace.GetLogger(ctx)
	jmClient, err := c.getJMClient()
	if err != nil {
		logger.Errorw("[JobManager] failed to get JM client for job delete", "error", err)
		return nil, err
	}

	// 转换workloadIDs为字符串数组
	workloadIDStrs := make([]string, len(workloadIDs))
	for i, id := range workloadIDs {
		workloadIDStrs[i] = id.String()
	}

	req := &pb.DeleteJobsRequest{
		Header:      h,
		WorkloadIds: workloadIDStrs,
		Forced:      forced,
	}

	logger.Debugw("[JobManager] deleting jobs", "workload_ids", workloadIDStrs, "forced", forced)

	return jmClient.DeleteJobs(ctx, req)
}

// ListJobs 查询任务列表
//
// 通过调用 JobManager 服务查询任务列表，支持分页和过滤条件。
// 主要用于主节点启动时同步JM中的推理任务数据。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - h *common.Header：请求头信息，包含用户身份和组织上下文
// - pageSize int32：每页大小，默认1000
// - page int32：页码，从1开始，0表示第一页
//
// 返回值：
// - []*pb.Job：任务列表
// - int64：总记录数，仅在第一次查询时返回
// - error：查询失败时的错误信息
func (c *realExternalClient) ListJobs(
	ctx context.Context,
	h *common.Header,
	pageSize int32,
	page int32,
) ([]*pb.Job, int64, error) {
	// 获取JobManager客户端
	jmClient, err := c.getJMClient()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get JobManager client: %w", err)
	}

	// 设置默认分页大小
	if pageSize <= 0 {
		pageSize = 10000
	}

	// 处理页码：0表示第一页，转换为1
	currentPage := page
	if currentPage <= 0 {
		currentPage = 1
	}

	// 构建请求
	req := &pb.ListJobsRequest{
		Header: h,
		Paging: &common.PagingRequest{
			PageSize: pageSize,
			Page:     currentPage,
		},
		Filters: &pb.JobFilters{
			// 在线服务：推理 + APP（通用 / 开发环境 / 标注工坊）
			WorkloadTypes: []common.WorkloadType{
				common.WorkloadType_INFER,
				common.WorkloadType_APP_GENERAL,
				common.WorkloadType_APP_WORKSPACE,
				common.WorkloadType_APP_LABELSTUDIO,
			},
		},
		ReturnTotal: currentPage <= 1, // 第一次查询时返回总数
	}

	logger := trace.GetLogger(ctx)
	logger.Debugw("[JobManager] fetching serving jobs (infer + app workload types)",
		"pageSize", pageSize,
		"currentPage", currentPage,
		"requestedPage", page,
	)

	// 调用JobManager服务
	resp, err := jmClient.ListJobs(ctx, req)
	if err != nil {
		logger.Errorw("[JobManager] failed to fetch jobs", "error", err)
		return nil, 0, err
	}

	// 获取总数（仅在第一次查询时返回）
	var total int64
	if currentPage == 1 && resp.PagingInfo != nil {
		total = resp.PagingInfo.Total
	}

	logger.Debugw("[JobManager] fetched serving jobs successfully",
		"jobCount", len(resp.Jobs),
		"currentPage", currentPage,
		"total", total,
	)

	return resp.Jobs, total, nil
}
