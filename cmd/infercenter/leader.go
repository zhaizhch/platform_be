package main

import (
	"context"
	"sync"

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
		// 从备变成主
		zap.S().Info("Role changed: Follower -> Leader, starting MQ consumer")
		if err := m.inferService.StartMQConsumer(); err != nil {
			zap.S().Errorf("Failed to start MQ consumer: %v", err)
		}
	} else {
		// 从主变成备
		zap.S().Info("Role changed: Leader -> Follower, stopping MQ consumer and shutting down")
		if err := m.inferService.StopMQConsumer(); err != nil {
			zap.S().Errorf("Failed to stop MQ consumer: %v", err)
		}
		// 发送退出信号
		select {
		case m.shutdownChan <- struct{}{}:
		default:
		}
	}
}
