// Package repo 包含与训练微调任务相关的数据访问逻辑。
package repo

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"gorm.io/gorm"
)

// TrainServiceRepo 实现 TrainServiceRepoInterface 接口
type TrainServiceRepo struct{}

// NewTrainServiceRepo 创建 TrainServiceRepo 实例
func NewTrainServiceRepo() TrainServiceRepoInterface {
	return &TrainServiceRepo{}
}

// Add 新增一条训练微调任务记录。
func (r *TrainServiceRepo) Add(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	return tx.WithContext(ctx).Create(task).Error
}

// Delete 删除一条训练微调任务记录。
func (r *TrainServiceRepo) Delete(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	// 使用软删除方式删除记录，更新deleted_at字段
	result := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
		Where("train_id = ?", task.TrainID).
		Where("version = ?", task.Version-1).
		Updates(map[string]interface{}{
			"deleted_at": gorm.DeletedAt{Time: time.Now(), Valid: true},
			"version":    task.Version,
			"updated_at": task.UpdatedAt,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

// Update 更新一条训练微调任务记录。
func (r *TrainServiceRepo) Update(ctx context.Context, tx *gorm.DB, task *entity.TrainDetailEntity) error {
	// 构建需要更新的字段映射
	updates := r.buildUpdateFields(task)

	// 如果没有需要更新的字段，则直接返回
	if len(updates) == 0 {
		return nil
	}

	// 执行更新操作
	result := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
		Where("train_id = ? AND version = ?", task.TrainID, task.Version-1).
		Updates(updates)

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// buildUpdateFields 构建需要更新的字段映射
func (r *TrainServiceRepo) buildUpdateFields(task *entity.TrainDetailEntity) map[string]interface{} {
	updates := make(map[string]interface{})

	// 基础字段
	r.addBasicFieldsToUpdate(updates, task)

	// 关联字段
	r.addRelationFieldsToUpdate(updates, task)

	// 配置字段
	r.addConfigFieldsToUpdate(updates, task)

	// 状态和版本字段
	r.addStatusFieldsToUpdate(updates, task)

	return updates
}

// addBasicFieldsToUpdate 添加基础字段到更新映射
func (r *TrainServiceRepo) addBasicFieldsToUpdate(updates map[string]interface{}, task *entity.TrainDetailEntity) {
	if task.Name != "" {
		updates["name"] = task.Name
	}
	if task.Description != "" {
		updates["description"] = task.Description
	}
	if task.BeginTime != nil && !task.BeginTime.IsZero() {
		updates["begin_time"] = task.BeginTime
	}
	if task.EndTime != nil && !task.EndTime.IsZero() {
		updates["end_time"] = task.EndTime
	}
	if task.UserID != 0 {
		updates["user_id"] = task.UserID
	}
}

// addRelationFieldsToUpdate 添加关联字段到更新映射
func (r *TrainServiceRepo) addRelationFieldsToUpdate(updates map[string]interface{}, task *entity.TrainDetailEntity) {
	if !task.ProjectID.IsEmpty() {
		updates["project_id"] = task.ProjectID
	}
	if !task.OrganizationID.IsEmpty() {
		updates["organization_id"] = task.OrganizationID
	}
	if task.JobType != "" {
		updates["job_type"] = task.JobType
	}
	if task.TrainFramework != "" {
		updates["train_framework"] = task.TrainFramework
	}
	if task.FineTuneType != "" {
		updates["fine_tune_type"] = task.FineTuneType
	}
	if task.FineTuneParameterStrategy != "" {
		updates["fine_tune_parameter_strategy"] = task.FineTuneParameterStrategy
	}
}

// addConfigFieldsToUpdate 添加配置字段到更新映射
func (r *TrainServiceRepo) addConfigFieldsToUpdate(updates map[string]interface{}, task *entity.TrainDetailEntity) {
	if task.Model != nil {
		updates["model"] = task.Model
	}
	if task.TrainDatasets != nil {
		updates["train_datasets"] = task.TrainDatasets
	}
	if task.HyperParameters != nil {
		updates["hyper_parameters"] = task.HyperParameters
	}
	if task.TrainCode != nil {
		updates["train_code"] = task.TrainCode
	}
	if task.RuntimeConfig != nil {
		updates["runtime_config"] = task.RuntimeConfig
	}
	if task.SchedulingConfig != nil {
		updates["scheduling_config"] = task.SchedulingConfig
	}
	if task.TrainResults != nil {
		updates["train_results"] = task.TrainResults
	}
}

// addStatusFieldsToUpdate 添加状态和版本字段到更新映射
func (r *TrainServiceRepo) addStatusFieldsToUpdate(updates map[string]interface{}, task *entity.TrainDetailEntity) {
	if task.TrainStatus != 0 {
		updates["train_status"] = task.TrainStatus
	}
	if task.RetryContext != "" {
		updates["retry_context"] = task.RetryContext
	}
	if task.Token != "" {
		updates["token"] = task.Token
	}
	if task.Version != 0 {
		updates["version"] = task.Version
	}
	if task.RetryCount != 0 {
		updates["retry_count"] = task.RetryCount
	}
	if task.TrainMsg != "" {
		updates["train_msg"] = task.TrainMsg
	}
}

// Get 根据主键ID查询任务。
func (r *TrainServiceRepo) Get(
	ctx context.Context,
	tx *gorm.DB,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	var task entity.TrainDetailEntity
	if err := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
		Where("train_id = ?", trainID).
		Where("deleted_at IS NULL").
		First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// GetLite 根据主键ID查询任务的轻量级详情，只包含少量必要信息。
func (r *TrainServiceRepo) GetLite(
	ctx context.Context,
	tx *gorm.DB,
	trainID types.UUID,
) (*entity.TrainDetailEntity, error) {
	var task entity.TrainDetailEntity
	if err := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
		Where("train_id = ?", trainID).
		Where("deleted_at IS NULL").
		Select("train_id, user_id, train_status, version").
		First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// List 按过滤条件、分页与排序查询任务列表。
func (r *TrainServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *common.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	var tasks []*entity.TrainDetailEntity
	var total int64

	query := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 应用分页
	if param.BaseQueryParams.PageSize > 0 && param.BaseQueryParams.Page > 0 {
		query = query.Limit(int(param.BaseQueryParams.Paging.PageSize)).
			Offset(int((param.BaseQueryParams.Paging.Page - 1) * param.BaseQueryParams.Paging.PageSize))
	}

	// 应用排序
	if param.BaseQueryParams.Sort != "" {
		order := param.BaseQueryParams.Sort
		if param.BaseQueryParams.Order != "" {
			order += " " + param.BaseQueryParams.Order
		}
		query = query.Order(order)
	} else {
		// 默认排序
		query = query.Order("created_at DESC")
	}

	// 执行查询
	if err := query.Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

// Count 按过滤条件查询训练微调任务的数量。
func (r *TrainServiceRepo) Count(
	ctx context.Context,
	tx *gorm.DB,
	param *common.TrainServiceQueryParams,
) (int64, error) {
	var count int64

	query := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}

	return count, nil
}

// applyFilters 应用查询过滤条件
func (r *TrainServiceRepo) applyFilters(query *gorm.DB, param *common.TrainServiceQueryParams) *gorm.DB {
	// 只有当ProjectList不为空时才应用project_id过滤条件
	if len(param.ProjectList) > 0 {
		query = query.Where("project_id IN ?", param.ProjectList)
	} else {
		query = query.Where("user_id = ?", param.BaseQueryParams.UserID)
	}

	// 只有当JobType不为空时才应用job_type过滤条件
	if param.JobType != "" {
		query = query.Where("job_type = ?", param.JobType)
	}

	// 始终应用软删除过滤条件
	query = query.Where("deleted_at IS NULL")

	if param.FineTuneType != "" {
		query = query.Where("fine_tune_type = ?", param.FineTuneType)
	}
	if param.FineTuneParameterStrategy != "" {
		query = query.Where("fine_tune_parameter_strategy = ?", param.FineTuneParameterStrategy)
	}
	if param.TrainFramework != "" {
		query = query.Where("train_framework = ?", param.TrainFramework)
	}
	if !param.QueueID.IsEmpty() {
		// queue_id 存储在 runtime_config JSON 字段中，需要使用 JSON 查询
		query = query.Where("JSON_EXTRACT(runtime_config, '$.queue_id') = ?", param.QueueID)
	}
	if param.Priority != "" {
		query = query.Where("JSON_EXTRACT(runtime_config, '$.priority') = ?", param.Priority)
	}

	// Name模糊查询
	if param.BaseQueryParams.Name != "" {
		query = query.Where("name LIKE ?", "%"+param.BaseQueryParams.Name+"%")
	}

	// States组合查询
	if len(param.BaseQueryParams.States) > 0 {
		query = query.Where("train_status IN ?", param.BaseQueryParams.States)
	}

	return query
}

// BatchUpdateStatus 批量更新状态 进行轻量级更新并检出未成功的任务
func (r *TrainServiceRepo) BatchUpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	jobs []*entity.TrainDetailEntity,
) ([]*entity.TrainDetailEntity, error) {
	if len(jobs) == 0 {
		return nil, nil
	}

	// 收集所有job的ID和旧版本号
	trainIDs := make([]types.UUID, len(jobs))
	oldVersions := make([]int, len(jobs))
	for i, job := range jobs {
		trainIDs[i] = job.TrainID
		oldVersions[i] = job.Version - 1 // 使用旧版本号进行乐观锁检查
	}

	// 批量更新状态和版本号，使用乐观锁机制
	result := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
		Where("train_id IN ? AND version IN ?", trainIDs, oldVersions).
		Updates(map[string]interface{}{
			"train_status": gorm.Expr("CASE train_id " + r.buildCaseWhenStatement(jobs, "train_status") + " END"),
			"version":      gorm.Expr("CASE train_id " + r.buildCaseWhenStatement(jobs, "version") + " END"),
			"updated_at":   time.Now(),
		})

	if result.Error != nil {
		return nil, result.Error
	}

	// 如果更新的行数小于提供的任务数量，说明有任务因为乐观锁冲突而未被更新
	if result.RowsAffected < int64(len(jobs)) {
		// 查询哪些任务仍然具有旧版本号（更新失败）
		var existingJobs []entity.TrainDetailEntity
		tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
			Select("train_id, version").
			Where("train_id IN ?", trainIDs).
			Where("version IN ?", oldVersions).
			Find(&existingJobs)
		// 收集更新失败的任务
		failedJobs := make([]*entity.TrainDetailEntity, 0, len(existingJobs))
		for i := range existingJobs {
			// 找到对应的原始job
			for _, job := range jobs {
				if job.TrainID == existingJobs[i].TrainID {
					failedJobs = append(failedJobs, job)
					break
				}
			}
		}

		return failedJobs, nil
	}

	// 所有任务都更新成功
	return nil, nil
}

// buildCaseWhenStatement 构建CASE WHEN语句
func (r *TrainServiceRepo) buildCaseWhenStatement(jobs []*entity.TrainDetailEntity, field string) string {
	caseWhen := ""
	for _, job := range jobs {
		switch field {
		case "train_status":
			caseWhen += fmt.Sprintf("WHEN '%s' THEN %d ", job.TrainID.String(), job.TrainStatus)
		case "version":
			caseWhen += fmt.Sprintf("WHEN '%s' THEN %d ", job.TrainID.String(), job.Version)
		}
	}
	return caseWhen
}

// BatchDelete 批量删除任务(软删除)
func (r *TrainServiceRepo) BatchDelete(ctx context.Context, tx *gorm.DB, jobIDs []types.UUID) ([]types.UUID, error) {
	// 检查输入参数
	if len(jobIDs) == 0 {
		return nil, nil
	}

	// 使用软删除方式批量删除记录，更新deleted_at字段
	result := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
		Where("train_id IN ?", jobIDs).
		Updates(map[string]interface{}{
			"deleted_at": gorm.DeletedAt{Time: time.Now(), Valid: true},
			"updated_at": time.Now(),
		})

	if result.Error != nil {
		return nil, result.Error
	}

	// 检查是否有删除失败的任务
	// 如果更新的行数小于提供的任务ID数量，说明有任务未找到或已被删除
	if result.RowsAffected < int64(len(jobIDs)) {
		// 查询哪些任务仍然存在（未被删除）
		var existingJobs []entity.TrainDetailEntity
		tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
			Where("train_id IN ?", jobIDs).
			Where("deleted_at IS NULL").
			Find(&existingJobs)

		// 收集未删除成功的任务ID
		failedTrainIDs := make([]types.UUID, len(existingJobs))
		for i := range existingJobs {
			failedTrainIDs[i] = existingJobs[i].TrainID
		}

		return failedTrainIDs, nil
	}

	// 所有任务都删除成功
	return nil, nil
}
