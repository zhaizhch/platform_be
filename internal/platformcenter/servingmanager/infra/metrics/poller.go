package metrics

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/repo"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// HealthPoller 健康状态轮询器
type HealthPoller struct {
	promClient   *PrometheusClient
	db           *gorm.DB
	instanceRepo repo.ServingInstanceRepoInterface
	job          string
	pollingPeriod time.Duration
	isRunning    bool
	mu           sync.RWMutex
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}

// NewHealthPoller 创建健康状态轮询器
func NewHealthPoller(
	db *gorm.DB,
	endpoint string,
	job string,
	pollingPeriod time.Duration,
) *HealthPoller {
	ctx, cancel := context.WithCancel(context.Background())
	return &HealthPoller{
		promClient:    NewPrometheusClient(endpoint),
		db:            db,
		instanceRepo:  repo.NewServingInstanceRepo(),
		job:           job,
		pollingPeriod: pollingPeriod,
		ctx:           ctx,
		cancel:        cancel,
	}
}

// Start 启动健康状态轮询器
func (p *HealthPoller) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.isRunning {
		return nil
	}

	if p.job == "" {
		zap.S().Info("Prometheus job is empty, skipping health poller startup")
		return nil
	}

	p.isRunning = true
	p.wg.Add(1)
	go p.run()

	zap.S().Infow("Health poller started",
		"endpoint", p.promClient.endpoint,
		"job", p.job,
		"pollingPeriod", p.pollingPeriod,
	)
	return nil
}

// Stop 停止健康状态轮询器
func (p *HealthPoller) Stop() error {
	p.mu.Lock()
	if !p.isRunning {
		p.mu.Unlock()
		return nil
	}
	p.isRunning = false
	p.mu.Unlock()

	p.cancel()
	p.wg.Wait()

	zap.S().Info("Health poller stopped")
	return nil
}

// run 运行轮询循环
func (p *HealthPoller) run() {
	defer p.wg.Done()

	ticker := time.NewTicker(p.pollingPeriod)
	defer ticker.Stop()

	// 立即执行一次
	p.pollOnce()

	for {
		select {
		case <-p.ctx.Done():
			return
		case <-ticker.C:
			p.pollOnce()
		}
	}
}

// pollOnce 执行一次轮询
func (p *HealthPoller) pollOnce() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 查询 Prometheus 获取所有实例的健康状态
	instances, err := p.promClient.QueryInstances(ctx, p.job)
	if err != nil {
		zap.S().Errorw("Failed to query Prometheus for instance health",
			"error", err,
			"job", p.job,
		)
		return
	}

	if len(instances) == 0 {
		zap.S().Debugw("No instances found in Prometheus query",
			"job", p.job,
		)
		return
	}

	// 按 workload_id 分组统计健康实例数量
	workloadHealth := make(map[string]*workloadHealthInfo)
	for _, instance := range instances {
		if instance.WorkloadID == "" {
			// 如果没有 workload_id，跳过
			continue
		}

		if _, ok := workloadHealth[instance.WorkloadID]; !ok {
			workloadHealth[instance.WorkloadID] = &workloadHealthInfo{
				workloadID:    instance.WorkloadID,
				healthyCount:  0,
				unhealthyCount: 0,
			}
		}

		if instance.IsHealthy {
			workloadHealth[instance.WorkloadID].healthyCount++
		} else {
			workloadHealth[instance.WorkloadID].unhealthyCount++
		}
	}

	// 更新数据库中的健康状态
	for workloadIDStr, healthInfo := range workloadHealth {
		workloadID, err := types.ParseUUID(workloadIDStr)
		if err != nil {
			zap.S().Warnw("Failed to parse workload_id",
				"workload_id", workloadIDStr,
				"error", err,
			)
			continue
		}

		if err := p.updateHealthStatus(ctx, workloadID, healthInfo); err != nil {
			zap.S().Errorw("Failed to update health status",
				"workload_id", workloadIDStr,
				"error", err,
			)
		}
	}

	zap.S().Debugw("Health poll completed",
		"total_instances", len(instances),
		"workloads_checked", len(workloadHealth),
	)
}

type workloadHealthInfo struct {
	workloadID     string
	healthyCount   int
	unhealthyCount int
}

// updateHealthStatus 更新推理任务的健康状态
func (p *HealthPoller) updateHealthStatus(
	ctx context.Context,
	workloadID types.UUID,
	healthInfo *workloadHealthInfo,
) error {
	// 根据健康实例数量确定整体健康状态
	// 规则：
	// - 如果有健康实例且无不健康实例：健康 (1)
	// - 如果有不健康实例：不健康 (2)
	// - 如果没有任何实例：未知 (0)
	var healthStatus int32 = int32(api.ServingHealthStatusUnknown)

	totalInstances := healthInfo.healthyCount + healthInfo.unhealthyCount
	if totalInstances == 0 {
		healthStatus = int32(api.ServingHealthStatusUnknown)
	} else if healthInfo.unhealthyCount > 0 {
		// 有不健康实例
		if healthInfo.healthyCount > 0 {
			// 部分健康，视为降级
			healthStatus = int32(api.ServingHealthStatusDegraded)
		} else {
			// 全部不健康
			healthStatus = int32(api.ServingHealthStatusUnhealthy)
		}
	} else {
		// 全部健康
		healthStatus = int32(api.ServingHealthStatusHealthy)
	}

	// 更新数据库
	updates := map[string]interface{}{
		"health_status":    healthStatus,
		"last_health_check": time.Now(),
	}

	if err := p.instanceRepo.UpdateStatus(ctx, p.db, workloadID, updates); err != nil {
		return fmt.Errorf("failed to update health status: %w", err)
	}

	zap.S().Debugw("Updated health status",
		"workload_id", workloadID,
		"health_status", healthStatus,
		"healthy_count", healthInfo.healthyCount,
		"unhealthy_count", healthInfo.unhealthyCount,
	)

	return nil
}

// RegisterHealthPoller 注册并启动健康状态轮询器（全局函数，类似 MQ）
var (
	healthPollerInstance *HealthPoller
	healthPollerMu        sync.Mutex
)

// RegisterHealthPoller 注册健康状态轮询器
func RegisterHealthPoller(
	db *gorm.DB,
	cfg *config.Configuration,
) error {
	healthPollerMu.Lock()
	defer healthPollerMu.Unlock()

	if healthPollerInstance != nil {
		return fmt.Errorf("health poller already registered")
	}

	if cfg == nil || cfg.InferCenter.Prometheus.Endpoint == "" {
		zap.S().Info("Prometheus endpoint not configured, skipping health poller registration")
		return nil
	}

	job := cfg.InferCenter.Prometheus.Job
	pollingPeriod := cfg.InferCenter.Prometheus.PollingPeriod
	if pollingPeriod == 0 {
		pollingPeriod = 30 * time.Second // 默认30秒
	}

	healthPollerInstance = NewHealthPoller(
		db,
		cfg.InferCenter.Prometheus.Endpoint,
		job,
		pollingPeriod,
	)

	return nil
}

// StartHealthPoller 启动健康状态轮询器
func StartHealthPoller() error {
	healthPollerMu.Lock()
	defer healthPollerMu.Unlock()

	if healthPollerInstance == nil {
		return fmt.Errorf("health poller not registered")
	}

	return healthPollerInstance.Start()
}

// StopHealthPoller 停止健康状态轮询器
func StopHealthPoller() error {
	healthPollerMu.Lock()
	defer healthPollerMu.Unlock()

	if healthPollerInstance == nil {
		return nil
	}

	err := healthPollerInstance.Stop()
	healthPollerInstance = nil
	return err
}

