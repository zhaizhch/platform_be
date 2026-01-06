package repo

import (
	"context"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
)

// PreprocessJobRepository GORM预处理任务仓库实现
type PreprocessJobRepository struct{}

// NewPreprocessJobRepository 创建GORM预处理任务仓库实例
func NewPreprocessJobRepository() PreprocessJobRepoInterface {
	return &PreprocessJobRepository{}
}

// Create 创建预处理任务
func (r *PreprocessJobRepository) Create(ctx context.Context, tx *gorm.DB, task *api.PreprocessJob) error {
	return tx.WithContext(ctx).Create(task).Error
}

// GetByID 根据ID获取预处理任务
func (r *PreprocessJobRepository) GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.PreprocessJob, error) {
	var preprocessJob api.PreprocessJob
	err := tx.WithContext(ctx).Where("id = ?", id).First(&preprocessJob).Error
	if err != nil {
		return nil, err
	}
	return &preprocessJob, nil
}

// GetByIDForUpdate 根据ID获取预处理任务并锁定
func (r *PreprocessJobRepository) GetByIDForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.PreprocessJob, error) {
	var preprocessJob api.PreprocessJob
	err := tx.WithContext(ctx).
		Set("gorm:query_option", "FOR UPDATE").
		Where("id = ?", id).
		First(&preprocessJob).Error
	if err != nil {
		return nil, err
	}
	return &preprocessJob, nil
}

// GetByTargetVersionID 根据目标版本ID获取预处理任务
func (r *PreprocessJobRepository) GetByTargetVersionID(
	ctx context.Context,
	tx *gorm.DB,
	versionID types.UUID,
) (*api.PreprocessJob, error) {
	var preprocessJob api.PreprocessJob
	err := tx.WithContext(ctx).Where("target_version_id = ?", versionID).First(&preprocessJob).Error
	if err != nil {
		return nil, err
	}
	return &preprocessJob, nil
}

// BatchGetByID 根据ID列表批量获取预处理任务
func (r *PreprocessJobRepository) BatchGetByID(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
) ([]*api.PreprocessJob, error) {
	if len(ids) == 0 {
		return []*api.PreprocessJob{}, nil
	}

	var preprocessJobs []*api.PreprocessJob
	err := tx.WithContext(ctx).Where("id IN ?", ids).Find(&preprocessJobs).Error
	if err != nil {
		return nil, err
	}
	return preprocessJobs, nil
}

// BatchGetLite 根据ID列表批量获取预处理任务（仅包含必要字段）
func (r *PreprocessJobRepository) BatchGetLite(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
) ([]*api.PreprocessJob, error) {
	if len(ids) == 0 {
		return []*api.PreprocessJob{}, nil
	}

	var preprocessJobs []*api.PreprocessJob
	// Select specific fields
	err := tx.WithContext(ctx).
		Select("id, creator_id, dataset_id, version_id, target_version_id, organization_id, project_id, status, job_status").
		Where("id IN ?", ids).
		Find(&preprocessJobs).Error
	if err != nil {
		return nil, err
	}
	return preprocessJobs, nil
}

// List 获取预处理任务列表
func (r *PreprocessJobRepository) List(
	ctx context.Context,
	tx *gorm.DB,
	params *api.PreprocessJobQueryParams,
) ([]*api.PreprocessJob, int64, error) {
	query := tx.WithContext(ctx).Model(&api.PreprocessJob{})

	// Apply filters based on params
	if !params.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", params.OrganizationID)
	}

	if len(params.ProjectIDs) > 0 {
		query = query.Where("project_id IN ?", params.ProjectIDs)
	}

	if params.CreatorID != 0 {
		query = query.Where("creator_id = ?", params.CreatorID)
	}

	if params.Name != "" {
		query = query.Where("name LIKE ?", "%"+params.Name+"%")
	}

	if len(params.Statuses) > 0 {
		query = query.Where("status IN ?", params.Statuses)
	}

	if len(params.Priorities) > 0 {
		// 构建JSON查询条件来过滤priority字段
		priorityConditions := make([]string, len(params.Priorities))
		args := make([]interface{}, len(params.Priorities))
		for i, priority := range params.Priorities {
			priorityConditions[i] = "computing_quota_item->>'priority' = ?"
			args[i] = priority
		}
		query = query.Where("("+strings.Join(priorityConditions, " OR ")+")", args...)
	}

	if params.Paging.Sort != "" {
		query = query.Order(params.Paging.Sort + " " + params.Paging.Order)
	} else {
		query = query.Order("created_at desc")
	}

	// Get total count before pagination
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Apply pagination
	if params.Page > 0 && params.PageSize > 0 {
		offset := (params.Page - 1) * params.PageSize
		query = query.Offset(int(offset)).Limit(int(params.PageSize))
	}

	var preprocessJobs []*api.PreprocessJob
	if err := query.Find(&preprocessJobs).Error; err != nil {
		return nil, 0, err
	}

	return preprocessJobs, total, nil
}

