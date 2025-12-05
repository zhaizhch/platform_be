// Package mq provides message-queue consumers for the serving manager.
package mq

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"

	"go.uber.org/zap"
)

// ServingTaskMsgHandler 消息处理器接口
type ServingTaskMsgHandler interface {
	HandleServingTaskMessage(ctx context.Context, msg []byte, headers map[string]interface{}) error
}

// Consumer MQ消费者管理器
type Consumer struct {
	mqClient      mq.PlatformMQ
	handler       ServingTaskMsgHandler
	queueName     string
	workerNum     int
	prefetchCount int
	isRunning     bool
	mu            sync.RWMutex
	ctx           context.Context
	cancel        context.CancelFunc
}

// NewConsumer 创建MQ消费者
func NewConsumer(
	mqClient mq.PlatformMQ,
	handler ServingTaskMsgHandler,
	queueName string,
	workerNum int,
	prefetchCount int,
) *Consumer {
	ctx, cancel := context.WithCancel(context.Background())
	return &Consumer{
		mqClient:      mqClient,
		handler:       handler,
		queueName:     queueName,
		workerNum:     workerNum,
		prefetchCount: prefetchCount,
		ctx:           ctx,
		cancel:        cancel,
	}
}

// Start 启动MQ消费者
func (c *Consumer) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.isRunning {
		return nil
	}

	// 创建消费选项，支持多worker并行处理
	options := &mq.ConsumptionOptions{
		Mode:             mq.ParallelMode,
		Concurrency:      c.workerNum,
		PrefetchCount:    c.prefetchCount, // 使用配置的预取数量
		MaxRetries:       3,
		RetryDelay:       1000,
		MultiProcessMode: false, // 单进程多worker模式
	}

	// 优化预取数量
	options.OptimizePrefetchCount()

	// 绑定第一个routing key（来自JM的消息）
	err := c.mqClient.ConsumeTopic(
		c.queueName,
		mq.RoutingKeyJobManagerInfer,
		c.messageHandler,
		options,
	)
	if err != nil {
		return err
	}

	// 额外绑定第二个routing key（来自非leader节点的扩缩容操作消息）
	// 使用BindQueue来绑定，因为队列已经通过ConsumeTopic创建和绑定了第一个routing key
	err = c.mqClient.BindQueue(
		c.queueName,
		mq.RoutingKeyServingManagerScaleOperation,
	)
	if err != nil {
		zap.S().Warnw("Failed to bind additional routing key for scale operation, but consumer is still running",
			"queue", c.queueName,
			"routing_key", mq.RoutingKeyServingManagerScaleOperation,
			"error", err,
		)
		// 不返回错误，因为主要的消费者已经启动成功
	} else {
		zap.S().Infow("Successfully bound additional routing key for scale operation",
			"queue", c.queueName,
			"routing_key", mq.RoutingKeyServingManagerScaleOperation,
		)
	}

	c.isRunning = true
	zap.S().Infof("MQ consumer started for queue: %s with %d workers, listening to %s and %s",
		c.queueName, c.workerNum, mq.RoutingKeyJobManagerInfer, mq.RoutingKeyServingManagerScaleOperation)
	return nil
}

// Stop 停止MQ消费者
func (c *Consumer) Stop() error {
	c.mu.Lock()
	if !c.isRunning {
		c.mu.Unlock()
		return nil
	}
	c.isRunning = false
	c.mu.Unlock()

	// 在锁外执行cancel，避免在锁内调用可能阻塞的操作
	c.cancel()
	zap.S().Infof("MQ consumer stopped for queue: %s", c.queueName)
	return nil
}

// IsRunning 检查消费者是否正在运行
func (c *Consumer) IsRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isRunning
}

// messageHandler 内部消息处理函数（支持headers）
func (c *Consumer) messageHandler(msg []byte, headers map[string]interface{}) error {
	// 检查上下文是否已取消
	select {
	case <-c.ctx.Done():
		return c.ctx.Err()
	default:
	}

	// 从配置读取超时时间
	cfg := config.GetConfig()
	timeoutSeconds := cfg.InferCenter.MQConsumer.MessageTimeout
	if timeoutSeconds <= 0 {
		timeoutSeconds = 30 // 默认30秒
	}

	// 创建带超时的上下文，避免消息处理阻塞太久
	ctx, cancel := context.WithTimeout(c.ctx, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()

	// 使用goroutine处理消息，避免阻塞MQ消费者
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				zap.S().Errorw("Message handler panic recovered", "panic", r)
				done <- fmt.Errorf("message handler panic: %v", r)
			}
		}()
		done <- c.handler.HandleServingTaskMessage(ctx, msg, headers)
	}()

	// 等待处理完成或超时
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("message processing timeout after %ds: %w", timeoutSeconds, ctx.Err())
	}
}

// 全局消费者实例，用于管理
var (
	globalConsumer *Consumer
	consumerMu     sync.RWMutex
)

// RegisterServingTaskConsumer 注册ServingTask消费者，从配置文件读取worker数量
func RegisterServingTaskConsumer(
	queueName string,
	mqClient mq.PlatformMQ,
	handler ServingTaskMsgHandler,
) error {
	// 先检查是否有运行中的消费者，避免锁嵌套
	var oldConsumer *Consumer
	consumerMu.RLock()
	if globalConsumer != nil && globalConsumer.IsRunning() {
		oldConsumer = globalConsumer
	}
	consumerMu.RUnlock()

	// 如果有旧消费者，先停止它（在锁外执行，避免死锁）
	if oldConsumer != nil {
		_ = oldConsumer.Stop()
	}

	// 从infer配置读取worker数量
	cfg := config.GetConfig()
	workerNum := cfg.InferCenter.MQConsumer.WorkerNum
	if workerNum <= 0 {
		workerNum = 1 // 默认至少1个worker
	}

	// 从配置读取预取数量，如果未设置则使用默认值
	prefetchCount := cfg.InferCenter.MQConsumer.PrefetchCount
	if prefetchCount <= 0 {
		prefetchCount = workerNum * 2 // 默认预取数量为worker数的2倍
	}

	zap.S().
		Infof("Starting MQ consumer with %d workers and %d prefetch count from infer config", workerNum, prefetchCount)

	// 创建新消费者
	newConsumer := NewConsumer(mqClient, handler, queueName, workerNum, prefetchCount)

	// 启动新消费者
	if err := newConsumer.Start(); err != nil {
		return err
	}

	// 更新全局消费者引用
	consumerMu.Lock()
	globalConsumer = newConsumer
	consumerMu.Unlock()

	return nil
}

// StopServingTaskConsumer 停止ServingTask消费者
func StopServingTaskConsumer() error {
	consumerMu.Lock()
	defer consumerMu.Unlock()

	if globalConsumer != nil {
		return globalConsumer.Stop()
	}
	return nil
}

// IsServingTaskConsumerRunning 检查消费者是否正在运行
func IsServingTaskConsumerRunning() bool {
	consumerMu.RLock()
	defer consumerMu.RUnlock()

	if globalConsumer != nil {
		return globalConsumer.IsRunning()
	}
	return false
}
