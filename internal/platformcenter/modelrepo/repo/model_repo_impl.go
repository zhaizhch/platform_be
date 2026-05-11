package repo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// modelRepoImpl 模型数据访问实现 - Repository层实现
// 负责模型相关的数据库操作，实现ModelRepo接口
//
// 设计特点:
// - 支持事务操作，可传入事务对象或使用默认数据库连接
// - 统一的错误处理和日志记录
// - 完整的CRUD操作支持
// - 支持分页查询和条件过滤
type modelRepoImpl struct {
	db *gorm.DB // GORM数据库连接实例
}

// NewModelRepo 创建模型数据访问实例
// 参数:
//   - db: GORM数据库连接实例
//
// 返回:
//   - ModelRepo: 模型数据访问接口实现
func NewModelRepo(db *gorm.DB) ModelRepo {
	return &modelRepoImpl{
		db: db,
	}
}

// CreateModel 创建模型 - 数据库插入操作
// 在数据库中创建新的模型记录，支持事务操作
//
// 业务逻辑:
// 1. 参数验证：检查模型实体是否为空
// 2. 事务处理：使用传入的事务或默认数据库连接
// 3. 数据插入：调用GORM的Create方法插入记录
// 4. 错误处理：统一包装数据库错误
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 可选的事务对象，为nil时使用默认数据库连接
//   - model: 要创建的模型实体，包含所有必要字段
//
// 返回:
//   - *domain.ModelEntity: 创建成功的模型实体（包含生成的ID等）
//   - error: 创建失败时的错误信息
//
// 注意事项:
// - 创建成功后，model对象会被GORM更新（如自动生成的ID、时间戳等）
// - 支持在事务中调用，确保数据一致性
func (r *modelRepoImpl) CreateModel(
	ctx context.Context,
	tx *gorm.DB,
	model *domain.ModelEntity,
) (*domain.ModelEntity, error) {
	// 参数验证
	if model == nil {
		return nil, fmt.Errorf("%w: model entity is nil", domain.ErrEntityNil)
	}

	// 调试日志：记录创建请求的详细信息
	trace.GetLogger(ctx).Debugf("CreateModel called with entity: %+v", model)

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库插入操作
	trace.GetLogger(ctx).Debug("About to call GORM Create...")
	if err := db.WithContext(ctx).Create(model).Error; err != nil {
		trace.GetLogger(ctx).Debugf("GORM Create failed: %v", err)

		// 提供更详细的错误信息，帮助定位具体的问题字段
		if strings.Contains(err.Error(), "invalid input value") {
			return nil, fmt.Errorf("failed to create model: invalid field value - %w", err)
		} else if strings.Contains(err.Error(), "violates check constraint") {
			return nil, fmt.Errorf("failed to create model: constraint violation - %w", err)
		} else if strings.Contains(err.Error(), "violates not-null constraint") {
			return nil, fmt.Errorf("failed to create model: required field missing - %w", err)
		} else if strings.Contains(err.Error(), "duplicate key value") {
			return nil, fmt.Errorf("failed to create model: duplicate key - %w", err)
		}

		return nil, fmt.Errorf("failed to create model: %w", err)
	}

	return model, nil
}

// GetModelByID 根据ID获取模型 - 数据库查询操作
// 通过模型ID从数据库中查询单个模型记录
//
// 业务逻辑:
// 1. 参数验证：检查模型ID是否为空
// 2. 事务处理：使用传入的事务或默认数据库连接
// 3. 数据查询：使用GORM的First方法查询记录
// 4. 错误处理：区分记录不存在和其他数据库错误
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 可选的事务对象，为nil时使用默认数据库连接
//   - id: 要查询的模型ID
//
// 返回:
//   - *domain.ModelEntity: 查询到的模型实体，记录不存在时返回nil
//   - error: 查询失败时的错误信息，记录不存在时返回nil
//
// 注意事项:
// - 记录不存在时返回(nil, nil)，不视为错误
// - 支持在事务中调用，保证数据一致性
func (r *modelRepoImpl) GetModelByID(ctx context.Context, tx *gorm.DB, id *types.UUID) (*domain.ModelEntity, error) {
	// 参数验证
	if id == nil {
		return nil, fmt.Errorf("%w: model id is nil", domain.ErrEntityNil)
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库查询操作
	var model domain.ModelEntity
	// 直接使用 UUID 类型查询，GORM 会自动处理（与 applyIDsCondition 保持一致）
	// 对于 SQLite，GORM 会正确处理 binary(16) 类型的 UUID
	if err := db.WithContext(ctx).Where("id = ?", *id).First(&model).Error; err != nil {
		// 区分记录不存在和其他数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound // 记录不存在，返回明确的错误类型
		}
		return nil, fmt.Errorf("failed to get model by id: %w", err)
	}

	return &model, nil
}

// GetModelByIDForUpdate 根据ID获取模型并加行级锁（SELECT FOR UPDATE）
// 用于在事务中锁定 model 行，防止并发更新导致的竞态条件
// 参数:
//   - ctx: 上下文
//   - tx: 数据库事务实例（必须在事务中调用）
//   - id: 模型的UUID
//
// 返回:
//   - *domain.ModelEntity: 查询到的模型实体，如果不存在则返回错误
//   - error: 查询失败时的错误信息
func (r *modelRepoImpl) GetModelByIDForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	id *types.UUID,
) (*domain.ModelEntity, error) {
	if id == nil {
		return nil, fmt.Errorf("%w: model id is nil", domain.ErrEntityNil)
	}

	if tx == nil {
		return nil, fmt.Errorf("%w: transaction is required for SELECT FOR UPDATE", domain.ErrInvalidParameter)
	}

	var model domain.ModelEntity
	// 使用 SELECT FOR UPDATE 显式加行级排他锁
	// 直接使用 UUID 类型查询，GORM 会自动处理（与 GetModelByID 保持一致）
	// 对于 SQLite，GORM 会正确处理 binary(16) 类型的 UUID
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", *id).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound
		}
		return nil, fmt.Errorf("failed to get model by id for update: %w", err)
	}

	return &model, nil
}

