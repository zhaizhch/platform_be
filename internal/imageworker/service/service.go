// Package service 包包含 gRPC 服务的处理器实现，将 service 层暴露为 RPC。
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/imageworker/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/imageworker"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// workerInternalService 抽象内部服务的核心操作，实现恢复与处理镜像操作的依赖。
type workerInternalService interface {
	RecoverPendingOperations(time.Duration, internalservice.OperationHandler) error
	RecoverRunningOperations(internalservice.OperationHandler) error
	HandleOperation(context.Context, internalservice.OperationType, []byte) error
}

// Service 是 ImageWorkerService 的 gRPC 处理器。
type Service struct {
	server.PlatformServiceBase
	proto.UnimplementedImageWorkerServiceServer

	// 内部服务
	internalService workerInternalService

	// 消息队列客户端
	mqClient mq.PlatformMQ

	// 配额管理客户端
	quotaClient clients.QuotaClient

	// 用于管理daemon的退出
	wg     sync.WaitGroup
	stopCh chan struct{}

	failoverInterval         time.Duration
	pendingAutoStartInterval time.Duration
}

var (
	imageRepoFactory       = repositories.NewImageRepository
	operationRepoFactory   = repositories.NewOperationRepository
	quotaClientFactory     = clients.NewQuotaClient
	internalServiceFactory = func(
		quota clients.QuotaClient,
		image repositories.ImageRepository,
		op repositories.OperationRepository,
	) workerInternalService {
		return internalservice.NewInternalService(quota, image, op)
	}
	mqRetryBackoff = 5 * time.Second
)

// NewService 创建 Service 实例。
// 初始化镜像仓库与操作仓库，并装配内部服务与消息队列客户端。
//
// 参数:
// - db: 数据库连接实例，供仓库层使用
// - mqClient: 消息队列客户端，用于消费镜像相关任务
// - quotaManagerEndpoint: 命令行覆盖配置中的配额管理端点
//
// 返回值:
// - *Service: 构建完成的服务对象，失败时返回 nil
//
// 处理流程:
// 1. 校验外部依赖是否为空
// 2. 初始化镜像与操作仓库
// 3. 读取配置决定故障恢复间隔
// 4. 启动启动期恢复、消息队列守护和故障恢复守护
func NewService(
	db *gorm.DB,
	mqClient mq.PlatformMQ, // 添加消息队列客户端
	quotaManagerEndpoint string,
) *Service {
	if !validateNewServiceInputs(db, mqClient) {
		return nil
	}

	imageRepo, opRepo, err := newWorkerRepositories(db)
	if err != nil {
		zap.S().Errorf("failed to create repositories: %v", err)
		return nil
	}

	cfg, err := loadImageWorkerConfig()
	if err != nil {
		zap.S().Error(err.Error())
		return nil
	}

	endpoint, err := resolveQuotaEndpoint(cfg, quotaManagerEndpoint)
	if err != nil {
		zap.S().Error(err.Error())
		return nil
	}

	quotaClient, err := quotaClientFactory(endpoint)
	if err != nil {
		zap.S().Errorf("failed to create quota manager client: %v", err)
		return nil
	}

	failoverInterval, pendingAutoStartInterval := resolveWorkerIntervals(cfg)

	internalSvc := internalServiceFactory(quotaClient, imageRepo, opRepo)

	s := &Service{
		internalService:          internalSvc,
		mqClient:                 mqClient,
		quotaClient:              quotaClient,
		stopCh:                   make(chan struct{}),
		failoverInterval:         failoverInterval,
		pendingAutoStartInterval: pendingAutoStartInterval,
	}

	zap.S().Infow(
		"image worker service initialized",
		"failover_interval", failoverInterval,
		"pending_auto_start_interval", pendingAutoStartInterval,
	)

	s.startDaemons()

	return s
}

// validateNewServiceInputs 校验创建 Service 所需的核心依赖是否可用。
// 当数据库或消息队列客户端缺失时记录日志并阻止继续执行。
//
// 参数:
// - db: gorm 数据库实例，应在外部初始化完成
// - mqClient: 消息队列客户端，用于消费镜像任务
//
// 返回值:
// - bool: 依赖满足时为 true，缺失时为 false
//
// 处理流程:
// 1. 检查数据库实例是否为空
// 2. 检查消息队列客户端是否为空
// 3. 校验通过则返回 true，否则记录日志并返回 false
func validateNewServiceInputs(db *gorm.DB, mqClient mq.PlatformMQ) bool {
	if db == nil {
		zap.S().Error("nil gorm.DB passed to NewService")
		return false
	}
	if mqClient == nil {
		zap.S().Warn("mq client is nil")
		return false
	}
	return true
}

