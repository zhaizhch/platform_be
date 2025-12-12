// Package client provides common client utilities.
package client

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"time"

	"gitlab.bjuci.io/platform-be/internal/report/helper"

	"github.com/prometheus/client_golang/api"
	v1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"
	"go.uber.org/zap"
)

// PrometheusClient provides methods to query Prometheus
type PrometheusClient struct {
	api      v1.API
	endpoint string
}

// PrometheusClientConfig 配置 Prometheus 客户端
type PrometheusClientConfig struct {
	Endpoint string
	Username string
	Password string
}

// basicAuthRoundTripper wraps an http.RoundTripper and adds Basic Auth
type basicAuthRoundTripper struct {
	username string
	password string
	base     http.RoundTripper
}

// RoundTrip implements http.RoundTripper interface
func (rt *basicAuthRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if rt.username != "" && rt.password != "" {
		auth := rt.username + ":" + rt.password
		encoded := base64.StdEncoding.EncodeToString([]byte(auth))
		req.Header.Set("Authorization", "Basic "+encoded)
	}
	return rt.base.RoundTrip(req)
}

// NewPrometheusClient creates a new Prometheus client
// If username and password are provided in config, Basic Auth will be used
func NewPrometheusClient() *PrometheusClient {
	config := readConfig()

	// 创建带有 Basic Auth 的 HTTP Client（如果需要）
	var roundTripper http.RoundTripper
	if config.Username != "" || config.Password != "" {
		roundTripper = &basicAuthRoundTripper{
			username: config.Username,
			password: config.Password,
			base:     http.DefaultTransport,
		}
	}

	client, err := api.NewClient(api.Config{
		Address:      config.Endpoint,
		RoundTripper: roundTripper,
	})
	if err != nil {
		zap.S().Warnw("Failed to create Prometheus client, will use nil client",
			"endpoint", config.Endpoint,
			"error", err,
		)
		return &PrometheusClient{
			api:      nil,
			endpoint: config.Endpoint,
		}
	}

	return &PrometheusClient{
		api:      v1.NewAPI(client),
		endpoint: config.Endpoint,
	}
}

// Query performs a PromQL query and returns the result as a Vector
func (c *PrometheusClient) Query(
	ctx context.Context,
	query string,
) (model.Vector, error) {
	if c.api == nil {
		return nil, fmt.Errorf("prometheus client not initialized")
	}

	// 使用 Prometheus API 客户端查询
	result, warnings, err := c.api.Query(ctx, query, time.Time{})
	if err != nil {
		return nil, fmt.Errorf("failed to query Prometheus: %w", err)
	}

	if len(warnings) > 0 {
		zap.S().Warnw("Prometheus query returned warnings",
			"warnings", warnings,
			"query", query,
		)
	}

	// 解析结果
	vector, ok := result.(model.Vector)
	if !ok {
		return nil, fmt.Errorf("unexpected result type: %T, expected Vector", result)
	}

	return vector, nil
}

// GetEndpoint 获取 Prometheus 端点地址
func (c *PrometheusClient) GetEndpoint() string {
	return c.endpoint
}

// NewPrometheusAPI returns a new Prometheus API instance with an error if failed
func NewPrometheusAPI() (v1.API, error) {
	config := readConfig()
	apiConfig := api.Config{Address: config.Endpoint}
	if config.Username != "" || config.Password != "" { // Optional Basic authentication
		apiConfig.RoundTripper = &basicAuthRoundTripper{
			username: config.Username,
			password: config.Password,
			base:     http.DefaultTransport,
		}
	}
	client, err := api.NewClient(apiConfig)
	if err != nil {
		return nil, err
	}
	return v1.NewAPI(client), nil
}

func readConfig() *PrometheusClientConfig {
	return helper.Configure[PrometheusClientConfig]("prometheus/client.yaml", "prometheus_client")
}
