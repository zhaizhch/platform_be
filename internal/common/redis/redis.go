// Package redis 提供与Redis相关的通用功能
package redis

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// WaitForRedis 等待Redis连接就绪
// 该函数会定期检查Redis连接状态，直到连接就绪或超时
func WaitForRedis(ctx context.Context,
	client *redis.Client,
	maxWaitTime time.Duration,
	checkInterval time.Duration,
) error {
	// 创建带超时的上下文
	timeoutCtx, cancel := context.WithTimeout(ctx, maxWaitTime)
	defer cancel()

	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	// 等待Redis连接就绪
	connected := false
	for !connected {
		select {
		case <-timeoutCtx.Done():
			zap.S().Warnf("Timeout waiting for Redis connection to be ready")
			return timeoutCtx.Err()
		case <-ticker.C:
			// 检查Redis连接是否就绪
			if client != nil {
				// 尝试执行Ping命令检查连接
				_, err := client.Ping(ctx).Result()
				if err == nil {
					connected = true
					zap.S().Info("Redis connection is ready")
				}
			}
		}
	}

	return nil
}