// UpdateModel 更新模型 - 数据库更新操作
// 更新数据库中的模型记录，支持事务操作
//
// 业务逻辑:
// 1. 参数验证：检查模型实体是否为空
// 2. 事务处理：使用传入的事务或默认数据库连接
// 3. 数据更新：使用GORM的Save方法更新记录
// 4. 错误处理：统一包装数据库错误
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 可选的事务对象，为nil时使用默认数据库连接
//   - model: 要更新的模型实体，必须包含有效的ID
//
// 返回:
//   - *domain.ModelEntity: 更新成功的模型实体
//   - error: 更新失败时的错误信息
//
// 注意事项:
// - 使用Save方法会更新所有字段，包括零值字段
// - 支持在事务中调用，确保数据一致性
// - 更新成功后，model对象会被GORM更新（如UpdatedAt时间戳）
func (r *modelRepoImpl) UpdateModel(
	ctx context.Context,
	tx *gorm.DB,
	model *domain.ModelEntity,
) (*domain.ModelEntity, error) {
	// 参数验证
	if model == nil {
		return nil, fmt.Errorf("%w: model entity is nil", domain.ErrEntityNil)
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库更新操作
	if err := db.WithContext(ctx).Save(model).Error; err != nil {
		return nil, fmt.Errorf("failed to update model: %w", err)
	}

	return model, nil
}

// DeleteModel 删除模型 - 数据库删除操作
// 从数据库中删除指定ID的模型记录，支持事务操作
//
// 业务逻辑:
// 1. 参数验证：检查模型ID是否为空
// 2. 事务处理：使用传入的事务或默认数据库连接
// 3. 数据删除：使用GORM的Delete方法删除记录
// 4. 错误处理：统一包装数据库错误
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 可选的事务对象，为nil时使用默认数据库连接
//   - id: 要删除的模型ID
//
// 返回:
//   - error: 删除失败时的错误信息，成功时返回nil
//
// 注意事项:
// - 使用软删除（如果ModelEntity配置了DeletedAt字段）
// - 支持在事务中调用，确保数据一致性
// - 删除不存在的记录不会报错
func (r *modelRepoImpl) DeleteModel(ctx context.Context, tx *gorm.DB, id *types.UUID) error {
	// 参数验证
	if id == nil {
		return fmt.Errorf("%w: model id is nil", domain.ErrInvalidParameter)
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	if err := r.DeleteRecommendationsForModel(ctx, db, *id); err != nil {
		return fmt.Errorf("failed to delete model recommendations: %w", err)
	}

	// 执行数据库删除操作
	if err := db.WithContext(ctx).Where("id = ?", id).Delete(&domain.ModelEntity{}).Error; err != nil {
		return fmt.Errorf("failed to delete model: %w", err)
	}

	return nil
}

// buildNameLikeCondition 构建名称的模糊查询条件
// 对每个名称使用 ILIKE 进行不区分大小写的模糊匹配
// 多个名称之间使用 OR 连接
func buildNameLikeCondition(names []string) string {
	conditions := make([]string, len(names))
	for i, name := range names {
		// 使用 LOWER 函数和 LIKE 实现不区分大小写的模糊匹配
		conditions[i] = fmt.Sprintf("LOWER(name) LIKE '%%%s%%'", strings.ToLower(name))
	}
	return strings.Join(conditions, " OR ")
}

// applyQueryConditions 应用查询条件到GORM查询对象
// 将条件map中的各种过滤条件应用到查询对象上
func (r *modelRepoImpl) applyQueryConditions(
	ctx context.Context,
	query *gorm.DB,
	conditions map[string]interface{},
) *gorm.DB {
	// 检查是否存在基于名称的条件，这些应该在业务层处理
	nameBasedConditions := []string{"owner_name", "creator_name", "organization_name", "project_name", "cluster_name"}
	for _, key := range nameBasedConditions {
		if value, exists := conditions[key]; exists && value != nil {
			// 记录警告日志，这些条件应该在业务层处理
			trace.GetLogger(ctx).
				Warnw("Name-based filtering should be handled in business layer", "key", key, "value", value)
			// 从条件中删除这些基于名称的过滤条件
			delete(conditions, key)
		}
	}

	// 处理所有其他条件
	for key, value := range conditions {
		if value != nil {
			query = r.applySingleCondition(ctx, query, key, value)
		}
	}

	return query
}

// applySingleCondition 应用单个查询条件
//

func (r *modelRepoImpl) applySingleCondition(
	ctx context.Context,
	query *gorm.DB,
	key string,
	value interface{},
) *gorm.DB {
	if value == nil {
		return query
	}

	switch key {
	case "organization_id", "project_id":
		return r.applyUUIDCondition(ctx, query, key, value)
	case "ids":
		// 支持通过模型ID列表批量查询
		return r.applyIDsCondition(ctx, query, value)
	case "builtin":
		return query.Where("builtin = ?", value)
	case "recommended":
		b, ok := value.(bool)
		if !ok {
			return query
		}
		if b {
			return query.Where("recommend_score <> 0")
		}
		return query.Where("recommend_score = 0")
	case "available":
		return r.applyAvailableCondition(query, value)
	case "cluster_id":
		return query.Where("cluster_id = ?", value)
	case "owner_id":
		return query.Where("owner_id = ?", value)
	case "creator_id":
		return query.Where("creator_id = ?", value)
	case "scope_condition":
		// 第一层过滤器：scope conditions，以"或"的形式组织各级模型
		if scopeConditionStr, ok := value.(string); ok && scopeConditionStr != "" {
			trace.GetLogger(ctx).Debugw("Applying scope condition", "condition", scopeConditionStr)
			return query.Where(scopeConditionStr)
		}
		trace.GetLogger(ctx).Warnw("Invalid or empty scope condition", "value", value, "type", fmt.Sprintf("%T", value))
		return query
	case "private_model_condition":
		// 私人模型权限控制条件
		if privateModelConditionStr, ok := value.(string); ok && privateModelConditionStr != "" {
			trace.GetLogger(ctx).Debugw("Applying private model condition", "condition", privateModelConditionStr)
			return query.Where(privateModelConditionStr)
		}
		trace.GetLogger(ctx).
			Warnw("Invalid or empty private model condition", "value", value, "type", fmt.Sprintf("%T", value))
		return query
	default:
		return r.applyMultiValueCondition(ctx, query, key, value)
	}
}

// applyUUIDCondition 应用UUID条件（organization_id, project_id）
func (r *modelRepoImpl) applyUUIDCondition(
	ctx context.Context,
	query *gorm.DB,
	key string,
	value interface{},
) *gorm.DB {
	trace.GetLogger(ctx).
		Debugw("Processing UUID filter", "key", key, "value", value, "type", fmt.Sprintf("%T", value))

	switch v := value.(type) {
	case []types.UUID:
		if len(v) > 0 {
			// 将UUID数组转换为字符串数组
			uuidStrings := make([]string, len(v))
			for i, uuid := range v {
				uuidStrings[i] = uuid.String()
			}
			trace.GetLogger(ctx).Debugw("Using UUID IN clause", "key", key, "uuids", uuidStrings)
			return query.Where(key+" IN ?", uuidStrings)
		}
	case types.UUID:
		trace.GetLogger(ctx).Debugw("Using UUID = clause", "key", key, "uuid", v.String())
		return query.Where(key+" = ?", v.String())
	case string:
		if v == "" {
			trace.GetLogger(ctx).Warnw("Empty string for UUID, skipping condition", "key", key)
			return query
		}
		trace.GetLogger(ctx).Debugw("Using UUID = clause with string", "key", key, "uuid", v)
		return query.Where(key+" = ?", v)
	default:
		trace.GetLogger(ctx).Warnw("Unhandled UUID value type", "key", key, "value", value, "type", fmt.Sprintf("%T", value))
	}
	return query
}

// applyIDsCondition 应用模型ID列表条件
func (r *modelRepoImpl) applyIDsCondition(
	ctx context.Context,
	query *gorm.DB,
	value interface{},
) *gorm.DB {
	trace.GetLogger(ctx).Debugw("Processing IDs filter", "value", value, "type", fmt.Sprintf("%T", value))

	switch v := value.(type) {
	case []types.UUID:
		if len(v) > 0 {
			trace.GetLogger(ctx).Debugw("Using IDs IN clause", "ids", v)
			return query.Where("id IN ?", v)
		}
	case []string:
		if len(v) > 0 {
			// 将字符串数组转换为UUID数组
			uuids := make([]types.UUID, 0, len(v))
			for _, idStr := range v {
				if uuid, err := types.ParseUUID(idStr); err == nil {
					uuids = append(uuids, uuid)
				}
			}
			if len(uuids) > 0 {
				trace.GetLogger(ctx).Debugw("Using IDs IN clause with string array", "ids", uuids)
				return query.Where("id IN ?", uuids)
			}
		}
	default:
		trace.GetLogger(ctx).Warnw("Unhandled IDs value type", "value", value, "type", fmt.Sprintf("%T", value))
	}
	return query
}

// applyAvailableCondition 应用可用性条件
// 将Available State单独处理，因为它是一个高频筛选
func (r *modelRepoImpl) applyAvailableCondition(query *gorm.DB, value interface{}) *gorm.DB {
	if value.(bool) {
		return query.Where("state = ?", string(types.ModelStateAvailable))
	}
	return query.Where("state != ?", string(types.ModelStateAvailable))
}

// applyMultiValueCondition 应用多值查询条件
func (r *modelRepoImpl) applyMultiValueCondition(
	ctx context.Context,
	query *gorm.DB,
	key string,
	value interface{},
) *gorm.DB {
	values, ok := value.([]string)
	if !ok || len(values) == 0 {
		return query
	}

	return r.applyStringArrayCondition(ctx, query, key, values)
}

// applyStringArrayCondition 应用字符串数组条件
//
//nolint:gocyclo,funlen // 函数包含复杂的字符串数组条件处理逻辑，复杂度较高但逻辑清晰
func (r *modelRepoImpl) applyStringArrayCondition(
	ctx context.Context,
	query *gorm.DB,
	key string,
	values []string,
) *gorm.DB {
	switch key {
	case "types":
		trace.GetLogger(ctx).Debugw("ListModels: processing types condition", "types", values)
		return query.Where("type IN ?", values)
	case "names":
		trace.GetLogger(ctx).Debugw("ListModels: processing names condition", "names", values)
		return query.Where(buildNameLikeCondition(values))
	case "languages":
		trace.GetLogger(ctx).Debugw("ListModels: processing languages condition", "languages", values)
		return query.Where("language IN ?", values)
	case "states":
		trace.GetLogger(ctx).Debugw("ListModels: processing states condition", "states", values)
		return query.Where("state IN ?", values)
	case "usages":
		trace.GetLogger(ctx).Debugw("ListModels: adding usages filter (jsonb)", "usages", values)
		isSQLite := r.db != nil && r.db.Dialector != nil && r.db.Dialector.Name() == "sqlite"
		hasUnspecified := false
		nonEmpty := make([]string, 0, len(values))
		for _, v := range values {
			if v == string(types.UsageUnspecified) || v == "" {
				hasUnspecified = true
				continue
			}
			nonEmpty = append(nonEmpty, v)
		}

		// usages 为空数组表示未设置（兼容迁移前的 NULL）
		if hasUnspecified && len(nonEmpty) == 0 {
			if isSQLite {
				return query.Where("COALESCE(json_array_length(usages), 0) = 0")
			}
			return query.Where("(usages IS NULL OR usages = '[]'::jsonb)")
		}
		if hasUnspecified && len(nonEmpty) > 0 {
			if isSQLite {
				conds := make([]string, 0, len(nonEmpty)+1)
				args := make([]interface{}, 0, len(nonEmpty))
				conds = append(conds, "COALESCE(json_array_length(usages), 0) = 0")
				for _, v := range nonEmpty {
					conds = append(conds, "EXISTS (SELECT 1 FROM json_each(usages) WHERE value = ?)")
					args = append(args, v)
				}
				return query.Where("("+strings.Join(conds, " OR ")+")", args...)
			}

			conds := make([]string, 0, len(nonEmpty)+1)
			args := make([]interface{}, 0, len(nonEmpty))
			conds = append(conds, "(usages IS NULL OR usages = '[]'::jsonb)")
			for _, v := range nonEmpty {
				jsonbArray, err := json.Marshal([]string{v})
				if err != nil {
					trace.GetLogger(ctx).Warnw(
						"Failed to marshal JSONB array for usage value",
						"value", v,
						"error", err,
					)
					continue
				}
				conds = append(conds, "usages @> ?")
				args = append(args, string(jsonbArray))
			}
			if len(args) == 0 {
				return query.Where(conds[0])
			}
			return query.Where("("+strings.Join(conds, " OR ")+")", args...)
		}
		return r.applyJSONBArrayCondition(ctx, query, "usages", nonEmpty)
	case "categories":
		return query.Where("category IN ?", values)
	case "system_tags":
		return r.applyJSONBArrayCondition(ctx, query, "system_tags", values)
	case "frameworks":
		trace.GetLogger(ctx).Debugw("ListModels: processing frameworks condition", "frameworks", values)
		// frameworks是JSONB类型，使用PostgreSQL的JSONB操作符进行查询
		// 查询frameworks数组中包含任意一个指定framework的记录
		return r.applyJSONBArrayCondition(ctx, query, "frameworks", values)
	case "tags":
		trace.GetLogger(ctx).Debugw("ListModels: processing tags condition", "tags", values)
		// tags是JSONB类型，使用PostgreSQL的JSONB操作符进行查询
		// 查询tags数组中包含任意一个指定tag的记录
		return r.applyJSONBArrayCondition(ctx, query, "tags", values)
	// case "visible_org_ids":
	// 	zap.S().Debugw("ListModels: processing visible org IDs condition", "visible_org_ids", values)
	// 	return query.Where("organization_id IN ?", values)
	// case "visible_project_ids":
	// 	zap.S().Debugw("ListModels: processing visible project IDs condition", "visible_project_ids", values)
	// 	return query.Where("project_id IN ?", values)
	case "ownertypes":
		trace.GetLogger(ctx).Infof("Repository Layer: Processing ownertypes - Input values: %v", values)
		// 将字符串类型的owner types转换为对应的整数值
		ownerTypeInts := make([]int32, 0, len(values))
		for i, value := range values {
			trace.GetLogger(ctx).Infof("Repository Layer: Converting ownertype[%d]: %s", i, value)
			// 统一转换为小写以匹配 StringToOwnerTypeMap 的键
			normalizedValue := strings.ToLower(value)
			// 处理 "PERSONAL" 的特殊情况，映射到 "user"
			if normalizedValue == "personal" {
				normalizedValue = "user"
			}
			// 使用 types.ParseOwnerType 解析字符串为 OwnerType
			ownerType := types.ParseOwnerType(normalizedValue)
			if ownerType.IsValid() {
				ownerTypeInts = append(ownerTypeInts, int32(ownerType))
				trace.GetLogger(ctx).
					Infof("Repository Layer: Mapped %s -> %d (%s)", value, ownerType, ownerType.String())
			} else {
				trace.GetLogger(ctx).Warnf("Repository Layer: Unknown owner type: %s", value)
			}
		}
		trace.GetLogger(ctx).Infof("Repository Layer: Final ownerTypeInts: %v", ownerTypeInts)
		if len(ownerTypeInts) > 0 {
			trace.GetLogger(ctx).Infof("Repository Layer: Applying WHERE owner_type IN (%v)", ownerTypeInts)
			return query.Where("owner_type IN ?", ownerTypeInts)
		}
		return query
	default:
		return query
	}
}

// applyJSONBArrayCondition 应用JSONB数组查询条件
// 用于查询JSONB数组字段（如frameworks、tags）中包含任意一个指定值的记录
// 使用PostgreSQL的 @> 操作符进行数组包含查询
// 使用json.Marshal安全地构建JSONB数组，避免SQL注入风险
func (r *modelRepoImpl) applyJSONBArrayCondition(
	ctx context.Context,
	query *gorm.DB,
	columnName string,
	values []string,
) *gorm.DB {
	if len(values) == 0 {
		return query
	}

	// SQLite does not support Postgres JSONB operators (@>, ::jsonb).
	// For tests (sqlite) and local runs, fall back to JSON1 extension: json_each().
	if r.db != nil && r.db.Dialector != nil && r.db.Dialector.Name() == "sqlite" {
		if len(values) == 1 {
			return query.Where(
				"EXISTS (SELECT 1 FROM json_each("+columnName+") WHERE value = ?)",
				values[0],
			)
		}
		validConditions := make([]string, 0, len(values))
		validArgs := make([]interface{}, 0, len(values))
		for _, v := range values {
			validConditions = append(
				validConditions,
				"EXISTS (SELECT 1 FROM json_each("+columnName+") WHERE value = ?)",
			)
			validArgs = append(validArgs, v)
		}
		return query.Where("("+strings.Join(validConditions, " OR ")+")", validArgs...)
	}

	// 对于单个值，直接使用 @> 操作符
	if len(values) == 1 {
		// 使用json.Marshal安全地构建JSONB数组，避免特殊字符（引号、反斜杠等）导致的JSON格式错误
		jsonbArray, err := json.Marshal([]string{values[0]})
		if err != nil {
			trace.GetLogger(ctx).Warnw("Failed to marshal JSONB array for single value",
				"column", columnName, "value", values[0], "error", err)
			return query
		}
		trace.GetLogger(ctx).Debugw("ListModels: applying single JSONB array condition",
			"column", columnName, "value", string(jsonbArray))
		return query.Where(columnName+" @> ?", string(jsonbArray))
	}

	// 对于多个值，使用 OR 条件，匹配包含任意一个值的记录
	// 直接构建有效的conditions和args，避免索引不匹配问题
	validConditions := make([]string, 0, len(values))
	validArgs := make([]interface{}, 0, len(values))
	for _, value := range values {
		// 使用json.Marshal安全地构建JSONB数组，避免特殊字符（引号、反斜杠等）导致的JSON格式错误
		jsonbArray, err := json.Marshal([]string{value})
		if err != nil {
			trace.GetLogger(ctx).Warnw("Failed to marshal JSONB array for value",
				"column", columnName, "value", value, "error", err)
			// 跳过无效的值，继续处理其他值
			continue
		}
		validConditions = append(validConditions, columnName+" @> ?")
		validArgs = append(validArgs, string(jsonbArray))
	}
	if len(validConditions) == 0 {
		trace.GetLogger(ctx).Warnw("No valid JSONB array conditions after filtering",
			"column", columnName, "total_values", len(values))
		return query
	}
	trace.GetLogger(ctx).Debugw("ListModels: applying multiple JSONB array conditions",
		"column", columnName, "values", values, "valid_count", len(validConditions))
	return query.Where("("+strings.Join(validConditions, " OR ")+")", validArgs...)
}

// applyPagination 应用分页参数
// pageSize < 0 表示返回全部数据（不分页），pageSize == 0 使用默认分页
func (r *modelRepoImpl) applyPagination(query *gorm.DB, pageNo, pageSize int32) *gorm.DB {
	if pageSize < 0 {
		// pageSize < 0 表示返回全部数据，不应用分页限制
		return query
	}

	// 如果 pageSize == 0，使用默认分页大小
	if pageSize == 0 {
		pageSize = types.DefaultPageSize
	}

	offset := 0
	if pageNo > 1 {
		offset = int(pageSize * (pageNo - 1))
	}
	return query.Offset(offset).Limit(int(pageSize))
}

// applySorting 应用排序参数
func (r *modelRepoImpl) applySorting(query *gorm.DB, sort, order string) *gorm.DB {
	orderClause := types.DefaultSortField + " " + types.SortOrderDesc // 默认排序
	if sort != "" {
		// 白名单验证：仅允许白名单字段
		validSorts := map[string]bool{
			string(types.APISortKeyCreatedAt): true,
			string(types.APISortKeyUpdatedAt): true,
		}
		if validSorts[sort] {
			orderDirection := types.SortOrderDesc
			if order == types.SortOrderAsc {
				orderDirection = types.SortOrderAsc
			}
			orderClause = sort + " " + orderDirection
		}
	}
	return query.Order(orderClause)
}

// ListModels 列出模型 - 数据库分页查询操作
// 从数据库中查询模型列表，支持分页和过滤条件
//
// 业务逻辑:
// 1. 事务处理：使用传入的事务或默认数据库连接
// 2. 查询构建：创建基础查询对象
// 3. 条件过滤：根据请求参数添加过滤条件
// 4. 总数统计：先统计符合条件的记录总数
// 5. 分页处理：根据分页参数应用OFFSET和LIMIT
// 6. 数据查询：执行查询获取实际数据
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 可选的事务对象，为nil时使用默认数据库连接
//   - conditions: 查询条件map
//   - pageNo: 页码
//   - pageSize: 每页大小
//   - sort: 排序字段
//   - order: 排序方向
//
// 返回:
//   - []*domain.ModelEntity: 查询到的模型实体列表
//   - int64: 符合条件的记录总数（用于分页计算）
//   - error: 查询失败时的错误信息
//
// 注意事项:
// - 先统计总数再查询数据，确保分页信息准确
// - 支持在事务中调用，保证数据一致性
// - 过滤逻辑根据实际需求实现
func (r *modelRepoImpl) ListModels(
	ctx context.Context,
	tx *gorm.DB,
	scopeConditions interface{}, filterConditions map[string]interface{},
	pageNo, pageSize int32,
	sort, order string,
) ([]*domain.ModelEntity, int64, error) {
	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 构建基础查询对象
	query := db.WithContext(ctx).Model(&domain.ModelEntity{})

	// 轻量列表模式：仅查询列表展示必须字段，避免读取大文本/JSON字段
	summaryOnly := false
	if raw, ok := filterConditions["summary_only"]; ok {
		if enabled, castOK := raw.(bool); castOK && enabled {
			summaryOnly = true
		}
		delete(filterConditions, "summary_only")
	}

	// 可用模型列表（简洁结构）：查询必要字段（含归属信息），避免读取大文本/JSON字段
	compactOnly := false
	if raw, ok := filterConditions["compact_only"]; ok {
		if enabled, castOK := raw.(bool); castOK && enabled {
			compactOnly = true
		}
		delete(filterConditions, "compact_only")
	}

	// 要求至少存在一个 AVAILABLE revision（用于 count 与 list 保持一致）
	requireAvailableRevision := false
	if raw, ok := filterConditions["require_available_revision"]; ok {
		if enabled, castOK := raw.(bool); castOK && enabled {
			requireAvailableRevision = true
		}
		delete(filterConditions, "require_available_revision")
	}

	// 先应用scope conditions（权限范围条件）
	query = r.applyScopeConditions(ctx, query, scopeConditions)

	// 再应用filter conditions（业务过滤条件）
	query = r.applyQueryConditions(ctx, query, filterConditions)

	if requireAvailableRevision {
		// models 表别名由 gorm 生成，这里使用显式表名以避免歧义
		query = query.Where(
			"EXISTS (SELECT 1 FROM model_revisions mr WHERE mr.model_id = models.id AND mr.state = ? AND mr.deleted_at IS NULL)",
			string(types.RevisionStateAvailable),
		)
	}

	// 统计符合条件的记录总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count models: %w", err)
	}

	// 应用分页参数
	query = r.applyPagination(query, pageNo, pageSize)

	// 应用排序
	query = r.applySorting(query, sort, order)

	if summaryOnly {
		query = query.Select(
			"id",
			"name",
			"type",
			"usages",
			"language",
			"creator_id",
			"owner_type",
			"builtin",
			"recommend_score",
			"state",
			"created_at",
			"updated_at",
			"organization_id",
			"project_id",
			"owner_id",
		)
	}

	if compactOnly {
		query = query.Select(
			"id",
			"name",
			"category",
			"type",
			"usages",
			"owner_type",
			"organization_id",
			"project_id",
			"owner_id",
			"builtin",
			"state",
		)
	}

	// 执行数据查询
	var models []*domain.ModelEntity
	if err := query.Find(&models).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list models: %w", err)
	}

	return models, total, nil
}

