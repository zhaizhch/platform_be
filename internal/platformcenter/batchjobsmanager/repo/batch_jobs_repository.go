package repo

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/api/entity"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// batchJobsRepo 批处理任务数据访问实现
type batchJobsRepo struct {
	db *gorm.DB
}

// NewBatchJobsRepo 创建批处理任务数据访问实例
func NewBatchJobsRepo(db *gorm.DB) BatchJobsRepo {
	return &batchJobsRepo{
		db: db,
	}
}

// Create 创建批处理任务
func (r *batchJobsRepo) Create(ctx context.Context, job *entity.BatchJobsEntity) error {
	return r.db.WithContext(ctx).Create(job).Error
}

// GetByID 根据ID获取批处理任务详情
func (r *batchJobsRepo) GetByID(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
	var job entity.BatchJobsEntity
	err := r.db.WithContext(ctx).Where("job_id = ?", jobID).Where("deleted_at IS NULL").First(&job).Error
	return &job, err
}

// GetByIDLite 根据ID获取批处理任务的轻量级详情，只包含少量必要信息
func (r *batchJobsRepo) GetByIDLite(ctx context.Context, jobID types.UUID) (*entity.BatchJobsEntity, error) {
	var job entity.BatchJobsEntity
	err := r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{}).
		Where("job_id = ?", jobID).
		Where("deleted_at IS NULL").
		Select("job_id, id, user_id, project_id, organization_id, status, version").
		First(&job).Error
	return &job, err
}

// BatchGetJobsLite 批量获取批处理任务的轻量级详情
func (r *batchJobsRepo) BatchGetJobsLite(
	ctx context.Context,
	jobIDs []types.UUID,
) ([]*entity.BatchJobsEntity, error) {
	var jobs []*entity.BatchJobsEntity
	err := r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{}).
		Where("job_id IN ?", jobIDs).
		Where("deleted_at IS NULL").
		Select("job_id, id, user_id, project_id, organization_id, status, version").
		Find(&jobs).Error
	return jobs, err
}

// buildUpdateFields 构建需要更新的字段映射
func (r *batchJobsRepo) buildUpdateFields(job *entity.BatchJobsEntity) map[string]interface{} {
	updates := make(map[string]interface{})

	// 基础字段
	r.addBasicFieldsToUpdate(updates, job)

	// 配置字段
	r.addConfigFieldsToUpdate(updates, job)

	// 状态字段
	r.addStatusFieldsToUpdate(updates, job)

	return updates
}

// addBasicFieldsToUpdate 添加基础字段到更新映射
func (r *batchJobsRepo) addBasicFieldsToUpdate(updates map[string]interface{}, job *entity.BatchJobsEntity) {
	if job.StartTime != nil && !job.StartTime.IsZero() {
		updates["start_time"] = job.StartTime
	}
	if job.EndTime != nil && !job.EndTime.IsZero() {
		updates["end_time"] = job.EndTime
	}
	if job.UserID != 0 {
		updates["user_id"] = job.UserID
	}
	if !job.ProjectID.IsEmpty() {
		updates["project_id"] = job.ProjectID
	}
	if !job.OrganizationID.IsEmpty() {
		updates["organization_id"] = job.OrganizationID
	}
	if job.JobName != "" {
		updates["job_name"] = job.JobName
	}
	if job.Description != "" {
		updates["description"] = job.Description
	}
	if job.JobType != "" {
		updates["job_type"] = job.JobType
	}
}

