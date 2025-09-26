package cache

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
)

type (
	jobCache struct {
		Cache map[types.UUID]*domain.Job
	}
)

var globalJobCache *jobCache

func init() {
	globalJobCache = &jobCache{
		Cache: make(map[types.UUID]*domain.Job),
	}
}

// GetJob 从缓存中获取job
func GetJob(id types.UUID) *domain.Job {
	return globalJobCache.Cache[id]
}

// SetJob 将job加入缓存
func SetJob(job *domain.Job) {
	globalJobCache.Cache[job.ID] = job
}

// UnsetJob 从缓存中移除job
func UnsetJob(job *domain.Job) {
	delete(globalJobCache.Cache, job.ID)
}