// CountPrivateModelsInScope 统计指定可见范围内的私人模型数量（owner_id = userID）
func (r *modelRepoImpl) CountPrivateModelsInScope(
	ctx context.Context,
	tx *gorm.DB,
	scopeConditions interface{},
	userID int64,
) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	query := db.WithContext(ctx).Model(&domain.ModelEntity{})
	query = r.applyScopeConditions(ctx, query, scopeConditions)

	privateCase := "CASE WHEN owner_type = ? AND owner_id = ? THEN 1 ELSE 0 END"
	args := []interface{}{int32(types.OwnerTypeUser), userID}

	var count int64
	if err := query.Select("COALESCE(SUM("+privateCase+"), 0)", args...).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count private models: %w", err)
	}
	return count, nil
}

// CountSharedModelsInScope 统计指定可见范围内的共享模型数量（平台/组织/项目共享）
func (r *modelRepoImpl) CountSharedModelsInScope(
	ctx context.Context,
	tx *gorm.DB,
	scopeConditions interface{},
) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	query := db.WithContext(ctx).Model(&domain.ModelEntity{})
	query = r.applyScopeConditions(ctx, query, scopeConditions)

	sharedCase := "CASE WHEN owner_type IN (?, ?, ?) THEN 1 ELSE 0 END"
	args := []interface{}{
		int32(types.OwnerTypePlatform),
		int32(types.OwnerTypeOrganization),
		int32(types.OwnerTypeProject),
	}

	var count int64
	if err := query.Select("COALESCE(SUM("+sharedCase+"), 0)", args...).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count shared models: %w", err)
	}
	return count, nil
}

