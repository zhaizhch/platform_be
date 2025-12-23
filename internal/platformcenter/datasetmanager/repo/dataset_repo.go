// Package repo provides the dataset repository implementation for managing datasets in the database.
// It includes methods for creating, retrieving, updating, deleting, and querying datasets.
package repo

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"

	"gorm.io/gorm"
)

// DatasetRepository GORM数据集仓库实现
type DatasetRepository struct{}

// NewDatasetRepository 创建GORM数据集仓库实例
func NewDatasetRepository() DatasetRepoInterface {
	return &DatasetRepository{}
}

// Create 创建数据集
func (r *DatasetRepository) Create(ctx context.Context, tx *gorm.DB, dataset *api.Dataset) error {
	return tx.WithContext(ctx).Create(dataset).Error
}

// GetByID 根据ID获取数据集
func (r *DatasetRepository) GetByID(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.Dataset, error) {
	var dataset api.Dataset
	err := tx.WithContext(ctx).Where("id = ?", id).First(&dataset).Error
	if err != nil {
		return nil, err
	}
	return &dataset, nil
}

// BatchGet 根据ID列表批量获取数据集
func (r *DatasetRepository) BatchGet(ctx context.Context, tx *gorm.DB, ids []types.UUID) ([]*api.Dataset, error) {
	if len(ids) == 0 {
		return []*api.Dataset{}, nil
	}

	var datasets []*api.Dataset
	err := tx.WithContext(ctx).Where("id IN ?", ids).Find(&datasets).Error
	if err != nil {
		return nil, err
	}
	return datasets, nil
}

// List 列出数据集
func (r *DatasetRepository) List(
	ctx context.Context,
	tx *gorm.DB,
	paging types.Paging,
	filter *api.DatasetFilter,
) ([]*api.Dataset, int, error) {
	// Build the query based on filter conditions
	query := tx.WithContext(ctx).Model(&api.Dataset{})

	// Apply all filters
	query = r.applyFilters(query, filter)

	// Count total datasets
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Apply pagination if provided
	if paging.Page > 0 && paging.PageSize > 0 {
		offset := int((paging.Page - 1) * paging.PageSize)
		query = query.Offset(offset).Limit(int(paging.PageSize))
	}

	// Determine sorting
	sortField := paging.SortOrDefault(types.DefaultSortField)
	order := paging.OrderOrDefault(types.SortOrderDesc)
	query = query.Order(fmt.Sprintf("%s %s", sortField, order))

	// Execute query
	var datasets []*api.Dataset
	if err := query.Find(&datasets).Error; err != nil {
		return nil, 0, err
	}

	return datasets, int(total), nil
}

// applyFilters applies all the filter conditions to the query
func (r *DatasetRepository) applyFilters(query *gorm.DB, filter *api.DatasetFilter) *gorm.DB {
	// Apply name filter if provided
	if filter.Name != nil && *filter.Name != "" {
		query = query.Where("name LIKE ?", "%"+*filter.Name+"%")
	}

	// Apply organization ID filter if provided
	if !filter.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", filter.OrganizationID)
	}

	// Apply project ID filter if provided
	if !filter.ProjectID.IsEmpty() {
		query = query.Where("project_id = ?", filter.ProjectID)
	}

	// Apply category filter if provided
	if len(filter.Category) > 0 {
		query = query.Where("category IN ?", filter.Category)
	}

	// Apply format filter if provided
	if len(filter.Format) > 0 {
		query = query.Where("format IN ?", filter.Format)
	}

	// Apply availability filter if provided
	query = r.applyAvailabilityFilter(query, filter)

	// Apply scope-based filtering with ownership
	query = r.applyScopeFilter(query, filter)

	// Apply owner ID filter
	if filter.OwnerID > 0 {
		query = query.Where("owner_id = ?", filter.OwnerID)
	}

	// Apply status filterapplyVisibilityFilter
	if len(filter.Statuses) > 0 {
		query = query.Where("status IN ?", filter.Statuses)
	}

	return query
}

