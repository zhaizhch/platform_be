package repo

import (
	"context"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"

	"gorm.io/gorm"
)

type (
	// JobRepoInterface 服务仓库接口
	JobRepoInterface interface {
		AddJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error
		GetJob(ctx context.Context, tx *gorm.DB, id types.UUID) (*domain.Job, error)
		ListJobs(ctx context.Context, tx *gorm.DB, req *pb.ListJobsRequest) ([]*domain.Job, *int64, error)
		UpdateJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error
		DeleteJobs(ctx context.Context, tx *gorm.DB, jobs []*domain.Job) error
	}
)

type jobRepo struct{}

// DeleteJobs implements JobRepoInterface.
func (j *jobRepo) DeleteJobs(ctx context.Context, tx *gorm.DB, jobs []*domain.Job) error {
	jobIDs := make([]string, len(jobs))
	for i := range jobs {
		jobIDs[i] = jobs[i].ID.String()
	}
	if err := tx.WithContext(ctx).Delete(&domain.VersionedResource{}, "job_id IN (?)", jobIDs).Error; err != nil {
		return fmt.Errorf("delete resourceRefs failed: %w", err)
	}
	if err := tx.WithContext(ctx).Delete(&domain.JobOperation{}, "job_id IN (?)", jobIDs).Error; err != nil {
		return fmt.Errorf("delete jobOps failed: %w", err)
	}
	return tx.WithContext(ctx).Delete(&domain.Job{}, "id IN (?)", jobIDs).Error
}

// UpdateJob implements JobRepoInterface.
func (j *jobRepo) UpdateJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error {
	return tx.WithContext(ctx).Save(job).Error
}

//nolint:gocyclo // every filter is needed
func (j *jobRepo) filterJobs(tx *gorm.DB, filters *pb.JobFilters) *gorm.DB {
	if filters == nil {
		return tx
	}
	if len(filters.Ids) > 0 {
		tx = tx.Where("id IN (?)", types.MustParseUUIDList(filters.Ids))
	}
	if filters.OwnerId != nil {
		tx = tx.Where("owner_id = ?", filters.OwnerId)
	}
	if len(filters.JobStates) > 0 {
		strStates := make([]string, 0)
		for _, state := range filters.JobStates {
			strStates = append(strStates, state.String())
		}
		tx = tx.Where("state IN (?)", strStates)
	}
	if filters.ActiveOnly {
		tx = tx.Where("state IN (?)", domain.ActiveJobStates)
	}
	if filters.NonstaticOnly {
		tx = tx.Where("state IN (?)", domain.NonStaticJobStates)
	}
	if filters.WorkloadType != nil {
		tx = tx.Where("workload_type = ?", filters.WorkloadType.String())
	}
	if len(filters.WorkloadIds) > 0 {
		tx = tx.Where("workload_id IN (?)", types.MustParseUUIDList(filters.WorkloadIds))
	}
	if filters.OrganizationId != nil {
		tx = tx.Where("organization_id = ?", types.MustParseUUID(*filters.OrganizationId))
	}
	if filters.ProjectId != nil {
		tx = tx.Where("project_id = ?", types.MustParseUUID(*filters.ProjectId))
	}
	if filters.QueueId != nil {
		tx = tx.Where("queue_id = ?", types.MustParseUUID(*filters.QueueId))
	}
	if filters.QuotaId != nil {
		tx = tx.Where("quota_id = ?", types.MustParseUUID(*filters.QuotaId))
	}
	if filters.Priority != nil {
		tx = tx.Where("priority = ?", filters.Priority)
	}
	if filters.RefResourceId != nil || filters.RefResourceVersionId != nil {
		tx = tx.Joins("JOIN job_resource_relations ON job_resource_relations.job_id = jobs.id")
	}
	if filters.RefResourceId != nil {
		tx = tx.Where("job_resource_relations.resource_id = ?", types.MustParseUUID(*filters.RefResourceId))
	}
	if filters.RefResourceVersionId != nil {
		tx = tx.Where("job_resource_relations.version_id = ?", types.MustParseUUID(*filters.RefResourceVersionId))
	}
	return tx
}

// ListJobs implements JobRepoInterface.
func (j *jobRepo) ListJobs(ctx context.Context, tx *gorm.DB, req *pb.ListJobsRequest) ([]*domain.Job, *int64, error) {
	var jobs []*domain.Job
	var total *int64
	var err error

	tx = tx.WithContext(ctx).Model(&domain.Job{})

	tx = j.filterJobs(tx, req.Filters)

	if req.ReturnTotal {
		var tmpTotal int64
		if err := tx.Count(&tmpTotal).Error; err != nil {
			return nil, nil, err
		}
		total = &tmpTotal
	}

	tx = doPaging(tx, req.Paging)

	err = tx.Find(&jobs).Error
	return jobs, total, err
}

// AddJob 先插入操作，再插入资源引用，再创建任务
func (j *jobRepo) AddJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error {
	if len(job.Metadata.ResourceRefs) > 0 {
		if err := tx.WithContext(ctx).Create(job.Metadata.ResourceRefs).Error; err != nil {
			return fmt.Errorf("create resourceRefs failed: %w", err)
		}
	}
	return tx.WithContext(ctx).Create(job).Error
}

// GetJob 先获取任务，再获取最近操作
func (j *jobRepo) GetJob(ctx context.Context, tx *gorm.DB, id types.UUID) (*domain.Job, error) {
	var job domain.Job
	if err := tx.WithContext(ctx).Where("id = ?", id).First(&job).Error; err != nil {
		return &job, err
	}
	job.Status.LatestOp = &domain.JobOperation{}
	if err := tx.WithContext(ctx).Where("job_id = ?", job.Status.LatestOpID).First(&job.Status.LatestOp).Error; err != nil &&
		!errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	job.Metadata.ResourceRefs = make([]domain.VersionedResource, 0)
	if err := tx.WithContext(ctx).Where("job_id = ?", id).Find(&job.Metadata.ResourceRefs).Error; err != nil &&
		!errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return &job, nil
}

// JobRepo global var JobRepo
var JobRepo JobRepoInterface = new(jobRepo)
