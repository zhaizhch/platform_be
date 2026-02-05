package repo

import (
	"context"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// InferServiceRepo 发布的推理服务的数据仓库。
type InferServiceRepo struct{}

// NewInferServiceRepo 创建的发布推理服务仓库实现。
func NewInferServiceRepo() *InferServiceRepo { return &InferServiceRepo{} }

// ==================== 通用工具函数 ====================

// validateTxAndService 验证事务和服务对象的通用函数
func validateTxAndService(tx *gorm.DB, service *api.InferServicePO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	if service == nil || service.ID.IsEmpty() {
		return ErrInvalidService
	}
	return nil
}

// handleConstraintError 处理约束冲突错误的通用函数
func handleConstraintError(err error) error {
	if err == nil {
		return nil
	}
	if IsConstraintViolation(err) {
		return ErrConstraintViolation
	}
	return err
}

// ==================== CRUD 操作 ====================

// Add 新增一条已发布推理服务记录。
func (r *InferServiceRepo) Add(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	if err := validateTxAndService(tx, service); err != nil {
		return err
	}

	err := tx.WithContext(ctx).Create(service).Error
	return handleConstraintError(err)
}

// Delete 删除一条已发布推理服务记录。
func (r *InferServiceRepo) Delete(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	if err := validateTxAndService(tx, service); err != nil {
		return err
	}

	return tx.WithContext(ctx).Where("id = ?", service.ID).Delete(&api.InferServicePO{}).Error
}

// BatchDelete 批量删除推理服务记录
func (r *InferServiceRepo) BatchDelete(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
) ([]types.UUID, []*api.DeleteFailureItem, error) {
	if tx == nil {
		return nil, nil, gorm.ErrInvalidDB
	}
	if len(ids) == 0 {
		return nil, nil, nil
	}

	// 直接按ID批量删除
	result := tx.WithContext(ctx).
		Where("id IN ?", ids).
		Delete(&api.InferServicePO{})
	if result.Error != nil {
		return nil, nil, result.Error
	}

	// 如果所有记录都成功删除，直接返回
	if result.RowsAffected >= int64(len(ids)) {
		return ids, nil, nil
	}

	// 部分删除失败，查询哪些ID仍然存在
	var remaining []*api.InferServicePO
	if err := tx.WithContext(ctx).
		Where("id IN ? AND deleted_at IS NULL", ids).
		Find(&remaining).Error; err != nil {
		// 如果查询失败，假设所有都成功（保守处理）
		return ids, nil, nil
	}

	// 构建剩余ID集合
	remainingSet := make(map[types.UUID]bool, len(remaining))
	for _, svc := range remaining {
		remainingSet[svc.ID] = true
	}

	// 分离成功和失败的ID
	successIDs := make([]types.UUID, 0, len(ids))
	var failures []*api.DeleteFailureItem

	for _, id := range ids {
		if !remainingSet[id] {
			successIDs = append(successIDs, id)
		} else {
			failures = append(failures, &api.DeleteFailureItem{
				ID:           id.String(),
				ErrorMessage: "failed to delete inference service",
				ErrorCode:    "INTERNAL_ERROR",
			})
		}
	}

	return successIDs, failures, nil
}

// DeleteByServingTask 删除在线推理任务时清理服务发布表
func (r *InferServiceRepo) DeleteByServingTask(ctx context.Context, tx *gorm.DB, taskID types.UUID) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	if taskID.IsEmpty() {
		return ErrInvalidService
	}

	// 删除主记录
	if err := tx.WithContext(ctx).Where("id = ?", taskID).
		Delete(&api.InferServicePO{}).Error; err != nil {
		return err
	}

	// 设置关联服务状态为已删除
	return r.UpdateStateByTaskID(ctx, tx, taskID, api.InferServiceStateStale)
}

// UpdateStateByTaskID 根据推理任务ID批量更新关联的推理服务状态
// 主要用于批量更新状态，比如在用、停用等
func (r *InferServiceRepo) UpdateStateByTaskID(
	ctx context.Context,
	tx *gorm.DB,
	taskID types.UUID,
	state api.InferServiceState,
) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	if taskID.IsEmpty() {
		return ErrInvalidService
	}

	return tx.WithContext(ctx).Model(&api.InferServicePO{}).
		Where("infer_serving_id = ? AND deleted_at IS NULL", taskID).
		Updates(map[string]interface{}{
			"state":      state,
			"updated_at": time.Now(),
		}).Error
}