// Update 更新预处理任务
func (r *PreprocessJobRepository) Update(ctx context.Context, tx *gorm.DB, task *api.PreprocessJob) error {
	return tx.WithContext(ctx).Save(task).Error
}

// Delete 删除预处理任务
func (r *PreprocessJobRepository) Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error {
	// TODO: 实现删除预处理任务逻辑
	_, _, _ = ctx, tx, id
	return nil
}

// BatchDelete 批量删除预处理任务
func (r *PreprocessJobRepository) BatchDelete(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
) (*api.BatchOperationResult, error) {
	result := &api.BatchOperationResult{
		AllSuccess: true,
		Failures:   make(map[string]string),
	}

	// Delete all preprocess jobs with the given IDs
	if err := tx.WithContext(ctx).Where("id IN ?", ids).Delete(&api.PreprocessJob{}).Error; err != nil {
		// If there's an error, mark all as failed
		result.AllSuccess = false
		for _, id := range ids {
			result.Failures[id.String()] = err.Error()
		}
		return result, err
	}

	return result, nil
}

// BatchUpdateStatus 批量更新预处理任务状态
func (r *PreprocessJobRepository) BatchUpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
	status types.State,
) (*api.BatchOperationResult, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	result := &api.BatchOperationResult{
		AllSuccess: true,
		Failures:   make(map[string]string),
	}

	// Update each preprocess job individually to check RowsAffected
	for _, id := range ids {
		updateResult := tx.WithContext(ctx).Model(&api.PreprocessJob{}).Where("id = ?", id).Update("status", status)
		if err := updateResult.Error; err != nil {
			result.Failures[id.String()] = err.Error()
			result.AllSuccess = false
			continue
		}

		// Check if any rows were affected
		if updateResult.RowsAffected == 0 {
			result.Failures[id.String()] = "record not found or no changes made"
			result.AllSuccess = false
		}
	}

	return result, nil
}

// Count 统计预处理任务数量
func (r *PreprocessJobRepository) Count(
	ctx context.Context,
	tx *gorm.DB,
	params *api.PreprocessCountParams,
) (int64, error) {
	// 构建查询
	query := tx.WithContext(ctx).Model(&api.PreprocessJob{})

	// 根据scope类型和ID进行过滤
	switch params.ScopeType {
	case types.OwnerTypeProject:
		// 项目范围：只统计指定项目下的任务
		query = query.Where("project_id IN ?", params.ProjectIDs)
	case types.OwnerTypeOrganization:
		// 组织范围：只统计指定组织下的任务
		query = query.Where("organization_id = ?", params.OrganizationID)
	case types.OwnerTypePlatform:
		// 平台范围：不进行组织/项目过滤（统计所有任务）
		// 注意：在实际实现中，可能需要根据用户权限进行过滤
	default:
		// 默认情况：不进行组织/项目过滤
	}

	// 如果指定了所有者ID，则只统计该用户创建的任务
	if params.OwnerID > 0 {
		query = query.Where("creator_id = ?", params.OwnerID)
	}

	// 执行计数查询
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}

	return count, nil
}

// CountByScope 按范围统计预处理任务
func (r *PreprocessJobRepository) CountByScope(
	ctx context.Context,
	tx *gorm.DB,
	scopeType string,
	scopeID string,
) (map[string]int32, error) {
	// TODO: 实现按范围统计预处理任务逻辑
	_, _, _, _ = ctx, tx, scopeType, scopeID
	return map[string]int32{}, nil
}
