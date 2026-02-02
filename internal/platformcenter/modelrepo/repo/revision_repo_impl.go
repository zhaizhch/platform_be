package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/debug"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// modelRevisionRepoImpl 模型版本数据访问实现
type modelRevisionRepoImpl struct {
	db *gorm.DB
}

// NewModelRevisionRepo 创建模型版本数据访问实例
func NewModelRevisionRepo(db *gorm.DB) ModelRevisionRepo {
	return &modelRevisionRepoImpl{
		db: db,
	}
}

// CreateModelRevision 创建模型版本
func (r *modelRevisionRepoImpl) CreateModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	revision *domain.ModelRevisionEntity,
) (*domain.ModelRevisionEntity, error) {
	if revision == nil {
		return nil, fmt.Errorf("%w: revision entity is nil", domain.ErrEntityNil)
	}

	// 使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 记录实体详细信息
	debug.LogModelRevisionEntity(ctx, revision)

	// 验证实体
	if err := debug.ValidateModelRevisionForCreation(ctx, revision); err != nil {
		trace.GetLogger(ctx).Debugf("Validation failed: %v", err)
		return nil, fmt.Errorf("%w: %w", domain.ErrInvalidParameter, err)
	}

	// 检查ModelID对应的模型是否存在
	var modelExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelEntity{}).Select("count(*) > 0").Where("id = ?", revision.ModelID).Find(&modelExists).Error; err != nil {
		trace.GetLogger(ctx).Debugf("Failed to check model existence: %v", err)
		return nil, fmt.Errorf("failed to check model existence: %w", err)
	}
	if !modelExists {
		trace.GetLogger(ctx).Debugf("Model with ID %s does not exist", revision.ModelID.String())
		return nil, fmt.Errorf("model with id %s does not exist", revision.ModelID.String())
	}

	// 检查SourceID对应的源是否存在
	var sourceExists bool
	if err := db.WithContext(ctx).Model(&domain.ModelRevisionSourceEntity{}).Select("count(*) > 0").Where("id = ?", revision.SourceID).Find(&sourceExists).Error; err != nil {
		trace.GetLogger(ctx).Debugf("Failed to check source existence: %v", err)
		return nil, fmt.Errorf("failed to check source existence: %w", err)
	}
	if !sourceExists {
		trace.GetLogger(ctx).Debugf("Source with ID %s does not exist", revision.SourceID.String())
		return nil, fmt.Errorf("source with id %s does not exist", revision.SourceID.String())
	}

	// 执行创建操作
	if err := db.WithContext(ctx).Create(revision).Error; err != nil {
		trace.GetLogger(ctx).Debugf("Failed to create model revision: %v", err)
		return nil, fmt.Errorf("failed to create model revision: %w", err)
	}

	trace.GetLogger(ctx).Debugf("Successfully created model revision with ID: %s", revision.ID.String())
	return revision, nil
}

// GetModelRevisionByID 根据ID获取模型版本
func (r *modelRevisionRepoImpl) GetModelRevisionByID(
	ctx context.Context,
	tx *gorm.DB,
	id *types.UUID,
) (*domain.ModelRevisionEntity, error) {
	if id == nil {
		return nil, fmt.Errorf("%w: revision id is nil", domain.ErrInvalidParameter)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	// 直接使用 UUID 类型查询，GORM 会自动处理（与 applyIDsCondition 保持一致）
	// 对于 SQLite，GORM 会正确处理 binary(16) 类型的 UUID
	if err := db.WithContext(ctx).Where("id = ?", *id).First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound
		}
		return nil, fmt.Errorf("failed to get revision by id: %w", err)
	}

	return &revision, nil
}

// GetModelRevisionByIDForShare 根据ID获取模型版本并加共享锁（SELECT FOR SHARE）
// 用于在事务中读取 revision 时加共享锁，防止并发修改但允许并发读取
// 锁顺序说明：
// - 与 worker 的锁顺序一致：先 FOR SHARE 锁 revision，再 FOR UPDATE 锁 model
// - 用于读取 revision 状态，不修改 revision
//
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务实例（必须在事务中调用）
//   - id: 版本的UUID
//
// 返回:
//   - *domain.ModelRevisionEntity: 查询到的版本实体，如果不存在则返回错误
//   - error: 查询失败时的错误信息
func (r *modelRevisionRepoImpl) GetModelRevisionByIDForShare(
	ctx context.Context,
	tx *gorm.DB,
	id *types.UUID,
) (*domain.ModelRevisionEntity, error) {
	if id == nil {
		return nil, fmt.Errorf("%w: revision id is nil", domain.ErrInvalidParameter)
	}

	if tx == nil {
		return nil, fmt.Errorf("%w: transaction is required for SELECT FOR SHARE", domain.ErrInvalidParameter)
	}

	var revision domain.ModelRevisionEntity
	// 使用 SELECT FOR SHARE 加共享锁，允许并发读取但防止并发修改
	// 注意：必须在事务中调用，否则 SELECT FOR SHARE 无效
	if err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "SHARE"}).
		Where("id = ?", *id).
		First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound
		}
		return nil, fmt.Errorf("failed to get revision by id for share: %w", err)
	}

	return &revision, nil
}

