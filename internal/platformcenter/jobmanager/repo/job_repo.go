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
		// AddJob 新增任务
		AddJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error
		// GetJob 获取任务
		GetJob(ctx context.Context, tx *gorm.DB, id types.UUID) (*domain.Job, error)
		// ListJobs 获取任务列表
		ListJobs(ctx context.Context, tx *gorm.DB, req *pb.ListJobsRequest) ([]*domain.Job, *int64, error)
		// ListAllJobs 返回所有活跃任务(包含任务最新操作)，用于failover
		ListAllJobs(ctx context.Context, tx *gorm.DB) ([]*domain.Job, error)
		// UpdateJob 更新任务
		UpdateJob(ctx context.Context, tx *gorm.DB, job *domain.Job) error
		// DeleteJobs 删除任务
		DeleteJobs(ctx context.Context, tx *gorm.DB, jobs []*domain.Job) error
		// ListHotModels 获取热门模型列表
		ListHotModels(ctx context.Context, tx *gorm.DB, req *pb.ListHotModelsRequest) ([]ModelCount, error)
		// 统计运行中的任务（excludeWorkloadTypes 为 workload_type 字符串，如 APP_WORKSPACE）
		CountActiveJobs(
			ctx context.Context,
			tx *gorm.DB,
			userID int64,
			orgID, projectID types.UUID,
			excludeWorkloadTypes []string,
		) ([]JobCount, error)
	}

	// ModelCount 模型ID以及其被引用的次数
	ModelCount struct {
		ModelID  string `json:"model_id"`
		RefCount int32  `json:"ref_count"`
	}

	// JobCount 任务统计(按任务类型)
	JobCount struct {
		JobType string `json:"job_type"`
		Count   int32  `json:"count"`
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
	if filters.NonTerminatedOnly {
		tx = tx.Where("state In (?)", domain.NonTerminatedJobStates)
	}
	if len(filters.WorkloadTypes) > 0 {
		strTypes := make([]string, 0, len(filters.WorkloadTypes))
		for _, wt := range filters.WorkloadTypes {
			strTypes = append(strTypes, wt.String())
		}
		tx = tx.Where("workload_type IN ?", strTypes)
	} else if filters.WorkloadType != nil {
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

	// 忽略K8sObjects字段，因为ListJobs不需要返回它，而它通常特别大
	tx = tx.Omit(domain.ColumnK8sObjects)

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
	// 忽略K8sObjects字段，因为它通常特别大
	if err := tx.WithContext(ctx).Where("id = ?", id).Omit(domain.ColumnK8sObjects).First(&job).Error; err != nil {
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
	tx = tx.WithContext(ctx).Table("job_resource_relations").Select("resource_id as model_id, count(*) as ref_count")
	tx = tx.Where("created_at >= CURRENT_DATE - MAKE_INTERVAL(days => ?) and resource_type = ?", latestDays, "MODEL")
	if req.ModelType != nil {
		tx = tx.Where("model_type = ?", *req.ModelType)
	}
	if req.OwnerType != nil {
		tx = tx.Where("owner_type = ?", *req.OwnerType)
	}
	tx = tx.Group("resource_id").Order("count(*) desc").Limit(limitTotal)
	if err := tx.Find(&modelCounts).Error; err != nil {
		return nil, err
	}
	return modelCounts, nil
}

// ListAllJobs implements JobRepoInterface.
func (j *jobRepo) ListAllJobs(ctx context.Context, tx *gorm.DB) (jobs []*domain.Job, err error) {
	type tmpResult struct {
		Job *domain.Job          `gorm:"embedded;embeddedPrefix:job_"`
		Op  *domain.JobOperation `gorm:"embedded;embeddedPrefix:op_"`
	}
	var results []*tmpResult

	err = tx.WithContext(ctx).Raw(
		`
			SELECT
				j.id as job_id,
				j.name as job_name,
				j.queue_name as job_queue_name,
				j.owner_id as job_owner_id,
				j.queue_id as job_queue_id,
				j.project_id as job_project_id,
				j.organization_id as job_organization_id,
				j.cluster_id as job_cluster_id,
				j.workload_type as job_workload_type,
				j.workload_id as job_workload_id,
				j.priority as job_priority,
				j.created_at as job_created_at,
				j.updated_at as job_updated_at,
				j.state as job_state,
				j.state_reason as job_state_reason,
				j.state_message as job_state_message,
				j.ready_replicas as job_ready_replicas,
				j.started_at as job_started_at,
				j.finished_at as job_finished_at,
				j.pruned_at as job_pruned_at,
				j.latest_op_id as job_latest_op_id,
				j.k8s_objects as job_k8s_objects,
				j.job_quota_request_detail as job_job_quota_request_detail,
				o.id as op_id,
				o.job_id as op_job_id,
				o.created_at as op_created_at,
				o.updated_at as op_updated_at,
				o.phase as op_phase,
				o.phase_reason as op_phase_reason,
				o.phase_message as op_phase_message,
				o.executed as op_executed,
				o.scheduled as op_scheduled,
				o.executed_at as op_executed_at,
				o.scheduled_at as op_scheduled_at,
				o.description as op_description,
				o.type as op_type,
				o.k8s_objects as op_k8s_objects,
				o.job_quota_request_detail as op_job_quota_request_detail
			FROM 
				jobs j LEFT JOIN job_operations o ON j.latest_op_id = o.id
			WHERE
				j.deleted_at IS NULL
		`).Scan(&results).Error

	for _, result := range results {
		result.Job.Status.LatestOp = result.Op
		result.Op.Metadata.Job = result.Job
		jobs = append(jobs, result.Job)
	}

	return jobs, err
}

// CountActiveJobsSQL 统计活跃任务的sql语句
const CountActiveJobsSQL = `
SELECT workload_type AS job_type, count(*) AS count 
FROM jobs
WHERE deleted_at IS NULL AND state IN ('SCHEDULED','STARTING','RUNNIG','STOPPING')
GROUP BY workload_type
`

// CountActiveJobs implements JobRepoInterface.
func (j *jobRepo) CountActiveJobs(
	ctx context.Context,
	tx *gorm.DB,
	userID int64,
	orgID, projectID types.UUID,
	excludeWorkloadTypes []string,
) ([]JobCount, error) {
	var jobCounts []JobCount
	tx = tx.WithContext(ctx).Table("jobs").Select("workload_type AS job_type, count(*) AS count")
	tx = tx.Where("state IN (?)", domain.ActiveJobStates)
	tx = tx.Where("owner_id = ?", userID)
	if len(excludeWorkloadTypes) > 0 {
		tx = tx.Where("workload_type NOT IN ?", excludeWorkloadTypes)
	}
	if !orgID.IsEmpty() {
		tx = tx.Where("organization_id = ?", orgID)
	}
	if !projectID.IsEmpty() {
		tx = tx.Where("project_id = ?", projectID)
	}
	tx = tx.Group("workload_type")
	if err := tx.Scan(&jobCounts).Error; err != nil {
		return nil, err
	}
	return jobCounts, nil
}

// JobRepo global var JobRepo
var JobRepo JobRepoInterface = new(jobRepo)
