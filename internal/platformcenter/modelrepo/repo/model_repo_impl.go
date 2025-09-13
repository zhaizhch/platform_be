package repo

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	pkgerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "model entity is nil")
	}

	// 调试日志：记录创建请求的详细信息
	zap.S().Debugf("CreateModel called with entity: %+v", model)
	zap.S().Debugf("Frameworks JSON: %s", string(model.Frameworks))

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库插入操作
	zap.S().Debug("About to call GORM Create...")
	if err := db.WithContext(ctx).Create(model).Error; err != nil {
		zap.S().Debugf("GORM Create failed: %v", err)
		return nil, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to create model: %v", err)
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "model id is nil")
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
			return nil, nil // 记录不存在，返回nil而不是错误
		}
		return nil, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model by id: %v", err)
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "model entity is nil")
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库更新操作
	if err := db.WithContext(ctx).Save(model).Error; err != nil {
		return nil, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to update model: %v", err)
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
		return pkgerrors.NewRPCErrorf(codes.InvalidArguments, "model id is nil")
	}

	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 执行数据库删除操作
	if err := db.WithContext(ctx).Where("id = ?", id).Delete(&domain.ModelEntity{}).Error; err != nil {
		return pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to delete model: %v", err)
	}

	return nil
}

// ListModels 列出模型 - 数据库分页查询操作
// 从数据库中查询模型列表，支持分页和过滤条件
//
// 业务逻辑:
// 1. 事务处理：使用传入的事务或默认数据库连接
// 2. 查询构建：创建基础查询对象
// 3. 条件过滤：根据请求参数添加过滤条件（待实现）
// 4. 总数统计：先统计符合条件的记录总数
// 5. 分页处理：根据分页参数应用OFFSET和LIMIT
// 6. 数据查询：执行查询获取实际数据
//
// 参数:
//   - ctx: 上下文对象，用于超时控制和取消操作
//   - tx: 可选的事务对象，为nil时使用默认数据库连接
//   - req: 列表查询请求，包含分页和过滤参数
//
// 返回:
//   - []*domain.ModelEntity: 查询到的模型实体列表
//   - int64: 符合条件的记录总数（用于分页计算）
//   - error: 查询失败时的错误信息
//
// 注意事项:
// - 先统计总数再查询数据，确保分页信息准确
// - 支持在事务中调用，保证数据一致性
// - 过滤逻辑待根据实际需求实现
func (r *modelRepoImpl) ListModels(
	ctx context.Context,
	tx *gorm.DB,
	req *api.ListModelsRequest,
) ([]*domain.ModelEntity, int64, error) {
	// 事务处理：使用传入的事务或默认数据库连接
	db := tx
	if db == nil {
		db = r.db
	}

	// 构建基础查询对象
	query := db.WithContext(ctx).Model(&domain.ModelEntity{})

	// TODO: 根据实际需求添加过滤逻辑
	// 例如：按所有者、标签、状态等条件过滤

	// 统计符合条件的记录总数
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to count models: %v", err)
	}

	// 应用分页参数
	if req != nil && req.Paging != nil && req.Paging.PageSize > 0 {
		// 计算偏移量
		offset := 0
		if req.Paging.Page > 1 {
			offset = int(req.Paging.PageSize * (req.Paging.Page - 1))
		}
		// 应用分页限制
		query = query.Offset(offset).Limit(int(req.Paging.PageSize))
	}

	// 执行数据查询
	var models []*domain.ModelEntity
	if err := query.Find(&models).Error; err != nil {
		return nil, 0, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to list models: %v", err)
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
		return nil, pkgerrors.NewRPCErrorf(codes.InvalidArguments, "model name is empty")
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
			return nil, nil // 记录不存在，返回nil而不是错误
		}
		return nil, pkgerrors.NewRPCErrorf(codes.ModelRepoFailOnDBOperations, "failed to get model by name: %v", err)
	}

	return &model, nil
}