// applyScopeConditions 应用权限范围条件
// 专门处理统一的权限范围条件，包括IncludePlatform, VisibleOrgIDs, VisibleProjectIDs, OwnerID等
// 这些条件用于控制用户可见的数据范围
//

func (r *modelRepoImpl) applyScopeConditions(
	ctx context.Context,
	query *gorm.DB,
	scopeConditions interface{},
) *gorm.DB {
	if scopeConditions == nil {
		return query
	}

	// 使用类型断言获取ScopeConditions结构体
	scope, ok := scopeConditions.(*types.ScopeConditions)
	if !ok {
		trace.GetLogger(ctx).Warnw("Invalid scope conditions type", "type", fmt.Sprintf("%T", scopeConditions))
		return query
	}

	trace.GetLogger(ctx).Debugw("Applying scope conditions", "scope", scope)
	trace.GetLogger(ctx).
		Infof("Scope conditions details: IncludePlatform=%v, VisibleOrgIDs=%v, VisibleProjectIDs=%v, VisibleOrgIDsForShared=%v, VisibleProjectIDsForShared=%v, OwnerID=%v, InManagementMode=%v",
			scope.IncludePlatform, scope.VisibleOrgIDs, scope.VisibleProjectIDs, scope.VisibleOrgIDsForShared, scope.VisibleProjectIDsForShared, scope.OwnerID, scope.InManagementMode)

	// 根据是否为管理模式，调用不同的处理函数
	if scope.InManagementMode {
		return r.applyManagementModeScopeConditions(ctx, query, scope)
	}
	return r.applyNormalModeScopeConditions(ctx, query, scope)
}