// Update 更新一条已发布推理服务记录。
func (r *InferServiceRepo) Update(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	if err := validateTxAndService(tx, service); err != nil {
		return err
	}

	err := tx.WithContext(ctx).Model(&api.InferServicePO{}).Where("id = ?", service.ID).
		Select("*").Updates(service).Error
	return handleConstraintError(err)
}

// UpdateFields 更新指定字段，只更新传入的字段，不影响其他字段
func (r *InferServiceRepo) UpdateFields(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
	updates map[string]interface{},
) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	if id.IsEmpty() {
		return ErrInvalidService
	}

	if len(updates) == 0 {
		return nil // 没有更新内容，直接返回
	}

	// 确保更新时间戳
	updates["updated_at"] = time.Now()

	// 执行更新操作，只更新指定的字段
	result := tx.WithContext(ctx).
		Model(&api.InferServicePO{}).
		Where("id = ?", id).
		Updates(updates)
	if result.Error != nil {
		return handleConstraintError(result.Error)
	}
	// 检查是否有记录被更新（如果服务不存在，RowsAffected 为 0）
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// DeleteByScope 按范围删除已发布推理服务记录。
// 用于处理三种场景：
// 1. 删除指定用户的所有推理服务（is_remove_member=true, user_id>0）
// 2. 删除用户在指定组织/项目中的推理服务（is_remove_member=true, user_id>0, scope_id非空）
// 3. 删除指定组织/项目中的所有推理服务（is_remove_member=false, user_id=0, scope_id非空）
func (r *InferServiceRepo) DeleteByScope(
	ctx context.Context,
	tx *gorm.DB,
	scopeType types.OwnerType,
	scopeID types.UUID,
	isRemoveMember bool,
	userID int64,
) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	query := tx.WithContext(ctx).Where("deleted_at IS NULL")

	// 场景: 彻底删除用户 - 删除指定用户的所有推理服务
	if isRemoveMember && userID > 0 && scopeType == types.OwnerTypePlatform {
		query = query.Where("owner_id = ? AND scope_type = ?", userID, types.OwnerTypeUser)
		return query.Delete(&api.InferServicePO{}).Error
	}

	if (scopeType == types.OwnerTypeOrganization || scopeType == types.OwnerTypeProject) && !scopeID.IsEmpty() {
		// 场景: 彻底删除组织单元 - 删除指定组织/项目中的所有推理服务
		if !isRemoveMember {
			switch scopeType {
			case types.OwnerTypeOrganization:
				query = query.Where("organization_id = ?", scopeID)
			case types.OwnerTypeProject:
				query = query.Where("project_id = ?", scopeID)
			default:
				// 其他范围类型不适用于推理服务
				return ErrInvalidCondition
			}
			return query.Delete(&api.InferServicePO{}).Error
		}

		// 场景: 从组织单元删除用户成员 - 删除用户在指定组织/项目中的推理服务
		if isRemoveMember && userID > 0 {
			query = query.Where("owner_id = ? AND scope_type = ?", userID, types.OwnerTypeUser)
			switch scopeType {
			case types.OwnerTypeOrganization:
				query = query.Where("organization_id = ?", scopeID)
			case types.OwnerTypeProject:
				query = query.Where("project_id = ?", scopeID)
			default:
				return ErrInvalidCondition
			}
			return query.Delete(&api.InferServicePO{}).Error
		}
	}

	// 如果走到这里，说明参数组合不合法
	return ErrInvalidCondition
}

// ==================== 查询操作 ====================

// get 根据主键ID查询已发布推理服务的内部方法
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
	db := tx.WithContext(ctx).Clauses(clauses...).Where("id = ?", id)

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
	return r.get(ctx, tx, id, clause.Locking{Strength: "UPDATE"})
}

