// Package metrics provides Prometheus-based health monitoring for inference instances.
package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.uber.org/zap"
)

// PrometheusResponse represents the response from Prometheus API
type PrometheusResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []interface{}      `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// InstanceHealth represents the health status of an instance from Prometheus
type InstanceHealth struct {
	WorkloadID string
	InstanceID string
	IsHealthy  bool
	Timestamp  time.Time
}

// PrometheusClient provides methods to query Prometheus
type PrometheusClient struct {
	endpoint string
	client   *http.Client
}

// NewPrometheusClient creates a new Prometheus client
func NewPrometheusClient(endpoint string) *PrometheusClient {
	return &PrometheusClient{
		endpoint: endpoint,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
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

	// 构建 PromQL 查询
	query := fmt.Sprintf(`up{job="%s"}`, job)
	queryURL := fmt.Sprintf("%s/api/v1/query", c.endpoint)
	params := url.Values{}
	params.Set("query", query)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, queryURL+"?"+params.Encode(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			zap.S().Warnw("Failed to close response body", "error", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("prometheus query failed with status %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var promResp PrometheusResponse
	if err := json.Unmarshal(body, &promResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if promResp.Status != "success" {
		return nil, fmt.Errorf("prometheus query returned non-success status: %s", promResp.Status)
	}

	// 解析结果
	instances := make([]InstanceHealth, 0, len(promResp.Data.Result))
	for _, result := range promResp.Data.Result {
		instance := InstanceHealth{}

		// 提取 workload_id
		if workloadID, ok := result.Metric["workload_id"]; ok {
			instance.WorkloadID = workloadID
		}

		// 提取 instance_id (可能是 pod 名称或其他标识)
		if instanceID, ok := result.Metric["instance"]; ok {
			instance.InstanceID = instanceID
		} else if pod, ok := result.Metric["pod"]; ok {
			instance.InstanceID = pod
		}

		// 解析健康状态值
		// Prometheus 返回的 value 格式: [timestamp, "value"]
		if len(result.Value) >= 2 {
			if valueStr, ok := result.Value[1].(string); ok {
				value, err := strconv.ParseFloat(valueStr, 64)
				if err == nil {
					// up 指标：1 表示健康，0 表示不健康
					instance.IsHealthy = value == 1.0
				}
			}

			// 解析时间戳
			if timestampStr, ok := result.Value[0].(string); ok {
				if timestamp, err := strconv.ParseFloat(timestampStr, 64); err == nil {
					instance.Timestamp = time.Unix(int64(timestamp), 0)
				}
			}
		}

		instances = append(instances, instance)
	}

	return instances, nil
}

