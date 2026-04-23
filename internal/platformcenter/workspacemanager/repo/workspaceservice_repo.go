// Package repo 包含与开发环境任务相关的数据访问逻辑。
package repo

import (
	"context"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/api/entity"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// WorkspaceServiceRepo 实现 WorkspaceServiceRepoInterface 接口
type WorkspaceServiceRepo struct{}

// NewWorkspaceServiceRepo 创建 WorkspaceServiceRepo 实例
func NewWorkspaceServiceRepo() WorkspaceServiceRepoInterface {
	return &WorkspaceServiceRepo{}
}

// Add 新增一条开发环境任务记录。
func (r *WorkspaceServiceRepo) Add(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error {
	return tx.WithContext(ctx).Create(workspace).Error
}

// Delete 软删除一条开发环境任务记录。
func (r *WorkspaceServiceRepo) Delete(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error {
	// 使用软删除方式删除记录，更新 deleted_at 字段
	result := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
		Where("workspace_id = ?", workspace.WorkspaceID).
		Where("version = ?", workspace.Version).
		Updates(map[string]interface{}{
			"deleted_at": gorm.DeletedAt{Time: time.Now(), Valid: true},
			"version":    workspace.Version + 1,
			"updated_at": workspace.UpdatedAt,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

// Update 更新一条开发环境任务记录。
func (r *WorkspaceServiceRepo) Update(ctx context.Context, tx *gorm.DB, workspace *entity.WorkspaceJobsEntity) error {
	// 构建需要更新的字段映射
	updates := r.buildUpdateFields(workspace)

	// 如果没有需要更新的字段，则直接返回
	if len(updates) == 0 {
		return nil
	}

	// 执行更新操作
	result := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
		Where("workspace_id = ? AND version = ?", workspace.WorkspaceID, workspace.Version-1).
		Where("deleted_at IS NULL").
		Updates(updates)

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// buildUpdateFields 构建需要更新的字段映射
func (r *WorkspaceServiceRepo) buildUpdateFields(workspace *entity.WorkspaceJobsEntity) map[string]interface{} {
	updates := make(map[string]interface{})

	// 基础字段
	r.addBasicFieldsToUpdate(updates, workspace)

	// 关联字段
	r.addRelationFieldsToUpdate(updates, workspace)

	// 配置字段
	r.addConfigFieldsToUpdate(updates, workspace)

	// 状态和版本字段
	r.addStatusFieldsToUpdate(updates, workspace)

	return updates
}

// addBasicFieldsToUpdate 添加基础字段到更新映射
func (r *WorkspaceServiceRepo) addBasicFieldsToUpdate(
	updates map[string]interface{},
	workspace *entity.WorkspaceJobsEntity,
) {
	if workspace.WorkspaceName != "" {
		updates["workspace_name"] = workspace.WorkspaceName
	}
	if workspace.Description != "" {
		updates["description"] = workspace.Description
	}
	if workspace.StartTime != nil && !workspace.StartTime.IsZero() {
		updates["start_time"] = workspace.StartTime
	}
	if workspace.EndTime != nil && !workspace.EndTime.IsZero() {
		updates["end_time"] = workspace.EndTime
	}
	if workspace.UserID != 0 {
		updates["user_id"] = workspace.UserID
	}
	if workspace.TTLHours != 0 {
		updates["ttl_hours"] = workspace.TTLHours
	}
}

// addRelationFieldsToUpdate 添加关联字段到更新映射
func (r *WorkspaceServiceRepo) addRelationFieldsToUpdate(
	updates map[string]interface{},
	workspace *entity.WorkspaceJobsEntity,
) {
	if !workspace.ProjectID.IsEmpty() {
		updates["project_id"] = workspace.ProjectID
	}
	if !workspace.OrganizationID.IsEmpty() {
		updates["organization_id"] = workspace.OrganizationID
	}
	if workspace.EnvType != "" {
		updates["env_type"] = workspace.EnvType
	}
	if !workspace.ServingTaskID.IsEmpty() {
		updates["serving_task_id"] = workspace.ServingTaskID
	}
}

// addConfigFieldsToUpdate 添加配置字段到更新映射
func (r *WorkspaceServiceRepo) addConfigFieldsToUpdate(
	updates map[string]interface{},
	workspace *entity.WorkspaceJobsEntity,
) {
	// 对于实现了 driver.Valuer 接口的结构体类型，仅在非零值时添加到更新映射中
	// 避免 GetLite 等只获取部分字段的方法导致其他字段被清空

	// 检查 DatasetsConfig 字段是否为非零值
	if len(workspace.DatasetsConfig) > 0 {
		updates["datasets_config"] = workspace.DatasetsConfig
	}

	// 检查 ModelConfig 字段是否为非零值
	if len(workspace.ModelConfig) > 0 {
		updates["model_config"] = workspace.ModelConfig
	}

	// 检查 ImageConfig 字段是否为非零值
	if workspace.ImageConfig.ID != "" {
		updates["image_config"] = workspace.ImageConfig
	}

	// 检查 RuntimeConfig 字段是否为非零值
	if !isWorkspaceRuntimeConfigZero(workspace.RuntimeConfig) {
		updates["runtime_config"] = workspace.RuntimeConfig
	}

	// 检查 ResourceConfig 字段是否为非零值
	if workspace.ResourceConfig.ComputingQuotaItem != nil {
		updates["resource_config"] = workspace.ResourceConfig
	}

	// 检查 NetworkConfig 字段是否为非零值
	if !isWorkspaceNetworkConfigZero(workspace.NetworkConfig) {
		updates["network_config"] = workspace.NetworkConfig
	}

	// 检查 StorageConfig 字段是否为非零值
	if !isWorkspaceStorageConfigZero(workspace.StorageConfig) {
		updates["storage_config"] = workspace.StorageConfig
	}

	// 检查 ExtraConfig 字段是否为非零值
	if !isJSONZero(workspace.ExtraConfig) {
		updates["extra_config"] = workspace.ExtraConfig
	}

	// 检查 AccessInfo 字段是否为非零值
	if !isAccessInfoZero(&workspace.AccessInfo) {
		updates["access_info"] = workspace.AccessInfo
	}

	// 检查 Credentials 字段是否为非零值
	if !isJSONZero(workspace.Credentials) {
		updates["credentials"] = workspace.Credentials
	}

	// 检查 RunResult 字段是否为非零值
	if !isRunResultZero(&workspace.RunResult) {
		updates["run_result"] = workspace.RunResult
	}
}

// isWorkspaceRuntimeConfigZero 检查 WorkspaceRuntimeConfig 是否为零值
func isWorkspaceRuntimeConfigZero(wrc entity.WorkspaceRuntimeConfig) bool {
	return len(wrc.Envs) == 0 &&
		wrc.QueueID.String() == "" &&
		wrc.Priority == "" &&
		wrc.PostCommands == "" &&
		!wrc.SaveOutput &&
		len(wrc.ExtraParams) == 0
}

// isWorkspaceStorageConfigZero 检查 WorkspaceStorageConfig 是否为零值
func isWorkspaceStorageConfigZero(wsc entity.WorkspaceStorageConfig) bool {
	return wsc.WorkDirectory == ""
}

// isWorkspaceNetworkConfigZero 检查 WorkspaceNetworkConfig 是否为零值
func isWorkspaceNetworkConfigZero(wnc entity.WorkspaceNetworkConfig) bool {
	return wnc.ServicePort == 0
}

// isJSONZero 检查 JSON 类型是否为零值
func isJSONZero(jsonData interface{}) bool {
	if jsonData == nil {
		return true
	}
	// 对于 datatypes.JSON 类型，检查是否为空或 null
	switch v := jsonData.(type) {
	case []byte:
		return len(v) == 0 || string(v) == "null"
	default:
		return false
	}
}

// isAccessInfoZero 检查 AccessInfo 是否为零值
func isAccessInfoZero(ai *entity.AccessInfo) bool {
	return ai.URL == "" &&
		ai.SSHConnectionString == "" &&
		ai.SSHHost == "" &&
		ai.SSHPort == 0 &&
		ai.SSHUser == "" &&
		ai.Protocol == "" &&
		ai.Port == 0 &&
		len(ai.ExtraInfo) == 0
}

// isRunResultZero 检查 RunResult 是否为零值
func isRunResultZero(rr *entity.RunResult) bool {
	return rr.Location == "" &&
		len(rr.OutputLinks) == 0 &&
		rr.LogLink == "" &&
		len(rr.ExecutionStats) == 0
}

// addStatusFieldsToUpdate 添加状态和版本字段到更新映射
func (r *WorkspaceServiceRepo) addStatusFieldsToUpdate(
	updates map[string]interface{},
	workspace *entity.WorkspaceJobsEntity,
) {
	if workspace.Status != 0 {
		updates["status"] = workspace.Status
	}
	if workspace.DeployStatus != 0 {
		updates["deploy_status"] = workspace.DeployStatus
	}
	if workspace.Msg != "" {
		updates["msg"] = workspace.Msg
	}
	if workspace.Version != 0 {
		updates["version"] = workspace.Version
	}
}

// Get 根据主键 ID 查询任务。
func (r *WorkspaceServiceRepo) Get(
	ctx context.Context,
	tx *gorm.DB,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	var workspace entity.WorkspaceJobsEntity
	if err := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
		Where("workspace_id = ?", workspaceID).
		Where("deleted_at IS NULL").
		First(&workspace).Error; err != nil {
		return nil, err
	}
	return &workspace, nil
}

// GetLite 根据主键 ID 查询任务的轻量级详情，只包含少量必要信息。
func (r *WorkspaceServiceRepo) GetLite(
	ctx context.Context,
	tx *gorm.DB,
	workspaceID types.UUID,
) (*entity.WorkspaceJobsEntity, error) {
	var workspace entity.WorkspaceJobsEntity
	if err := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
		Where("workspace_id = ?", workspaceID).
		Where("deleted_at IS NULL").
		Select("workspace_id, serving_task_id, user_id, project_id, organization_id, status," +
			" deploy_status, version, env_type").
		First(&workspace).Error; err != nil {
		return nil, err
	}
	return &workspace, nil
}

// BatchGetLite 根据主键 ID 列表批量查询任务的轻量级详情，只包含少量必要信息。
func (r *WorkspaceServiceRepo) BatchGetLite(
	ctx context.Context,
	tx *gorm.DB,
	ids []types.UUID,
) ([]*entity.WorkspaceJobsEntity, error) {
	var workspaces []*entity.WorkspaceJobsEntity
	if err := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
		Where("workspace_id IN ?", ids).
		Where("deleted_at IS NULL").
		Select("workspace_id, serving_task_id, user_id, status, deploy_status, project_id, organization_id, version, " +
			"env_type").
		Find(&workspaces).Error; err != nil {
		return nil, err
	}

	return workspaces, nil
}

// List 按过滤条件、分页与排序查询任务列表。
func (r *WorkspaceServiceRepo) List(
	ctx context.Context,
	tx *gorm.DB,
	param *api.WorkspaceServiceQueryParams,
) ([]*entity.WorkspaceJobsEntity, int64, error) {
	var workspaces []*entity.WorkspaceJobsEntity
	var total int64

	query := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	// 获取总数
	if err := query.Count(&total).Error; err != nil {
		zap.S().Errorf("failed to count workspace jobs: %v", err)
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
	if err := query.Find(&workspaces).Error; err != nil {
		zap.S().Errorf("failed to list workspace jobs: %v", err)
		return nil, 0, err
	}

	return workspaces, total, nil
}

// Count 按过滤条件查询开发环境任务的数量。
func (r *WorkspaceServiceRepo) Count(
	ctx context.Context,
	tx *gorm.DB,
	param *api.WorkspaceServiceQueryParams,
) (int64, error) {
	var count int64

	query := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{})

	// 应用过滤条件
	query = r.applyFilters(query, param)

	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}

	return count, nil
}

// applyFilters 应用查询过滤条件
func (r *WorkspaceServiceRepo) applyFilters(query *gorm.DB, param *api.WorkspaceServiceQueryParams) *gorm.DB {
	// 始终应用软删除过滤条件
	query = query.Where("deleted_at IS NULL")

	// 对所有参数进行判空处理
	if len(param.BaseQueryParams.ProjectList) > 0 {
		query = query.Where("project_id IN ?", param.BaseQueryParams.ProjectList)
	}

	// 只有当非管理员模式时 需要进行 user 过滤
	if !param.BaseQueryParams.IsAdmin {
		query = query.Where("user_id = ?", param.BaseQueryParams.UserID)
	}

	// 过滤不为空的 OrganizationID
	if !param.BaseQueryParams.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", param.BaseQueryParams.OrganizationID)
	}

	// Name 模糊查询
	if param.BaseQueryParams.Name != "" {
		query = query.Where("workspace_name LIKE ?", "%"+param.BaseQueryParams.Name+"%")
	}

	// EnvType 过滤
	if len(param.EnvType) > 0 {
		query = query.Where("env_type IN ?", param.EnvType)
	}

	// Status 组合查询
	if len(param.BaseQueryParams.States) > 0 {
		query = query.Where("status IN ?", param.BaseQueryParams.States)
	}

	// QueueID 过滤 (存储在 runtime_config JSON 字段中)
	if !param.BaseQueryParams.QueueID.IsEmpty() {
		query = query.Where("runtime_config->>'queue_id' = ?", param.BaseQueryParams.QueueID.String())
	}

	// Priority 过滤
	if len(param.BaseQueryParams.Priority) > 0 {
		query = query.Where("runtime_config->>'priority' IN ?", param.BaseQueryParams.Priority)
	}

	// ResourceType 过滤 (machine_model 存储在 resource_config JSON 字段中)
	// resource_config 结构: {"computing_resource_spec": {"machine_model": "A100"}, ...}
	if len(param.ResourceType) > 0 {
		// 使用 ->> 操作符提取 machine_model 并进行比较
		conditions := make([]string, 0, len(param.ResourceType))
		values := make([]interface{}, 0, len(param.ResourceType))
		for _, resourceType := range param.ResourceType {
			// 直接查询 computing_resource_spec.machine_model
			conditions = append(conditions,
				"resource_config->'computing_resource_spec'->>'machine_model' = ?")
			values = append(values, resourceType)
		}
		if len(conditions) > 0 {
			query = query.Where("("+joinConditions(conditions, " OR ")+")", values...)
		}
	}

	// StartTime 过滤
	if param.BaseQueryParams.StartTime != nil {
		query = query.Where("start_time >= ?", param.BaseQueryParams.StartTime)
	}

	return query
}

// joinConditions 连接多个 SQL 条件
func joinConditions(conditions []string, separator string) string {
	if len(conditions) == 0 {
		return ""
	}
	result := conditions[0]
	for i := 1; i < len(conditions); i++ {
		result += separator + conditions[i]
	}
	return result
}

// BatchUpdateStatus 批量更新状态进行轻量级更新并检出未成功的任务
func (r *WorkspaceServiceRepo) BatchUpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	workspaces []*entity.WorkspaceJobsEntity,
) ([]*entity.WorkspaceJobsEntity, error) {
	if len(workspaces) == 0 {
		return nil, nil
	}

	// 收集所有 workspace 的 ID 和旧版本号
	workspaceIDs := make([]types.UUID, len(workspaces))
	oldVersions := make([]int32, len(workspaces))
	for i, ws := range workspaces {
		workspaceIDs[i] = ws.WorkspaceID
		oldVersions[i] = ws.Version - 1 // 使用旧版本号进行乐观锁检查
	}

	// 批量更新状态和版本号，使用乐观锁机制
	result := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
		Where("workspace_id IN ? AND version IN ?", workspaceIDs, oldVersions).
		Where("deleted_at IS NULL").
		Updates(map[string]interface{}{
			"status": gorm.Expr("CASE workspace_id " + r.buildCaseWhenStatement(workspaces, "status") + " END"),
			"deploy_status": gorm.Expr(
				"CASE workspace_id " + r.buildCaseWhenStatement(workspaces, "deploy_status") + " END",
			),
			"version":    gorm.Expr("CASE workspace_id " + r.buildCaseWhenStatement(workspaces, "version") + " END"),
			"updated_at": time.Now(),
		})

	if result.Error != nil {
		return nil, result.Error
	}

	// 如果更新的行数小于提供的任务数量，说明有任务因为乐观锁冲突而未被更新
	if result.RowsAffected < int64(len(workspaces)) {
		// 查询哪些任务仍然具有旧版本号（更新失败）
		var existingJobs []entity.WorkspaceJobsEntity
		tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
			Select("workspace_id, version").
			Where("workspace_id IN ?", workspaceIDs).
			Where("version IN ?", oldVersions).
			Find(&existingJobs)

		// 收集更新失败的任务
		failedJobs := make([]*entity.WorkspaceJobsEntity, 0, len(existingJobs))
		for i := range existingJobs {
			// 找到对应的原始 workspace
			for _, ws := range workspaces {
				if ws.WorkspaceID == existingJobs[i].WorkspaceID {
					failedJobs = append(failedJobs, ws)
					break
				}
			}
		}

		return failedJobs, nil
	}

	// 所有任务都更新成功
	return nil, nil
}

// buildCaseWhenStatement 构建 CASE WHEN 语句
func (r *WorkspaceServiceRepo) buildCaseWhenStatement(workspaces []*entity.WorkspaceJobsEntity, field string) string {
	caseWhen := ""
	for _, ws := range workspaces {
		switch field {
		case "status":
			caseWhen += fmt.Sprintf("WHEN '%s' THEN %d ", ws.WorkspaceID.String(), ws.Status)
		case "deploy_status":
			caseWhen += fmt.Sprintf("WHEN '%s' THEN %d ", ws.WorkspaceID.String(), ws.DeployStatus)
		case "version":
			caseWhen += fmt.Sprintf("WHEN '%s' THEN %d ", ws.WorkspaceID.String(), ws.Version)
		}
	}
	return caseWhen
}

// BatchDelete 批量删除任务 (软删除)
func (r *WorkspaceServiceRepo) BatchDelete(
	ctx context.Context,
	tx *gorm.DB,
	workspaceIDs []types.UUID,
) ([]types.UUID, error) {
	// 检查输入参数
	if len(workspaceIDs) == 0 {
		return nil, nil
	}

	// 使用软删除方式批量删除记录，更新 deleted_at 字段
	result := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
		Where("workspace_id IN ?", workspaceIDs).
		Updates(map[string]interface{}{
			"deleted_at": gorm.DeletedAt{Time: time.Now(), Valid: true},
			"updated_at": time.Now(),
		})

	if result.Error != nil {
		return nil, result.Error
	}

	// 检查是否有删除失败的任务
	// 如果更新的行数小于提供的任务 ID 数量，说明有任务未找到或已被删除
	if result.RowsAffected < int64(len(workspaceIDs)) {
		// 查询哪些任务仍然存在（未被删除）
		var existingJobs []entity.WorkspaceJobsEntity
		tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{}).
			Where("workspace_id IN ?", workspaceIDs).
			Where("deleted_at IS NULL").
			Find(&existingJobs)

		// 收集未删除成功的任务 ID
		failedWorkspaceIDs := make([]types.UUID, len(existingJobs))
		for i := range existingJobs {
			failedWorkspaceIDs[i] = existingJobs[i].WorkspaceID
		}

		return failedWorkspaceIDs, nil
	}

	// 所有任务都删除成功
	return nil, nil
}

// GetStats 统计开发环境任务数量，按运行状态分类
func (r *WorkspaceServiceRepo) GetStats(
	ctx context.Context,
	tx *gorm.DB,
	param *api.WorkspaceServiceQueryParams,
) (*api.WorkspaceStats, error) {
	// 构建基础查询
	baseQuery := tx.WithContext(ctx).Model(&entity.WorkspaceJobsEntity{})

	// 应用过滤条件（复用applyFilters方法，确保权限和范围过滤一致）
	baseQuery = r.applyFilters(baseQuery, param)

	// 使用一次查询统计所有状态的数量
	type StatusCount struct {
		Status int32
		Count  int64
	}

	var statusCounts []StatusCount
	if err := baseQuery.Session(&gorm.Session{}).
		Select("status, COUNT(*) as count").
		Group("status").
		Scan(&statusCounts).Error; err != nil {
		zap.S().Errorf("failed to count workspaces by status: %v", err)
		return nil, err
	}

	// 初始化各状态计数器
	var runningCount, pendingCount, initCount, stoppedCount, otherCount int64

	// 遍历查询结果，分类统计
	for _, sc := range statusCounts {
		switch types.State(sc.Status) {
		case types.Running:
			runningCount = sc.Count
		case types.Pending:
			pendingCount = sc.Count
		case types.Init:
			initCount = sc.Count
		case types.Stopped:
			stoppedCount = sc.Count
		default:
			otherCount += sc.Count // 其他所有状态归为other
		}
	}

	// 计算总数
	totalCount := runningCount + pendingCount + initCount + stoppedCount + otherCount

	return &api.WorkspaceStats{
		Total:   totalCount,
		Running: runningCount,
		Pending: pendingCount,
		Init:    initCount,
		Stopped: stoppedCount,
		Other:   otherCount,
	}, nil
}