// applyManagementModeScopeConditions 应用管理模式下的可见范围条件
// 管理模式特点：
// 1. 私人模型只显示在有管理权限的项目中（通过 VisibleProjectIDs 过滤）
// 2. 不使用 organization_id 来过滤私人模型，因为组织下可能有非可管理项目
func (r *modelRepoImpl) applyManagementModeScopeConditions(
	ctx context.Context,
	query *gorm.DB,
	scope *types.ScopeConditions,
) *gorm.DB {
	var conditions []string
	var args []interface{}

	// 1. 平台级共享模型查询条件
	if scope.IncludePlatform {
		conditions = append(conditions, "(owner_type = ? AND organization_id IS NULL AND project_id IS NULL)")
		args = append(args, int32(types.OwnerTypePlatform))
	}

	// 2. 组织级共享模型查询条件
	// 如果有VisibleOrgIDs，则添加org id符合条件的org level的共享模型
	if len(scope.VisibleOrgIDs) > 0 {
		conditions = append(conditions, "(owner_type = ? AND organization_id IN ?)")
		args = append(args, int32(types.OwnerTypeOrganization), scope.VisibleOrgIDs)
	}

	// 3. 项目级共享模型和私人模型查询条件
	// 如果有VisibleProjectIDs，则添加project id符合条件的project level和私人模型
	if len(scope.VisibleProjectIDs) > 0 {
		var projectConditions []string
		var projectArgs []interface{}

		// 3.1 项目级共享模型
		projectConditions = append(projectConditions, "(owner_type = ? AND project_id IN ?)")
		projectArgs = append(projectArgs, int32(types.OwnerTypeProject), scope.VisibleProjectIDs)

		// 3.2 私人模型：所有用户的私人模型都只显示在有管理权限的项目中
		projectConditions = append(projectConditions, "(owner_type = ? AND project_id IN ?)")
		projectArgs = append(projectArgs, int32(types.OwnerTypeUser), scope.VisibleProjectIDs)

		// 合并项目级条件（项目共享模型 OR 私人模型）
		projectCondition := "(" + strings.Join(projectConditions, " OR ") + ")"
		conditions = append(conditions, projectCondition)
		args = append(args, projectArgs...)
	}

	// 管理模式下若没有任何可见范围，必须返回空结果，避免退化为无 scope 限制查询。
	if len(conditions) == 0 {
		return query.Where("1 = 0")
	}

	// 应用查询条件
	return r.applyConditionsToQuery(ctx, query, conditions, args)
}