// GetModelRevisionByNameAndModelID 根据模型ID和版本名称获取模型版本
func (r *modelRevisionRepoImpl) GetModelRevisionByNameAndModelID(
	ctx context.Context,
	tx *gorm.DB,
	modelID *types.UUID,
	name string,
) (*domain.ModelRevisionEntity, error) {
	if modelID == nil {
		return nil, fmt.Errorf("%w: model id is nil", domain.ErrInvalidParameter)
	}
	if name == "" {
		return nil, fmt.Errorf("%w: revision name is empty", domain.ErrInvalidParameter)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("model_id = ? AND name = ?", modelID, name).First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound
		}
		return nil, fmt.Errorf("failed to get revision by name and model id: %w", err)
	}

	return &revision, nil
}

// UpdateRevisionState 更新模型版本状态
func (r *modelRevisionRepoImpl) UpdateRevisionState(
	ctx context.Context,
	tx *gorm.DB,
	revisionID types.UUID,
	state types.RevisionState,
) error {
	db := tx
	if db == nil {
		db = r.db
	}

	// 直接使用GORM更新revision状态
	result := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("id = ?", revisionID).
		Updates(map[string]interface{}{
			"state":      string(state),
			"updated_at": time.Now(),
		})

	if result.Error != nil {
		return fmt.Errorf("failed to update revision state: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("no revision found for revision_id: %s", revisionID)
	}

	return nil
}

// UpdateRevisionStateIfNotIn 条件更新模型版本状态（乐观锁，通用方法）
// 只有当当前状态不在排除列表中时才更新
// 使用原子性更新操作：UPDATE ... WHERE id = ? AND state NOT IN (...)
// 一条 UPDATE 语句原子性地完成检查和更新，比两步操作更高效
// 减少锁持有时间，提高并发性能
//
// 锁机制说明：
// - PostgreSQL 的 UPDATE 语句会自动对匹配的行加行级排他锁（ROW-LEVEL EXCLUSIVE LOCK）
// - 这是数据库的默认行为，无需显式加锁（如 SELECT FOR UPDATE）
// - 在事务中，UPDATE 语句会对匹配的行加锁，直到事务提交或回滚
// - 其他事务的 UPDATE/DELETE 操作会被阻塞，直到当前事务完成
// - 这种自动行锁机制保证了并发安全，避免了竞态条件
func (r *modelRevisionRepoImpl) UpdateRevisionStateIfNotIn(
	ctx context.Context,
	tx *gorm.DB,
	revisionID types.UUID,
	newState types.RevisionState,
	excludeStates []types.RevisionState,
) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	// 如果没有排除状态，直接更新
	if len(excludeStates) == 0 {
		result := db.WithContext(ctx).
			Model(&domain.ModelRevisionEntity{}).
			Where("id = ?", revisionID).
			Updates(map[string]interface{}{
				"state":      string(newState),
				"updated_at": time.Now(),
			})

		if result.Error != nil {
			return false, fmt.Errorf("failed to update revision state: %w", result.Error)
		}

		return result.RowsAffected > 0, nil
	}

	// 构建 NOT IN 条件
	excludeStateStrings := make([]string, len(excludeStates))
	for i, state := range excludeStates {
		excludeStateStrings[i] = string(state)
	}

	// 使用原子性更新：只有当状态不在排除列表中时才更新
	// 注意：PostgreSQL 的 UPDATE 语句会自动对匹配的行加行级排他锁
	// 构建动态的 WHERE 条件
	query := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("id = ?", revisionID)

	// 使用 GORM 的 Not 方法构建 NOT IN 条件
	query = query.Where("state NOT IN ?", excludeStateStrings)

	// UPDATE 语句会自动加行锁，保证并发安全
	result := query.Updates(map[string]interface{}{
		"state":      string(newState),
		"updated_at": time.Now(),
	})

	if result.Error != nil {
		return false, fmt.Errorf("failed to update revision state: %w", result.Error)
	}

	// RowsAffected > 0 表示更新成功（当前状态不在排除列表中）
	// RowsAffected == 0 表示当前状态在排除列表中，跳过更新
	return result.RowsAffected > 0, nil
}

