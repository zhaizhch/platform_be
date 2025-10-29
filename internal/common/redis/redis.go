// Package redis 提供与Redis相关的通用功能
package redis

import (
	"context"
	"fmt"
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

	// 检查Redis客户端是否为nil
	if client == nil {
		zap.S().Error("Redis client is nil")
		return fmt.Errorf("redis client is not initialized")
	}

	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	// 记录初始连接尝试
	zap.S().
		Infof("Starting to wait for Redis connection (max wait time: %v, check interval: %v)", maxWaitTime, checkInterval)

	// 等待Redis连接就绪
	connected := false
	attempts := 0
	for !connected {
		select {
		case <-timeoutCtx.Done():
			zap.S().Warnf("Timeout waiting for Redis connection to be ready after %d attempts", attempts)
			return timeoutCtx.Err()
		case <-ticker.C:
			// 检查Redis连接是否就绪
			connected = checkRedisConnection(ctx, client, &attempts)
		}
	}

	return nil
}

// checkRedisConnection 检查Redis连接状态
func checkRedisConnection(ctx context.Context, client *redis.Client, attempts *int) bool {
	*attempts++
	// 尝试执行Ping命令检查连接
	zap.S().Debugf("Attempt #%d: Pinging Redis server", *attempts)
	_, err := client.Ping(ctx).Result()
	if err == nil {
		zap.S().Infof("Redis connection is ready after %d attempts", *attempts)
		return true
	}
	// 记录连接失败的详细信息
	zap.S().Warnf("Attempt #%d: Failed to ping Redis server: %v", *attempts, err)
	// 获取Redis客户端的一些基本信息用于调试
	opts := client.Options()
	if opts != nil {
		zap.S().Debugf("Redis connection info - Addr: %s, DB: %d", opts.Addr, opts.DB)
	}

	return false
}

// AcquireLock 获取分布式锁
func AcquireLock(ctx context.Context,
	redisClient *redis.Client,
	lockKey string,
	expiry time.Duration,
) (bool, error) {
	// 检查redisClient是否为nil
	if redisClient == nil {
		return false, fmt.Errorf("redis client is not initialized")
	}

	// 记录加锁尝试
	zap.S().Debugf("Attempting to acquire lock: %s with expiry: %v", lockKey, expiry)

	// 使用Redis的SET命令获取锁，带有NX（不存在时设置）和EX（过期时间）选项
	result := redisClient.SetNX(ctx, lockKey, "locked", expiry)
	if result.Err() != nil {
		zap.S().Errorf("Failed to acquire lock %s: %v", lockKey, result.Err())
		return false, result.Err()
	}

	acquired := result.Val()
	if acquired {
		zap.S().Infof("Successfully acquired lock: %s", lockKey)
	} else {
		zap.S().Infof("Failed to acquire lock: %s - already locked", lockKey)
	}

	return acquired, nil
}

// RequireFailover 检测是否需要执行故障转移
func RequireFailover(ctx context.Context,
	redisClient *redis.Client,
	lockKey string,
	expiry time.Duration,
) (bool, error) {
	// 等待服务完全启动，改为基于Redis连接健康检查的等待机制
	// 使用公共的Redis等待函数
	zap.S().Infof("Waiting for Redis connection to be ready for failover (lock key: %s)", lockKey)
	err := WaitForRedis(ctx,
		redisClient, 30*time.Second, 1*time.Second)
	if err != nil {
		zap.S().Warnf("Failed to wait for Redis connection to be ready for failover: %v", err)
		return false, err
	}

	// 获取分布式锁
	zap.S().Infof("Attempting to acquire failover lock: %s", lockKey)
	locked, err := AcquireLock(ctx, redisClient, lockKey, expiry) // 10分钟过期时间
	if err != nil {
		zap.S().Errorf("Failed to acquire failover lock: %v", err)
		return false, err
	}

	if !locked {
		zap.S().Info("Another instance is handling failover, skipping")
		return false, nil
	}

	zap.S().Info("Successfully acquired failover lock, proceeding with failover")
	return true, nil
}