// applyAvailabilityFilter applies the availability filter to the query
func (r *DatasetRepository) applyAvailabilityFilter(query *gorm.DB, filter *api.DatasetFilter) *gorm.DB {
	if filter.Available != nil {
		if *filter.Available {
			query = query.Where("available_at IS NOT NULL")
		} else {
			query = query.Where("available_at IS NULL")
		}
	}
	return query
}

// applyScopeFilter applies ownership-based filtering combined with visibility filter
// Different ownerships are combined with OR logic:
// - Platform shared: owner_type = 4
// - Organization shared: owner_type = 3 AND organization_id IN filter.VisibilityFilter.Organizations
// - Project shared: owner_type = 2 AND project_id IN filter.VisibilityFilter.Projects
// - Personal: owner_type = 1 AND project_id IN filter.VisibilityFilter.Projects
func (r *DatasetRepository) applyScopeFilter(query *gorm.DB, filter *api.DatasetFilter) *gorm.DB {
	if len(filter.Ownerships) == 0 {
		// If no ownerships specified, return no data
		return query.Where("1 = 0")
	}

	var conditions []string
	var args []interface{}

	for _, ownership := range filter.Ownerships {
		switch ownership {
		case types.OwnerTypePlatform:
			// Platform shared datasets - no additional filtering
			conditions = append(conditions, "owner_type = ?")
			args = append(args, types.OwnerTypePlatform)

		case types.OwnerTypeOrganization:
			// Organization shared datasets with visible organizations
			if len(filter.VisibilityFilter.Organizations) > 0 {
				conditions = append(conditions, "(owner_type = ? AND organization_id IN ?)")
				args = append(args, types.OwnerTypeOrganization, filter.VisibilityFilter.Organizations)
			}

		case types.OwnerTypeProject:
			// Project shared datasets with visible projects
			if len(filter.VisibilityFilter.Projects) > 0 {
				conditions = append(conditions, "(owner_type = ? AND project_id IN ?)")
				args = append(args, types.OwnerTypeProject, filter.VisibilityFilter.Projects)
			}

		case types.OwnerTypeUser:
			// Personal datasets with visible projects
			if len(filter.VisibilityFilter.Projects) > 0 {
				conditions = append(conditions, "(owner_type = ? AND project_id IN ?)")
				args = append(args, types.OwnerTypeUser, filter.VisibilityFilter.Projects)
			}

		default:
			// Unsupported ownership type - panic
			panic(fmt.Sprintf("unsupported ownership type: %d", ownership))
		}
	}

	if len(conditions) > 0 {
		// Combine all conditions with OR
		whereClause := "(" + strings.Join(conditions, " OR ") + ")"
		query = query.Where(whereClause, args...)
	} else {
		// If ownerships were specified but no conditions were generated (e.g. empty visibility lists),
		// it means no datasets match the criteria.
		return query.Where("1 = 0")
	}

	return query
}

// Update 更新数据集
func (r *DatasetRepository) Update(ctx context.Context, tx *gorm.DB, dataset *api.Dataset) error {
	return tx.WithContext(ctx).Save(dataset).Error
}

// Delete 删除数据集
func (r *DatasetRepository) Delete(ctx context.Context, tx *gorm.DB, id types.UUID) error {
	return tx.WithContext(ctx).Where("id = ?", id).Delete(&api.Dataset{}).Error
}

// CountSharedByScopeWithParams 按参数范围统计共享数据集
func (r *DatasetRepository) CountSharedByScopeWithParams(
	ctx context.Context,
	tx *gorm.DB,
	params *api.DatasetCountParams,
) (int64, error) {
	// Build the query based on scope type
	query := tx.WithContext(ctx).Model(&api.Dataset{})

	// Filter for shared datasets (owner_type 2, 3, or 4)
	query = query.Where("owner_type IN ?", []int{2, 3, 4})

	// Apply scope-specific filters
	query = r.applySharedScopeFilters(query, params)
	if query == nil {
		return 0, nil
	}

	// Count shared datasets
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return 0, err
	}

	return total, nil
}

