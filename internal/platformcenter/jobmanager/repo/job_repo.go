package repo

import (
	"context"

	"gorm.io/gorm"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
)

type (
	// 服务仓库接口
	JobRepoInterface interface {
		AddJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error
		GetJob(ctx context.Context, tx *gorm.DB, id string) (*domain.Job, error)
	}
)

type jobRepo struct {
}

// AddJob implements JobRepoInterface.
func (j *jobRepo) AddJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error {
	return tx.WithContext(ctx).Create(job).Error
}

// GetJob implements JobRepoInterface.
func (j *jobRepo) GetJob(ctx context.Context, tx *gorm.DB, id string) (*domain.Job, error) {
	var job domain.Job
	return &job, tx.WithContext(ctx).Where("id = ?", id).First(&job).Error
}

// global var JobRepo
var JobRepo JobRepoInterface = new(jobRepo)