// UpdateRevisionStateIfNotTerminal 条件更新模型版本状态（乐观锁，便捷方法）
// 只有当当前状态不是终态（AVAILABLE、UNAVAILABLE、DELETING）时才更新
// 这是 UpdateRevisionStateIfNotIn 的便捷方法，使用默认的终态列表
func (r *modelRevisionRepoImpl) UpdateRevisionStateIfNotTerminal(
	ctx context.Context,
	tx *gorm.DB,
	revisionID types.UUID,
	newState types.RevisionState,
) (bool, error) {
	// 使用默认的终态列表
	terminalStates := []types.RevisionState{
		types.RevisionStateAvailable,
		types.RevisionStateUnavailable,
		types.RevisionStateDeleting,
	}
	return r.UpdateRevisionStateIfNotIn(ctx, tx, revisionID, newState, terminalStates)
}

// UpdateModelRevision 更新模型版本
func (r *modelRevisionRepoImpl) UpdateModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	revision *domain.ModelRevisionEntity,
) (*domain.ModelRevisionEntity, error) {
	if revision == nil {
		return nil, fmt.Errorf("%w: revision entity is nil", domain.ErrEntityNil)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	if err := db.WithContext(ctx).Save(revision).Error; err != nil {
		return nil, fmt.Errorf("failed to update revision: %w", err)
	}

	return revision, nil
}

// DeleteModelRevision 删除模型版本
func (r *modelRevisionRepoImpl) DeleteModelRevision(ctx context.Context, tx *gorm.DB, id *types.UUID) error {
	if id == nil {
		return fmt.Errorf("%w: revision id is nil", domain.ErrInvalidParameter)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	// 直接软删除，软删除不再更新 updated_at
	if err := db.WithContext(ctx).Where("id = ?", id).Delete(&domain.ModelRevisionEntity{}).Error; err != nil {
		return fmt.Errorf("failed to delete revision: %w", err)
	}

	return nil
}

// ListModelRevisions 列出模型版本
func (r *modelRevisionRepoImpl) ListModelRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelID *types.UUID,
	paging *domain.PagingRequest,
) ([]*domain.ModelRevisionEntity, error) {
	if modelID == nil {
		return nil, fmt.Errorf("%w: model id is required", domain.ErrInvalidParameter)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	// 构建查询 - 使用GORM的软删除机制
	query := db.WithContext(ctx).Where("model_id = ?", modelID)

	// 应用分页
	if paging != nil {
		if paging.Page > 1 && paging.PageSize > 0 {
			offset := (paging.Page - 1) * paging.PageSize
			query = query.Offset(int(offset))
		}
		if paging.PageSize > 0 {
			query = query.Limit(int(paging.PageSize))
		}
	}

	// 按创建时间倒序排列
	query = query.Order("created_at DESC")

	// 执行查询
	var revisions []*domain.ModelRevisionEntity
	if err := query.Find(&revisions).Error; err != nil {
		return nil, fmt.Errorf("failed to list revisions: %w", err)
	}

	// 添加调试日志
	fmt.Printf("DEBUG: ListModelRevisions for model %s, found %d revisions\n", modelID.String(), len(revisions))
	for i, rev := range revisions {
		fmt.Printf("DEBUG: Revision %d: ID=%s, Name=%s, State=%s, DeletedAt=%v\n",
			i, rev.ID.String(), rev.Name, rev.State, rev.DeletedAt)
	}

	return revisions, nil
}

// BatchListModelRevisions 批量列出多个模型的版本
// 用于优化 N+1 查询问题，一次性查询多个模型的版本
func (r *modelRevisionRepoImpl) BatchListModelRevisions(
	ctx context.Context,
	tx *gorm.DB,
	modelIDs []types.UUID,
) (map[types.UUID][]*domain.ModelRevisionEntity, error) {
	if len(modelIDs) == 0 {
		return make(map[types.UUID][]*domain.ModelRevisionEntity), nil
	}

	db := tx
	if db == nil {
		db = r.db
	}

	// 构建查询 - 使用GORM的软删除机制，查询所有指定模型的版本
	query := db.WithContext(ctx).Where("model_id IN ?", modelIDs)

	// 按创建时间倒序排列
	query = query.Order("created_at DESC")

	// 执行查询
	var revisions []*domain.ModelRevisionEntity
	if err := query.Find(&revisions).Error; err != nil {
		return nil, fmt.Errorf("failed to batch list revisions: %w", err)
	}

	// 按 model_id 分组
	result := make(map[types.UUID][]*domain.ModelRevisionEntity)
	for _, rev := range revisions {
		result[rev.ModelID] = append(result[rev.ModelID], rev)
	}

	// 确保所有模型ID都在结果中（即使没有版本也返回空列表）
	for _, modelID := range modelIDs {
		if _, exists := result[modelID]; !exists {
			result[modelID] = []*domain.ModelRevisionEntity{}
		}
	}

	return result, nil
}

// GetLatestModelRevision 获取模型的最新版本
func (r *modelRevisionRepoImpl) GetLatestModelRevision(
	ctx context.Context,
	tx *gorm.DB,
	modelID *types.UUID,
) (*domain.ModelRevisionEntity, error) {
	if modelID == nil {
		return nil, fmt.Errorf("%w: model id is nil", domain.ErrInvalidParameter)
	}

	db := tx
	if db == nil {
		db = r.db
	}

	var revision domain.ModelRevisionEntity
	if err := db.WithContext(ctx).Where("model_id = ?", modelID).Order("created_at DESC").First(&revision).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound
		}
		return nil, fmt.Errorf("failed to get latest revision: %w", err)
	}

	return &revision, nil
}