// applySharedScopeFilters applies scope-specific filters for shared datasets
func (r *DatasetRepository) applySharedScopeFilters(query *gorm.DB, params *api.DatasetCountParams) *gorm.DB {
	switch params.ScopeType {
	case types.OwnerTypePlatform:
		return r.applyPlatformScopeFilters(query, params)
	case types.OwnerTypeOrganization:
		return r.applyOrganizationScopeFilters(query, params)
	case types.OwnerTypeProject:
		return r.applyProjectScopeFilters(query, params)
	default:
		return nil
	}
}

// applyPlatformScopeFilters applies platform scope filters for shared datasets
func (r *DatasetRepository) applyPlatformScopeFilters(query *gorm.DB, params *api.DatasetCountParams) *gorm.DB {
	// For platform scope, filter by visible organizations AND projects (union)
	// Platform shared datasets don't need filtering
	// Organization shared datasets need to match visible orgs
	// Project shared datasets need to match visible projects
	var conditions []string
	var values []interface{}

	// Platform shared (owner_type = 4) - no additional filtering
	conditions = append(conditions, "owner_type = 4")

	// Organization shared (owner_type = 3) with visible orgs
	if len(params.VisibleOrgs) > 0 {
		conditions = append(conditions, "(owner_type = 3 AND organization_id IN ?)")
		values = append(values, params.VisibleOrgs)
	}

	// Project shared (owner_type = 2) with visible projects
	if len(params.VisibleProjects) > 0 {
		conditions = append(conditions, "(owner_type = 2 AND project_id IN ?)")
		values = append(values, params.VisibleProjects)
	}

	if len(conditions) > 0 {
		query = r.combineConditionsWithOr(query, conditions, values)
	}

	return query
}

// applyOrganizationScopeFilters applies organization scope filters for shared datasets
func (r *DatasetRepository) applyOrganizationScopeFilters(query *gorm.DB, params *api.DatasetCountParams) *gorm.DB {
	// For organization scope, filter by visible organization IDs OR visible project IDs within those organizations
	var conditions []string
	var values []interface{}

	// Organization shared (owner_type = 3) with visible orgs
	if len(params.VisibleOrgs) > 0 {
		conditions = append(conditions, "(owner_type = 3 AND organization_id IN ?)")
		values = append(values, params.VisibleOrgs)
	}

	// Project shared (owner_type = 2) with visible projects and organizations
	if len(params.VisibleProjects) > 0 && len(params.VisibleOrgs) > 0 {
		conditions = append(conditions, "(owner_type = 2 AND project_id IN ? AND organization_id IN ?)")
		values = append(values, params.VisibleProjects, params.VisibleOrgs)
	} else if len(params.VisibleProjects) > 0 {
		conditions = append(conditions, "(owner_type = 2 AND project_id IN ?)")
		values = append(values, params.VisibleProjects)
	}

	if len(conditions) > 0 {
		query = r.combineConditionsWithOr(query, conditions, values)
	}

	return query
}

// applyProjectScopeFilters applies project scope filters for shared datasets
func (r *DatasetRepository) applyProjectScopeFilters(query *gorm.DB, params *api.DatasetCountParams) *gorm.DB {
	// For project scope, filter by visible project IDs
	if len(params.VisibleProjects) > 0 {
		return query.Where("(owner_type = 2 AND project_id IN ?)", params.VisibleProjects)
	}
	// If no visible projects, return nil to signal 0 count
	return nil
}

// combineConditionsWithOr combines multiple conditions with OR operator
func (r *DatasetRepository) combineConditionsWithOr(
	query *gorm.DB,
	conditions []string,
	values []interface{},
) *gorm.DB {
	whereClause := "(" + conditions[0]
	for i := 1; i < len(conditions); i++ {
		whereClause += " OR " + conditions[i]
	}
	whereClause += ")"
	return query.Where(whereClause, values...)
}