// GetBatchByIDs 批量查询指定ID的推理服务，支持组织和项目过滤
func (r *InferServiceRepo) GetBatchByIDs(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
	organizationID, projectID types.UUID,
) ([]*api.InferServicePO, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}
	if len(ids) == 0 {
		return []*api.InferServicePO{}, nil
	}

	query := tx.WithContext(ctx).
		Where("id IN ? AND deleted_at IS NULL", ids)

	// 如果提供了组织ID，添加组织过滤条件
	if !organizationID.IsEmpty() {
		query = query.Where("organization_id = ?", organizationID)
	}

	// 如果提供了项目ID，添加项目过滤条件
	if !projectID.IsEmpty() {
		query = query.Where("project_id = ?", projectID)
	}

	var services []*api.InferServicePO
	if err := query.Find(&services).Error; err != nil {
		return nil, err
	}

	return services, nil
}

// ==================== 列表查询 ====================

// List 查询发布服务列表。
func (r *InferServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	params *api.InferServiceQueryParams,
) ([]*api.InferServicePO, int64, error) {
	if tx == nil {
		return nil, 0, gorm.ErrInvalidDB
	}

	// 构建基础查询
	q := tx.WithContext(ctx).
		Table("infer_serving_services s").
		Select(`
			s.id, s.name, s.infer_serving_id, s.scope_type,
			s.organization_id, s.project_id, s.owner_id, s.state,
			s.creator_id, s.model_info, s.description,
			s.created_at, s.updated_at, s.deleted_at,
			COALESCE(i.health_status, 0) as health_status,
			COALESCE(i.endpoint_url, '') as endpoint_url,
			COALESCE(i.runtime_info->>'protocol', 'openai') as protocol`).
		Joins("LEFT JOIN infer_serving_instances i ON s.infer_serving_id = i.infer_serving_id AND i.deleted_at IS NULL").
		Where("s.deleted_at IS NULL")

	// 应用过滤条件
	q = r.applyBasicFilters(q, params)
	q = r.applyVisibilityFilters(q, params)

	// 统计总数
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 应用排序和分页
	q = r.applySortingAndPaging(q, params)

	// 查询列表
	var list []*api.InferServicePO
	if err := q.Find(&list).Error; err != nil {
		return nil, 0, err
	}

	return list, total, nil
}

// InferServiceOwnerInfo 模型发布服务owner信息
type InferServiceOwnerInfo struct {
	ScopeType      types.OwnerType `gorm:"column:scope_type"`      // 作用域类型
	OrganizationID types.UUID      `gorm:"column:organization_id"` // 所属组织ID
	ProjectID      types.UUID      `gorm:"column:project_id"`      // 所属项目ID
	OwnerID        int64           `gorm:"column:owner_id"`        // 所属用户ID
	DeployMode     int32           `gorm:"column:deploy_mode"`     // 部署模式
}

// GetByModel 查询发布服务列表, model_id/state精确匹配
func (r *InferServiceRepo) GetByModel(
	ctx context.Context,
	tx *gorm.DB,
	modelID string,
	state api.InferServiceState,
) ([]*InferServiceOwnerInfo, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	// 查询列表
	var list []*InferServiceOwnerInfo
	err := tx.WithContext(ctx).
		Table("infer_serving_services s").
		Select(`
			s.infer_serving_id, s.scope_type,
			s.organization_id, s.project_id, s.owner_id, i.deploy_mode`).
		Joins("LEFT JOIN infer_serving i ON s.infer_serving_id = i.id AND i.deleted_at IS NULL").
		Where("s.state = ?", state).
		Where("s.deleted_at is NULL").
		Where("s.model_info->>'served_name' = ?", modelID).Find(&list).Error
	if err != nil {
		return nil, err
	}

	return list, nil
}