// newWorkerRepositories 构建镜像与操作的仓库实例。
// 将数据库句柄封装为仓库实现，供内部服务使用。
//
// 参数:
// - db: 已建立连接的 gorm 数据库实例
//
// 返回值:
// - repositories.ImageRepository: 镜像仓库实现
// - repositories.OperationRepository: 操作仓库实现
// - error: 构建任一仓库失败时返回错误
//
// 处理流程:
// 1. 使用数据库实例创建镜像仓库
// 2. 使用数据库实例创建操作仓库
// 3. 返回仓库实例与可能的错误
func newWorkerRepositories(db *gorm.DB) (repositories.ImageRepository, repositories.OperationRepository, error) {
	imageRepo, err := imageRepoFactory(db)
	if err != nil {
		return nil, nil, fmt.Errorf("create image repository: %w", err)
	}

	opRepo, err := operationRepoFactory(db)
	if err != nil {
		return nil, nil, fmt.Errorf("create operation repository: %w", err)
	}

	return imageRepo, opRepo, nil
}

// loadImageWorkerConfig 读取全局配置实例。
// 确保配置已初始化后返回给调用方。
//
// 参数:
// - 无
//
// 返回值:
// - *config.Configuration: 当前加载的配置实例
// - error: 配置未初始化时返回错误
//
// 处理流程:
// 1. 获取全局配置单例
// 2. 检查配置是否为空
// 3. 成功时返回配置实例，否则返回错误
func loadImageWorkerConfig() (*config.Configuration, error) {
	cfg := config.GetConfig()
	if cfg == nil {
		return nil, errors.New("configuration not initialized")
	}
	return cfg, nil
}

// resolveQuotaEndpoint 确定配额服务的访问端点。
// 支持命令行覆盖配置文件中的默认地址。
//
// 参数:
// - cfg: 已加载的全局配置
// - override: 命令行传入的端点覆盖值
//
// 返回值:
// - string: 选定后的配额服务端点
// - error: 端点缺失时返回错误
//
// 处理流程:
// 1. 读取配置中的默认端点并做裁剪
// 2. 判断命令行覆盖值是否有效，若有效则替换
// 3. 校验最终端点非空，返回端点或错误
func resolveQuotaEndpoint(cfg *config.Configuration, override string) (string, error) {
	endpoint := strings.TrimSpace(cfg.Image.Common.Quota.QuotaManagerEndpoint)
	trimmedOverride := strings.TrimSpace(override)
	if trimmedOverride != "" {
		zap.S().Infow(
			"Overriding quota manager endpoint via CLI flag",
			"original", endpoint,
			"override", trimmedOverride,
		)
		endpoint = trimmedOverride
	}
	if endpoint == "" {
		return "", errors.New("quota manager endpoint is not configured")
	}
	return endpoint, nil
}

// resolveWorkerIntervals 解析工作服务守护的时间间隔参数。
// 根据配置决定故障恢复与挂起操作自动拉起的周期。
//
// 参数:
// - cfg: 已加载的全局配置
//
// 返回值:
// - time.Duration: 故障恢复扫描间隔
// - time.Duration: pending 操作自动拉起间隔
//
// 处理流程:
// 1. 设置默认的守护间隔
// 2. 若配置提供有效值则替换默认间隔
// 3. 返回最终决定的两个时间间隔
func resolveWorkerIntervals(cfg *config.Configuration) (time.Duration, time.Duration) {
	failoverInterval := time.Minute
	pendingAutoStartInterval := 2 * time.Minute
	workerCfg := cfg.Image.Worker
	if workerCfg.FailoverScanInterval > 0 {
		failoverInterval = workerCfg.FailoverScanInterval
	}
	if workerCfg.PendingOperationAutoStartAfter > 0 {
		pendingAutoStartInterval = workerCfg.PendingOperationAutoStartAfter
	}
	return failoverInterval, pendingAutoStartInterval
}

// startDaemons 启动服务内的所有后台守护协程。
// 统一调度不同职责的守护任务，确保在服务构建后立即运行。
//
// 参数:
// - 无
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 启动启动期 failover 协程
// 2. 启动消息队列消费协程
// 3. 启动周期性故障恢复协程
func (s *Service) startDaemons() {
	s.spawn("startup failover worker", s.runStartupFailover)
	s.spawn("message queue daemon", s.startMessageQueueDaemon)
	s.spawn("failover daemon", s.startFailoverDaemon)
}

// spawn 启动命名的后台协程并维护 wait group。
// 为守护任务提供统一的启动入口与日志输出。
//
// 参数:
// - name: 协程名称，用于日志标识
// - fn: 实际执行的协程函数
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 增加 wait group 计数
// 2. 启动 goroutine 并记录启动日志
// 3. 执行传入函数并在结束时释放计数
func (s *Service) spawn(name string, fn func()) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		zap.S().Infow("service goroutine started", "name", name)
		fn()
	}()
}