// BatchGetModelRevisionQuotaUsages 获取模型版本配额占用情况
func (r *modelRevisionRepoImpl) BatchGetModelRevisionQuotaUsages(
	ctx context.Context,
	db *gorm.DB,
	conditions map[string]interface{},
) ([]*domain.ModelRevisionQuotaUsage, error) {
	if db == nil {
		db = r.db
	}

	// 构建查询SQL，关联模型表和版本表
	query := db.WithContext(ctx).
		Table("model_revisions mr").
		Select(`
			mr.id as revision_id,
			mr.model_id,
			m.organization_id,
			m.project_id,
			m.owner_id,
			m.owner_type,
			CAST(mr.total_size AS BIGINT) as total_size
		`).
		Joins("LEFT JOIN models m ON mr.model_id = m.id").
		Where("mr.state IN ? AND mr.deleted_at IS NULL", conditions["states"])

	// 添加其他过滤条件
	if orgID, exists := conditions["organization_id"]; exists {
		query = query.Where("m.organization_id = ?", orgID)
	}
	if projectID, exists := conditions["project_id"]; exists {
		query = query.Where("m.project_id = ?", projectID)
	}
	if ownerID, exists := conditions["owner_id"]; exists {
		query = query.Where("m.owner_id = ?", ownerID)
	}
	if ownerType, exists := conditions["owner_type"]; exists {
		query = query.Where("m.owner_type = ?", ownerType)
	}

	// 执行查询
	var quotaUsages []*domain.ModelRevisionQuotaUsage
	if err := query.Find(&quotaUsages).Error; err != nil {
		return nil, fmt.Errorf("failed to get model revision quota usage: %w", err)
	}

	return quotaUsages, nil
}

// BatchPreCheckRevisionInfo 批量查询模型版本信息
func (r *modelRevisionRepoImpl) BatchPreCheckRevisionInfo(
	ctx context.Context,
	db *gorm.DB,
	revisionIDs []string,
	includeModel bool,
) ([]*domain.ModelRevisionInfo, error) {
	if db == nil {
		db = r.db
	}

	if len(revisionIDs) == 0 {
		return []*domain.ModelRevisionInfo{}, nil
	}

	// 将字符串ID转换为UUID，确保查询类型与数据库一致
	revisionUUIDs := make([]types.UUID, 0, len(revisionIDs))
	for _, idStr := range revisionIDs {
		uuidVal, err := types.ParseUUID(idStr)
		if err != nil {
			return nil, fmt.Errorf("invalid revision id format: %s, error: %w", idStr, err)
		}
		revisionUUIDs = append(revisionUUIDs, uuidVal)
	}

	// 构建基础查询SQL
	var selectFields string
	if includeModel {
		// 包含模型信息时，需要 JOIN models 表
		// 对于 SAVE_AS 方式，使用 model 的 source_model_id 而不是 model_revision_sources 的 source_model_id
		selectFields = `
			mr.id as revision_id, 
			mr.model_id, 
			mr.file_mount_path,
			mr.state,
			CASE 
				WHEN mr.import_method = 'DOWNLOAD' THEN mrs.source_model_id
				WHEN mr.import_method = 'MANUAL_UPLOAD' THEN mr.upload_model_id
				WHEN mr.import_method = 'SAVE_AS' THEN COALESCE(m.source_model_id, mr.upload_model_id)
				WHEN mr.import_method = 'SHARE' THEN COALESCE(mrs.source_model_id, mr.upload_model_id)
				ELSE NULL
			END as source_name,
			m.type as model_type,
			m.usage as model_usage,
			m.language as model_language,
			m.specs as model_specs
		`
	} else {
		// 不包含模型信息时，只查询版本信息
		selectFields = `
			mr.id as revision_id, 
			mr.model_id, 
			mr.file_mount_path,
			mr.state,
			CASE 
				WHEN mr.import_method = 'DOWNLOAD' THEN mrs.source_model_id
				WHEN mr.import_method = 'MANUAL_UPLOAD' THEN mr.upload_model_id
				WHEN mr.import_method = 'SAVE_AS' THEN COALESCE(mrs.source_model_id, mr.upload_model_id)
				WHEN mr.import_method = 'SHARE' THEN COALESCE(mrs.source_model_id, mr.upload_model_id)
				ELSE NULL
			END as source_name
		`
	}

	// 构建查询
	query := db.WithContext(ctx).
		Table("model_revisions mr").
		Select(selectFields).
		Joins("LEFT JOIN model_revision_sources mrs ON mr.source_id = mrs.id")

	if includeModel {
		query = query.Joins("LEFT JOIN models m ON mr.model_id = m.id")
	}

	// 过滤条件：只查询未删除的 revision
	query = query.Where("mr.id IN ? AND mr.deleted_at IS NULL", revisionUUIDs)

	// 执行查询
	var revisionInfos []*domain.ModelRevisionInfo
	if err := query.Find(&revisionInfos).Error; err != nil {
		return nil, fmt.Errorf("failed to batch get model revision info: %w", err)
	}

	// 验证是否所有请求的版本ID都找到了
	if len(revisionInfos) != len(revisionIDs) {
		return nil, fmt.Errorf("not all revision IDs found: expected %d, got %d", len(revisionIDs), len(revisionInfos))
	}

	return revisionInfos, nil
}