// addConfigFieldsToUpdate 添加配置字段到更新映射
func (r *batchJobsRepo) addConfigFieldsToUpdate(updates map[string]interface{}, job *entity.BatchJobsEntity) {
	// DatasetsConfig 是一个切片，检查长度是否大于0或者是否被设置为nil
	if job.DatasetsConfig != nil {
		updates["datasets_config"] = job.DatasetsConfig
	}

	// ModelConfig 是一个切片，检查长度是否大于0或者是否被设置为nil
	if job.ModelConfig != nil {
		updates["model_config"] = job.ModelConfig
	}

	// ImageConfig 是一个结构体，需要检查是否为空值
	if job.ImageConfig.ID != "" || job.ImageConfig.Name != "" || job.ImageConfig.Rev != "" {
		updates["image_config"] = job.ImageConfig
	}

	// RuntimeConfig 是一个结构体，需要检查是否为空值（含仅开启自动容错）
	if job.RuntimeConfig.QueueID.String() != "" || job.RuntimeConfig.Priority != "" ||
		len(job.RuntimeConfig.Envs) > 0 || job.RuntimeConfig.EnableAutoFaultTolerance {
		updates["runtime_config"] = job.RuntimeConfig
	}

	// ResourceConfig 是一个映射，检查是否为nil或者长度大于0
	if job.ResourceConfig != nil {
		updates["resource_config"] = job.ResourceConfig
	}

	// ExtraConfig 是datatypes.JSON类型，检查是否为nil或者长度大于0
	if len(job.ExtraConfig) > 0 {
		updates["extra_config"] = job.ExtraConfig
	}
}

// addStatusFieldsToUpdate 添加状态字段到更新映射
func (r *batchJobsRepo) addStatusFieldsToUpdate(updates map[string]interface{}, job *entity.BatchJobsEntity) {
	if job.Status != 0 {
		updates["status"] = job.Status
	}
	if job.RunResult.Location != "" || len(job.RunResult.ModelRevisions) > 0 ||
		len(job.RunResult.DatasetVersionInfo) > 0 ||
		job.RunResult.RuntimeInfo.Name != "" ||
		job.RunResult.Yaml != nil {
		updates["run_result"] = job.RunResult
	}
	if job.Msg != "" {
		updates["msg"] = job.Msg
	}
}

// Update 更新批处理任务
func (r *batchJobsRepo) Update(ctx context.Context, job *entity.BatchJobsEntity) error {
	// 构建需要更新的字段映射
	updates := r.buildUpdateFields(job)

	// 如果没有需要更新的字段，则直接返回
	if len(updates) == 0 {
		return nil
	}

	// 执行更新操作，使用乐观锁机制
	result := r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{}).
		Where("job_id = ? AND version = ?", job.JobID, job.Version-1).
		Updates(updates)

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// BatchUpdateStatus 批量更新状态
func (r *batchJobsRepo) BatchUpdateStatus(
	ctx context.Context,
	jobs []*entity.BatchJobsEntity,
) ([]*entity.BatchJobsEntity, error) {
	if len(jobs) == 0 {
		return nil, nil
	}

	// 记录更新失败的任务列表
	failedJobs := make([]*entity.BatchJobsEntity, 0)

	// 逐个更新每个任务的状态，确保每个任务都能正确使用乐观锁
	for _, job := range jobs {
		// 构建仅包含状态相关字段的更新映射
		updates := make(map[string]interface{})

		// 只更新状态字段
		if job.Status != 0 {
			updates["status"] = job.Status
		}

		// 添加更新时间和版本号
		updates["updated_at"] = time.Now()
		updates["version"] = job.Version

		// 执行更新操作，使用乐观锁机制
		result := r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{}).
			Where("job_id = ? AND version = ?", job.JobID, job.Version-1).
			Updates(updates)

		if result.Error != nil {
			// 记录失败的任务，但不中断整个批量操作
			failedJobs = append(failedJobs, job)
			continue
		}

		// 检查是否更新成功（乐观锁是否生效）
		if result.RowsAffected == 0 {
			// 记录失败的任务，但不中断整个批量操作
			failedJobs = append(failedJobs, job)
			continue
		}
	}

	return failedJobs, nil
}

// Delete 删除批处理任务(软删除)
func (r *batchJobsRepo) Delete(ctx context.Context, jobID types.UUID) error {
	// 使用软删除方式删除记录，更新deleted_at字段
	result := r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{}).
		Where("job_id = ?", jobID).
		Updates(map[string]interface{}{
			"deleted_at": gorm.DeletedAt{Time: time.Now(), Valid: true},
			"updated_at": time.Now(),
		})

	return result.Error
}