// appendNormalModeProjectSharedAndPersonalScope 拼接项目级共享与私人模型的 OR 条件及占位参数。
func appendNormalModeProjectSharedAndPersonalScope(
	conditions []string,
	args []interface{},
	scope *types.ScopeConditions,
) ([]string, []interface{}) {
	var parts []string
	var flat []interface{}
	if len(scope.VisibleProjectIDsForShared) > 0 {
		parts = append(parts, "(owner_type = ? AND project_id IN ?)")
		flat = append(flat, int32(types.OwnerTypeProject), scope.VisibleProjectIDsForShared)
	}
	if len(scope.VisibleProjectIDs) > 0 {
		personal := "(owner_type = ? AND project_id IN ?"
		personalArgs := []interface{}{int32(types.OwnerTypeUser), scope.VisibleProjectIDs}
		if scope.OwnerID != nil {
			personal += " AND owner_id = ?"
			personalArgs = append(personalArgs, *scope.OwnerID)
		}
		personal += ")"
		parts = append(parts, personal)
		flat = append(flat, personalArgs...)
	}
	if len(parts) == 0 {
		return conditions, args
	}
	joined := "(" + strings.Join(parts, " OR ") + ")"
	conditions = append(conditions, joined)
	args = append(args, flat...)
	return conditions, args
}

// applyNormalModeScopeConditions 应用非管理模式下的可见范围条件
// 非管理模式特点：
// 1. 私人模型可以通过 VisibleProjectIDs 或 VisibleOrgIDs 过滤
// 2. 可能有 OwnerID 限制（只显示当前用户的模型）
func (r *modelRepoImpl) applyNormalModeScopeConditions(
	ctx context.Context,
	query *gorm.DB,
	scope *types.ScopeConditions,
) *gorm.DB {
	var conditions []string
	var args []interface{}

	// 1. 平台级共享模型查询条件
	if scope.IncludePlatform {
		conditions = append(conditions, "(owner_type = ? AND organization_id IS NULL AND project_id IS NULL)")
		args = append(args, int32(types.OwnerTypePlatform))
	}

	// 2. 组织级共享模型（终版）：仅 VisibleOrgIDsForShared，即 *Meta 成员组织 ID 与 ViewSharedModel 的交集
	if len(scope.VisibleOrgIDsForShared) > 0 {
		conditions = append(conditions, "(owner_type = ? AND organization_id IN ?)")
		args = append(args, int32(types.OwnerTypeOrganization), scope.VisibleOrgIDsForShared)
	}

	// 3. 项目级共享（终版：*Meta∩ViewSharedModel）与私人模型（仅 *Meta）分立
	if len(scope.VisibleProjectIDsForShared) > 0 || len(scope.VisibleProjectIDs) > 0 {
		conditions, args = appendNormalModeProjectSharedAndPersonalScope(conditions, args, scope)
	} else if len(scope.VisibleOrgIDs) > 0 {
		// 如果没有VisibleProjectIDs但有VisibleOrgIDs，可以显示组织下的私人模型
		personalCondition := "(owner_type = ? AND organization_id IN ?"
		personalArgs := []interface{}{int32(types.OwnerTypeUser), scope.VisibleOrgIDs}

		// 如果有OwnerID限制，添加owner_id条件
		if scope.OwnerID != nil {
			personalCondition += " AND owner_id = ?"
			personalArgs = append(personalArgs, *scope.OwnerID)
		}

		personalCondition += ")"
		conditions = append(conditions, personalCondition)
		args = append(args, personalArgs...)
	}

	// 应用查询条件
	return r.applyConditionsToQuery(ctx, query, conditions, args)
}

