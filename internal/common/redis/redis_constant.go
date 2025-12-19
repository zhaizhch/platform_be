// Package redis 包含与 Redis 相关的常量定义
package redis

const (
	// TrainFailoverLockKey 训练服务故障转移分布式锁键
	TrainFailoverLockKey = "train_service_failover_lock"

	// BatchFailoverLockKey 批处理服务故障转移分布式锁键
	BatchFailoverLockKey = "batch_job_service_failover_lock"

	// ModelRepoFailoverLockKey 模型仓库服务故障转移分布式锁键
	ModelRepoFailoverLockKey = "modelrepo_service_failover_lock"
)