// CountPersonalByScopeWithParams 按参数范围统计个人数据集
func (r *DatasetRepository) CountPersonalByScopeWithParams(
	ctx context.Context,
	tx *gorm.DB,
	params *api.DatasetCountParams,
) (int64, error) {
	// Build the query based on scope type
	query := tx.WithContext(ctx).Model(&api.Dataset{})

	// Filter for personal datasets (owner_type = 1 and owner_id = current user)
	query = query.Where("owner_type = ? AND owner_id = ?", 1, params.OwnerID)

	if len(params.VisibleProjects) > 0 {
		query = query.Where("project_id IN ?", params.VisibleProjects)
	}

	// Apply status filter
	if len(params.Statuses) > 0 {
		query = query.Where("status IN ?", params.Statuses)
	}

	// Count personal datasets
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return 0, err
	}

	return total, nil
}

// ListSharedByScopeWithParams 按参数范围列出共享数据集
func (r *DatasetRepository) ListSharedByScopeWithParams(
	ctx context.Context,
	tx *gorm.DB,
	paging types.Paging,
	params *api.DatasetFilter,
) ([]*api.Dataset, int, error) {
	// Build the query based on scope type
	query := tx.WithContext(ctx).Model(&api.Dataset{})

	// Filter for shared datasets (owner_type 2, 3, or 4)
	if len(params.Ownerships) == 0 {
		query = query.Where("owner_type IN ?", []int{
			int(types.OwnerTypeProject), int(types.OwnerTypeOrganization),
			int(types.OwnerTypePlatform),
		})
	} else {
		query = query.Where("owner_type IN ?", params.Ownerships)
	}
	// Apply scope-based filtering
	query = r.applySharedScopeFilter(query, params)

	// Apply additional filters from params
	query = r.applyAdditionalFilters(query, params)

	// Count datasets
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Determine sorting
	sortField := paging.SortOrDefault(types.DefaultSortField)

	order := paging.OrderOrDefault(types.SortOrderDesc)

	query = query.Order(fmt.Sprintf("%s %s", sortField, order))

	// Apply pagination if provided
	if paging.Page > 0 && paging.PageSize > 0 {
		offset := int((paging.Page - 1) * paging.PageSize)
		query = query.Offset(offset).Limit(int(paging.PageSize))
	}

	// Execute query
	var datasets []*api.Dataset
	if err := query.Find(&datasets).Error; err != nil {
		return nil, 0, err
	}

	return datasets, int(total), nil
}

// applySharedScopeFilter applies the scope-based filtering for shared datasets
func (r *DatasetRepository) applySharedScopeFilter(query *gorm.DB, params *api.DatasetFilter) *gorm.DB {
	switch params.ScopeType {
	case types.OwnerTypePlatform:
		return r.applyPlatformScopeFilter(query, params)
	case types.OwnerTypeOrganization:
		return r.applyOrganizationScopeFilter(query, params)
	case types.OwnerTypeProject:
		return r.applyProjectScopeFilter(query, params)
	default:
		// For unsupported scope types, add a condition that will return empty result
		return query.Where("1 = 0") // This will ensure no results
	}
}

// applyPlatformScopeFilter applies filtering for platform scope
func (r *DatasetRepository) applyPlatformScopeFilter(query *gorm.DB, params *api.DatasetFilter) *gorm.DB {
	// For platform scope, filter by visible organizations AND projects (union)
	// Platform shared datasets don't need filtering
	// Organization shared datasets need to match visible orgs
	// Project shared datasets need to match visible projects
	var conditions []string
	var values []interface{}

	// Platform shared (owner_type = 4) - no additional filtering
	conditions = append(conditions, "owner_type = 4")

	// Organization shared (owner_type = 3) with visible orgs
	if len(params.VisibilityFilter.Organizations) > 0 {
		conditions = append(conditions, "(owner_type = 3 AND organization_id IN ?)")
		values = append(values, params.VisibilityFilter.Organizations)
	}

	// Project shared (owner_type = 2) with visible projects
	if len(params.VisibilityFilter.Projects) > 0 {
		conditions = append(conditions, "(owner_type = 2 AND project_id IN ?)")
		values = append(values, params.VisibilityFilter.Projects)
	}

	if len(conditions) > 0 {
		// Combine all conditions with OR
		whereClause := "(" + conditions[0]
		for i := 1; i < len(conditions); i++ {
			whereClause += " OR " + conditions[i]
		}
		whereClause += ")"
		query = query.Where(whereClause, values...)
	}

	return query
}