// applyConditionsToQuery 将条件应用到查询中
func (r *modelRepoImpl) applyConditionsToQuery(
	ctx context.Context,
	query *gorm.DB,
	conditions []string,
	args []interface{},
) *gorm.DB {
	if len(conditions) > 0 {
		whereClause := "(" + strings.Join(conditions, " OR ") + ")"
		trace.GetLogger(ctx).Infof("Final scope conditions: %s, args: %v", whereClause, args)
		query = query.Where(whereClause, args...)
	} else {
		trace.GetLogger(ctx).Warnw("No scope conditions applied - this may cause issues")
		// 不要返回nil，而是返回原始query，让后续的filter conditions处理
	}
	return query
}

// GetModelByName 根据名称获取模型 - 数据库查询操作
// 通过模型名称从数据库中查询单个模型记录
//
// 业务逻辑:
// 1. 参数验证：检查模型名称是否为空
// 2. 事务处理：使用传入的事务或默认数据库连接
// 3. 数据查询：使用GORM的First方法按名称查询记录
// 4. 错误处理：区分记录不存在和其他数据库错误
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 可选的事务对象，为nil时使用默认数据库连接
//   - name: 要查询的模型名称
//
// 返回:
//   - *domain.ModelEntity: 查询到的模型实体，记录不存在时返回nil
//   - error: 查询失败时的错误信息，记录不存在时返回nil
//
// 注意事项:
// - 记录不存在时返回(nil, nil)，不视为错误
// - 支持在事务中调用，保证数据一致性
// - 模型名称应该是唯一的，查询结果应该只有一条记录
func (r *modelRepoImpl) GetModelByName(ctx context.Context, tx *gorm.DB, name string) (*domain.ModelEntity, error) {
	// 参数验证
	if name == "" {
		return nil, fmt.Errorf("%w: model name is empty", domain.ErrInvalidParameter)
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库查询操作
	var model domain.ModelEntity
	if err := db.WithContext(ctx).Where("name = ?", name).First(&model).Error; err != nil {
		// 区分记录不存在和其他数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound // 记录不存在，返回明确的错误类型
		}
		return nil, fmt.Errorf("failed to get model by name: %w", err)
	}

	return &model, nil
}

// GetModelByNameAndProject 根据名称和项目ID获取模型
// 通过模型名称和项目ID从数据库中查询单个模型记录
//
// 业务逻辑:
// 1. 参数验证：检查模型名称和项目ID是否为空
// 2. 事务处理：使用传入的事务或默认数据库连接
// 3. 数据查询：使用GORM的First方法按名称和项目ID查询记录
// 4. 错误处理：区分记录不存在和其他数据库错误
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 数据库连接或事务实例，支持事务中调用
//   - name: 要查询的模型名称
//   - projectID: 项目ID
//
// 返回:
//   - *domain.ModelEntity: 查询到的模型实体，记录不存在时返回nil
//   - error: 查询失败时的错误信息，记录不存在时返回nil
//
// 注意事项:
// - 记录不存在时返回(nil, nil)，不视为错误
// - 支持在事务中调用，保证数据一致性
// - 模型名称在项目内应该是唯一的，查询结果应该只有一条记录
func (r *modelRepoImpl) GetModelByNameAndProject(
	ctx context.Context,
	tx *gorm.DB,
	name string,
	projectID string,
) (*domain.ModelEntity, error) {
	// 参数验证
	if name == "" {
		return nil, fmt.Errorf("%w: model name is empty", domain.ErrInvalidParameter)
	}
	if projectID == "" {
		return nil, fmt.Errorf("%w: project ID is empty", domain.ErrInvalidParameter)
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库查询操作
	var model domain.ModelEntity
	if err := db.WithContext(ctx).Where("name = ? AND project_id = ?", name, projectID).First(&model).Error; err != nil {
		// 区分记录不存在和其他数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrEntityNotFound // 记录不存在，返回明确的错误类型
		}
		return nil, fmt.Errorf("failed to get model by name and project: %w", err)
	}

	return &model, nil
}

// BatchGetUserModelsInProjects 批量查询用户在指定项目中的所有模型
// 用于删除用户模型时的批量查询，获取所有需要删除的模型ID
func (r *modelRepoImpl) BatchGetUserModelsInProjects(
	ctx context.Context,
	tx *gorm.DB,
	userID int64,
	projectIDs []types.UUID,
) ([]string, error) {
	return r.batchGetModelsInProjects(ctx, tx, projectIDs, userID, true)
}

// BatchGetModelsInProjects 批量查询指定项目中的所有模型
// 用于删除项目所有模型时的批量查询，获取所有需要删除的模型ID
func (r *modelRepoImpl) BatchGetModelsInProjects(
	ctx context.Context,
	tx *gorm.DB,
	projectIDs []types.UUID,
) ([]string, error) {
	return r.batchGetModelsInProjects(ctx, tx, projectIDs, 0, false)
}

// batchGetModelsInProjects 批量查询项目中的模型（私有辅助方法）
// 统一的查询逻辑，支持按用户过滤或查询所有模型
func (r *modelRepoImpl) batchGetModelsInProjects(
	ctx context.Context,
	tx *gorm.DB,
	projectIDs []types.UUID,
	userID int64,
	isUserMember bool,
) ([]string, error) {
	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	if len(projectIDs) == 0 {
		return []string{}, nil
	}

	// 构建查询条件
	query := db.WithContext(ctx).Table("models").Select("id")

	if isUserMember {
		// 查询特定用户的模型
		query = query.Where("owner_id = ? AND project_id IN ?", userID, projectIDs)
	} else {
		// 查询所有模型
		query = query.Where("project_id IN ?", projectIDs)
	}

	// 执行查询
	var modelIDs []string
	if err := query.Pluck("id", &modelIDs).Error; err != nil {
		return nil, fmt.Errorf("failed to get model IDs: %w", err)
	}

	return modelIDs, nil
}

