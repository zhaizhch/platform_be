// Package service implements the online inference service.
package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/metrics"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"

	"go.uber.org/zap"
)

// HealthPollerConfig 健康状态轮询器配置
type HealthPollerConfig struct {
	TaskUsecase   usecase.ServingTaskUsecase
	Endpoint      string
	Job           string
	PollingPeriod time.Duration
	Username      string
	Password      string
}

// HealthPoller 健康状态轮询器
type HealthPoller struct {
	promClient    *metrics.PrometheusClient
	taskUsecase   usecase.ServingTaskUsecase
	job           string
	pollingPeriod time.Duration
	isRunning     bool
	mu            sync.RWMutex
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
}

// NewHealthPoller 创建健康状态轮询器
func NewHealthPoller(config HealthPollerConfig) *HealthPoller {
	ctx, cancel := context.WithCancel(context.Background())
	return &HealthPoller{
		promClient: metrics.NewPrometheusClient(metrics.PrometheusClientConfig{
			Endpoint: config.Endpoint,
			Username: config.Username,
			Password: config.Password,
		}),
		taskUsecase:   config.TaskUsecase,
		job:           config.Job,
		pollingPeriod: config.PollingPeriod,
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
		"endpoint", p.promClient.GetEndpoint(),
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
				workloadID:     instance.WorkloadID,
				healthyCount:   0,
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
	// 通过 usecase 层更新健康状态
	if err := p.taskUsecase.UpdateInstanceHealthStatus(
		ctx,
		workloadID,
		healthInfo.healthyCount,
		healthInfo.unhealthyCount,
	); err != nil {
		return fmt.Errorf("failed to update health status: %w", err)
	}

	return nil
}

// initHealthPoller 初始化健康状态轮询器
func (s *Service) initHealthPoller(cfg *config.Configuration) error {
	if cfg == nil || cfg.InferCenter.Prometheus.Endpoint == "" {
		zap.S().Info("Prometheus endpoint not configured, skipping health poller initialization")
		return nil
	}

	pollingPeriod := cfg.InferCenter.Prometheus.PollingPeriod
	if pollingPeriod == 0 {
		pollingPeriod = 30 * time.Second // 默认30秒
	}

	s.healthPoller = NewHealthPoller(HealthPollerConfig{
		TaskUsecase:   s.taskMgr,
		Endpoint:      cfg.InferCenter.Prometheus.Endpoint,
		Job:           cfg.InferCenter.Prometheus.Job,
		PollingPeriod: pollingPeriod,
		Username:      cfg.InferCenter.Prometheus.Username,
		Password:      cfg.InferCenter.Prometheus.Password,
	})

	return nil
}

