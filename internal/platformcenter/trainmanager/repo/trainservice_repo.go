// Package repo 包含与训练微调任务相关的数据访问逻辑。
package repo

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"

	"go.uber.org/zap"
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
		Where("deleted_at IS NULL").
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
	// 对于实现了driver.Valuer接口的结构体类型，仅在非零值时添加到更新映射中
	// 避免GetLite等只获取部分字段的方法导致其他字段被清空

	// 检查Model字段是否为非零值
	if len(task.Model) > 0 {
		updates["model"] = task.Model
	}

	// 检查TrainDatasets字段是否为非零值
	if !isTrainDatasetZero(task.TrainDatasets) {
		updates["train_datasets"] = task.TrainDatasets
	}

	// 检查HyperParameters字段是否为非零值
	if !isHyperParametersZero(&task.HyperParameters) {
		updates["hyper_parameters"] = task.HyperParameters
	}

	// 检查TrainCode字段是否为非零值
	if !isTrainCodeConfigZero(task.TrainCode) {
		updates["train_code"] = task.TrainCode
	}

	// 检查RuntimeConfig字段是否为非零值
	if !isTrainingRuntimeConfigZero(&task.RuntimeConfig) {
		updates["runtime_config"] = task.RuntimeConfig
	}

	// 检查SchedulingConfig字段是否为非零值
	if !isSchedulingConfigZero(task.SchedulingConfig) {
		updates["scheduling_config"] = task.SchedulingConfig
	}

	// 检查TrainResults字段是否为非零值
	if !isTrainResultsZero(&task.TrainResults) {
		updates["train_results"] = task.TrainResults
	}
}

// isTrainDatasetZero 检查TrainDataset是否为零值
func isTrainDatasetZero(td entity.TrainDataset) bool {
	return len(td.Datasets) == 0 && td.ValSize == 0
}

// isHyperParametersZero 检查HyperParameters是否为零值
func isHyperParametersZero(hp *entity.HyperParameters) bool {
	return hp.Epochs == 0 && hp.LearningRate == 0 && hp.BatchSize == 0 && hp.MaxSamples == 0 &&
		hp.WarmupSteps == 0 && hp.MaxSeqLength == 0 && hp.MaxGradNorm == 0 &&
		hp.GradientAccumulationSteps == 0 && hp.OptimizationMethod == "" &&
		hp.LoraParams == nil && hp.LoggingSteps == 0 && hp.SaveSteps == 0 &&
		len(hp.ExtraParams) == 0 && hp.AccelerateMode == ""
}

// isTrainCodeConfigZero 检查TrainCodeConfig是否为零值
func isTrainCodeConfigZero(tcc api.TrainCodeConfig) bool {
	return tcc.CodeAddress == "" && tcc.LaunchCmd == "" && len(tcc.ExtraParams) == 0 && tcc.CodeSource == ""
}

// isTrainingRuntimeConfigZero 检查TrainingRuntimeConfig是否为零值
func isTrainingRuntimeConfigZero(trc *entity.TrainingRuntimeConfig) bool {
	if trc == nil {
		return true
	}
	return len(trc.Envs) == 0 &&
		trc.QueueID.String() == "" &&
		trc.Priority == "" &&
		trc.Strategy == "" &&
		len(trc.ResourceGroups) == 0 &&
		trc.Image == nil &&
		!trc.EnableAutoFaultTolerance &&
		trc.FtMaxRetries == 0
}

// isSchedulingConfigZero 检查SchedulingConfig是否为零值
func isSchedulingConfigZero(sc entity.SchedulingConfig) bool {
	return sc.Strategy == "" && sc.MaxRetries == 0 && sc.Timeout == 0 && len(sc.ExtraParams) == 0
}

// isTrainResultsZero 检查TrainResults是否为零
func isTrainResultsZero(tr *entity.TrainResults) bool {
	return tr.Location == "" &&
		len(tr.ModelRevisions) == 0 &&
		len(tr.DatasetVersionInfo) == 0 && isRuntimeImageZero(&tr.RuntimeInfo) &&
		tr.Yaml == nil && isTaskKeyInfoZero(&tr.TaskKeyInfo)
}

