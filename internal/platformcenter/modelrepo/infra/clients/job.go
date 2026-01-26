// Package clients 提供与 JobManager 服务交互的客户端工具
package clients

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// JobClient 定义 JobManager 服务客户端接口
type JobClient interface {
	// CheckModelInUse 检查模型是否正在被任务使用
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	// 返回:
	//   - bool: 如果模型正在被使用则返回 true
	//   - error: 错误信息，如果成功则为 nil
	CheckModelInUse(ctx context.Context, header *pbcommon.Header, modelID string) (bool, error)

	// CheckRevisionInUse 检查模型版本是否正在被任务使用
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - modelID: 模型ID
	//   - revisionID: 版本ID
	// 返回:
	//   - bool: 如果版本正在被使用则返回 true
	//   - error: 错误信息，如果成功则为 nil
	CheckRevisionInUse(ctx context.Context, header *pbcommon.Header, modelID, revisionID string) (bool, error)
}

// realJobClient JobManager 服务客户端的实际实现
type realJobClient struct {
	jobManagerClient pbjob.JobManagerServiceClient
}

// NewJobClient 创建新的 JobManager 服务客户端实例
//
// 参数:
//   - jobManagerClient: JobManager 服务的 gRPC 客户端
//
// 返回:
//   - JobClient: JobManager 服务客户端接口的实现
func NewJobClient(jobManagerClient pbjob.JobManagerServiceClient) JobClient {
	return &realJobClient{
		jobManagerClient: jobManagerClient,
	}
}

// buildServiceHeaderForJob 创建带有 service token 的 header，保留原始 header 的 trace 信息以便链路追踪
// 这是一个辅助函数，用于统一 job client 的 header 构建逻辑
// 已废弃：请使用 util.CreateServiceHeaderWithTrace 替代
// Deprecated: Use util.CreateServiceHeaderWithTrace instead
func buildServiceHeaderForJob(ctx context.Context, header *pbcommon.Header) *pbcommon.Header {
	return util.CreateServiceHeaderWithTrace(ctx, header)
}

// CheckModelInUse 检查模型是否正在被任务使用
func (c *realJobClient) CheckModelInUse(
	ctx context.Context,
	header *pbcommon.Header,
	modelID string,
) (bool, error) {
	logger := trace.GetLogger(ctx)

	// 构造分页参数，只需要检查是否存在引用
	paging := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: 1,
	}

	// 调用 ListJobs 函数检查模型是否被引用
	// 不指定 WorkloadType，检查所有类型的任务（训练、推理、微调、批量推理等）
	resp, err := c.listJobs(
		ctx,
		header,
		paging,
		&modelID,
		nil, // refResourceVersionID 设为 nil，只检查模型级别
	)
	if err != nil {
		logger.Error("Failed to list jobs when checking model reference",
			"error", err,
			"model_id", modelID,
		)
		return false, err
	}

	// 如果返回的 jobs 数量大于 0，说明有引用
	hasReference := len(resp.Jobs) > 0
	if hasReference {
		logger.Infof("Model %s is referenced by %d jobs", modelID, len(resp.Jobs))
	}

	return hasReference, nil
}

// CheckRevisionInUse 检查模型版本是否正在被任务使用
func (c *realJobClient) CheckRevisionInUse(
	ctx context.Context,
	header *pbcommon.Header,
	modelID, revisionID string,
) (bool, error) {
	logger := trace.GetLogger(ctx)

	// 构造分页参数，只需要检查是否存在引用
	paging := &pbcommon.PagingRequest{
		Page:     1,
		PageSize: 1,
	}

	// 调用 ListJobs 函数检查版本是否被引用
	// 不指定 WorkloadType，检查所有类型的任务（训练、推理、微调、批量推理等）
	resp, err := c.listJobs(
		ctx,
		header,
		paging,
		&modelID,
		&revisionID, // 同时指定模型ID和版本ID
	)
	if err != nil {
		logger.Error("Failed to list jobs when checking revision reference",
			"error", err,
			"model_id", modelID,
			"revision_id", revisionID,
		)
		return false, err
	}

	// 如果返回的 jobs 数量大于 0，说明有引用
	hasReference := len(resp.Jobs) > 0
	if hasReference {
		logger.Infof("Revision %s of model %s is referenced by %d jobs", revisionID, modelID, len(resp.Jobs))
	}

	return hasReference, nil
}

// listJobs 调用 JobManager 的 ListJobs 接口
// 不指定 WorkloadType，检查所有类型的任务
func (c *realJobClient) listJobs(
	ctx context.Context,
	header *pbcommon.Header,
	paging *pbcommon.PagingRequest,
	refResourceID *string,
	refResourceVersionID *string,
) (*pbjob.ListJobsResponse, error) {
	logger := trace.GetLogger(ctx)

	// 构造筛选条件，不指定 WorkloadType，检查所有类型的任务
	filters := &pbjob.JobFilters{}

	// 设置引用资源ID（如果提供）
	if refResourceID != nil {
		filters.RefResourceId = refResourceID
	}

	// 设置引用资源版本ID（如果提供）
	if refResourceVersionID != nil {
		filters.RefResourceVersionId = refResourceVersionID
	}

	// 只检查非完成态的作业，排除完成态的作业（STOPPED、SUCCEEDED、FAILED、DELETED）
	filters.JobStates = []pbcommon.JobState{
		pbcommon.JobState_PENDING,
		pbcommon.JobState_SCHEDULED,
		pbcommon.JobState_STARTING,
		pbcommon.JobState_RUNNING,
		pbcommon.JobState_STOPPING,
	}

	// 创建带有 service token 的 header，保留原始 header 的 trace 信息以便链路追踪
	serviceHeader := buildServiceHeaderForJob(ctx, header)

	resp, err := c.jobManagerClient.ListJobs(
		ctx,
		&pbjob.ListJobsRequest{
			Header:  serviceHeader,
			Paging:  paging,
			Filters: filters,
		},
	)
	if err != nil {
		logger.Error("ListJobs",
			"error", err,
			"ref_resource_id", refResourceID,
			"ref_resource_version_id", refResourceVersionID,
		)
		return nil, commonerrors.NewRPCErrorf(
			codes.ModelRepoFailOnDBOperations,
			"job-manager: failed to list jobs: %v",
			err,
		)
	}

	logger.Info("ListJobs",
		"ref_resource_id", refResourceID,
		"ref_resource_version_id", refResourceVersionID,
		"job_count", len(resp.Jobs),
	)

	return resp, nil
}
