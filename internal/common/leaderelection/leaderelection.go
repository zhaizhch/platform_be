// Package leaderelection provides the leader election functionality.
package leaderelection

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"

	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
)

// Config 选主配置
type Config struct {
	// LockName 锁的名称，用于标识选主资源
	LockName string
	// LockNamespace 锁所在的命名空间
	LockNamespace string
	// Identity 当前实例的唯一标识，通常使用Pod名称
	Identity string
	// LeaseDuration 租约持续时间，非leader等待多久后尝试获取leader
	LeaseDuration time.Duration
	// RenewDeadline leader续约截止时间
	RenewDeadline time.Duration
	// RetryPeriod 重试间隔
	RetryPeriod time.Duration
}

// Manager 选主管理器
type Manager struct {
	config         Config
	resourceClient client.ResourceClientOperation
	elector        *leaderelection.LeaderElector
	isLeader       bool
	callbacks      LeaderCallbacks
}

// LeaderCallbacks 选主回调函数
type LeaderCallbacks struct {
	OnStartedLeading func(context.Context)
	OnStoppedLeading func()
	OnNewLeader      func(identity string)
}

// NewManager 创建选主管理器
func NewManager(
	config Config,
	resourceClient client.ResourceClientOperation,
	callbacks LeaderCallbacks,
) (*Manager, error) {
	if resourceClient == nil {
		return nil, fmt.Errorf("resource client cannot be nil")
	}

	// 设置默认值
	if config.Identity == "" {
		config.Identity = fmt.Sprintf("leader-election-%d", time.Now().Unix())
	}

	if config.LeaseDuration == 0 {
		config.LeaseDuration = 15 * time.Second
	}
	if config.RenewDeadline == 0 {
		config.RenewDeadline = 10 * time.Second
	}
	if config.RetryPeriod == 0 {
		config.RetryPeriod = 2 * time.Second
	}

	manager := &Manager{
		config:         config,
		resourceClient: resourceClient,
		callbacks:      callbacks,
	}

	// 创建选主配置
	leaderElectionConfig := leaderelection.LeaderElectionConfig{
		Lock: &resourcelock.LeaseLock{
			LeaseMeta: metav1.ObjectMeta{
				Name:      config.LockName,
				Namespace: config.LockNamespace,
			},
			Client: resourceClient.GetKubeClient().CoordinationV1(),
			LockConfig: resourcelock.ResourceLockConfig{
				Identity: config.Identity,
			},
		},
		LeaseDuration: config.LeaseDuration,
		RenewDeadline: config.RenewDeadline,
		RetryPeriod:   config.RetryPeriod,
		Callbacks: leaderelection.LeaderCallbacks{
			OnStartedLeading: func(ctx context.Context) {
				manager.isLeader = true
				zap.S().Infof("Started leading: %s", config.Identity)
				if callbacks.OnStartedLeading != nil {
					callbacks.OnStartedLeading(ctx)
				}
			},
			OnStoppedLeading: func() {
				manager.isLeader = false
				zap.S().Infof("Stopped leading: %s", config.Identity)
				if callbacks.OnStoppedLeading != nil {
					callbacks.OnStoppedLeading()
				}
			},
			OnNewLeader: func(identity string) {
				zap.S().Infof("New leader elected: %s", identity)
				if callbacks.OnNewLeader != nil {
					callbacks.OnNewLeader(identity)
				}
			},
		},
		ReleaseOnCancel: true,
	}

	// 创建选主器
	elector, err := leaderelection.NewLeaderElector(leaderElectionConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create leader elector: %w", err)
	}

	manager.elector = elector
	return manager, nil
}

// Run 开始选主过程
func (m *Manager) Run(ctx context.Context) {
	zap.S().Infof("Starting leader election for identity: %s", m.config.Identity)
	m.elector.Run(ctx)
}

// IsLeader 检查当前实例是否为leader
func (m *Manager) IsLeader() bool {
	return m.isLeader
}

// GetLeader 获取当前leader的标识
func (m *Manager) GetLeader() string {
	return m.elector.GetLeader()
}