// isRuntimeImageZero 检查RuntimeImage是否为零值
func isRuntimeImageZero(ri *api.RuntimeImage) bool {
	return ri.Name == "" && ri.ID == "" && ri.Image == "" && ri.Launcher == "" &&
		len(ri.Envs) == 0 && ri.CondaHome == "" && ri.CondaEnv == ""
}

// isTaskKeyInfoZero 检查TaskKeyInfo是否为零值
func isTaskKeyInfoZero(tki *api.TaskKeyInfo) bool {
	return tki.ID == "" && tki.TaskAPIKey == ""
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
		Select("train_id, user_id, project_id, organization_id, train_status, version, runtime_config").
		First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// BatchGetLite 根据主键ID列表批量查询任务的轻量级详情，只包含少量必要信息。
func (r *TrainServiceRepo) BatchGetLite(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
) ([]*entity.TrainDetailEntity, error) {
	var tasks []*entity.TrainDetailEntity
	if err := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{}).
		Where("train_id IN ?", ids).
		Where("deleted_at IS NULL").
		Select("train_id, user_id, train_status, project_id, organization_id, version, runtime_config").
		Find(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, nil
}

// List 按过滤条件、分页与排序查询任务列表。
func (r *TrainServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *api.TrainServiceQueryParams,
) ([]*entity.TrainDetailEntity, int64, error) {
	var tasks []*entity.TrainDetailEntity
	var total int64

	query := tx.WithContext(ctx).Model(&entity.TrainDetailEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		zap.S().Errorf("failed to count train tasks: %v", err)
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
		zap.S().Errorf("failed to list train tasks: %v", err)
		return nil, 0, err
	}

	return tasks, total, nil
}

// Count 按过滤条件查询训练微调任务的数量。
func (r *TrainServiceRepo) Count(
	ctx context.Context,
	tx *gorm.DB,
	param *api.TrainServiceQueryParams,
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
func (r *TrainServiceRepo) applyFilters(query *gorm.DB, param *api.TrainServiceQueryParams) *gorm.DB {
	// 始终应用软删除过滤条件
	query = query.Where("deleted_at IS NULL")
	// 对所有参数进行判空处理
	if len(param.BaseQueryParams.ProjectList) > 0 {
		query = query.Where("project_id IN ?", param.BaseQueryParams.ProjectList)
	}
	// 只有当非管理员模式时 需要进行user过滤
	if !param.BaseQueryParams.IsAdmin {
		query = query.Where("user_id = ?", param.BaseQueryParams.UserID)
	}

	// 过滤不为空的OrganizationID
	if !param.BaseQueryParams.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", param.BaseQueryParams.OrganizationID)
	}

	// 只有当JobType不为空时才应用job_type过滤条件
	if param.BaseQueryParams.JobType != "" {
		query = query.Where("job_type = ?", param.BaseQueryParams.JobType)
	}

	if len(param.FineTuneType) > 0 {
		query = query.Where("fine_tune_type IN ?", param.FineTuneType)
	}
	if len(param.FineTuneParameterStrategy) > 0 {
		query = query.Where("fine_tune_parameter_strategy IN ?", param.FineTuneParameterStrategy)
	}
	if len(param.TrainFramework) > 0 {
		query = query.Where("train_framework IN ?", param.TrainFramework)
	}
	if !param.BaseQueryParams.QueueID.IsEmpty() {
		// queue_id 存储在 runtime_config JSON 字段中，需要使用 JSON 查询
		query = query.Where("runtime_config->>'queue_id' = ?", param.BaseQueryParams.QueueID.String())
	}
	if len(param.BaseQueryParams.Priority) > 0 {
		query = query.Where("runtime_config->>'priority' IN ?", param.BaseQueryParams.Priority)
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
		Where("deleted_at IS NULL").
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