// applyBasicFilters 应用基础过滤条件
func (r *InferServiceRepo) applyBasicFilters(q *gorm.DB, params *api.InferServiceQueryParams) *gorm.DB {
	// 检查是否使用了表别名（通过检查查询是否包含 JOIN）
	hasTableAlias := r.hasTableAlias(q)

	if name := strings.TrimSpace(params.Name); name != "" {
		if hasTableAlias {
			q = q.Where("s.name ILIKE ?", "%"+util.EscapeLikePattern(name)+"%")
		} else {
			q = q.Where("name ILIKE ?", "%"+util.EscapeLikePattern(name)+"%")
		}
	}
	if len(params.States) > 0 {
		if hasTableAlias {
			q = q.Where("s.state IN ?", params.States)
		} else {
			q = q.Where("state IN ?", params.States)
		}
	}
	if len(params.HealthStatuses) > 0 {
		// 直接使用JOIN后的字段进行过滤
		q = q.Where("COALESCE(i.health_status, 0) IN ?", params.HealthStatuses)
	}
	if len(params.OwnerTypes) > 0 {
		if hasTableAlias {
			q = q.Where("s.scope_type IN ?", params.OwnerTypes)
		} else {
			q = q.Where("scope_type IN ?", params.OwnerTypes)
		}
	}
	if modelID := strings.TrimSpace(params.ModelID); modelID != "" {
		if hasTableAlias {
			q = q.Where("s.model_info->>'served_name' ILIKE ?", "%"+util.EscapeLikePattern(modelID)+"%")
		} else {
			q = q.Where("model_info->>'served_name' ILIKE ?", "%"+util.EscapeLikePattern(modelID)+"%")
		}
	}
	if len(params.ModelTypes) > 0 {
		if hasTableAlias {
			q = q.Where("s.model_info->>'type' IN ?", params.ModelTypes)
		} else {
			q = q.Where("model_info->>'type' IN ?", params.ModelTypes)
		}
	}
	if params.Protocol != "" {
		// 协议过滤逻辑：直接使用JOIN后的实例表中的 JSONB 冗余字段
		q = q.Where("COALESCE(i.runtime_info->>'protocol', 'openai') = ?", params.Protocol)
	}
	return q
}

// hasTableAlias 检查查询是否使用了表别名
func (r *InferServiceRepo) hasTableAlias(q *gorm.DB) bool {
	// 通过检查查询语句是否包含 JOIN 来判断是否使用了表别名
	// 这是一个简单的启发式方法，实际项目中可能需要更复杂的检测
	statement := q.Statement
	if statement == nil {
		return false
	}

	// 检查是否有 JOIN 子句
	return len(statement.Joins) > 0
}

// applySortingAndPaging 应用排序和分页
func (r *InferServiceRepo) applySortingAndPaging(q *gorm.DB, params *api.InferServiceQueryParams) *gorm.DB {
	// 不分表
	if params.Page == -1 || params.PageSize == -1 {
		return q
	}

	// 排序
	col := r.sanitizeSortField(params.Paging.Sort)
	if col == "" {
		col = types.CreatedAt
	}

	desc := !strings.EqualFold(params.Paging.Order, "ASC")
	q = q.Order(clause.OrderByColumn{
		Column: clause.Column{Name: col},
		Desc:   desc,
	}).Order("id DESC") // 次级排序保证稳定性

	// 分页
	return q.Offset(params.Paging.Offset()).Limit(params.Paging.Limit())
}

// sanitizeSortField 排序白名单
func (r *InferServiceRepo) sanitizeSortField(input string) string {
	allowedFields := map[string]string{
		"name":            "name",
		"state":           "state",
		"organization_id": "organization_id",
		"project_id":      "project_id",
		"owner_type":      "scope_type",
		"created_at":      "created_at",
		"updated_at":      "updated_at",
		"owner_id":        "owner_id",
		"creator_id":      "creator_id",
		"health_status":   "COALESCE(i.health_status, 0)",
	}

	if field, exists := allowedFields[input]; exists {
		return field
	}
	return ""
}

// ==================== 统计查询 ====================