// applyOrganizationScopeFilter applies filtering for organization scope
func (r *DatasetRepository) applyOrganizationScopeFilter(query *gorm.DB, params *api.DatasetFilter) *gorm.DB {
	// For organization scope, filter by visible organization IDs OR visible project IDs within those organizations
	var conditions []string
	var values []interface{}

	// Organization shared (owner_type = 3) with visible orgs
	if len(params.VisibilityFilter.Organizations) > 0 {
		conditions = append(conditions, "(owner_type = 3 AND organization_id IN ?)")
		values = append(values, params.VisibilityFilter.Organizations)
	}

	// Project shared (owner_type = 2) with visible projects and organizations
	if len(params.VisibilityFilter.Projects) > 0 && len(params.VisibilityFilter.Organizations) > 0 {
		conditions = append(conditions, "(owner_type = 2 AND project_id IN ? AND organization_id IN ?)")
		values = append(values, params.VisibilityFilter.Projects, params.VisibilityFilter.Organizations)
	} else if len(params.VisibilityFilter.Projects) > 0 {
		conditions = append(conditions, "(owner_type = 2 AND project_id IN ?)")
		values = append(values, params.VisibilityFilter.Projects)
	}

	if len(conditions) > 0 {
		// Combine all conditions with OR
		whereClause := "(" + conditions[0]
		for i := 1; i < len(conditions); i++ {
			whereClause += " OR " + conditions[i]
		}
		whereClause += ")"
		query = query.Where(whereClause, values...)
	}

	return query
}

// applyProjectScopeFilter applies filtering for project scope
func (r *DatasetRepository) applyProjectScopeFilter(query *gorm.DB, params *api.DatasetFilter) *gorm.DB {
	// For project scope, filter by visible project IDs
	if len(params.VisibilityFilter.Projects) > 0 {
		query = query.Where("(owner_type = 2 AND project_id IN ?)", params.VisibilityFilter.Projects)
	} else {
		// If no visible projects, add a condition that will return empty result
		query = query.Where("1 = 0") // This will ensure no results
	}
	return query
}

// applyAdditionalFilters applies additional filters from params
func (r *DatasetRepository) applyAdditionalFilters(query *gorm.DB, params *api.DatasetFilter) *gorm.DB {
	// Apply name filter if provided
	if params.Name != nil && *params.Name != "" {
		query = query.Where("name LIKE ?", "%"+*params.Name+"%")
	}

	// Apply category filter if provided
	if len(params.Category) > 0 {
		query = query.Where("category IN ?", params.Category)
	}

	// Apply format filter if provided
	if len(params.Format) > 0 {
		query = query.Where("format IN ?", params.Format)
	}

	// Apply availability filter if provided
	if params.Available != nil {
		if *params.Available {
			query = query.Where("available_at IS NOT NULL")
		} else {
			query = query.Where("available_at IS NULL")
		}
	}

	// Apply status filter
	if len(params.Statuses) > 0 {
		query = query.Where("status IN ?", params.Statuses)
	} else {
		query = query.Where("status IN ?", []types.DatasetState{types.DatasetStateAvailable, types.DatasetStateUnavailable})
	}

	return query
}

