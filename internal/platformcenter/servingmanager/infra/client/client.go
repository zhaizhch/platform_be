package client

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client/iamclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client/jmclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/client/mmclient"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
)

// realExternalClient 统一外部服务客户端的实际实现
//
// 该结构体组合了各个子模块的客户端，提供统一的接口访问。
// 遵循组合优于继承的设计原则，通过组合实现接口的统一。
type realExternalClient struct {
	// 各个子模块客户端可以在这里添加具体的实现
	// TODO - 需要不同模块的的grpc connection
}

// NewExternalClient 创建新的外部服务客户端实例
//
// 返回一个实现了 ExternalClient 接口的实例，该实例封装了所有外部服务的调用。
// 在实际使用中，可以通过依赖注入的方式将此实例传递给需要调用外部服务的组件。
//
// 返回值：
// - ExternalClient：外部服务客户端接口的实现
func NewExternalClient() ExternalClient {
	return &realExternalClient{}
}

// ===========================================
// IAM 客户端接口实现
// ===========================================

// CheckAuth 检查用户权限
func (c *realExternalClient) CheckAuth(
	ctx context.Context,
	h *common.Header,
	action string,
	queueID *types.UUID,
) error {
	return iamclient.CheckAuth(ctx, h, action, queueID)
}

// CheckPublishAuth 检查用户发布权限
func (c *realExternalClient) CheckPublishAuth(
	ctx context.Context,
	h *common.Header,
	action string,
	param *api.ServingTaskPublishParams,
) error {
	return iamclient.CheckPublishAuth(ctx, h, action, param)
}

// GetOrgUnitUserTree 获取用户模式下的组织单元树
func (c *realExternalClient) GetOrgUnitUserTree(
	ctx context.Context,
	h *common.Header,
	scopeType types.OwnerType,
) (orgs, projs map[types.UUID]string, err error) {
	_ = scopeType
	return iamclient.GetOrgUnitUserTree(ctx, h)
}

// GetOrgUnitMgmtTree 获取管理员模式下的组织单元树
func (c *realExternalClient) GetOrgUnitMgmtTree(
	ctx context.Context,
	h *common.Header,
	scopeType types.OwnerType,
) (orgs, projs map[types.UUID]string, err error) {
	_ = scopeType
	return iamclient.GetOrgUnitMgmtTree(ctx, h)
}

// ===========================================
// Job & Quota Manager 客户端接口实现
// ===========================================

// PreCheckQuota 预检查资源配额
func (c *realExternalClient) PreCheckQuota(
	ctx context.Context,
	h *common.Header,
	demand *api.ServingResourceDemand,
) error {
	return jmclient.PreCheckQuota(ctx, h, demand)
}

// GetAcceleratorResourceMeta 获取加速卡资源元信息
func (c *realExternalClient) GetAcceleratorResourceMeta(
	ctx context.Context,
	h *common.Header,
	machineModel string,
) (map[string]*types.AcceleratorResourceMeta, error) {
	_, _, _ = ctx, h, machineModel

	return nil, nil
}

// SubmitJob 提交任务
func (c *realExternalClient) SubmitJob(
	ctx context.Context,
	h *common.Header,
	jobReq *SubmitJobRequest,
) (*types.UUID, error) {
	req := &pb.CreateJobRequest{
		Header:   h,
		Spec:     buildJobSpec(jobReq),
		Metadata: buildJobMeta(jobReq),
		DryRun:   true, // 先设置成true（不下发k8s），后续再设置成false
	}
	return jmclient.SubmitJob(ctx, req)
}

// GetJob 获取任务详情
func (c *realExternalClient) GetJob(
	ctx context.Context,
	h *common.Header,
	jobID *types.UUID,
	taskID *types.UUID,
) (*pb.Job, error) {
	req := &pb.GetJobRequest{
		Header: h,
		Id:     jobID.String(),
	}
	_ = taskID // 暂时不使用 taskID
	jobResp, err := jmclient.GetJob(ctx, req)
	if err != nil {
		return nil, err
	}
	return jobResp.Job, nil
}

// ScaleJob 扩缩容任务
func (c *realExternalClient) ScaleJob(
	ctx context.Context,
	h *common.Header,
	jobReq *SubmitJobRequest,
) error {
	if jobReq == nil || jobReq.Task == nil || jobReq.Task.JobID.IsEmpty() {
		return api.ErrInvalidData
	}
	jobID := jobReq.Task.JobID
	req := &pb.ScaleJobRequest{
		Header: h,
		Id:     jobID.String(),
		Spec:   buildJobSpec(jobReq),
		DryRun: true, // 先设置成true（不下发k8s），后续再设置成false
	}
	_, err := jmclient.ScaleJob(ctx, req)
	return err
}

// StopJob 停止任务
func (c *realExternalClient) StopJob(
	ctx context.Context,
	h *common.Header,
	jobID *types.UUID,
	taskID *types.UUID,
) error {
	req := &pb.StopJobsRequest{
		Header: h,
		Ids:    []string{jobID.String()},
		DryRun: true, // 先设置成true（不下发k8s），后续再设置成false
	}
	_ = taskID // 暂时不使用
	_, err := jmclient.StopJobs(ctx, req)
	return err
}

// ===========================================
// ModelRepo 客户端接口实现
// ===========================================

// GetModelAndRevision 获取模型和版本信息
func (c *realExternalClient) GetModelAndRevision(
	ctx context.Context,
	h *common.Header,
	model, revision *types.UUID,
) (*api.ModelInfo, error) {
	return mmclient.GetModelAndRevision(ctx, h, model, revision)
}
