// Package constants holds shared constants for modelrepo.
package constants

import (
	"time"

	commonconfig "gitlab.bjuci.io/platform-be/internal/common/config"
)

// 默认值常量（当未配置或配置非法时回退）
const (
	defaultFailoverScanInterval         = 10 * time.Minute
	defaultDeletingStuckTimeout         = 10 * time.Minute
	defaultImportingStuckGracePeriod    = 10 * time.Minute
	defaultAllocatedStuckTimeout        = 10 * time.Minute
	defaultAllocatingStuckTimeout       = 5 * time.Minute
	defaultImportCommittingStuckTimeout = 10 * time.Minute
	defaultModelNoRevisionGracePeriod   = 5 * time.Minute

	defaultTopRecommendModelLimit           = 3
	defaultRecommendModelLimit              = 30
	defaultMinPlatformRecommendedModelLimit = 1
)

// getConfig 安全获取全局配置（可能为 nil）
func getConfig() *commonconfig.Configuration {
	return commonconfig.GetConfig()
}

// FailoverScanInterval failover daemon 扫描间隔
// - 默认值：10 分钟
// - 可通过配置项 modelrepo.failover_scan_interval 覆盖
func FailoverScanInterval() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.FailoverScanInterval > 0 {
		return cfg.ModelRepo.FailoverScanInterval
	}
	return defaultFailoverScanInterval
}

// DeletingStuckTimeout DELETING 状态的卡顿超时，用于 failover 过滤
// - 默认值：10 分钟
// - 可通过配置项 modelrepo.deleting_stuck_timeout 覆盖
func DeletingStuckTimeout() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.DeletingStuckTimeout > 0 {
		return cfg.ModelRepo.DeletingStuckTimeout
	}
	return defaultDeletingStuckTimeout
}

// ImportingStuckGracePeriod IMPORTING 状态的宽限期，用于 failover 过滤
// - 默认值：10 分钟
// - 可通过配置项 modelrepo.importing_stuck_grace_period 覆盖
func ImportingStuckGracePeriod() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.ImportingStuckGracePeriod > 0 {
		return cfg.ModelRepo.ImportingStuckGracePeriod
	}
	return defaultImportingStuckGracePeriod
}

// AllocatedStuckTimeout ALLOCATED 状态卡住的超时时间
// - 默认值：10 分钟
// - 可通过配置项 modelrepo.allocated_stuck_timeout 覆盖
func AllocatedStuckTimeout() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.AllocatedStuckTimeout > 0 {
		return cfg.ModelRepo.AllocatedStuckTimeout
	}
	return defaultAllocatedStuckTimeout
}

// AllocatingStuckTimeout ALLOCATING 状态卡住的超时时间
// - 默认值：5 分钟
// - 可通过配置项 modelrepo.allocating_stuck_timeout 覆盖
func AllocatingStuckTimeout() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.AllocatingStuckTimeout > 0 {
		return cfg.ModelRepo.AllocatingStuckTimeout
	}
	return defaultAllocatingStuckTimeout
}

// ImportCommittingStuckTimeout IMPORT_COMMITTING 状态卡住的超时时间
// - 默认值：10 分钟
// - 可通过配置项 modelrepo.import_committing_stuck_timeout 覆盖
func ImportCommittingStuckTimeout() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.ImportCommittingStuckTimeout > 0 {
		return cfg.ModelRepo.ImportCommittingStuckTimeout
	}
	return defaultImportCommittingStuckTimeout
}

// ModelNoRevisionGracePeriod Model 没有 revision 的宽限期
// - 默认值：5 分钟
// - 可通过配置项 modelrepo.model_no_revision_grace_period 覆盖
func ModelNoRevisionGracePeriod() time.Duration {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.ModelNoRevisionGracePeriod > 0 {
		return cfg.ModelRepo.ModelNoRevisionGracePeriod
	}
	return defaultModelNoRevisionGracePeriod
}

// TopRecommendModelLimit 首推列表截取条数（topK）
func TopRecommendModelLimit() int {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.TopRecommendModelLimit > 0 {
		return cfg.ModelRepo.TopRecommendModelLimit
	}
	return defaultTopRecommendModelLimit
}

// RecommendModelLimit 一般推荐列表截取条数（topN）
func RecommendModelLimit() int {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.RecommendModelLimit > 0 {
		return cfg.ModelRepo.RecommendModelLimit
	}
	return defaultRecommendModelLimit
}

// MinPlatformRecommendedModelLimit 取消推荐/删除推荐模型时要求至少保留的推荐模型数
func MinPlatformRecommendedModelLimit() int {
	cfg := getConfig()
	if cfg != nil && cfg.ModelRepo.MinPlatformRecommendedModelLimit > 0 {
		return cfg.ModelRepo.MinPlatformRecommendedModelLimit
	}
	return defaultMinPlatformRecommendedModelLimit
}