// startMessageQueueDaemon 监听 MQ 消息并处理异步操作请求。
// 为每条消息包装 panic 保护，确保守护协程稳定运行。
//
// 参数:
// - 无
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 检查停止信号，必要时退出
// 2. 注册带 panic 保护的消息处理器
// 3. 轮询消费队列，发生错误时等待后重试
func (s *Service) startMessageQueueDaemon() {
	// 守护 goroutine 的顶层 panic 保护，避免整个进程因未捕获的 panic 退出
	defer func() {
		if r := recover(); r != nil {
			zap.S().Errorf("panic recovered in message queue daemon: %v", r)
		}
		zap.S().Info("Message queue daemon exited")
	}()

	zap.S().Info("Message queue daemon entering consume loop")

	// 将 processMessage 包装一层，捕获 panic 并记录错误，确保 handler 不会导致消费者 goroutine 退出
	handler := func(msg []byte) error {
		defer func() {
			if r := recover(); r != nil {
				zap.S().Errorf("panic recovered in message handler: %v", r)
			}
		}()
		zap.S().Infow("Message received from queue", "message_size", len(msg))
		return s.processMessage(msg)
	}

	for {
		select {
		case <-s.stopCh:
			zap.S().Info("Message queue daemon stopping due to stop signal before subscribe")
			return
		default:
		}

		if err := s.mqClient.Consume(utils.QueueName, handler); err != nil {
			zap.S().Errorf("failed to start message queue consumer: %v", err)
			select {
			case <-s.stopCh:
				zap.S().Info("Message queue daemon stopping due to stop signal")
				return
			case <-time.After(mqRetryBackoff):
				continue
			}
		}

		zap.S().Info("Message queue consumer successfully registered")
		break
	}

	<-s.stopCh
	zap.S().Info("Message queue daemon stopping due to stop signal")
}