// ListPersonalByScopeWithParams 按参数范围列出个人数据集
func (r *DatasetRepository) ListPersonalByScopeWithParams(
	ctx context.Context,
	tx *gorm.DB,
	paging types.Paging,
	params *api.DatasetFilter,
) ([]*api.Dataset, int, error) {
	// Build the query based on scope type
	query := tx.WithContext(ctx).Model(&api.Dataset{})

	// Filter for personal datasets (owner_type = 1 and owner_id = current user)
	query = query.Where("owner_type = ? AND owner_id = ?", 1, params.OwnerID)

	// Apply additional filters from params
	r.applyAdditionalFilters(query, params)

	if len(params.VisibilityFilter.Projects) > 0 {
		query = query.Where("project_id IN ?", params.VisibilityFilter.Projects)
	}

	// Count personal datasets
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Apply pagination if provided
	if paging.Page > 0 && paging.PageSize > 0 {
		offset := int((paging.Page - 1) * paging.PageSize)
		query = query.Offset(offset).Limit(int(paging.PageSize))
	}

	// Determine sorting
	sortField := paging.SortOrDefault(types.DefaultSortField)

	order := paging.OrderOrDefault(types.SortOrderDesc)

	query = query.Order(fmt.Sprintf("%s %s", sortField, order))

	// Execute query
	var datasets []*api.Dataset
	if err := query.Find(&datasets).Error; err != nil {
		return nil, 0, err
	}

	return datasets, int(total), nil
}

// GetByScope 按范围获取数据集
// 用于处理三种场景：
// 1. 获取指定用户的所有数据集
// 2. 获取用户在指定组织/项目中的数据集
// 3. 获取指定组织/项目中的所有数据集
func (r *DatasetRepository) GetByScope(
	ctx context.Context,
	tx *gorm.DB,
	scopeType types.OwnerType,
	scopeID types.UUID,
	isRemoveMember bool,
	userID int64,
) ([]*api.Dataset, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	query := tx.WithContext(ctx).Model(&api.Dataset{}).Where("deleted_at IS NULL")

	// 场景1: 获取指定用户的全平台所有数据集
	if isRemoveMember && userID > 0 && scopeType == types.OwnerTypePlatform {
		query = query.Where("owner_id = ? AND owner_type = ?", userID, int32(types.OwnerTypeUser))
		datasets, err := r.executeDatasetQuery(query)
		return datasets, err
	}

	// 场景2: 获取用户在指定组织/项目中的数据集
	if isRemoveMember && userID > 0 && !scopeID.IsEmpty() {
		query = query.Where("owner_id = ? AND owner_type = ?", userID, int32(types.OwnerTypeUser))
		switch scopeType {
		case types.OwnerTypeOrganization:
			query = query.Where("organization_id = ?", scopeID)
		case types.OwnerTypeProject:
			query = query.Where("project_id = ?", scopeID)
		default:
			return []*api.Dataset{}, nil
		}
		datasets, err := r.executeDatasetQuery(query)
		return datasets, err
	}

	// 场景3: 获取指定组织/项目中的所有数据集
	if !isRemoveMember && !scopeID.IsEmpty() {
		switch scopeType {
		case types.OwnerTypeOrganization:
			query = query.Where("organization_id = ?", scopeID)
		case types.OwnerTypeProject:
			query = query.Where("project_id = ?", scopeID)
		default:
			// Other scope types not applicable for datasets
			return []*api.Dataset{}, nil
		}
		datasets, err := r.executeDatasetQuery(query)
		return datasets, err
	}

	// If we get here, the parameters are invalid
	return []*api.Dataset{}, nil
}

// executeDatasetQuery executes the query and returns the datasets
func (r *DatasetRepository) executeDatasetQuery(query *gorm.DB) ([]*api.Dataset, error) {
	var datasets []*api.Dataset
	err := query.Find(&datasets).Error
	return datasets, err
}

// UpdateStatusAndAvailability 更新数据集状态和AvailableAt
func (r *DatasetRepository) UpdateStatusAndAvailability(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
	status *types.DatasetState,
	availableAt *time.Time,
	updateAvailableAt bool,
) error {
	updates := make(map[string]interface{})
	if status != nil {
		updates["status"] = *status
	}
	if updateAvailableAt {
		updates["available_at"] = availableAt
	}

	if len(updates) == 0 {
		return nil
	}

	return tx.WithContext(ctx).Model(&api.Dataset{}).
		Where("id = ?", id).
		Updates(updates).Error
}
