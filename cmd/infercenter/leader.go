package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/leaderelection"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/service"

	"go.uber.org/zap"
)

// leaderElectionManager 管理选主状态和服务
type leaderElectionManager struct {
	isLeader     bool
	mutex        sync.RWMutex
	shutdownChan chan struct{} // 添加退出通道

	inferService  *service.Service
	leaderManager *leaderelection.Manager
}

// Run 实现 server.Runner 接口
func (m *leaderElectionManager) Run(ctx context.Context) error {
	if m.leaderManager != nil {
		zap.S().Info("Starting leader election ...")
		m.leaderManager.Run(ctx)
	}
	return nil
}

// IsLeader 检查当前是否为leader
func (m *leaderElectionManager) IsLeader() bool {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	return m.isLeader
}

// setLeaderStatus 设置leader状态
func (m *leaderElectionManager) setLeaderStatus(isLeader bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	// 记录状态变化
	oldStatus := m.isLeader
	if oldStatus == isLeader {
		return // 状态没有变化
	}

	// 更新状态
	m.isLeader = isLeader

	// 更新服务的leader状态
	m.inferService.SetLeaderStatus(isLeader)

	// 根据状态变化执行相应操作
	if isLeader {
		m.handleBecomeLeader()
	} else {
		m.handleBecomeFollower()
	}
}

// getSyncTimeout 获取数据同步超时时间
func (m *leaderElectionManager) getSyncTimeout() time.Duration {
	// 从配置中获取超时时间，如果配置不存在则使用默认值
	cfg := config.GetConfig()
	if cfg != nil && cfg.InferCenter.DataRecovery.SyncTimeout > 0 {
		return cfg.InferCenter.DataRecovery.SyncTimeout
	}
	// 默认60秒
	return 60 * time.Second
}

// getMQConsumerRetryConfig 获取MQ消费者重试配置
func (m *leaderElectionManager) getMQConsumerRetryConfig() (int, time.Duration) {
	cfg := config.GetConfig()
	if cfg != nil {
		maxRetries := cfg.InferCenter.DataRecovery.MQConsumer.MaxRetries
		retryInterval := cfg.InferCenter.DataRecovery.MQConsumer.RetryInterval
		if maxRetries > 0 && retryInterval > 0 {
			return maxRetries, retryInterval
		}
	}
	// 默认配置：重试6次，间隔5秒
	return 6, 5 * time.Second
}

// handleBecomeLeader 处理从备变成主的逻辑
func (m *leaderElectionManager) handleBecomeLeader() {
	zap.S().Info("Role changed: Follower -> Leader, starting data reconciliation")

	syncTimeout := m.getSyncTimeout()
	ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
	defer cancel()

	startTime := time.Now()
	zap.S().Info("[recover] Starting data recovery process for leader node")
	if err := m.inferService.SyncDataFromJobManager(ctx); err != nil {
		zap.S().Errorf("Failed to sync JM data and initialize FSM after role change: %v, exiting immediately", err)
		go func() {
			time.Sleep(100 * time.Millisecond)
			os.Exit(99)
		}()
		return
	}
	duration := time.Since(startTime)
	zap.S().Infow("[recover] Data recovery process completed successfully",
		"duration", duration.String(),
	)

	zap.S().Info("Starting MQ consumer")
	if err := m.startMQConsumerWithRetry(); err != nil {
		zap.S().Errorf("Failed to start MQ consumer after retries: %v, exiting immediately", err)
		go func() {
			time.Sleep(100 * time.Millisecond)
			os.Exit(99)
		}()
		return
	}

	zap.S().Info("Starting health poller")
	if err := m.inferService.StartHealthPoller(); err != nil {
		zap.S().Errorf("Failed to start health poller: %v", err)
	}

	if err := m.inferService.StartStuckSendingHousekeeping(); err != nil {
		zap.S().Errorf("Failed to start stuck-sending housekeeping: %v", err)
	}
}

// handleBecomeFollower 处理从主变成备的逻辑
func (m *leaderElectionManager) handleBecomeFollower() {
	zap.S().Info("Role changed: Leader -> Follower, stopping MQ consumer and shutting down")
	if err := m.inferService.StopStuckSendingHousekeeping(); err != nil {
		zap.S().Errorf("Failed to stop stuck-sending housekeeping: %v", err)
	}
	if err := m.inferService.StopMQConsumer(); err != nil {
		zap.S().Errorf("Failed to stop MQ consumer: %v", err)
	}
	if err := m.inferService.StopHealthPoller(); err != nil {
		zap.S().Errorf("Failed to stop health poller: %v", err)
	}

	select {
	case m.shutdownChan <- struct{}{}:
		zap.S().Info("Shutdown signal sent successfully")
	case <-time.After(5 * time.Second):
		zap.S().Warn("Failed to send shutdown signal within timeout, forcing exit")
		go func() {
			time.Sleep(100 * time.Millisecond)
			os.Exit(0)
		}()
	}
}

// startMQConsumerWithRetry 启动MQ消费者，使用配置的重试参数
func (m *leaderElectionManager) startMQConsumerWithRetry() error {
	maxRetries, retryInterval := m.getMQConsumerRetryConfig()

	for i := 0; i < maxRetries; i++ {
		zap.S().Infow("Attempting to start MQ consumer", "attempt", i+1, "maxRetries", maxRetries)

		if err := m.inferService.StartMQConsumer(); err != nil {
			zap.S().Warnw("Failed to start MQ consumer", "attempt", i+1, "error", err)

			// 如果不是最后一次尝试，等待后重试
			if i < maxRetries-1 {
				zap.S().Infow("Retrying MQ consumer start", "retryIn", retryInterval.String())
				time.Sleep(retryInterval)
				continue
			}

			// 最后一次尝试失败，返回错误
			return err
		}

		// 启动成功
		zap.S().Info("MQ consumer started successfully")
		return nil
	}

	// 这里不应该到达，但为了安全起见
	return fmt.Errorf("MQ consumer failed to start after %d attempts", maxRetries)
}
