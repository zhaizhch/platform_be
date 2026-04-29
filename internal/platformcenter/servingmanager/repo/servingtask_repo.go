package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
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

// GetBatchByIDs 批量查询指定ID的推理任务，支持组织和项目过滤
func (r *ServingTaskRepo) GetBatchByIDs(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
	organizationID, projectID types.UUID,
) ([]*api.ServingTaskPO, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}
	if len(ids) == 0 {
		return []*api.ServingTaskPO{}, nil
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

	var tasks []*api.ServingTaskPO
	if err := query.Find(&tasks).Error; err != nil {
		return nil, err
	}

	return tasks, nil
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

	// 构建基础查询
	q := tx.WithContext(ctx).
		Table("infer_serving s").
		Select(`
			s.id,
			s.name,
			s.version,
			s.organization_id,
			s.project_id,
			s.creator_id,
			s.state,
			s.job_id,
			s.desired_replicas,
			s.created_at,
			s.updated_at,
			s.started_at,
			s.stopped_at,
			s.deploy_mode,
			s.task_type,
			COALESCE((s.serving_config->>'enable_auto_fault_tolerance')::boolean, false) AS enable_auto_fault_tolerance,
			s.model_info,
			s.ongoing_status,
			COALESCE(s.resources->>'queue_id', '') as queue_id,
			COALESCE(s.resources->>'queue_name', '') as queue_name,
			COALESCE(s.resources->>'priority', '') as priority,
			COALESCE(i.health_status, 0) as health_status,
			COALESCE(i.endpoint_url, '') as endpoint_url
		`).
		Joins("LEFT JOIN infer_serving_instances i ON s.id = i.infer_serving_id AND i.deleted_at IS NULL").
		Where("s.deleted_at IS NULL")

	// 应用过滤条件
	q = applyServingTaskFilters(q, params)

	// 统计总数
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 应用排序和分页
	col := sanitizeSortField(params.Paging.Sort)
	if col == "" {
		col = "s.created_at"
	}
	desc := true
	if strings.EqualFold(params.Paging.Order, "ASC") {
		desc = false
	}
	q = q.Order(clause.OrderByColumn{
		Column: clause.Column{Name: col},
		Desc:   desc,
	}).Order("s.id DESC") // 次级排序保证稳定性
	q.Offset(params.Paging.Offset()).Limit(params.Paging.Limit())

	// 查询结果到临时结构
	type resultRow struct {
		api.ServingTaskInfo
		QueueIDStr   string `gorm:"column:queue_id"`
		QueueName    string `gorm:"column:queue_name"`
		Priority     string `gorm:"column:priority"`
		HealthStatus int32  `gorm:"column:health_status"`
		EndpointURL  string `gorm:"column:endpoint_url"`
	}

	var rows []resultRow
	if err := q.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	// 转换为最终结果
	list := make([]*api.ServingTaskInfo, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		task := &row.ServingTaskInfo

		// 解析 QueueID
		if row.QueueIDStr != "" {
			if id, err := types.ParseUUID(row.QueueIDStr); err == nil {
				task.QueueID = id
			}
		}

		// 设置额外字段
		task.QueueName = row.QueueName
		task.Priority = row.Priority
		task.HealthStatus = row.HealthStatus
		task.EndpointURL = row.EndpointURL

		list = append(list, task)
	}

	return list, total, nil
}

// applyServingTaskFilters 应用查询过滤条件
func applyServingTaskFilters(q *gorm.DB, params *api.ServingTaskQueryParams) *gorm.DB {
	if name := strings.TrimSpace(params.Name); name != "" {
		q = q.Where("s.name ILIKE ?", "%"+util.EscapeLikePattern(name)+"%")
	}

	if !params.OrganizationID.IsEmpty() {
		q = q.Where("s.organization_id = ?", params.OrganizationID)
	}

	// 处理项目过滤逻辑
	if !params.ProjectID.IsEmpty() {
		// 如果指定了具体项目ID，优先使用它
		q = q.Where("s.project_id = ?", params.ProjectID)
	} else if len(params.VisibleProjects) > 0 {
		// 否则使用可见项目列表
		q = q.Where("s.project_id IN ?", params.VisibleProjects)
	}

	if !params.QueueID.IsEmpty() {
		q = q.Where("s.resources->>'queue_id' = ?", params.QueueID.String())
	}

	if params.CreatorID > 0 {
		q = q.Where("s.creator_id = ?", params.CreatorID)
	}

	if len(params.States) > 0 {
		q = q.Where("s.state IN ?", params.States)
	}

	if len(params.DeployModes) > 0 {
		q = q.Where("s.deploy_mode IN ?", params.DeployModes)
	}

	if len(params.TaskTypes) > 0 {
		q = q.Where("s.task_type IN ?", params.TaskTypes)
	}

	// 支持按大类过滤（如所有 APP 子类型）
	if params.TaskTypeFamily == "inference" {
		q = q.Where("s.task_type = 0 OR (s.task_type >= 100 AND s.task_type < 200)")
	} else if params.TaskTypeFamily == "app" {
		q = q.Where(
			"(s.task_type >= 300 AND s.task_type < 400) OR s.task_type IN ?",
			[]int32{
				int32(api.ServingTaskTypeAppInternalDataLabel),
				int32(api.ServingTaskTypeAppInternalJupyter),
			},
		)
	}

	if len(params.HealthStatuses) > 0 {
		// 直接使用JOIN后的字段进行过滤
		q = q.Where("COALESCE(i.health_status, 0) IN ?", params.HealthStatuses)
	}

	if len(params.Priorities) > 0 {
		// 构建JSON查询条件
		priorityConditions := make([]string, len(params.Priorities))
		args := make([]interface{}, len(params.Priorities))
		for i, priority := range params.Priorities {
			priorityConditions[i] = "s.resources->>'priority' = ?"
			args[i] = priority
		}
		q = q.Where("("+strings.Join(priorityConditions, " OR ")+")", args...)
	}

	return q
}

