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
	commonrabbitmq "gitlab.bjuci.io/platform-be/internal/common/mq/rabbitmq"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/imageworker/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	imageworkerpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/imageworker"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	gproto "google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

// workerInternalService 抽象内部服务的核心操作，实现恢复与处理镜像操作的依赖。
type workerInternalService interface {
	RecoverPendingOperations(time.Duration, internalservice.OperationHandler) error
	RecoverRunningOperations(internalservice.OperationHandler) error
	HandleOperation(context.Context, internalservice.OperationType, []byte) error
	HandleSaveJobEvent(context.Context, []byte) error
}

const (
	defaultMaxParallelTasks = 20
	queueCapacityMultiplier = 4
	minQueueCapacity        = 64
	saveJobEventQueueName   = types.QueueName + ".jobmanager.image-save"
)

type operationEnvelope struct {
	OperationType string `json:"operation_type"`
	OperationID   string `json:"operation_id"`
	TraceID       string `json:"trace_id"`
}

type queuedOperation struct {
	payload  []byte
	envelope operationEnvelope
	done     chan error
	source   string
}

type serviceClients struct {
	saveEventMQClient mq.PlatformMQ
	quotaClient       clients.QuotaClient
	jmClient          clients.JobManagerClient
}

// Service 是 ImageWorkerService 的 gRPC 处理器。
type Service struct {
	server.PlatformServiceBase
	imageworkerpb.UnimplementedImageWorkerServiceServer

	// 内部服务
	internalService workerInternalService

	// 消息队列客户端
	mqClient mq.PlatformMQ

	// saveEventMQClient 专用于消费 JobManager IMAGE_SAVE 事件，避免与普通 operation consumer 共享同一 MQ client。
	saveEventMQClient mq.PlatformMQ

	// 任务管理客户端
	jmClient clients.JobManagerClient

	// 配额管理客户端
	quotaClient clients.QuotaClient

	// 用于管理daemon的退出
	wg     sync.WaitGroup
	stopCh chan struct{}

	failoverInterval         time.Duration
	pendingAutoStartInterval time.Duration
	maxParallelTasks         int

	taskQueue chan *queuedOperation
	semaphore chan struct{}

	queueMu           sync.Mutex
	queuedOperations  map[string]struct{}
	runningOperations map[string]struct{}
	waiters           map[string][]chan error
}

