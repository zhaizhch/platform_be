// Package service 的 sweeper：周期性把超过冷却窗口仍停留在 SUCCESS 的记录自动归档到 COMPLETED。
//
// zzc/fault-rest-scaffold 分支脚手架版本：主循环骨架完整，tick 实际工作仅打日志。
package service

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/faulttolerance/repo"

	"go.uber.org/zap"
)

const (
	// defaultSweeperInterval sweeper 默认扫描间隔。
	defaultSweeperInterval = 1 * time.Minute
	// defaultDebounceWindow 防抖时间窗口：同一节点相同故障类型在此窗口内只处理一次
	defaultDebounceWindow = 15 * time.Minute
)

// sweeper 只关心"SUCCESS -> COMPLETED"这一步的自动归档：
//   - PENDING：流水线仍在处理，不干预；
//   - FAILED ：由重试机制重新驱动，不干预。
type sweeper struct {
	repo       repo.NodeFaultRepoInterface
	staleAfter time.Duration
	interval   time.Duration
}

// newSweeper 构造 sweeper；参数 <=0 时走默认值。
func newSweeper(r repo.NodeFaultRepoInterface, staleAfter, interval time.Duration) *sweeper {
	if interval <= 0 {
		interval = defaultSweeperInterval
	}
	if staleAfter <= 0 {
		staleAfter = defaultDebounceWindow
	}
	return &sweeper{repo: r, staleAfter: staleAfter, interval: interval}
}

// Run 实现 server.Runner 接口；由 platformServer 统一管理生命周期。
func (s *sweeper) Run(ctx context.Context) error {
	zap.S().Infof("faulttolerance sweeper started: interval=%v, staleAfter=%v", s.interval, s.staleAfter)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	s.runOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			zap.S().Info("faulttolerance sweeper stopped")
			return nil
		case <-ticker.C:
			s.runOnce(ctx)
		}
	}
}

// runOnce TODO(zzc): 真正调用 repo.SweepStaleToCompleted 并处理错误退避。
func (s *sweeper) runOnce(parent context.Context) {
	_ = parent
	// TODO: 真正调用 repo.SweepStaleToCompleted 并处理错误退避。
}