// BatchGetRevisionsByModelIDs 根据模型ID列表批量查询版本ID
func (r *modelRevisionRepoImpl) BatchGetRevisionsByModelIDs(
	ctx context.Context,
	tx *gorm.DB,
	modelIDs []string,
) ([]string, error) {
	if len(modelIDs) == 0 {
		return []string{}, nil
	}

	db := tx
	if db == nil {
		db = r.db
	}

	// 查询这些模型的所有版本ID
	var revisionIDs []string
	revisionQuery := db.WithContext(ctx).
		Table("model_revisions").
		Select("id").
		Where("model_id IN ?", modelIDs)

	if err := revisionQuery.Pluck("id", &revisionIDs).Error; err != nil {
		return nil, fmt.Errorf("failed to get model revision IDs: %w", err)
	}

	return revisionIDs, nil
}

// BatchMarkRevisionsAsState 批量标记版本状态
func (r *modelRevisionRepoImpl) BatchMarkRevisionsAsState(
	ctx context.Context,
	tx *gorm.DB,
	revisionIDs []string,
	state types.RevisionState,
) error {
	if len(revisionIDs) == 0 {
		return nil
	}

	db := tx
	if db == nil {
		db = r.db
	}

	// 批量更新版本状态为指定状态
	err := db.WithContext(ctx).
		Table("model_revisions").
		Where("id IN ?", revisionIDs).
		Updates(map[string]interface{}{
			"state":      state,
			"updated_at": time.Now(),
		}).Error
	if err != nil {
		return fmt.Errorf("failed to mark revisions as state %v: %w", state, err)
	}

	return nil
}

// GetOrphanedSourceIDs 查询孤立的 source ID
func (r *modelRevisionRepoImpl) GetOrphanedSourceIDs(
	ctx context.Context,
	tx *gorm.DB,
) ([]string, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	// 通过 LEFT JOIN 查询孤立的 source
	// 查找在 source 表中存在但在未删除的 revision 表中不存在的 source
	var orphanedSourceIDs []string

	query := `
		SELECT s.id 
		FROM model_revision_sources s 
		LEFT JOIN model_revisions mr ON s.id = mr.source_id AND mr.state != ?
		WHERE mr.source_id IS NULL
	`

	err := db.WithContext(ctx).Raw(query, types.RevisionStateDeleting).Scan(&orphanedSourceIDs).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get orphaned source IDs: %w", err)
	}

	return orphanedSourceIDs, nil
}

// BatchMarkSourcesAsState 批量标记 source 状态
func (r *modelRevisionRepoImpl) BatchMarkSourcesAsState(
	ctx context.Context,
	tx *gorm.DB,
	sourceIDs []string,
	state types.RevisionSourceState,
) error {
	if len(sourceIDs) == 0 {
		return nil
	}

	db := tx
	if db == nil {
		db = r.db
	}

	// 批量更新 source 状态为指定状态
	err := db.WithContext(ctx).
		Table("model_revision_sources").
		Where("id IN ?", sourceIDs).
		Updates(map[string]interface{}{
			"state":      string(state),
			"updated_at": time.Now(),
		}).Error
	if err != nil {
		return fmt.Errorf("failed to mark sources as state %s: %w", state, err)
	}

	return nil
}

