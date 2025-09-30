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
		ListHotModels(ctx context.Context, tx *gorm.DB, req *pb.ListHotModelsRequest) ([]ModelCount, error)
	}

	// ModelCount 模型ID以及其被引用的次数
	ModelCount struct {
		ModelID  string `json:"model_id"`
		RefCount int32  `json:"ref_count"`
	}
)

type jobRepo struct{}

// DeleteJobs implements JobRepoInterface.
func (j *jobRepo) DeleteJobs(ctx context.Context, tx *gorm.DB, jobs []*domain.Job) error {
	jobIDs := make([]types.UUID, len(jobs))
	for i := range jobs {
		jobIDs[i] = jobs[i].ID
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
		tx = tx.Where("jobs.id IN (?)", types.MustParseUUIDList(filters.Ids))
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
	if filters.WorkloadType != nil {
		tx = tx.Where("workload_type = ?", filters.WorkloadType.String())
	}
	if len(filters.WorkloadIds) > 0 {
		tx = tx.Where("workload_id IN (?)", types.MustParseUUIDList(filters.WorkloadIds))
	}
	if filters.OrganizationId != nil {
		tx = tx.Where("organization_id = ?", types.MustParseUUID(*filters.OrganizationId))
	}
	if filters.ClusterId != nil {
		tx = tx.Where("cluster_id = ?", types.MustParseUUID(*filters.ClusterId))
	}
	if filters.ProjectId != nil {
		tx = tx.Where("project_id = ?", types.MustParseUUID(*filters.ProjectId))
	}
	if filters.QueueId != nil {
		tx = tx.Where("queue_id = ?", types.MustParseUUID(*filters.QueueId))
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
	if err := tx.WithContext(ctx).Where("id = ?", job.Status.LatestOpID).First(job.Status.LatestOp).Error; err != nil &&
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

// HotModelsSQL 查询热门模型的sql语句
const HotModelsSQL = `
select resource_id as model_id, count(*) as ref_count 
from job_resource_relations 
where created_at >= CURRENT_DATE - MAKE_INTERVAL(days => ?) and resource_type = 'MODEL' 
group by resource_id 
order by count(*) desc
limit ?
`

// ListHotModels implements JobRepoInterface.
func (j *jobRepo) ListHotModels(ctx context.Context, tx *gorm.DB, req *pb.ListHotModelsRequest) ([]ModelCount, error) {
	latestDays := 30
	limitTotal := 20
	if req.LatestDays != nil {
		latestDays = int(*req.LatestDays)
	}
	if req.LimitTotal != nil {
		limitTotal = int(*req.LimitTotal)
	}
	var modelCounts []ModelCount
	if err := tx.WithContext(ctx).Raw(HotModelsSQL, latestDays, limitTotal).Find(&modelCounts).Error; err != nil {
		return nil, err
	}
	return modelCounts, nil
}

// JobRepo global var JobRepo
var JobRepo JobRepoInterface = new(jobRepo)