var (
	imageRepoFactory       = repositories.NewImageRepository
	operationRepoFactory   = repositories.NewOperationRepository
	quotaClientFactory     = clients.NewQuotaClient
	jmClientFactory        = clients.NewJobManagerClient
	ensureRegistrySecret   = internalservice.EnsureSaveJobRegistrySecret
	internalServiceFactory = func(
		jm clients.JobManagerClient,
		quota clients.QuotaClient,
		image repositories.ImageRepository,
		op repositories.OperationRepository,
	) workerInternalService {
		return internalservice.NewInternalService(jm, quota, image, op)
	}
	secondaryMQClientFactory = func(primary mq.PlatformMQ, cfg *config.Configuration) (mq.PlatformMQ, error) {
		if primary == nil {
			return nil, errors.New("mq client is nil")
		}
		if cfg == nil {
			return nil, errors.New("config is nil")
		}
		if _, ok := primary.(*commonrabbitmq.RabbitMQ); !ok {
			return primary, nil
		}
		return commonrabbitmq.InitRabbitMQ(&cfg.RabbitMQ)
	}
	mqRetryBackoff     = 5 * time.Second
	errServiceStopping = errors.New("image worker service stopping")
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
	centerEndpoint string,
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

	serviceClients, err := initServiceClients(mqClient, cfg, quotaManagerEndpoint, centerEndpoint)
	if err != nil {
		zap.S().Error(err.Error())
		return nil
	}

	failoverInterval, pendingAutoStartInterval, maxParallelTasks := resolveWorkerIntervals(cfg)
	if maxParallelTasks <= 0 {
		maxParallelTasks = defaultMaxParallelTasks
	}

	queueCapacity := maxParallelTasks * queueCapacityMultiplier
	if queueCapacity < minQueueCapacity {
		queueCapacity = minQueueCapacity
	}

	if err := ensureRegistrySecret(); err != nil {
		zap.S().Errorf("failed to ensure image worker registry secret: %v", err)
		if serviceClients.quotaClient != nil {
			_ = serviceClients.quotaClient.Close()
		}
		if serviceClients.jmClient != nil {
			_ = serviceClients.jmClient.Close()
		}
		closeSecondaryMQClient(serviceClients.saveEventMQClient, mqClient)
		return nil
	}

	internalSvc := internalServiceFactory(serviceClients.jmClient, serviceClients.quotaClient, imageRepo, opRepo)

	s := &Service{
		internalService:          internalSvc,
		jmClient:                 serviceClients.jmClient,
		mqClient:                 mqClient,
		saveEventMQClient:        serviceClients.saveEventMQClient,
		quotaClient:              serviceClients.quotaClient,
		stopCh:                   make(chan struct{}),
		failoverInterval:         failoverInterval,
		pendingAutoStartInterval: pendingAutoStartInterval,
		maxParallelTasks:         maxParallelTasks,
		taskQueue:                make(chan *queuedOperation, queueCapacity),
		semaphore:                make(chan struct{}, maxParallelTasks),
		queuedOperations:         make(map[string]struct{}),
		runningOperations:        make(map[string]struct{}),
		waiters:                  make(map[string][]chan error),
	}

	zap.S().Infow(
		"image worker service initialized",
		"failover_interval", failoverInterval,
		"pending_auto_start_interval", pendingAutoStartInterval,
		"max_parallel_tasks", maxParallelTasks,
	)

	s.startDaemons()

	return s
}

func initServiceClients(
	primaryMQClient mq.PlatformMQ,
	cfg *config.Configuration,
	quotaManagerEndpoint string,
	centerEndpoint string,
) (serviceClients, error) {
	clients := serviceClients{}
	cleanup := func() {
		if clients.quotaClient != nil {
			_ = clients.quotaClient.Close()
		}
		if clients.jmClient != nil {
			_ = clients.jmClient.Close()
		}
		closeSecondaryMQClient(clients.saveEventMQClient, primaryMQClient)
	}

	var err error
	clients.saveEventMQClient, err = secondaryMQClientFactory(primaryMQClient, cfg)
	if err != nil {
		return serviceClients{}, fmt.Errorf("failed to create save event mq client: %w", err)
	}

	quotaEndpoint, err := resolveQuotaEndpoint(cfg, quotaManagerEndpoint)
	if err != nil {
		cleanup()
		return serviceClients{}, err
	}

	clients.quotaClient, err = quotaClientFactory(quotaEndpoint)
	if err != nil {
		cleanup()
		return serviceClients{}, fmt.Errorf("failed to create quota manager client: %w", err)
	}

	platformCenterEndpoint, err := resolvePlatformCenterEndpoint(cfg, centerEndpoint)
	if err != nil {
		cleanup()
		return serviceClients{}, err
	}

	clients.jmClient, err = jmClientFactory(platformCenterEndpoint)
	if err != nil {
		cleanup()
		return serviceClients{}, fmt.Errorf("failed to create job manager client: %w", err)
	}

	return clients, nil
}