// ReportCounts 统计某个范围内的服务总数量与其中指定 owner 的服务数量。
func (r *InferServiceRepo) ReportCounts(
	ctx context.Context,
	tx *gorm.DB,
	param *api.InferServiceReportParams,
) (ownerCount, scopeCount int64, err error) {
	if tx == nil {
		return 0, 0, gorm.ErrInvalidDB
	}

	// 构建基础查询
	base := tx.WithContext(ctx).
		Table((&api.InferServicePO{}).TableName()).
		Where("deleted_at IS NULL")

	// 应用可见性查询
	db := r.applyVisibilityFilters(base, param)

	// 执行统计查询
	type row struct {
		ScopeCount int64
		OwnerCount int64
	}
	var out row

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

// ==================== 可见性查询构建 ====================

// applyVisibilityFilters 基于用户的(可见性/可管理性)构建查询条件（通过OR来拼接）：
// - 平台共享：scope_type = PLATFORM
// - 组织共享：scope_type = ORGANIZATION；若给定 OrgIDs（非all），则 organization_id IN OrgIDs
// - 项目共享：
//   - 若给定 ProjIDs（非all）：scope_type = PROJECT 且 project_id IN ProjIDs
//   - 若 ProjIDs 为 all：
//   - 若给定 OrgIDs（非all）：scope_type = PROJECT 且 organization_id IN OrgIDs
//   - Org 为 all：scope_type = PROJECT（所有项目）
//
// - 个人私有（仅本人）：规则同项目共享，但需额外 owner_id = OwnerID
func (r *InferServiceRepo) applyVisibilityFilters(
	base *gorm.DB,
	param api.VisibilityParams,
) *gorm.DB {
	// 使用 Session 创建新会话，但保持相同的连接和表结构
	vis := base.Session(&gorm.Session{}).Where("1 = 0")

	switch param.GetScopeType() {
	case types.OwnerTypePlatform:
		vis = addPlatformVisibility(vis)
		vis = addOrganizationVisibility(vis, param)
		vis = addProjectVisibility(vis, param)
		vis = addPersonalVisibility(vis, param)
	case types.OwnerTypeOrganization:
		vis = addOrganizationVisibility(vis, param)
		vis = addProjectVisibility(vis, param)
		vis = addPersonalVisibility(vis, param)
	case types.OwnerTypeProject:
		vis = addProjectVisibility(vis, param)
		vis = addPersonalVisibility(vis, param)
	case types.OwnerTypeUser:
		vis = addPersonalVisibility(vis, param)
	}

	// 把 OR 组整体 AND 回主查询（嵌套 WHERE，非子查询）
	return base.Where(vis)
}

// addPlatformVisibility 添加平台共享分支
func addPlatformVisibility(q *gorm.DB) *gorm.DB {
	return q.Or("scope_type = ?", int32(types.OwnerTypePlatform))
}

// addOrganizationVisibility 添加组织共享分支
func addOrganizationVisibility(q *gorm.DB, param api.VisibilityParams) *gorm.DB {
	OrgIDs := param.GetVisibleOrgs()
	if len(OrgIDs) > 0 {
		return q.Or("scope_type = ? AND organization_id IN ?", int32(types.OwnerTypeOrganization), OrgIDs)
	}
	return q
}

// addProjectVisibility 添加项目共享分支 (按项目过滤时， 传入的一定是可见组织内的项目列表，所以无需叠加组织条件)
func addProjectVisibility(q *gorm.DB, param api.VisibilityParams) *gorm.DB {
	ProjIDs := param.GetVisibleProjects()
	if len(ProjIDs) > 0 {
		return q.Or("scope_type = ? AND project_id IN ?", int32(types.OwnerTypeProject), ProjIDs)
	}
	return q
}

// addPersonalVisibility 添加个人私有分支
func addPersonalVisibility(q *gorm.DB, param api.VisibilityParams) *gorm.DB {
	OwnerID := param.GetOwnerID()
	ProjIDs := param.GetVisibleProjects()

	// 如果 OwnerID > 0 且 ProjIDs 不为空，则查看个人在可见项目中的私有服务
	if OwnerID > 0 && len(ProjIDs) > 0 {
		return q.Or(
			"scope_type = ? AND owner_id = ? AND project_id IN ?",
			int32(types.OwnerTypeUser),
			OwnerID,
			ProjIDs,
		)
	}

	if OwnerID > 0 {
		// 如果 OwnerID > 0 但 ProjIDs 为空，说明当前范围内没有项目，直接返回（个人服务一定在项目里）
		return q
	}

	// 如果没有 OwnerID，但有 ProjIDs，则查看指定项目中的所有个人服务
	if len(ProjIDs) > 0 {
		return q.Or("scope_type = ? AND project_id IN ?", int32(types.OwnerTypeUser), ProjIDs)
	}

	return q
}
