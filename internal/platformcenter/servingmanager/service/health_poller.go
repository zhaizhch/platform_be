// Package service implements the online inference service.
package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/usecase"

	"github.com/prometheus/common/model"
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

// InstanceHealth represents the health status of an instance from Prometheus
type InstanceHealth struct {
	WorkloadID    string
	InstanceID    string
	JobID         string
	ContainerName string
	IsHealthy     bool
	Timestamp     time.Time
}

// HealthPoller 健康状态轮询器
type HealthPoller struct {
	promClient    *client.PrometheusClient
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
func NewHealthPoller(promClient *client.PrometheusClient,
	taskUsecase usecase.ServingTaskUsecase,
	job string,
	pollingPeriod time.Duration,
) *HealthPoller {
	ctx, cancel := context.WithCancel(context.Background())
	return &HealthPoller{
		promClient:    promClient,
		taskUsecase:   taskUsecase,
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

	// 查询 Prometheus
	vector, err := p.queryPrometheus(ctx)
	if err != nil {
		return
	}
	if len(vector) == 0 {
		return
	}

	// 解析实例
	instances := p.parseInstances(vector)

	// 聚合健康统计数据
	workloadHealth := p.aggregateHealthStats(instances)

	// 更新健康状态
	p.updateHealthStatuses(ctx, workloadHealth)

	zap.S().Debugw("Health poll completed",
		"total_instances", len(instances),
		"workload_job_combinations", len(workloadHealth))
}

// queryPrometheus 查询 Prometheus 获取健康状态数据
func (p *HealthPoller) queryPrometheus(ctx context.Context) (model.Vector, error) {
	query := fmt.Sprintf(`up{job=%q}`, p.job)
	vector, err := p.promClient.Query(ctx, query)
	if err != nil {
		zap.S().Errorw("Failed to query Prometheus for instance health",
			"error", err,
			"job", p.job,
		)
		return nil, err
	}

	if len(vector) == 0 {
		zap.S().Debugw("No instances found in Prometheus query",
			"job", p.job,
		)
	}

	return vector, nil
}

// aggregateHealthStats 按 workload_id + job_id 分组，并按 container_name 统计健康状态
func (p *HealthPoller) aggregateHealthStats(instances []InstanceHealth) map[string]*api.WorkloadHealthInfo {
	workloadHealth := make(map[string]*api.WorkloadHealthInfo)

	for _, instance := range instances {
		key := p.getWorkloadJobKey(instance.WorkloadID, instance.JobID)
		healthInfo := p.getOrCreateHealthInfo(workloadHealth, key, instance.WorkloadID, instance.JobID)

		// 更新总体计数
		p.updateOverallCount(healthInfo, instance.IsHealthy)

		// 按容器名单独计数
		if instance.ContainerName != "" {
			p.updateContainerCount(healthInfo, instance.ContainerName, instance.IsHealthy)
		}
	}

	return workloadHealth
}

// getWorkloadJobKey 生成 workload_id + job_id 的组合 key
func (p *HealthPoller) getWorkloadJobKey(workloadID, jobID string) string {
	return fmt.Sprintf("%s:%s", workloadID, jobID)
}

// getOrCreateHealthInfo 获取或创建健康信息
func (p *HealthPoller) getOrCreateHealthInfo(
	workloadHealth map[string]*api.WorkloadHealthInfo,
	key, workloadID, jobID string,
) *api.WorkloadHealthInfo {
	if _, ok := workloadHealth[key]; !ok {
		workloadHealth[key] = &api.WorkloadHealthInfo{
			WorkloadID:      workloadID,
			JobID:           jobID,
			HealthyCount:    0,
			UnhealthyCount:  0,
			ContainerHealth: make(map[string]*api.ContainerHealthInfo),
		}
	}
	return workloadHealth[key]
}

// updateOverallCount 更新总体健康计数
func (p *HealthPoller) updateOverallCount(healthInfo *api.WorkloadHealthInfo, isHealthy bool) {
	if isHealthy {
		healthInfo.HealthyCount++
	} else {
		healthInfo.UnhealthyCount++
	}
}

// updateContainerCount 更新容器级别的健康计数
func (p *HealthPoller) updateContainerCount(healthInfo *api.WorkloadHealthInfo, containerName string, isHealthy bool) {
	if _, ok := healthInfo.ContainerHealth[containerName]; !ok {
		healthInfo.ContainerHealth[containerName] = &api.ContainerHealthInfo{
			ContainerName:  containerName,
			HealthyCount:   0,
			UnhealthyCount: 0,
		}
	}

	containerInfo := healthInfo.ContainerHealth[containerName]
	if isHealthy {
		containerInfo.HealthyCount++
	} else {
		containerInfo.UnhealthyCount++
	}
}

// updateHealthStatuses 批量更新健康状态
func (p *HealthPoller) updateHealthStatuses(ctx context.Context, workloadHealth map[string]*api.WorkloadHealthInfo) {
	for key, healthInfo := range workloadHealth {
		workloadID, err := types.ParseUUID(healthInfo.WorkloadID)
		if err != nil {
			zap.S().Warnw("Failed to parse workload_id, ignore",
				"key", key,
				"workload_id", healthInfo.WorkloadID,
				"job_id", healthInfo.JobID,
				"error", err)
			continue
		}

		p.logHealthStats(healthInfo)

		// 通过 usecase 层更新健康状态
		if err := p.taskUsecase.UpdateInstanceHealthStatus(
			ctx,
			workloadID,
			healthInfo,
		); err != nil {
			zap.S().Errorw("Failed to update health status",
				"key", key,
				"workload_id", healthInfo.WorkloadID,
				"job_id", healthInfo.JobID,
				"error", err)
			continue
		}
	}
}

// logHealthStats 记录健康统计信息
func (p *HealthPoller) logHealthStats(healthInfo *api.WorkloadHealthInfo) {
	containerStats := make(map[string]map[string]int)
	for containerName, containerInfo := range healthInfo.ContainerHealth {
		containerStats[containerName] = map[string]int{
			"healthy":   containerInfo.HealthyCount,
			"unhealthy": containerInfo.UnhealthyCount,
		}
	}

	zap.S().Debugw("Updating health status for workload+job",
		"workload_id", healthInfo.WorkloadID,
		"job_id", healthInfo.JobID,
		"total_healthy", healthInfo.HealthyCount,
		"total_unhealthy", healthInfo.UnhealthyCount,
		"container_stats", containerStats)
}

// parseInstances 解析 Prometheus 查询结果为 InstanceHealth 列表
// 如果没有 workload_id 或 workload_id 为空，则忽略该实例
func (p *HealthPoller) parseInstances(vector model.Vector) []InstanceHealth {
	instances := make([]InstanceHealth, 0, len(vector))
	for _, sample := range vector {
		instance := InstanceHealth{}

		// 提取 workload_id，如果没有或为空则忽略该实例
		workloadID, ok := sample.Metric["workload_id"]
		if !ok || string(workloadID) == "" {
			continue
		}
		instance.WorkloadID = string(workloadID)
		// 提取 job_id
		if jobID, ok := sample.Metric["job_id"]; ok {
			instance.JobID = string(jobID)
		}
		if instance.JobID == "" {
			continue
		}

		if pod, ok := sample.Metric["pod"]; ok {
			instance.InstanceID = string(pod)
		} else if instanceID, ok := sample.Metric["instance"]; ok {
			instance.InstanceID = string(instanceID)
		}

		// 提取容器名
		if container, ok := sample.Metric["container"]; ok {
			instance.ContainerName = string(container)
		}

		// 解析健康状态值
		// up 指标：1 表示健康，0 表示不健康
		instance.IsHealthy = float64(sample.Value) == 1.0

		// 解析时间戳
		instance.Timestamp = sample.Timestamp.Time()

		instances = append(instances, instance)
	}
	return instances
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

	s.healthPoller = NewHealthPoller(
		client.NewPrometheusClient(client.PrometheusClientConfig{
			Endpoint: cfg.InferCenter.Prometheus.Endpoint,
			Username: cfg.InferCenter.Prometheus.Username,
			Password: cfg.InferCenter.Prometheus.Password,
		}),
		s.taskMgr,
		cfg.InferCenter.Prometheus.Job,
		pollingPeriod,
	)

	return nil
}
