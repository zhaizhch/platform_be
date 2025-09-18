// Package jmclient implements the JM client.
package jmclient

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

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
// - error：如果资源申请合理则返回 nil；如果无权限或检查失败则返回相应错误
func PreCheckQuota(ctx context.Context, h *commonpb.Header, demand *api.ServingResourceDemand) error {
	// TODO - 调用QM的接口，并在需要时转换错误返回
	_, _, _ = ctx, h, demand // 等待实际实现
	return nil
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
// - error：如果任务创建成功则返回 nil；如果无权限或创建失败则返回相应错误
func SubmitJob(ctx context.Context, jobReq *pb.CreateJobRequest) (*types.UUID, error) {
	// TODO - 调用JM的接口，并在需要时转换错误返回
	_, _ = ctx, jobReq // 等待实际实现
	jobID := types.NewUUID()
	return &jobID, nil
}

// StopJobs 停止任务并且删除
//
// 通过调用 JobManager 服务停止任务，并返回任务ID。
//
// 参数：
// - ctx context.Context：上下文，用于传递请求信息和超时控制
// - jobReq *pb.StopJobsRequest：任务详细配置
//
// 返回值：
// - *commonpb.BatchResponse：批量操作结果
// - error：如果操作失败则返回相应错误
func StopJobs(ctx context.Context, jobReq *pb.StopJobsRequest) (*commonpb.BatchResponse, error) {
	// TODO - 调用JM的接口，并在需要时转换错误返回
	_, _ = ctx, jobReq // 等待实际实现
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
// - *commonpb.SuccessResponse：操作结果
// - error：如果操作失败则返回相应错误
func ScaleJob(ctx context.Context, jobReq *pb.ScaleJobRequest) (*commonpb.SuccessResponse, error) {
	// TODO - 调用JM的接口，并在需要时转换错误返回
	_, _ = ctx, jobReq // 等待实际实现
	return &commonpb.SuccessResponse{}, nil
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
func GetJob(ctx context.Context, jobReq *pb.GetJobRequest) (*pb.GetJobResponse, error) {
	// TODO - 调用JM的接口，并在需要时转换错误返回
	_, _ = ctx, jobReq // 等待实际实现
	return &pb.GetJobResponse{}, nil
}