// BatchDelete 批量删除批处理任务(软删除)
func (r *batchJobsRepo) BatchDelete(ctx context.Context, jobIDs []types.UUID) ([]types.UUID, error) {
	if len(jobIDs) == 0 {
		return nil, nil
	}

	// 使用软删除方式批处理删除记录，更新deleted_at字段
	result := r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{}).
		Where("job_id IN ?", jobIDs).
		Updates(map[string]interface{}{
			"deleted_at": gorm.DeletedAt{Time: time.Now(), Valid: true},
			"updated_at": time.Now(),
		})

	if result.Error != nil {
		return nil, result.Error
	}

	// 检查是否有删除失败的任务
	// 如果更新的行数小于提供的任务ID数量，说明有任务未找到
	if result.RowsAffected < int64(len(jobIDs)) {
		// 查询哪些任务仍然存在（未被删除）
		var existingJobs []entity.BatchJobsEntity
		r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{}).
			Where("job_id IN ?", jobIDs).
			Where("deleted_at IS NULL").
			Find(&existingJobs)

		// 收集未删除成功的任务ID
		failedJobIDs := make([]types.UUID, len(existingJobs))
		for i := range existingJobs {
			failedJobIDs[i] = existingJobs[i].JobID
		}

		return failedJobIDs, nil
	}

	// 所有任务都删除成功
	return nil, nil
}

// List 查询批处理任务列表
func (r *batchJobsRepo) List(
	ctx context.Context,
	param *api.BaseQueryParams,
) ([]*entity.BatchJobsEntity, int64, error) {
	var jobs []*entity.BatchJobsEntity
	var total int64

	query := r.db.WithContext(ctx).Model(&entity.BatchJobsEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	// 获取总数
	query.Count(&total)

	// 应用分页
	if param.PageSize > 0 && param.Page > 0 {
		query = query.Limit(int(param.Paging.PageSize)).
			Offset(int((param.Paging.Page - 1) * param.Paging.PageSize))
	}

	// 应用排序
	if param.Sort != "" {
		order := param.Sort
		if param.Order != "" {
			order += " " + param.Order
		}
		query = query.Order(order)
	} else {
		// 默认排序
		query = query.Order("created_at DESC")
	}

	// 查询数据
	query.Find(&jobs)

	return jobs, total, nil
}

// applyFilters 应用查询过滤条件
func (r *batchJobsRepo) applyFilters(query *gorm.DB, param *api.BaseQueryParams) *gorm.DB {
	// 始终应用软删除过滤条件
	query = query.Where("deleted_at IS NULL")

	// Status 状态查询
	if len(param.States) > 0 {
		query = query.Where("status IN ?", param.States)
	}

	// Priority 优先级查询 (存储在 runtime_config JSON 字段中)
	if len(param.Priority) > 0 {
		query = query.Where("runtime_config->>'priority' IN ?", param.Priority)
	}

	// QueueID 队列ID查询
	if !param.QueueID.IsEmpty() {
		zap.S().Debugf("Filtering by QueueID: %s", param.QueueID.String())
		query = query.Where("runtime_config->>'queue_id' = ?", param.QueueID.String())
	}

	// JobType 任务类型查询
	if param.JobType != "" {
		query = query.Where("job_type = ?", param.JobType)
	}

	// ProjectList 项目列表查询
	if len(param.ProjectList) > 0 {
		query = query.Where("project_id IN ?", param.ProjectList)
	}

	// OrganizationID 组织ID查询
	if !param.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", param.OrganizationID)
	}

	if !param.IsAdmin {
		// 非管理员模式，添加用户过滤条件
		query = query.Where("user_id = ?", param.UserID)
	}

	// StartTime 训练记录时间查询
	if param.StartTime != nil && !param.StartTime.IsZero() {
		query = query.Where("start_time >= ?", param.StartTime)
	}

	// BeginTime 训练开始时间查询
	if param.BeginTime != nil && !param.BeginTime.IsZero() {
		query = query.Where("start_time >= ?", param.BeginTime)
	}

	// Name 任务名称模糊查询
	if param.Name != "" {
		query = query.Where("job_name LIKE ?", "%"+param.Name+"%")
	}

	return query
}