// BatchDeleteSources 批量删除 source
func (r *modelRevisionRepoImpl) BatchDeleteSources(
	ctx context.Context,
	tx *gorm.DB,
	sourceIDs []string,
) ([]*domain.DeleteFailureItem, error) {
	if len(sourceIDs) == 0 {
		return []*domain.DeleteFailureItem{}, nil
	}

	var failures []*domain.DeleteFailureItem
	db := tx
	if db == nil {
		db = r.db
	}

	// 在给定事务中批量删除 source（不创建新事务）
	for _, sourceID := range sourceIDs {
		// 解析 source ID
		sourceUUID, parseErr := types.ParseUUID(sourceID)
		if parseErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           sourceID,
				ErrorMessage: fmt.Sprintf("invalid source ID: %v", parseErr),
			})
			continue
		}

		// 直接删除 source 记录
		if deleteErr := db.WithContext(ctx).Table("model_revision_sources").Where("id = ?", sourceUUID).Delete(&struct {
			ID types.UUID `gorm:"primaryKey"`
		}{ID: sourceUUID}).Error; deleteErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           sourceID,
				ErrorMessage: deleteErr.Error(),
			})
		}
	}

	return failures, nil
}

// BatchDeleteModelRevisions 批量删除模型版本
func (r *modelRevisionRepoImpl) BatchDeleteModelRevisions(
	ctx context.Context,
	tx *gorm.DB,
	revisionIDs []string,
) ([]*domain.DeleteFailureItem, error) {
	if len(revisionIDs) == 0 {
		return []*domain.DeleteFailureItem{}, nil
	}

	var failures []*domain.DeleteFailureItem
	db := tx
	if db == nil {
		db = r.db
	}

	// 在给定事务中批量删除版本（不创建新事务）
	for _, revisionID := range revisionIDs {
		// 解析版本ID
		revisionUUID, parseErr := types.ParseUUID(revisionID)
		if parseErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           revisionID,
				ErrorMessage: fmt.Sprintf("invalid revision ID: %v", parseErr),
			})
			continue
		}

		// 调用单个删除方法
		if deleteErr := r.DeleteModelRevision(ctx, db, &revisionUUID); deleteErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           revisionID,
				ErrorMessage: deleteErr.Error(),
			})
		}
	}

	return failures, nil
}

// GetModelRevisionStates 获取模型的所有版本状态
func (r *modelRevisionRepoImpl) GetModelRevisionStates(
	ctx context.Context,
	tx *gorm.DB,
	modelID types.UUID,
) ([]string, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var revisionStates []string
	err := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Where("model_id = ? AND state != ?", modelID, types.RevisionStateDeleting).
		Pluck("state", &revisionStates).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get revision states: %w", err)
	}

	return revisionStates, nil
}

// GetModelRevisionStatesForShare 获取模型的所有版本状态并加共享锁（SELECT FOR SHARE）
// 用于在事务中读取 revision 状态时加共享锁，防止并发修改
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务实例（必须在事务中调用）
//   - modelID: 模型ID
//
// 返回:
//   - []string: 版本状态列表
//   - error: 查询失败时的错误信息
func (r *modelRevisionRepoImpl) GetModelRevisionStatesForShare(
	ctx context.Context,
	tx *gorm.DB,
	modelID types.UUID,
) ([]string, error) {
	if tx == nil {
		return nil, fmt.Errorf("%w: transaction is required for SELECT FOR SHARE", domain.ErrInvalidParameter)
	}

	var revisionStates []string
	// 使用 SELECT FOR SHARE 加共享锁，允许并发读取但防止并发修改
	err := tx.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Clauses(clause.Locking{Strength: "SHARE"}).
		Where("model_id = ? AND state != ?", modelID, types.RevisionStateDeleting).
		Pluck("state", &revisionStates).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get revision states for share: %w", err)
	}

	return revisionStates, nil
}

// GetSourceFileStoragePath 根据 source ID 获取文件存储路径
func (r *modelRevisionRepoImpl) GetSourceFileStoragePath(
	ctx context.Context,
	tx *gorm.DB,
	sourceID types.UUID,
) (string, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	// 查询 ModelRevisionSourceEntity 获取 FileStoragePath
	var source domain.ModelRevisionSourceEntity
	if err := db.WithContext(ctx).Where("id = ?", sourceID).First(&source).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("%w: model revision source not found", domain.ErrEntityNotFound)
		}
		return "", fmt.Errorf("failed to get model revision source: %w", err)
	}

	return source.FileStoragePath, nil
}

