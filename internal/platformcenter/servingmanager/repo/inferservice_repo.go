package repo

import (
	"context"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InferServiceRepo 发布的推理服务的数据仓库。
type InferServiceRepo struct{}

// NewInferServiceRepo 创建的发布推理服务仓库实现。
func NewInferServiceRepo() *InferServiceRepo { return &InferServiceRepo{} }

// Add 新增一条已发布推理服务记录。
func (r *InferServiceRepo) Add(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	// gorm 创建时会自动处理 task == nil 的情况，返回ErrInvalidValue
	err := tx.WithContext(ctx).Create(service).Error
	if err != nil {
		// 使用通用函数检测约束冲突错误, 冲突在上层应该返回4xx而不是5xx
		if IsConstraintViolation(err) {
			return ErrConstraintViolation
		}

		return err
	}
	return nil
}

// Delete 删除一条已发布推理服务记录。
func (r *InferServiceRepo) Delete(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	// 需要处理入参，防止panic
	if service == nil || service.ID.IsEmpty() {
		return ErrInvalidService
	}

	return tx.WithContext(ctx).Where("id = ?", service.ID).Delete(&api.ServingTaskPO{}).Error
}

// DeleteByServingTask 删除在线推理任务时清理服务发布表
func (r *InferServiceRepo) DeleteByServingTask(ctx context.Context, tx *gorm.DB, taskID types.UUID) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	if err := tx.WithContext(ctx).Where("id = ?", taskID).
		Delete(&api.InferServicePO{}).Error; err != nil {
		return err
	}
	// 设置被删除任务的关联服务状态为已删除（3）
	return tx.WithContext(ctx).Model(&api.InferServicePO{}).
		Where("infer_serving_id = ?", taskID).
		Update("state", api.InferServiceStateStale).Error
}

// Update 更新一条已发布推理服务记录。
func (r *InferServiceRepo) Update(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	if service == nil || service.ID.IsEmpty() {
		// 需要处理入参，防止panic
		return ErrInvalidService
	}

	err := tx.WithContext(ctx).Model(&api.InferServicePO{}).Where("id = ?", service.ID).
		Select("*").Updates(service).Error
	if err != nil {
		// 使用通用函数检测约束冲突错误
		if IsConstraintViolation(err) {
			return ErrConstraintViolation
		}

		return err
	}

	return nil
}

// Get 根据主键ID查询已发布推理服务。
func (r *InferServiceRepo) get(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
	clauses ...clause.Expression,
) (*api.InferServicePO, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	if id.IsEmpty() {
		return nil, ErrInvalidService
	}

	var service api.InferServicePO
	// 构建查询并应用传入的子句 (e.g., locking)
	// Build the query and apply incoming clauses (e.g., locking).
	db := tx.WithContext(ctx).Clauses(clauses...).Where("id = ?", id)

	// 使用 Take 来获取一条记录。Take 会在找不到记录时返回 gorm.ErrRecordNotFound。
	// Use Take to get one record. It returns gorm.ErrRecordNotFound if no record is found.
	err := db.Take(&service).Error
	if err != nil {
		return nil, err
	}

	return &service, nil
}

// Get 根据主键ID查询任务。
func (r *InferServiceRepo) Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.InferServicePO, error) {
	return r.get(ctx, tx, id)
}

// GetForUpdate 根据主键ID查询任务并加行级锁。
func (r *InferServiceRepo) GetForUpdate(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.InferServicePO, error) {
	return r.get(ctx, tx, id, clause.Locking{Strength: "UPDATE"}) // 传入locking clause
}

// List 查询发布服务列表。
func (r *InferServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	params *api.InferServiceQueryParams,
) ([]*api.InferServicePO, int64, error) {
	if tx == nil {
		return nil, 0, gorm.ErrInvalidDB
	}
	q := tx.WithContext(ctx).Model(&api.InferServicePO{})
	q = r.applyInferenceServiceFilters(q, params)

	// 统计总数
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 排序
	col := r.sanitizeSortField(params.Paging.Sort)
	if col == "" {
		col = types.CreatedAt
	}
	desc := true
	if strings.EqualFold(params.Paging.Order, "ASC") {
		desc = false
	}
	q = q.Order(clause.OrderByColumn{
		Column: clause.Column{Name: col},
		Desc:   desc,
	}).Order("id DESC") // 次级排序保证稳定性

	// 应用分页逻辑
	q.Offset(params.Paging.Offset()).Limit(params.Paging.Limit())

	// 查询列表
	var list []*api.InferServicePO
	if err := q.Find(&list).Error; err != nil {
		return nil, 0, err
	}

	return list, total, nil
}

