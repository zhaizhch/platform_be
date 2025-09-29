package client

import (
	"context"
	"fmt"
	"sync"
	"time"

	rescl "gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"gorm.io/gorm"
)

// realExternalClient 统一外部服务客户端的实际实现
//
// 该结构体组合了各个子模块的客户端，提供统一的接口访问。
// 遵循组合优于继承的设计原则，通过组合实现接口的统一。
type realExternalClient struct {
	platformConn *grpc.ClientConn
	db           *gorm.DB

	// QM client相关字段，支持按需连接和自动重连
	qmEndpoint string
	qmConn     *grpc.ClientConn
	fakeQM     bool

	// 重连线程相关字段
	reconnectCtx    context.Context
	reconnectCancel context.CancelFunc
	reconnectWg     sync.WaitGroup
	reconnectOnce   sync.Once
}

// NewExternalClient 创建新的外部服务客户端实例
//
// 现在不再需要QM连接作为启动依赖，QM连接将在需要时按需建立。
// 如果启用了QM功能，会启动一个专门的重连线程来维护连接。
//
// 参数：
// - platformConn: 平台中心的gRPC连接
// - qmEndpoint: QuotaManager服务的端点地址，如果为空则禁用QM功能
// - db: 数据库连接，用于需要数据库访问的外部接口
//
// 返回值：
// - ExternalClient：外部服务客户端接口的实现
func NewExternalClient(platformConn *grpc.ClientConn, qmEndpoint string, db *gorm.DB) ExternalClient {
	client := &realExternalClient{
		platformConn: platformConn,
		db:           db,
		qmEndpoint:   qmEndpoint,
		fakeQM:       qmEndpoint == "",
	}

	// 如果启用了QM功能，启动重连线程并立即尝试建立连接
	if !client.fakeQM {
		client.reconnectCtx, client.reconnectCancel = context.WithCancel(context.Background())
		client.startReconnectThread()
		// 立即尝试建立初始连接
		go client.doReconnect()
	}

	return client
}

// startReconnectThread 启动QM连接重连线程
func (c *realExternalClient) startReconnectThread() {
	c.reconnectWg.Add(1)
	go func() {
		defer c.reconnectWg.Done()

		ticker := time.NewTicker(30 * time.Second) // 每30秒检查一次连接状态
		defer ticker.Stop()

		for {
			select {
			case <-c.reconnectCtx.Done():
				zap.S().Info("QM reconnect thread stopped")
				return
			case <-ticker.C:
				c.checkAndReconnect()
			}
		}
	}()
}

// checkAndReconnect 检查并重连QM连接
func (c *realExternalClient) checkAndReconnect() {
	if c.fakeQM {
		return
	}

	// 如果连接不存在或状态不好，尝试重连
	needReconnect := false
	if c.qmConn == nil {
		needReconnect = true
		zap.S().Debug("QM connection is nil, need to reconnect")
	} else {
		state := c.qmConn.GetState()
		if state != connectivity.Ready && state != connectivity.Idle {
			needReconnect = true
			zap.S().Warnf("QM connection is in bad state: %v, need to reconnect", state)
		}
	}

	if needReconnect {
		c.reconnectOnce.Do(func() {
			go c.doReconnect()
		})
	}
}

// doReconnect 执行重连操作
func (c *realExternalClient) doReconnect() {
	defer func() {
		c.reconnectOnce = sync.Once{} // 重置，允许下次重连
	}()

	// 关闭旧连接
	if c.qmConn != nil {
		_ = c.qmConn.Close()
		c.qmConn = nil
	}

	// 建立新连接
	conn, err := grpc.NewClient(
		c.qmEndpoint,
		grpcdial.GrpcDialOptions(grpcdial.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Errorf("failed to connect to quota manager(%s): %v", c.qmEndpoint, err)
		return
	}

	c.qmConn = conn

	zap.S().Infof("successfully connected to quota manager at %s", c.qmEndpoint)
}

// getQMClient 获取QM客户端，当qmConn为nil时返回错误
func (c *realExternalClient) getQMClient() (qmpb.QuotaManagerServiceClient, error) {
	if c.fakeQM {
		return rescl.FakeQMInstance, nil
	}

	// 当qmConn为nil时，返回错误
	if c.qmConn == nil {
		return nil, fmt.Errorf("quota manager connection is not available")
	}

	// 每次调用时动态生成客户端
	return qmpb.NewQuotaManagerServiceClient(c.qmConn), nil
}

// Close 关闭客户端并清理资源
func (c *realExternalClient) Close() error {
	// 停止重连线程
	if c.reconnectCancel != nil {
		c.reconnectCancel()
		c.reconnectWg.Wait()
	}

	// 关闭QM连接
	if c.qmConn != nil {
		err := c.qmConn.Close()
		if err != nil {
			zap.S().Warnf("failed to close QM connection: %v", err)
		}
		c.qmConn = nil
	}

	zap.S().Info("ExternalClient closed successfully")
	return nil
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
	// 直接调用现有函数，不需要修改 iamclient 包
	return CheckAuth(ctx, h, action, queueID)
}

// CheckPublishAuth 检查用户发布权限
func (c *realExternalClient) CheckPublishAuth(
	ctx context.Context,
	h *common.Header,
	action string,
	param *api.ServingTaskPublishParams,
) error {
	// 直接调用现有函数
	return CheckPublishAuth(ctx, h, action, param)
}

// GetOrgUnitUserTree 获取用户模式下的组织单元树
func (c *realExternalClient) GetOrgUnitUserTree(
	ctx context.Context,
	h *common.Header,
	scopeType types.OwnerType,
) (orgs, projs map[types.UUID]string, err error) {
	// 直接调用现有函数
	return GetOrgUnitUserTree(ctx, h, c.db, scopeType)
}

// ===========================================
// Job & Quota Manager 客户端接口实现
// ===========================================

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
	}
	return SubmitJob(ctx, req)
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
	jobResp, err := GetJob(ctx, req)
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
	}
	_, err := ScaleJob(ctx, req)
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
	}
	_ = taskID // 暂时不使用
	_, err := StopJobs(ctx, req)
	return err
}
