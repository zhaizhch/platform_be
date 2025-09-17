package repo

import (
	"context"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ServingTaskRepo 在线推理任务的数据仓库
type ServingTaskRepo struct{}

// NewServingTaskRepo 创建的在线推理任务仓库实现。
func NewServingTaskRepo() *ServingTaskRepo { return &ServingTaskRepo{} }

// Add 新增一条在线推理任务记录。
func (r *ServingTaskRepo) Add(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	// gorm 创建时会自动处理 task == nil 的情况，返回ErrInvalidValue
	err := tx.WithContext(ctx).Create(task).Error
	if err != nil {
		// 使用通用函数检测约束冲突错误
		if IsConstraintViolation(err) {
			return ErrConstraintViolation
		}

		return err
	}

	return nil
}

// Delete 删除一条在线推理任务记录（软删除）。
func (r *ServingTaskRepo) Delete(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	if task == nil || task.ID.IsEmpty() {
		// 需要处理入参，防止panic
		return ErrInvalidTask
	}

	return tx.WithContext(ctx).Where("id = ?", task.ID).Delete(&api.ServingTaskPO{}).Error
}

// Update 更新一条在线推理任务记录（事务由外层传入）。
func (r *ServingTaskRepo) Update(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	if task == nil || task.ID.IsEmpty() {
		// 需要处理入参，防止panic
		return ErrInvalidTask
	}
	// 此函数需要业务层起事务，先select for update再更新
	err := tx.WithContext(ctx).Model(&api.ServingTaskPO{}).Where("id = ?", task.ID).
		Select("*").Updates(task).Error
	if err != nil {
		// 使用通用函数检测约束冲突错误
		if IsConstraintViolation(err) {
			return ErrConstraintViolation
		}

		return err
	}

	return nil
}

// get private function for querying tasks by ID, supporting custom query options.
func (r *ServingTaskRepo) get(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
	clauses ...clause.Expression,
) (*api.ServingTaskPO, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	if id.IsEmpty() {
		return nil, ErrInvalidTask
	}

	var task api.ServingTaskPO
	// 构建查询并应用传入的子句 (e.g., locking)
	// Build the query and apply incoming clauses (e.g., locking).
	db := tx.WithContext(ctx).Clauses(clauses...).Where("id = ?", id)

	// 使用 Take 来获取一条记录。Take 会在找不到记录时返回 gorm.ErrRecordNotFound。
	// Use Take to get one record. It returns gorm.ErrRecordNotFound if no record is found.
	err := db.Take(&task).Error
	if err != nil {
		return nil, err
	}

	return &task, nil
}

// Get 根据主键ID查询任务。
func (r *ServingTaskRepo) Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error) {
	return r.get(ctx, tx, id)
}

// GetForUpdate 根据主键ID查询任务并加行级锁。
func (r *ServingTaskRepo) GetForUpdate(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error) {
	return r.get(ctx, tx, id, clause.Locking{Strength: "UPDATE"}) // 传入locking clause
}

// GetWithInstance 根据主键ID查询任务及其运行时实例信息
// 这个方法会关联查询 infer_serving 和 infer_serving_instances 两张表
func (r *ServingTaskRepo) GetWithInstance(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingTaskPO, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	if id.IsEmpty() {
		return nil, ErrInvalidTask
	}

	var task api.ServingTaskPO

	// 使用 GORM 的 Preload 功能关联查询运行时实例信息
	// 注意：这里会进行左连接，如果没有对应的实例记录，RuntimeInstance 将为 nil
	err := tx.WithContext(ctx).
		Preload("RuntimeInstance").
		Where("id = ?", id).
		Take(&task).Error
	if err != nil {
		return nil, err
	}

	return &task, nil
}

// List 按过滤条件、分页与排序查询任务列表。
func (r *ServingTaskRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	params *api.ServingTaskQueryParams,
) ([]*api.ServingTaskInfo, int64, error) {
	if tx == nil {
		return nil, 0, gorm.ErrInvalidDB
	}
	q := tx.WithContext(ctx).Model(&api.ServingTaskPO{})
	q = applyServingTaskFilters(q, params)

	// 统计总数
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 排序
	col := sanitizeSortField(params.Paging.Sort)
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
	var list []*api.ServingTaskInfo
	if err := q.Find(&list).Error; err != nil {
		return nil, 0, err
	}

	return list, total, nil
}