// BatchGetUserModelsInOrgs 批量查询用户在指定组织中的所有模型
// 用于删除用户模型时的批量查询，获取所有需要删除的模型ID
func (r *modelRepoImpl) BatchGetUserModelsInOrgs(
	ctx context.Context,
	tx *gorm.DB,
	userID int64,
	orgIDs []types.UUID,
) ([]string, error) {
	return r.batchGetModelsInOrgs(ctx, tx, orgIDs, userID, true)
}

// BatchGetModelsInOrgs 批量查询指定组织中的所有模型
// 用于删除组织所有模型时的批量查询，获取所有需要删除的模型ID
func (r *modelRepoImpl) BatchGetModelsInOrgs(
	ctx context.Context,
	tx *gorm.DB,
	orgIDs []types.UUID,
) ([]string, error) {
	return r.batchGetModelsInOrgs(ctx, tx, orgIDs, 0, false)
}

// BatchGetUserAllModels 批量查询用户的所有模型
// 用于删除用户所有模型时的批量查询，获取所有需要删除的模型ID
func (r *modelRepoImpl) BatchGetUserAllModels(
	ctx context.Context,
	tx *gorm.DB,
	userID int64,
) ([]string, error) {
	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 构建查询条件
	query := db.WithContext(ctx).Table("models").Select("id")

	// 查询特定用户的所有模型
	query = query.Where("owner_id = ?", userID)

	// 执行查询
	var modelIDs []string
	if err := query.Pluck("id", &modelIDs).Error; err != nil {
		return nil, fmt.Errorf("failed to get user all model IDs: %w", err)
	}

	return modelIDs, nil
}

// batchGetModelsInOrgs 批量查询组织中的模型（私有辅助方法）
// 统一的查询逻辑，支持按用户过滤或查询所有模型
func (r *modelRepoImpl) batchGetModelsInOrgs(
	ctx context.Context,
	tx *gorm.DB,
	orgIDs []types.UUID,
	userID int64,
	isUserMember bool,
) ([]string, error) {
	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	if len(orgIDs) == 0 {
		return []string{}, nil
	}

	// 构建查询条件
	query := db.WithContext(ctx).Table("models").Select("id")

	if isUserMember {
		// 查询特定用户的模型
		query = query.Where("owner_id = ? AND organization_id IN ?", userID, orgIDs)
	} else {
		// 查询所有模型
		query = query.Where("organization_id IN ?", orgIDs)
	}

	// 执行查询
	var modelIDs []string
	if err := query.Pluck("id", &modelIDs).Error; err != nil {
		return nil, fmt.Errorf("failed to get model IDs in organizations: %w", err)
	}

	return modelIDs, nil
}

// BatchDeleteModels 批量删除模型
func (r *modelRepoImpl) BatchDeleteModels(
	ctx context.Context,
	tx *gorm.DB,
	modelIDs []string,
) ([]*domain.DeleteFailureItem, error) {
	if len(modelIDs) == 0 {
		return []*domain.DeleteFailureItem{}, nil
	}

	var failures []*domain.DeleteFailureItem
	db := tx
	if db == nil {
		db = r.db
	}

	// 在给定事务中批量删除模型（不创建新事务）
	for _, modelID := range modelIDs {
		// 解析模型ID
		modelUUID, parseErr := types.ParseUUID(modelID)
		if parseErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           modelID,
				ErrorMessage: fmt.Sprintf("invalid model ID: %v", parseErr),
			})
			continue
		}

		// 直接调用 modelRepo 删除模型
		if deleteErr := r.DeleteModel(ctx, db, &modelUUID); deleteErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           modelID,
				ErrorMessage: deleteErr.Error(),
			})
		}
	}

	return failures, nil
}

// BatchMarkModelsAsState 批量标记模型状态
func (r *modelRepoImpl) BatchMarkModelsAsState(
	ctx context.Context,
	tx *gorm.DB,
	modelIDs []string,
	state types.ModelState,
) ([]*domain.DeleteFailureItem, error) {
	if len(modelIDs) == 0 {
		return []*domain.DeleteFailureItem{}, nil
	}

	var failures []*domain.DeleteFailureItem
	db := tx
	if db == nil {
		db = r.db
	}

	// 在给定事务中批量更新模型状态（不创建新事务）
	for _, modelID := range modelIDs {
		// 解析模型ID
		modelUUID, parseErr := types.ParseUUID(modelID)
		if parseErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           modelID,
				ErrorMessage: fmt.Sprintf("invalid model ID: %v", parseErr),
			})
			continue
		}

		// 更新模型状态
		if updateErr := db.WithContext(ctx).Model(&domain.ModelEntity{}).
			Where("id = ?", modelUUID).
			Updates(map[string]interface{}{
				"state":      string(state),
				"updated_at": time.Now(),
			}).Error; updateErr != nil {
			failures = append(failures, &domain.DeleteFailureItem{
				ID:           modelID,
				ErrorMessage: fmt.Sprintf("failed to mark model as %s: %v", state, updateErr),
			})
		}
	}

	return failures, nil
}

// UpdateModelState 更新单个模型状态
func (r *modelRepoImpl) UpdateModelState(
	ctx context.Context,
	tx *gorm.DB,
	modelID types.UUID,
	state types.ModelState,
) error {
	db := tx
	if db == nil {
		db = r.db
	}

	result := db.WithContext(ctx).
		Model(&domain.ModelEntity{}).
		Where("id = ?", modelID).
		Updates(map[string]interface{}{
			"state":      string(state),
			"updated_at": time.Now(),
		})

	if result.Error != nil {
		return fmt.Errorf("failed to update model state to %s: %w", state, result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("no model found for model_id: %s", modelID)
	}

	return nil
}

// ListModelsWithoutRevisions 查询没有 revision 的 model
func (r *modelRepoImpl) ListModelsWithoutRevisions(
	ctx context.Context,
	db *gorm.DB,
) ([]*domain.ModelEntity, error) {
	if db == nil {
		db = r.db
	}

	var models []*domain.ModelEntity
	// 使用 LEFT JOIN 查询没有 revision 的非内置 model
	// 注意：
	// - builtin=true 的模型通常作为平台内置资源存在，不应该因为暂时没有 revision 而被 failover 清理
	// - 因此在数据库查询阶段就过滤掉 builtin 模型，避免后续业务层再做二次判断
	// - 按照锁顺序，这里不需要加锁，因为只是查询
	err := db.WithContext(ctx).
		Table("models m").
		Select("m.*").
		Joins("LEFT JOIN model_revisions mr ON m.id = mr.model_id AND mr.deleted_at IS NULL").
		Where("mr.id IS NULL AND m.deleted_at IS NULL AND m.builtin = FALSE").
		Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list models without revisions: %w", err)
	}

	return models, nil
}
