package client

import (
	"context"
	"fmt"
	"strings"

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

	// 转换返回结果到加速卡meta信息格式
	result := make(map[string]*types.AcceleratorResourceMeta)
	for _, item := range resp.Items {
		if item.ResourceDetail != nil && item.ResourceDetail.ResourceSpec != nil &&
			item.ResourceDetail.ResourceSpec.AcceleratorCount > 0 {
			resourceMeta := &types.AcceleratorResourceMeta{
				AcceleratorModel:        item.AcceleratorModel,
				AcceleratorResourceName: item.ResourceDetail.AcceleratorResourceName,
				DeviceMemResourceName:   item.ResourceDetail.DeviceMemResourceName,
				RDMASharedCount:         item.ResourceDetail.RdmaSharedCount,
				DeviceMemUnitMiB:        int32(item.ResourceDetail.DeviceMemUnitMib), //nolint:gosec // 单设备显存大小
			}
			// FIXME - 需要根据资源元信息中的vendor来设置 (QM后续会加入数据库)
			if strings.HasPrefix(item.ResourceDetail.AcceleratorResourceName, types.AccelVendorIluvatar) {
				resourceMeta.AcceleratorVendor = types.AccelVendorIluvatar
			} else {
				resourceMeta.AcceleratorVendor = types.AccelVendorNvidia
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
	_, err = qmClient.PreCheckJobQuota(ctx, req)
	if err != nil {
		logger.Errorw("[QuotaManager] failed to pre-check job quota", "error", err)
		// TODO: 需要根据错误码判断是否是资源不足
		return false, err
	}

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
// - *common.BatchResponse：批量操作结果
// - error：如果操作失败则返回相应错误
func StopJobs(ctx context.Context, jobReq *pb.StopJobsRequest) (*common.BatchResponse, error) {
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
// - *common.SuccessResponse：操作结果
// - error：如果操作失败则返回相应错误
func ScaleJob(ctx context.Context, jobReq *pb.ScaleJobRequest) (*common.SuccessResponse, error) {
	// TODO - 调用JM的接口，并在需要时转换错误返回
	_, _ = ctx, jobReq // 等待实际实现
	return &common.SuccessResponse{}, nil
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