// GetModelIDsByRevisionIDs 根据版本ID列表获取对应的模型ID列表
func (r *modelRevisionRepoImpl) GetModelIDsByRevisionIDs(
	ctx context.Context,
	db *gorm.DB,
	revisionIDs []string,
) ([]types.UUID, error) {
	if len(revisionIDs) == 0 {
		return []types.UUID{}, nil
	}

	// 解析版本ID为UUID
	revisionUUIDs := make([]types.UUID, 0, len(revisionIDs))
	for _, revisionID := range revisionIDs {
		revisionUUID, err := types.ParseUUID(revisionID)
		if err != nil {
			return nil, fmt.Errorf("invalid revision id format: %s, error: %w", revisionID, err)
		}
		revisionUUIDs = append(revisionUUIDs, revisionUUID)
	}

	// 构建查询条件
	query := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Select("DISTINCT model_id").
		Where("id IN ?", revisionUUIDs)

	var modelIDs []types.UUID
	if err := query.Pluck("model_id", &modelIDs).Error; err != nil {
		return nil, fmt.Errorf("failed to get model IDs for revisions: %w", err)
	}

	// 验证是否所有版本都找到了对应的模型
	// 由于使用了DISTINCT，模型ID数量可能少于版本ID数量（同一模型的多个版本）
	// 但我们需要确保所有版本都存在，所以先查询所有版本对应的模型ID（不使用DISTINCT）
	var allModelIDs []types.UUID
	allQuery := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Select("model_id").
		Where("id IN ?", revisionUUIDs)

	if err := allQuery.Pluck("model_id", &allModelIDs).Error; err != nil {
		return nil, fmt.Errorf("failed to verify all revisions exist: %w", err)
	}

	// 验证所有版本都存在（数量应该相等）
	if len(allModelIDs) != len(revisionUUIDs) {
		return nil, fmt.Errorf(
			"some revisions not found: expected %d, got %d model IDs",
			len(revisionUUIDs),
			len(allModelIDs),
		)
	}

	return modelIDs, nil
}

// GetModelInfosInGroupByRevisionIDs 根据版本ID列表获取按OwnerType分类的模型信息
func (r *modelRevisionRepoImpl) GetModelInfosInGroupByRevisionIDs(
	ctx context.Context,
	db *gorm.DB,
	revisionIDs []string,
) (*domain.ModelInfosByOwnerType, error) {
	if len(revisionIDs) == 0 {
		return &domain.ModelInfosByOwnerType{
			UserModels:         []domain.ModelOwnershipInfo{},
			ProjectModels:      []domain.ModelOwnershipInfo{},
			OrganizationModels: []domain.ModelOwnershipInfo{},
			PlatformModels:     []domain.ModelOwnershipInfo{},
		}, nil
	}

	revisionUUIDs := make([]types.UUID, 0, len(revisionIDs))
	for _, revisionID := range revisionIDs {
		revisionUUID, err := types.ParseUUID(revisionID)
		if err != nil {
			return nil, fmt.Errorf("invalid revision id format: %s, error: %w", revisionID, err)
		}
		revisionUUIDs = append(revisionUUIDs, revisionUUID)
	}

	// 查询版本对应的模型信息，包括模型ID、组织ID、项目ID、所有者ID和所有者类型
	var results []struct {
		ModelID   types.UUID  `gorm:"column:model_id"`
		OrgID     *types.UUID `gorm:"column:org_id"`
		ProjectID *types.UUID `gorm:"column:project_id"`
		OwnerID   *int64      `gorm:"column:owner_id"`
		OwnerType int32       `gorm:"column:owner_type"`
	}

	query := db.WithContext(ctx).
		Table("model_revisions mr").
		Select(`
			mr.model_id,
			m.organization_id as org_id,
			m.project_id,
			m.owner_id,
			m.owner_type
		`).
		Joins("LEFT JOIN models m ON mr.model_id = m.id").
		Where("mr.id IN ?", revisionUUIDs)

	if err := query.Find(&results).Error; err != nil {
		return nil, fmt.Errorf("failed to get model infos for revisions: %w", err)
	}

	// 验证所有版本都存在
	if len(results) != len(revisionUUIDs) {
		return nil, fmt.Errorf(
			"some revisions not found: expected %d, got %d model infos",
			len(revisionUUIDs),
			len(results),
		)
	}

	// 按OwnerType分类
	result := &domain.ModelInfosByOwnerType{
		UserModels:         []domain.ModelOwnershipInfo{},
		ProjectModels:      []domain.ModelOwnershipInfo{},
		OrganizationModels: []domain.ModelOwnershipInfo{},
		PlatformModels:     []domain.ModelOwnershipInfo{},
	}

	for _, row := range results {
		modelInfo := domain.ModelOwnershipInfo{
			ModelID:   row.ModelID,
			OrgID:     row.OrgID,
			ProjectID: row.ProjectID,
			OwnerID:   row.OwnerID,
		}

		switch types.OwnerType(row.OwnerType) {
		case types.OwnerTypeUser:
			result.UserModels = append(result.UserModels, modelInfo)
		case types.OwnerTypeProject:
			result.ProjectModels = append(result.ProjectModels, modelInfo)
		case types.OwnerTypeOrganization:
			result.OrganizationModels = append(result.OrganizationModels, modelInfo)
		case types.OwnerTypePlatform:
			result.PlatformModels = append(result.PlatformModels, modelInfo)
		default:
			// 未知的OwnerType，记录警告但继续处理
			// 可以考虑将其归类到用户模型中
			result.UserModels = append(result.UserModels, modelInfo)
		}
	}

	return result, nil
}