func closeSecondaryMQClient(secondary mq.PlatformMQ, primary mq.PlatformMQ) {
	if secondary == nil || secondary == primary {
		return
	}
	if err := secondary.Close(); err != nil {
		zap.S().Warnf("failed to close secondary message queue client: %v", err)
	}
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
// - int: 并发任务上限
//
// 处理流程:
// 1. 设置默认的守护间隔
// 2. 若配置提供有效值则替换默认间隔
// 3. 返回最终决定的两个时间间隔
func resolveWorkerIntervals(cfg *config.Configuration) (time.Duration, time.Duration, int) {
	failoverInterval := time.Minute
	pendingAutoStartInterval := 2 * time.Minute
	maxParallelTasks := defaultMaxParallelTasks
	workerCfg := cfg.Image.Worker
	if workerCfg.FailoverScanInterval > 0 {
		failoverInterval = workerCfg.FailoverScanInterval
	}
	if workerCfg.PendingOperationAutoStartAfter > 0 {
		pendingAutoStartInterval = workerCfg.PendingOperationAutoStartAfter
	}
	if workerCfg.MaxParallelTasks > 0 {
		maxParallelTasks = workerCfg.MaxParallelTasks
	}
	return failoverInterval, pendingAutoStartInterval, maxParallelTasks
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
	s.spawn("operation scheduler", s.startOperationScheduler)
	s.spawn("startup failover worker", s.runStartupFailover)
	s.spawn("message queue daemon", s.startMessageQueueDaemon)
	s.spawn("jobmanager image save event daemon", s.startSaveJobEventDaemon)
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

// 参数: 无
//
// 返回值:
// - bool: 是否正在停止的状态
//
// 处理流程:
// 1. 通过非阻塞检测 stopChan 通道是否被关闭判断服务是否处于停止中
func (s *Service) isStopping() bool {
	select {
	case <-s.stopCh:
		return true
	default:
		return false
	}
}

// enqueueAndWait 将操作放入内存队列并等待执行完成。
// 通过阻塞等待执行结果来确保与消息队列 ACK 的生命周期保持一致。
//
// 参数:
// - payload: 操作对应的原始消息体
// - source: 触发来源标识，便于日志排查
//
// 返回值:
// - error: 操作调度或执行过程中的错误，成功时返回 nil
//
// 处理流程:
// 1. 将操作包装为队列元素并入队
// 2. 等待执行结果或服务停止信号
// 3. 返回执行结果给调用方
func (s *Service) enqueueAndWait(payload []byte, source string) error {
	done := make(chan error, 1)
	if err := s.enqueueOperation(payload, source, done); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-s.stopCh:
		return errServiceStopping
	}
}

// enqueueOperation 将操作放入内存中的先来先服务队列。
// 支持同一 OperationID 的去重与等待者复用，避免并发执行。
//
// 参数:
// - payload: 操作的原始消息内容
// - source: 调度来源标识
// - done: 可选的完成通知通道，用于同步等待
//
// 返回值:
// - error: 入队或校验失败时返回错误，成功入队返回 nil
//
// 处理流程:
// 1. 解析消息头部获取操作标识
// 2. 根据当前运行/排队状态决定是否加入等待队列
// 3. 将操作推入缓冲队列，供调度器逐个拉取执行
func (s *Service) enqueueOperation(payload []byte, source string, done chan error) error {
	envelope, err := parseOperationEnvelope(payload)
	if err != nil {
		zap.S().Errorw(
			"failed to parse operation envelope",
			"error", err,
		)
		return err
	}

	if s.isStopping() {
		return errServiceStopping
	}

	cloned := append([]byte(nil), payload...)
	op := &queuedOperation{
		payload:  cloned,
		envelope: envelope,
		done:     done,
		source:   source,
	}

	s.queueMu.Lock()
	if _, running := s.runningOperations[envelope.OperationID]; running {
		if done != nil {
			s.waiters[envelope.OperationID] = append(s.waiters[envelope.OperationID], done)
		}
		s.queueMu.Unlock()
		zap.S().Infow(
			"operation already running, attaching waiter",
			"operation_id", envelope.OperationID,
			"operation_type", envelope.OperationType,
			"source", source,
		)
		return nil
	}
	if _, queued := s.queuedOperations[envelope.OperationID]; queued {
		if done != nil {
			s.waiters[envelope.OperationID] = append(s.waiters[envelope.OperationID], done)
		}
		s.queueMu.Unlock()
		zap.S().Infow(
			"operation already queued, attaching waiter",
			"operation_id", envelope.OperationID,
			"operation_type", envelope.OperationType,
			"source", source,
		)
		return nil
	}
	s.queuedOperations[envelope.OperationID] = struct{}{}
	s.queueMu.Unlock()

	select {
	case <-s.stopCh:
		s.queueMu.Lock()
		delete(s.queuedOperations, envelope.OperationID)
		s.queueMu.Unlock()
		return errServiceStopping
	case s.taskQueue <- op:
		zap.S().Infow(
			"operation enqueued",
			"operation_id", envelope.OperationID,
			"operation_type", envelope.OperationType,
			"source", source,
		)
		return nil
	}
}

// markOperationRunning 将操作从等待队列移动到运行集中。
//
// 参数:
// - operationID: 当前开始执行的操作 ID
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 从排队集合删除操作记录
// 2. 将操作 ID 标记为运行中
func (s *Service) markOperationRunning(operationID string) {
	s.queueMu.Lock()
	delete(s.queuedOperations, operationID)
	s.runningOperations[operationID] = struct{}{}
	s.queueMu.Unlock()
}

// finishQueuedOperation 在操作执行结束后清理状态。
// 会通知所有等待者并释放运行中的并发令牌。
//
// 参数:
// - op: 已完成的排队操作
// - err: 执行结果
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 从运行集合移除操作 ID，并获取等待者列表
// 2. 将结果返回给主调方及所有等待者
// 3. 释放并发限制信号量
func (s *Service) finishQueuedOperation(op *queuedOperation, err error) {
	if op == nil {
		return
	}

	s.queueMu.Lock()
	delete(s.runningOperations, op.envelope.OperationID)
	waiters := s.waiters[op.envelope.OperationID]
	delete(s.waiters, op.envelope.OperationID)
	s.queueMu.Unlock()

	if op.done != nil {
		select {
		case op.done <- err:
		default:
		}
	}

	for _, waiter := range waiters {
		if waiter == nil {
			continue
		}
		select {
		case waiter <- err:
		default:
		}
	}

	<-s.semaphore
}

// failQueuedOperation 在操作无法入队或执行前终止时清理状态。
//
// 参数:
// - op: 待清理的队列元素
// - err: 错误原因
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 移除排队状态，收集等待者
// 2. 将错误广播给所有等待通道
func (s *Service) failQueuedOperation(op *queuedOperation, err error) {
	if op == nil {
		return
	}

	s.queueMu.Lock()
	delete(s.queuedOperations, op.envelope.OperationID)
	waiters := s.waiters[op.envelope.OperationID]
	delete(s.waiters, op.envelope.OperationID)
	s.queueMu.Unlock()

	if op.done != nil {
		select {
		case op.done <- err:
		default:
		}
	}

	for _, waiter := range waiters {
		if waiter == nil {
			continue
		}
		select {
		case waiter <- err:
		default:
		}
	}
}

// failPendingQueue 将队列中剩余的待执行操作全部标记为失败。
//
// 参数:
// - err: 统一的失败原因，一般为服务停止信号
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 循环消费 taskQueue 中的所有元素
// 2. 对每个元素调用 failQueuedOperation 进行清理
func (s *Service) failPendingQueue(err error) {
	for {
		select {
		case op := <-s.taskQueue:
			s.failQueuedOperation(op, err)
		default:
			return
		}
	}
}

// startOperationScheduler 负责从队列中取出任务，并受限于最大并发度执行。
//
// 参数:
// - 无
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 循环监听 stopCh 与 taskQueue
// 2. 在可用并发度内启动操作执行 goroutine
// 3. 服务停止时清理剩余队列
func (s *Service) startOperationScheduler() {
	defer func() {
		if r := recover(); r != nil {
			zap.S().Errorf("panic recovered in operation scheduler: %v", r)
		}
		zap.S().Info("Operation scheduler exited")
	}()

	zap.S().Info("Operation scheduler started")

	for {
		select {
		case <-s.stopCh:
			s.failPendingQueue(errServiceStopping)
			return
		case op := <-s.taskQueue:
			if op == nil {
				continue
			}
			select {
			case s.semaphore <- struct{}{}:
				s.markOperationRunning(op.envelope.OperationID)
				go s.executeQueuedOperation(op)
			case <-s.stopCh:
				s.failQueuedOperation(op, errServiceStopping)
				s.failPendingQueue(errServiceStopping)
				return
			}
		}
	}
}

// executeQueuedOperation 在独立 goroutine 中执行单个排队任务。
//
// 参数:
// - op: 待执行的队列元素
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 调用 dispatchOperation 执行具体业务逻辑
// 2. 捕获 panic 并转换为错误
// 3. 完成后通知等待者并释放并发资源
func (s *Service) executeQueuedOperation(op *queuedOperation) {
	defer func() {
		if r := recover(); r != nil {
			err := fmt.Errorf("panic recovered while processing operation %s: %v", op.envelope.OperationID, r)
			zap.S().Errorw(
				"operation execution panic",
				"operation_id", op.envelope.OperationID,
				"operation_type", op.envelope.OperationType,
				"source", op.source,
				"panic", r,
			)
			s.finishQueuedOperation(op, err)
		}
	}()

	zap.S().Infow(
		"operation execution started",
		"operation_id", op.envelope.OperationID,
		"operation_type", op.envelope.OperationType,
		"source", op.source,
	)

	err := s.dispatchOperation(op.envelope, op.payload)
	if err != nil {
		zap.S().Errorw(
			"operation execution failed",
			"operation_id", op.envelope.OperationID,
			"operation_type", op.envelope.OperationType,
			"source", op.source,
			"error", err,
		)
	} else {
		zap.S().Infow(
			"operation execution finished",
			"operation_id", op.envelope.OperationID,
			"operation_type", op.envelope.OperationType,
			"source", op.source,
		)
	}
	s.finishQueuedOperation(op, err)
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

	options := s.buildMQConsumptionOptions()
	zap.S().Infow(
		"Message queue consumer options resolved",
		"mode", options.Mode,
		"concurrency", options.Concurrency,
		"prefetch_count", options.PrefetchCount,
	)

	// 将消息推入内部队列，并等待执行结果后再返回，保证ACK与执行状态一致
	handler := func(msg []byte, _ map[string]interface{}) error {
		defer func() {
			if r := recover(); r != nil {
				zap.S().Errorf("panic recovered in message handler: %v", r)
			}
		}()
		zap.S().Infow("Message received from queue", "message_size", len(msg))
		err := s.enqueueAndWait(msg, "mq")
		if err != nil {
			if errors.Is(err, errServiceStopping) {
				zap.S().Infow(
					"message handling interrupted due to service stop",
				)
			} else {
				zap.S().Errorw(
					"message handling failed",
					"error", err,
				)
			}
		}
		return err
	}

	for {
		select {
		case <-s.stopCh:
			zap.S().Info("Message queue daemon stopping due to stop signal before subscribe")
			return
		default:
		}

		if err := s.mqClient.Consume(types.QueueName, handler, options); err != nil {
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

// buildMQConsumptionOptions 根据当前配置构建消息队列消费参数。
// 参数: 无
//
// 返回值:
// - *mq.ConsumptionOptions: 针对批量异步任务配制的消费选项参数
//
// 处理流程:
// 1. 判断并获取最大的并发数额上限
// 2. 根据并行要求配置相关选项并返回打包的设置体
func (s *Service) buildMQConsumptionOptions() *mq.ConsumptionOptions {
	concurrency := s.maxParallelTasks
	if concurrency <= 0 {
		concurrency = defaultMaxParallelTasks
	}

	options := &mq.ConsumptionOptions{
		Mode:        mq.ParallelMode,
		Concurrency: concurrency,
	}
	options.OptimizePrefetchCount()
	return options
}

// startSaveJobEventDaemon 监听 JobManager 的 IMAGE_SAVE 状态事件并异步完成保存收尾。
// 该消费者与镜像操作队列拆分，避免 save 操作在提交成功后继续占用工作协程。
func (s *Service) startSaveJobEventDaemon() {
	defer func() {
		if r := recover(); r != nil {
			zap.S().Errorf("panic recovered in save job event daemon: %v", r)
		}
		zap.S().Info("Save job event daemon exited")
	}()

	options := s.buildMQConsumptionOptions()
	handler := func(msg []byte, _ map[string]interface{}) error {
		defer func() {
			if r := recover(); r != nil {
				zap.S().Errorf("panic recovered in save job event handler: %v", r)
			}
		}()
		return s.processSaveJobEvent(msg)
	}

	for {
		select {
		case <-s.stopCh:
			zap.S().Info("Save job event daemon stopping due to stop signal before subscribe")
			return
		default:
		}

		if err := s.saveEventMQClient.ConsumeTopic(
			saveJobEventQueueName,
			mq.RoutingKeyJobManagerImageSave,
			handler,
			options,
		); err != nil {
			zap.S().Errorf("failed to start save job event consumer: %v", err)
			select {
			case <-s.stopCh:
				zap.S().Info("Save job event daemon stopping due to stop signal")
				return
			case <-time.After(mqRetryBackoff):
				continue
			}
		}

		zap.S().Info("Save job event consumer successfully registered")
		break
	}

	<-s.stopCh
	zap.S().Info("Save job event daemon stopping due to stop signal")
}

func (s *Service) processSaveJobEvent(msg []byte) error {
	var event pbcommon.JobEvent
	if err := gproto.Unmarshal(msg, &event); err != nil {
		return fmt.Errorf("unmarshal save job event: %w", err)
	}
	if event.GetWorkloadType() != pbcommon.WorkloadType_IMAGE_SAVE {
		return nil
	}
	return s.internalService.HandleSaveJobEvent(context.Background(), msg)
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
		func(payload []byte) error {
			err := s.enqueueOperation(payload, "pending_recovery", nil)
			if errors.Is(err, errServiceStopping) {
				return nil
			}
			return err
		},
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

	if err := s.internalService.RecoverRunningOperations(func(payload []byte) error {
		err := s.enqueueOperation(payload, "running_recovery", nil)
		if errors.Is(err, errServiceStopping) {
			return nil
		}
		return err
	}); err != nil {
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
	envelope, err := parseOperationEnvelope(msg)
	if err != nil {
		zap.S().Errorf("Failed to parse message operation_type: %v", err)
		return err
	}
	return s.dispatchOperation(envelope, msg)
}

// parseOperationEnvelope 解析操作消息中的元信息。
// 正规化操作类型与标识，为调度与日志提供统一格式。
//
// 参数:
// - msg: 原始消息体
//
// 返回值:
// - operationEnvelope: 解析后的操作信息
// - error: 解析失败时返回错误
//
// 处理流程:
// 1. 解码 JSON 获取操作类型、ID、TraceID
// 2. 去除多余空格并统一大小写
// 3. 校验必要字段非空
func parseOperationEnvelope(msg []byte) (operationEnvelope, error) {
	var envelope operationEnvelope
	if err := json.Unmarshal(msg, &envelope); err != nil {
		return operationEnvelope{}, err
	}
	envelope.OperationType = strings.ToLower(strings.TrimSpace(envelope.OperationType))
	envelope.OperationID = strings.TrimSpace(envelope.OperationID)
	envelope.TraceID = strings.TrimSpace(envelope.TraceID)
	if envelope.OperationType == "" {
		return operationEnvelope{}, fmt.Errorf("operation_type is required")
	}
	if envelope.OperationID == "" {
		return operationEnvelope{}, fmt.Errorf("operation_id is required")
	}
	return envelope, nil
}

// dispatchOperation 根据操作类型分发处理逻辑。
//
// 参数:
// - envelope: 操作元信息
// - payload: 原始操作消息
//
// 返回值:
// - error: 内部处理失败时返回错误，成功时返回 nil
//
// 处理流程:
// 1. 记录操作上下文日志
// 2. 根据 operation_type 调用内部服务的对应处理函数
// 3. 返回内部处理结果
func (s *Service) dispatchOperation(envelope operationEnvelope, payload []byte) error {
	zap.S().Infow(
		"Processing image worker message",
		"operation_type", envelope.OperationType,
		"operation_id", envelope.OperationID,
		"trace_id", envelope.TraceID,
	)

	ctx := context.Background()

	switch envelope.OperationType {
	case "import":
		if err := s.internalService.HandleOperation(ctx, internalservice.OperationImport, payload); err != nil {
			zap.S().Errorw(
				"Failed to handle import operation",
				"operation_id", envelope.OperationID,
				"trace_id", envelope.TraceID,
				"error", err,
			)
			return err
		}
	case "share":
		if err := s.internalService.HandleOperation(ctx, internalservice.OperationShare, payload); err != nil {
			zap.S().Errorw(
				"Failed to handle share operation",
				"operation_id", envelope.OperationID,
				"trace_id", envelope.TraceID,
				"error", err,
			)
			return err
		}
	case "save":
		if err := s.internalService.HandleOperation(ctx, internalservice.OperationSave, payload); err != nil {
			zap.S().Errorw(
				"Failed to handle save operation",
				"operation_id", envelope.OperationID,
				"trace_id", envelope.TraceID,
				"error", err,
			)
			return err
		}
	case "delete":
		if err := s.internalService.HandleOperation(ctx, internalservice.OperationDelete, payload); err != nil {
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
		return nil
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

	primaryMQClient := s.mqClient
	saveEventMQClient := s.saveEventMQClient

	if s.quotaClient != nil {
		if err := s.quotaClient.Close(); err != nil {
			zap.S().Warnf("failed to close quota client: %v", err)
		}
		s.quotaClient = nil
	}

	if saveEventMQClient != nil && saveEventMQClient != primaryMQClient {
		if err := saveEventMQClient.Close(); err != nil {
			zap.S().Warnf("failed to close save event message queue client: %v", err)
		}
	}

	if primaryMQClient != nil {
		if err := primaryMQClient.Close(); err != nil {
			zap.S().Warnf("failed to close message queue client: %v", err)
		}
	}

	s.mqClient = nil
	s.saveEventMQClient = nil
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
	imageworkerpb.RegisterImageWorkerServiceServer(server, s)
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

// 参数:
// - cfg: 已解析的配置实例
// - override: 通过命令行或其他方式在启动时指定的覆盖值
//
// 返回值:
// - string: 确定好的端点地址
// - error: 当出现无法接受的空值时返回错误
//
// 处理流程:
// 1. 读取配置文件中的原始端点并去除两端空白
// 2. 若存在命令行覆盖则使用覆盖值
// 3. 校验不可为空后直接返回
func resolvePlatformCenterEndpoint(cfg *config.Configuration, override string) (string, error) {
	endpoint := strings.TrimSpace(cfg.Image.Common.Center.CenterEndpoint)
	trimmedOverride := strings.TrimSpace(override)
	if trimmedOverride != "" {
		zap.S().Infow(
			"Overriding platform center endpoint via CLI flag",
			"original", endpoint,
			"override", trimmedOverride,
		)
		endpoint = trimmedOverride
	}

	if endpoint == "" {
		return "", errors.New("job manager(platform center) endpoint is not configured")
	}

	return endpoint, nil
}
