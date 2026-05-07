// Package cache 实现了任务的本地缓存
package cache

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"

	"go.uber.org/zap"
)

type (
	jobCache struct {
		Lock sync.Mutex
		// Jobs 任务
		Jobs map[types.UUID]*domain.Job
	}
)

var globalJobCache *jobCache

// Init 初始化
func Init() {
	globalJobCache = &jobCache{
		Jobs: make(map[types.UUID]*domain.Job),
	}

	jobs, err := repo.JobRepo.ListAllJobs(context.Background(), repo.DB())
	if err != nil {
		panic(fmt.Sprintf("cache.Init panic: %v", err))
	}
	for _, job := range jobs {
		// 加载缓存
		SetJob(job)
	}

	zap.S().Info("cache.Init synced")
}

// GetAllJobs 获取所有任务
func GetAllJobs() map[types.UUID]*domain.Job {
	return globalJobCache.Jobs
}

// GetSortedJobs 获取按创建时间排序的所有任务
func GetSortedJobs() []*domain.Job {
	jobs := make([]*domain.Job, 0, len(globalJobCache.Jobs))
	for _, job := range globalJobCache.Jobs {
		jobs = append(jobs, job)
	}
	slices.SortStableFunc(jobs, func(a, b *domain.Job) int {
		if a.CreatedAt.Before(b.CreatedAt) {
			return -1
		} else if a.CreatedAt.After(b.CreatedAt) {
			return 1
		}
		return 0
	})
	return jobs
}

// GetJob 从缓存中获取job
func GetJob(id types.UUID) *domain.Job {
	globalJobCache.Lock.Lock()
	defer globalJobCache.Lock.Unlock()
	return globalJobCache.Jobs[id]
}

// SetJob 将job加入缓存
func SetJob(job *domain.Job) {
	globalJobCache.Lock.Lock()
	defer globalJobCache.Lock.Unlock()
	globalJobCache.Jobs[job.ID] = job
}

// UnsetJob 从缓存中移除job
func UnsetJob(job *domain.Job) {
	globalJobCache.Lock.Lock()
	defer globalJobCache.Lock.Unlock()
	delete(globalJobCache.Jobs, job.ID)
}
