// Package metrics provides Prometheus-based health monitoring for inference instances.
package metrics

import (
	"context"
	"fmt"
	"time"

	"github.com/prometheus/client_golang/api"
	v1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"

	"go.uber.org/zap"
)

// InstanceHealth represents the health status of an instance from Prometheus
type InstanceHealth struct {
	WorkloadID string
	InstanceID string
	IsHealthy  bool
	Timestamp  time.Time
}

// PrometheusClient provides methods to query Prometheus
type PrometheusClient struct {
	api      v1.API
	endpoint string
}

// NewPrometheusClient creates a new Prometheus client
func NewPrometheusClient(endpoint string) *PrometheusClient {
	client, err := api.NewClient(api.Config{
		Address: endpoint,
	})
	if err != nil {
		zap.S().Warnw("Failed to create Prometheus client, will use nil client",
			"endpoint", endpoint,
			"error", err,
		)
		return &PrometheusClient{
			api:      nil,
			endpoint: endpoint,
		}
	}

	return &PrometheusClient{
		api:      v1.NewAPI(client),
		endpoint: endpoint,
	}
}

// QueryInstances queries Prometheus for instance health status using the up metric
// query format: up{job="<job>"}
func (c *PrometheusClient) QueryInstances(
	ctx context.Context,
	job string,
) ([]InstanceHealth, error) {
	if job == "" {
		// 如果job为空，不进行健康检查
		return nil, nil
	}

	if c.api == nil {
		return nil, fmt.Errorf("prometheus client not initialized")
	}

	// 构建 PromQL 查询
	query := fmt.Sprintf(`up{job=%q}`, job)

	// 使用 Prometheus API 客户端查询
	result, warnings, err := c.api.Query(ctx, query, time.Time{})
	if err != nil {
		return nil, fmt.Errorf("failed to query Prometheus: %w", err)
	}

	if len(warnings) > 0 {
		zap.S().Warnw("Prometheus query returned warnings",
			"warnings", warnings,
			"job", job,
		)
	}

	// 解析结果
	vector, ok := result.(model.Vector)
	if !ok {
		return nil, fmt.Errorf("unexpected result type: %T, expected Vector", result)
	}

	instances := make([]InstanceHealth, 0, len(vector))
	for _, sample := range vector {
		instance := InstanceHealth{}

		// 提取 workload_id
		if workloadID, ok := sample.Metric["workload_id"]; ok {
			instance.WorkloadID = string(workloadID)
		}

		// 提取 instance_id (可能是 pod 名称或其他标识)
		if instanceID, ok := sample.Metric["instance"]; ok {
			instance.InstanceID = string(instanceID)
		} else if pod, ok := sample.Metric["pod"]; ok {
			instance.InstanceID = string(pod)
		}

		// 解析健康状态值
		// up 指标：1 表示健康，0 表示不健康
		instance.IsHealthy = float64(sample.Value) == 1.0

		// 解析时间戳
		instance.Timestamp = sample.Timestamp.Time()

		instances = append(instances, instance)
	}

	return instances, nil
}

// GetEndpoint 获取 Prometheus 端点地址
func (c *PrometheusClient) GetEndpoint() string {
	return c.endpoint
}