// startFailoverDaemon 周期性触发故障恢复逻辑。
// 通过定时器定期扫描待触发操作，确保 pending 任务被及时拉起。
//
// 参数:
// - 无
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 计算本次扫描间隔
// 2. 在启动时先执行一次 pending 恢复
// 3. 循环等待定时器和停止信号
// 4. 定时触发内部服务的 pending 恢复入口
func (s *Service) startFailoverDaemon() {
	interval := s.failoverInterval
	if interval <= 0 {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	defer func() {
		ticker.Stop()
		if r := recover(); r != nil {
			zap.S().Errorf("panic recovered in failover daemon: %v", r)
		}
		zap.S().Info("Failover daemon exited")
	}()

	zap.S().Infow("Failover daemon started", "interval", interval)

	if err := s.recoverPendingOperations(); err != nil {
		zap.S().Errorf("failover initial pending recovery failed: %v", err)
	}

	for {
		select {
		case <-s.stopCh:
			zap.S().Info("Failover daemon stopping due to stop signal")
			return
		case <-ticker.C:
			zap.S().Info("Failover daemon tick triggered")
			if err := s.recoverPendingOperations(); err != nil {
				zap.S().Errorf("failover recovery iteration failed: %v", err)
			}
		}
	}
}

// recoverPendingOperations 委托内部服务恢复被延迟的 pending 操作。
// 根据配置的等待间隔筛选待处理操作后，通过内部服务回调重放消息。
//
// 参数:
// - 无
//
// 返回值:
// - error: 恢复过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 读取配置中的 pending 自动触发间隔
// 2. 调用内部服务的恢复函数执行筛选与重放
// 3. 返回内部服务的执行结果
func (s *Service) recoverPendingOperations() error {
	zap.S().Infow(
		"Service layer triggering pending recovery",
		"pending_auto_start_interval", s.pendingAutoStartInterval,
	)
	err := s.internalService.RecoverPendingOperations(
		s.pendingAutoStartInterval,
		internalservice.OperationHandler(s.processMessage),
	)
	if err != nil {
		zap.S().Errorf("Service layer pending recovery failed: %v", err)
	} else {
		zap.S().Info("Service layer pending recovery completed")
	}
	return err
}

// runStartupFailover 在服务启动时执行一次，用于恢复 running 状态的操作。
// 通过内部服务重放运行中任务，避免异常重启导致的状态丢失。
//
// 参数:
// - 无
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 捕获潜在 panic，防止启动阶段崩溃
// 2. 调用内部服务的运行中任务恢复逻辑
// 3. 将失败信息输出到日志
func (s *Service) runStartupFailover() {
	defer func() {
		if r := recover(); r != nil {
			zap.S().Errorf("panic recovered in startup failover: %v", r)
		}
	}()

	zap.S().Info("Service layer startup failover triggered")

	if err := s.internalService.RecoverRunningOperations(
		internalservice.OperationHandler(s.processMessage),
	); err != nil {
		zap.S().Errorf("startup failover: %v", err)
	}
	zap.S().Info("Service layer startup failover finished")
}

// processMessage 处理从消息队列接收到的消息。
// 解析操作类型后将消息委托给内部服务执行具体逻辑。
//
// 参数:
// - msg: 原始 MQ 消息体，JSON 序列化的操作负载
//
// 返回值:
// - error: 处理过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 解析 payload 获取操作类型
// 2. 根据类型调用内部服务对应的 handler
// 3. 将执行结果返回给调用方
func (s *Service) processMessage(msg []byte) error {
	// 先解析 operation_type 再分支处理具体消息类型
	var envelope struct {
		OperationType string `json:"operation_type"`
		OperationID   string `json:"operation_id"`
		TraceID       string `json:"trace_id"`
	}
	if err := json.Unmarshal(msg, &envelope); err != nil {
		zap.S().Errorf("Failed to parse message operation_type: %v", err)
		return err
	}
	zap.S().Infow(
		"Processing image worker message",
		"operation_type", envelope.OperationType,
		"operation_id", envelope.OperationID,
		"trace_id", envelope.TraceID,
	)

	ctx := context.Background()

	switch envelope.OperationType {
	case "import":
		if err := s.internalService.HandleOperation(ctx, internalservice.OperationImport, msg); err != nil {
			zap.S().Errorw(
				"Failed to handle import operation",
				"operation_id", envelope.OperationID,
				"trace_id", envelope.TraceID,
				"error", err,
			)
			return err
		}
	case "share":
		if err := s.internalService.HandleOperation(ctx, internalservice.OperationShare, msg); err != nil {
			zap.S().Errorw(
				"Failed to handle share operation",
				"operation_id", envelope.OperationID,
				"trace_id", envelope.TraceID,
				"error", err,
			)
			return err
		}
	case "delete":
		err := s.internalService.HandleOperation(ctx, internalservice.OperationDelete, msg)
		if err != nil {
			zap.S().Errorw(
				"Failed to handle delete operation",
				"operation_id", envelope.OperationID,
				"trace_id", envelope.TraceID,
				"error", err,
			)
			return err
		}
	default:
		zap.S().Warnw(
			"Unknown operation type",
			"operation_type", envelope.OperationType,
			"operation_id", envelope.OperationID,
			"trace_id", envelope.TraceID,
		)
	}
	zap.S().Infow(
		"Message handled successfully",
		"operation_type", envelope.OperationType,
		"operation_id", envelope.OperationID,
		"trace_id", envelope.TraceID,
	)
	return nil
}

// Close 清理服务运行期资源。
// 在服务退出时关闭守护协程并回收相关资源。
//
// 参数:
// - 无
//
// 返回值:
// - error: 当前无实际错误返回，预留接口一致性
//
// 处理流程:
// 1. 关闭停止信号通道
// 2. 等待所有守护协程退出
// 3. 关闭外部连接
func (s *Service) Close() error {
	zap.S().Info("Service closing initiated")
	close(s.stopCh)
	s.wg.Wait()
	zap.S().Info("Service goroutines stopped")

	if s.quotaClient != nil {
		if err := s.quotaClient.Close(); err != nil {
			zap.S().Warnf("failed to close quota client: %v", err)
		}
		s.quotaClient = nil
	}

	if s.mqClient != nil {
		if err := s.mqClient.Close(); err != nil {
			zap.S().Warnf("failed to close message queue client: %v", err)
		}
		s.mqClient = nil
	}
	return nil
}

// AttachToServer 将 ImageWorkerService 注册到给定的 gRPC 服务器上。
//
// 参数:
// - server: gRPC 服务器实例，用于承载服务
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 调用 proto 生成代码完成服务注册
// 2. 使服务能够被外部 gRPC 客户端访问
func (s *Service) AttachToServer(server *grpc.Server) {
	zap.S().Info("Attaching ImageWorkerService to gRPC server")
	proto.RegisterImageWorkerServiceServer(server, s)
}

// CollectMetrics 返回该服务需要收集的 Prometheus 指标集合。
//
// 参数:
// - 无
//
// 返回值:
// - []prometheus.Collector: 指标收集器切片，当前为空
//
// 处理流程:
// 1. 预留指标暴露接口
// 2. 返回需要注册的指标集合
func (s *Service) CollectMetrics() []prometheus.Collector {
	zap.S().Debug("CollectMetrics called for ImageWorkerService")
	// TODO: 添加服务特定的指标收集器
	return []prometheus.Collector{}
}

// ServiceName 返回服务名，用于服务注册与识别。
//
// 参数:
// - 无
//
// 返回值:
// - string: 服务名称标识
//
// 处理流程:
// 1. 返回静态定义的服务名
func (s *Service) ServiceName() string {
	zap.S().Debug("ServiceName requested for ImageWorkerService")
	return "ImageWorkerService"
}