// sanitizeSortField 排序白名单
func sanitizeSortField(input string) string {
	switch input {
	case "name", "state", "organization_id", "project_id", "user_id",
		"deploy_mode", "task_type", "created_at", "updated_at", "started_at":
		return "s." + input
	case "queue_id", "priority":
		return "s.resources->>'" + input + "'"
	case "health_status":
		return "COALESCE(i.health_status, 0)" // 使用JOIN后的字段
	default:
		return "s.created_at"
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
	if len(param.VisibleOrgs) > 0 {
		// 指定组织：按组织ID过滤
		q = q.Where("organization_id IN ?", param.VisibleOrgs)
	}

	if len(param.VisibleProjects) > 0 {
		// 指定项目：按项目ID过滤
		q = q.Where("project_id IN ?", param.VisibleProjects)
	}

	// 添加用户过滤
	if param.OwnerID > 0 {
		q = q.Where("creator_id = ?", param.OwnerID)
	}

	// 添加状态过滤
	if len(param.States) > 0 {
		q = q.Where("state IN ?", param.States)
	}

	if param.TaskTypeFamily == "inference" {
		q = q.Where("task_type = 0 OR (task_type >= 100 AND task_type < 200)")
	} else if param.TaskTypeFamily == "app" {
		q = q.Where(
			"(task_type >= 300 AND task_type < 400) OR task_type IN ?",
			[]int32{
				int32(api.ServingTaskTypeAppInternalDataLabel),
				int32(api.ServingTaskTypeAppInternalJupyter),
			},
		)
	}

	return q
}

// UpdateStatus 更新任务的状态相关字段
// 这个方法专门用于状态变更，只更新指定的字段，不影响其他字段
func (r *ServingTaskRepo) UpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	taskID types.UUID,
	updates map[string]interface{},
) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	if taskID.IsEmpty() {
		return ErrInvalidTask
	}

	if len(updates) == 0 {
		return nil // 没有更新内容，直接返回
	}

	// 自动递增 epoch（如果调用者没有显式设置）
	if _, exists := updates["epoch"]; !exists {
		updates["epoch"] = gorm.Expr("epoch + 1")
	}

	// 确保更新时间戳
	updates["updated_at"] = time.Now()

	// 执行更新操作，只更新指定的字段
	err := tx.WithContext(ctx).
		Model(&api.ServingTaskPO{}).
		Where("id = ?", taskID).
		Updates(updates).Error
	if err != nil {
		// 使用通用函数检测约束冲突错误
		if IsConstraintViolation(err) {
			return ErrConstraintViolation
		}
		return err
	}

	return nil
}

// FindTaskIDByAppHostname 全局按 app_hostname 精确匹配查找冲突任务 ID（未软删）。
func (r *ServingTaskRepo) FindTaskIDByAppHostname(
	ctx context.Context,
	tx *gorm.DB,
	hostname string,
	excludeTaskID types.UUID,
) (types.UUID, error) {
	if tx == nil {
		return types.UUID{}, gorm.ErrInvalidDB
	}
	if hostname == "" {
		return types.UUID{}, nil
	}

	var ids []types.UUID
	q := tx.WithContext(ctx).Model(&api.ServingTaskPO{}).
		Where("deleted_at IS NULL").
		Where(
			"(serving_config #>> '{custom_backend,app_hostname}') = ?",
			hostname,
		)
	if !excludeTaskID.IsEmpty() {
		q = q.Where("id <> ?", excludeTaskID)
	}
	if err := q.Limit(1).Pluck("id", &ids).Error; err != nil {
		return types.UUID{}, err
	}
	if len(ids) == 0 {
		return types.UUID{}, nil
	}
	return ids[0], nil
}

// GetByJobID 获取指定JobID的推理任务数据库对象。
func (r *ServingTaskRepo) GetByJobID(ctx context.Context, tx *gorm.DB, jobID string) (*api.ServingTaskPO, error) {
	if tx == nil {
		return nil, gorm.ErrInvalidDB
	}

	var task api.ServingTaskPO
	err := tx.WithContext(ctx).Where("job_id = ?", jobID).Take(&task).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // Not found returns nil without error
		}
		return nil, err
	}
	return &task, nil
}
