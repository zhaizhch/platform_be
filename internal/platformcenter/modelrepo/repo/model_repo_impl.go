package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"go.uber.org/zap"
	"gorm.io/gorm"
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
		return nil, fmt.Errorf("%w: model entity is nil", api.ErrInternal)
	}

	// 调试日志：记录创建请求的详细信息
	zap.S().Debugf("CreateModel called with entity: %+v", model)
	zap.S().Debugf("Frameworks JSON: %s", string(model.Frameworks))
	zap.S().Debugf("Specs JSON: %s", string(model.Specs))
	zap.S().Debugf("ExtraInfo JSON: %s", string(model.ExtraInfo))
	zap.S().Debugf("Entity ID: %s", model.ID.String())
	zap.S().Debugf("ClusterID: %v", model.ClusterID)
	zap.S().Debugf("OrganizationID: %v", model.OrganizationID)
	zap.S().Debugf("ProjectID: %v", model.ProjectID)

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库插入操作
	zap.S().Debug("About to call GORM Create...")
	if err := db.WithContext(ctx).Create(model).Error; err != nil {
		zap.S().Debugf("GORM Create failed: %v", err)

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
		return nil, fmt.Errorf("%w: model id is nil", api.ErrInternal)
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库查询操作
	var model domain.ModelEntity
	if err := db.WithContext(ctx).Where("id = ?", id).First(&model).Error; err != nil {
		// 区分记录不存在和其他数据库错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, api.ErrNotFound // 记录不存在，返回明确的错误类型
		}
		return nil, fmt.Errorf("failed to get model by id: %w", err)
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
		return nil, fmt.Errorf("%w: model entity is nil", api.ErrInternal)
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
		return fmt.Errorf("%w: model id is nil", api.ErrValidation)
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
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
func (r *modelRepoImpl) applyQueryConditions(query *gorm.DB, conditions map[string]interface{}) *gorm.DB {
	for key, value := range conditions {
		query = r.applySingleCondition(query, key, value)
	}
	return query
}

// applySingleCondition 应用单个查询条件
func (r *modelRepoImpl) applySingleCondition(query *gorm.DB, key string, value interface{}) *gorm.DB {
	if value == nil {
		return query
	}

	switch key {
	case "organization_id":
		return query.Where("organization_id = ?", value)
	case "project_id":
		return query.Where("project_id = ?", value)
	case "builtin":
		return query.Where("builtin = ?", value)
	case "recommended":
		return query.Where("recommended = ?", value)
	case "available":
		return r.applyAvailableCondition(query, value)
	case "cluster_id":
		return query.Where("cluster_id = ?", value)
	default:
		return r.applyMultiValueCondition(query, key, value)
	}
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
func (r *modelRepoImpl) applyMultiValueCondition(query *gorm.DB, key string, value interface{}) *gorm.DB {
	values, ok := value.([]string)
	if !ok || len(values) == 0 {
		return query
	}

	return r.applyStringArrayCondition(query, key, values)
}

// applyStringArrayCondition 应用字符串数组条件
func (r *modelRepoImpl) applyStringArrayCondition(query *gorm.DB, key string, values []string) *gorm.DB {
	switch key {
	case "types":
		zap.S().Debugw("ListModels: processing types condition", "types", values)
		return query.Where("type IN ?", values)
	case "names":
		zap.S().Debugw("ListModels: processing names condition", "names", values)
		return query.Where(buildNameLikeCondition(values))
	case "languages":
		zap.S().Debugw("ListModels: processing languages condition", "languages", values)
		return query.Where("language IN ?", values)
	case "states":
		zap.S().Debugw("ListModels: processing states condition", "states", values)
		return query.Where("state IN ?", values)
	case "usages":
		zap.S().Debugw("ListModels: adding usage filter", "usages", values)
		return query.Where("usage IN ?", values)
	case "visible_org_ids":
		zap.S().Debugw("ListModels: processing visible org IDs condition", "visible_org_ids", values)
		return query.Where("organization_id IN ?", values)
	case "visible_project_ids":
		zap.S().Debugw("ListModels: processing visible project IDs condition", "visible_project_ids", values)
		return query.Where("project_id IN ?", values)
	default:
		return query
	}
}

// applyPagination 应用分页参数
func (r *modelRepoImpl) applyPagination(query *gorm.DB, pageNo, pageSize int32) *gorm.DB {
	if pageSize <= 0 {
		return query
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
		validSorts := map[string]string{
			"CREATED_AT": types.DefaultSortField,
			"UPDATED_AT": types.UpdatedAt,
			"fork_count": "fork_count", // TODO 需要参考JM接口
		}
		if dbField, ok := validSorts[sort]; ok {
			orderDirection := types.SortOrderDesc
			if order == types.SortOrderAsc {
				orderDirection = types.SortOrderAsc
			}
			orderClause = dbField + " " + orderDirection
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
	conditions map[string]interface{},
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

	// 应用查询条件
	query = r.applyQueryConditions(query, conditions)

	// 统计符合条件的记录总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count models: %w", err)
	}

	// 应用分页参数
	query = r.applyPagination(query, pageNo, pageSize)

	// 应用排序
	query = r.applySorting(query, sort, order)

	// 执行数据查询
	var models []*domain.ModelEntity
	if err := query.Find(&models).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list models: %w", err)
	}

	return models, total, nil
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
		return nil, fmt.Errorf("%w: model name is empty", api.ErrValidation)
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
			return nil, api.ErrNotFound // 记录不存在，返回明确的错误类型
		}
		return nil, fmt.Errorf("failed to get model by name: %w", err)
	}

	return &model, nil
}