// ListRevisionsByStateWithSource 根据状态查询 revision，并预加载关联的 source
func (r *modelRevisionRepoImpl) ListRevisionsByStateWithSource(
	ctx context.Context,
	db *gorm.DB,
	state types.RevisionState,
	beforeUpdatedAt *time.Time,
) ([]*domain.ModelRevisionEntity, error) {
	if db == nil {
		db = r.db
	}

	var revisions []*domain.ModelRevisionEntity
	// 使用 Preload 预加载 source，避免 N+1 查询问题
	query := db.WithContext(ctx).
		Preload("Source").
		Where("state = ? AND deleted_at IS NULL", string(state))

	if beforeUpdatedAt != nil {
		query = query.Where("updated_at < ?", *beforeUpdatedAt)
	}

	err := query.Find(&revisions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list revisions by state with source: %w", err)
	}

	return revisions, nil
}

// ListImportingRevisionsNeedingRecovery 查询 IMPORTING 状态且需要恢复的 revision
// 仅包含 source 为空，或 source 处于终态（COMPLETED/FAILED/CANCELED）的记录
// 可按 updated_at 过滤，避免刚进入 IMPORTING 的正常任务
func (r *modelRevisionRepoImpl) ListImportingRevisionsNeedingRecovery(
	ctx context.Context,
	db *gorm.DB,
	beforeUpdatedAt time.Time,
) ([]*domain.ModelRevisionEntity, error) {
	if db == nil {
		db = r.db
	}

	var revisions []*domain.ModelRevisionEntity
	err := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Preload("Source").
		Joins("LEFT JOIN model_revision_sources s ON s.id = model_revisions.source_id AND s.deleted_at IS NULL").
		Where("model_revisions.state = ? AND model_revisions.deleted_at IS NULL", string(types.RevisionStateImporting)).
		Where("model_revisions.updated_at < ?", beforeUpdatedAt).
		Where("(model_revisions.source_id IS NULL OR s.state IN (?, ?, ?))",
			types.RevisionSourceStateCompleted,
			types.RevisionSourceStateFailed,
			types.RevisionSourceStateCanceled).
		Find(&revisions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list importing revisions needing recovery: %w", err)
	}

	return revisions, nil
}

// ListRevisionsByStateAndTime 根据状态和时间范围查询 revision
func (r *modelRevisionRepoImpl) ListRevisionsByStateAndTime(
	ctx context.Context,
	db *gorm.DB,
	state types.RevisionState,
	beforeTime time.Time,
) ([]*domain.ModelRevisionEntity, error) {
	if db == nil {
		db = r.db
	}

	var revisions []*domain.ModelRevisionEntity
	err := db.WithContext(ctx).
		Where("state = ? AND created_at < ? AND deleted_at IS NULL", string(state), beforeTime).
		Find(&revisions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list revisions by state and time: %w", err)
	}

	return revisions, nil
}

// ListRevisionsByFilters 根据多个条件查询 revision
func (r *modelRevisionRepoImpl) ListRevisionsByFilters(
	ctx context.Context,
	db *gorm.DB,
	importMethod *types.ImportMethod,
	states []types.RevisionState,
	sinceTime time.Time,
) ([]*domain.ModelRevisionEntity, error) {
	if db == nil {
		db = r.db
	}

	// 构建查询，只选择需要的字段：id, model_id, state, created_at
	query := db.WithContext(ctx).
		Model(&domain.ModelRevisionEntity{}).
		Select("id, model_id, state, created_at").
		Where("deleted_at IS NULL").
		Where("created_at >= ?", sinceTime)

	// 如果指定了导入方法，添加过滤条件
	if importMethod != nil && *importMethod != types.ImportMethodUnspecified {
		// 将ImportMethod转换为数据库存储的字符串格式
		// 注意：数据库中使用的是大写下划线格式（如 DOWNLOAD），与types中的常量值一致
		query = query.Where("import_method = ?", string(*importMethod))
	}

	// 如果指定了状态列表，添加过滤条件
	if len(states) > 0 {
		stateStrings := make([]string, len(states))
		for i, state := range states {
			stateStrings[i] = string(state)
		}
		query = query.Where("state IN ?", stateStrings)
	}

	// 按创建时间倒序排列
	query = query.Order("created_at DESC")

	var revisions []*domain.ModelRevisionEntity
	if err := query.Find(&revisions).Error; err != nil {
		return nil, fmt.Errorf("failed to list revisions by filters: %w", err)
	}

	return revisions, nil
}
