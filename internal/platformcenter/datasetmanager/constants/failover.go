// Package constants holds shared constants for dataset manager.
package constants

import (
	"time"

	commonconfig "gitlab.bjuci.io/platform-be/internal/common/config"
)

// 默认值常量（当未配置或配置非法时回退）
const (
	defaultFailoverScanInterval = 10 * time.Minute
	defaultStuckTimeout         = 10 * time.Minute
	defaultLockExpiration       = 10 * time.Minute
)

// getConfig 安全获取全局配置（可能为 nil）
func getConfig() *commonconfig.Configuration {
	return commonconfig.GetConfig()
}

// FailoverScanInterval failover daemon 扫描间隔
// - 默认值：10 分钟
// - 可通过配置项 dataset.failover.scan_interval 覆盖
func FailoverScanInterval() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.Dataset.Failover.ScanInterval > 0 {
		return cfg.Dataset.Failover.ScanInterval
	}
	return defaultFailoverScanInterval
}

// StuckTimeout 中间状态卡顿超时，用于 failover 过滤
// - 默认值：10 分钟
// - 可通过配置项 dataset.failover.stuck_timeout 覆盖
// - 只处理超过此时间仍处于中间状态的版本
func StuckTimeout() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.Dataset.Failover.StuckTimeout > 0 {
		return cfg.Dataset.Failover.StuckTimeout
	}
	return defaultStuckTimeout
}

// LockExpiration 分布式锁过期时间
// - 默认值：10 分钟
// - 可通过配置项 dataset.failover.lock_expiration 覆盖
func LockExpiration() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.Dataset.Failover.LockExpiration > 0 {
		return cfg.Dataset.Failover.LockExpiration
	}
	return defaultLockExpiration
}