// applyServingTaskFilters 应用查询过滤条件
func applyServingTaskFilters(q *gorm.DB, params *api.ServingTaskQueryParams) *gorm.DB {
	if name := strings.TrimSpace(params.Name); name != "" {
		q = q.Where("name ILIKE ?", "%"+name+"%")
	}

	if !params.OrganizationID.IsEmpty() {
		q = q.Where("organization_id = ?", params.OrganizationID)
	}

	if !params.ProjectID.IsEmpty() {
		q = q.Where("project_id = ?", params.ProjectID)
	}

	if params.CreatorID > 0 {
		q = q.Where("creator_id = ?", params.CreatorID)
	}

	if len(params.States) > 0 {
		q = q.Where("state IN ?", params.States)
	}

	if params.DeployMode != "" {
		q = q.Where("deploy_mode = ?", params.DeployMode)
	}
	// TODO 按machine_model过滤, 目前字段在jsonb中， 后续看情况支持

	return q
}

// sanitizeSortField 排序白名单
func sanitizeSortField(input string) string {
	switch input {
	// 暂时没有需要做名称转换的
	case "name", "state", "organization_id", "project_id", "user_id",
		"deploy_mode", "created_at", "updated_at", "started_at":
		return input
	default:
		return ""
	}
}

// ReportCountsByState 统计指定范围内按状态分组的推理任务数量（高效单次查询）。
func (r *ServingTaskRepo) ReportCountsByState(
	ctx context.Context,
	tx *gorm.DB,
	param *api.ServingTaskReportParams,
) (map[string]int64, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	// 基于任务表并添加软删除过滤与上下文
	base := tx.WithContext(ctx).
		Table((&api.ServingTaskPO{}).TableName()).
		Where("deleted_at IS NULL")

	// 构建可见性查询（不包含状态过滤，因为我们要统计所有状态）
	paramWithoutStates := *param
	paramWithoutStates.States = nil
	db := r.buildVisibilityQuery(base, &paramWithoutStates)

	// 构建动态的SELECT语句
	// 预分配容量：1个total + 最多6个状态
	selectParts := make([]string, 0, 7)
	selectParts = append(selectParts, "COUNT(*) AS total")

	// 根据传入的状态参数构建CASE WHEN语句
	statesToQuery := param.States
	if len(statesToQuery) == 0 {
		// 如果没有指定状态，统计所有状态（除了unspecified），按固定顺序
		allStates := []api.ServingTaskState{
			api.ServingTaskStateNotDeployed,
			api.ServingTaskStateDeployFailed,
			api.ServingTaskStateDeploying,
			api.ServingTaskStateDeployed,
			api.ServingTaskStateScaling,
			api.ServingTaskStateStopping,
		}
		statesToQuery = allStates
	} else if len(statesToQuery) == 1 && statesToQuery[0] == api.ServingTaskStateUnspecified {
		// 如果只有一个状态且是unspecified，则仅返回total
		statesToQuery = nil
	}

	for _, state := range statesToQuery {
		stateName := state.String()
		selectParts = append(
			selectParts,
			fmt.Sprintf("COUNT(CASE WHEN state = %d THEN 1 END) AS %s", int32(state), stateName),
		)
	}

	selectSQL := strings.Join(selectParts, ", ")

	// 执行查询并获取结果
	rows, err := db.Select(selectSQL).Rows()
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil { //nolint:revive // 忽略关闭错误
			// 记录错误但不影响主流程
		}
	}()

	resultMap := make(map[string]int64)

	if rows.Next() {
		// 获取列名
		columns, err := rows.Columns()
		if err != nil {
			return nil, err
		}

		// 创建扫描目标
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		// 扫描数据
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, err
		}

		// 将结果映射到map中
		for i, col := range columns {
			if val, ok := values[i].(int64); ok {
				resultMap[col] = val
			}
		}
	}

	return resultMap, nil
}

// buildVisibilityQuery 构建基于范围的可见性查询
func (r *ServingTaskRepo) buildVisibilityQuery(
	base *gorm.DB,
	param *api.ServingTaskReportParams,
) *gorm.DB {
	q := base

	// 根据范围参数构建查询条件
	if !param.OrgAll && len(param.OrgIDs) > 0 {
		// 指定组织：按组织ID过滤
		q = q.Where("organization_id IN ?", param.OrgIDs)
	}

	if !param.ProjAll && len(param.ProjIDs) > 0 {
		// 指定项目：按项目ID过滤
		q = q.Where("project_id IN ?", param.ProjIDs)
	}

	// 添加用户过滤
	if param.OwnerID > 0 {
		q = q.Where("creator_id = ?", param.OwnerID)
	}

	// 添加状态过滤
	if len(param.States) > 0 {
		q = q.Where("state IN ?", param.States)
	}

	return q
}