// Count 按过滤条件查询发布服务的数量
func (r *InferServiceRepo) Count(ctx context.Context, tx *gorm.DB, param *api.InferServiceQueryParams) (int64, error) {
	if tx == nil {
		return 0, gorm.ErrInvalidDB
	}
	q := tx.WithContext(ctx).Model(&api.InferServicePO{})
	q = r.applyInferenceServiceFilters(q, param)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// ReportCounts 统计某个范围（整颗组织单元树）内的服务总数量与其中指定 owner 的服务数量。
// 根据 scope_type 和对应的 ID 列表进行过滤（由调用方提供)
// 该函数目前仅使用IN，用于IDs不太多的情况(SQL长度需要结合测试获得实际)
// TODO , 如果超过则需要后续考虑分批或回话内临时表方式
func (r *InferServiceRepo) ReportCounts(
	ctx context.Context,
	tx *gorm.DB,
	param *api.InferServiceReportParams,
) (ownerCount, scopeCount int64, err error) {
	if tx == nil {
		return 0, 0, gorm.ErrInvalidDB
	}

	// 基于服务表并添加软删除过滤与上下文
	base := tx.WithContext(ctx).
		Table((&api.InferServicePO{}).TableName()).
		Where("deleted_at IS NULL")

	// 仅查询服务表，并在主查询中添加软删除过滤
	db := r.buildVisibilityQuery(base, param)

	// 单次查询返回两个统计：scope 总数 与 owner 过滤数
	type row struct {
		ScopeCount int64
		OwnerCount int64
	}
	var out row

	// 使用 CASE WHEN 进行条件聚合；当 OwnerID 为 0 时，owner_count 将自然为 0
	selectSQL := `
		COUNT(*) AS scope_count,
		COUNT(CASE WHEN owner_id = ? THEN 1 END) AS owner_count
	`

	q := db.Select(selectSQL, param.OwnerID)
	if err := q.Scan(&out).Error; err != nil {
		return 0, 0, err
	}
	return out.OwnerCount, out.ScopeCount, nil
}

// buildVisibilityQuery 仅基于服务表构建可见性查询（无 join/subquery）：
// - 平台共享：scope_type = PLATFORM
// - 组织共享：scope_type = ORGANIZATION；若给定 OrgIDs（非all），则 organization_id IN OrgIDs
// - 项目共享：
//   - 若给定 ProjIDs（非all）：scope_type = PROJECT 且 project_id IN ProjIDs
//   - 若 ProjIDs 为 all：
//   - 若给定 OrgIDs（非all）：scope_type = PROJECT 且 organization_id IN OrgIDs
//   - Org 为 all：scope_type = PROJECT（所有项目）
//
// - 个人私有（仅本人）：规则同项目共享，但需额外 owner_id = OwnerID
func (r *InferServiceRepo) buildVisibilityQuery(
	base *gorm.DB,
	param *api.InferServiceReportParams,
) *gorm.DB {
	// 从恒假条件 Where("1 = 0") 开始，按需 Or(...) 拼接对应分支，避免无关分支被包含
	q := base.Where("1 = 0")

	switch param.ScopeType {
	case types.OwnerTypePlatform:
		q = addPlatformVisibility(q)
		q = addOrganizationVisibility(q, param)
		q = addProjectVisibility(q, param)
		q = addPersonalVisibility(q, param)
	case types.OwnerTypeOrganization:
		q = addOrganizationVisibility(q, param)
		q = addProjectVisibility(q, param)
		q = addPersonalVisibility(q, param)
	case types.OwnerTypeProject:
		q = addProjectVisibility(q, param)
		q = addPersonalVisibility(q, param)
	}

	return q
}

// addPlatformVisibility 添加平台共享分支
func addPlatformVisibility(q *gorm.DB) *gorm.DB {
	return q.Or("scope_type = ?", int32(types.OwnerTypePlatform))
}

// addOrganizationVisibility 添加组织共享分支
func addOrganizationVisibility(q *gorm.DB, param *api.InferServiceReportParams) *gorm.DB {
	if !param.OrgAll && len(param.OrgIDs) > 0 {
		return q.Or("scope_type = ? AND organization_id IN ?", int32(types.OwnerTypeOrganization), param.OrgIDs)
	}
	return q.Or("scope_type = ?", int32(types.OwnerTypeOrganization))
}

// addProjectVisibility 添加项目共享分支
func addProjectVisibility(q *gorm.DB, param *api.InferServiceReportParams) *gorm.DB {
	if !param.ProjAll && len(param.ProjIDs) > 0 {
		return q.Or("scope_type = ? AND project_id IN ?", int32(types.OwnerTypeProject), param.ProjIDs)
	}
	if !param.OrgAll && len(param.OrgIDs) > 0 {
		return q.Or("scope_type = ? AND organization_id IN ?", int32(types.OwnerTypeProject), param.OrgIDs)
	}
	return q.Or("scope_type = ?", int32(types.OwnerTypeProject))
}

// addPersonalVisibility 添加个人私有分支（仅本人）
func addPersonalVisibility(q *gorm.DB, param *api.InferServiceReportParams) *gorm.DB {
	if !param.ProjAll && len(param.ProjIDs) > 0 {
		return q.Or(
			"scope_type = ? AND owner_id = ? AND project_id IN ?",
			int32(types.OwnerTypeUser), param.OwnerID, param.ProjIDs,
		)
	}
	if !param.OrgAll && len(param.OrgIDs) > 0 {
		return q.Or(
			"scope_type = ? AND owner_id = ? AND organization_id IN ?",
			int32(types.OwnerTypeUser), param.OwnerID, param.OrgIDs,
		)
	}
	return q.Or("scope_type = ? AND owner_id = ?", int32(types.OwnerTypeUser), param.OwnerID)
}

// applyInferenceServiceFilters 应用查询过滤条件
func (r *InferServiceRepo) applyInferenceServiceFilters(q *gorm.DB, params *api.InferServiceQueryParams) *gorm.DB {
	if name := strings.TrimSpace(params.Name); name != "" {
		q = q.Where("name ILIKE ?", "%"+name+"%")
	}

	if params.CreatorID > 0 {
		q = q.Where("creator_id = ?", params.CreatorID)
	}

	if len(params.States) > 0 {
		q = q.Where("state IN ?", params.States)
	}

	// TODO: more filters

	return q
}

// sanitizeSortField 排序白名单
func (r *InferServiceRepo) sanitizeSortField(input string) string {
	switch input {
	// 暂时没有需要做名称转换的
	case "name", "state", "organization_id", "project_id", "scope_type",
		"created_at", "updated_at", "owner_id", "creator_id":
		return input
	default:
		return ""
	}
}
