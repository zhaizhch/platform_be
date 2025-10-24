package repo

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ServingInstanceRepo 推理服务实例仓库实现
type ServingInstanceRepo struct{}

// NewServingInstanceRepo 创建推理服务实例仓库
func NewServingInstanceRepo() ServingInstanceRepoInterface {
	return &ServingInstanceRepo{}
}

// Add 新增一条推理服务实例记录
func (r *ServingInstanceRepo) Add(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error {
	err := tx.WithContext(ctx).Create(instance).Error
	if err != nil {
		// 使用通用函数检测约束冲突错误
		if IsConstraintViolation(err) {
			return ErrConstraintViolation
		}

		return err
	}

	return nil
}

// Delete 删除一条推理服务实例记录（软删除）
func (r *ServingInstanceRepo) Delete(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error {
	return tx.WithContext(ctx).Delete(instance).Error
}

// DeleteByServingID 根据推理任务ID删除对应的实例记录
func (r *ServingInstanceRepo) DeleteByServingID(ctx context.Context, tx *gorm.DB, servingID types.UUID) error {
	return tx.WithContext(ctx).Where("infer_serving_id = ?", servingID).Delete(&api.ServingInstancePO{}).Error
}

// Update 更新一条推理服务实例记录
func (r *ServingInstanceRepo) Update(ctx context.Context, tx *gorm.DB, instance *api.ServingInstancePO) error {
	return tx.WithContext(ctx).Save(instance).Error
}

// get 内部方法，支持可选的查询子句（如锁定）
func (r *ServingInstanceRepo) get(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
	clauses ...clause.Expression,
) (*api.ServingInstancePO, error) {
	var instance api.ServingInstancePO

	// 构建查询并应用传入的子句（如锁定）
	db := tx.WithContext(ctx).Clauses(clauses...).Where("id = ?", id)

	// 使用 Take 来获取一条记录。Take 会在找不到记录时返回 gorm.ErrRecordNotFound。
	err := db.Take(&instance).Error
	if err != nil {
		return nil, err
	}

	return &instance, nil
}

// Get 根据主键ID查询实例
func (r *ServingInstanceRepo) Get(ctx context.Context, tx *gorm.DB, id types.UUID) (*api.ServingInstancePO, error) {
	return r.get(ctx, tx, id)
}

// GetByServingID 根据推理任务ID查询实例
func (r *ServingInstanceRepo) GetByServingID(
	ctx context.Context,
	tx *gorm.DB,
	servingID types.UUID,
) (*api.ServingInstancePO, error) {
	var instance api.ServingInstancePO

	err := tx.WithContext(ctx).Where("infer_serving_id = ?", servingID).Take(&instance).Error
	if err != nil {
		return nil, err
	}

	return &instance, nil
}

// GetForUpdate 根据主键ID查询实例并加行级锁
func (r *ServingInstanceRepo) GetForUpdate(
	ctx context.Context,
	tx *gorm.DB,
	id types.UUID,
) (*api.ServingInstancePO, error) {
	return r.get(ctx, tx, id, clause.Locking{Strength: "UPDATE"}) // 传入locking clause
}

// UpdateStatus 更新实例的状态相关字段
// 这个方法专门用于状态变更，只更新指定的字段，不影响其他字段
func (r *ServingInstanceRepo) UpdateStatus(
	ctx context.Context,
	tx *gorm.DB,
	servingID types.UUID,
	updates map[string]interface{},
) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}

	if servingID.IsEmpty() {
		return ErrInvalidTask
	}

	if len(updates) == 0 {
		return nil // 没有更新内容，直接返回
	}

	// 确保更新时间戳
	updates["updated_at"] = time.Now()

	// 执行更新操作，只更新指定的字段
	err := tx.WithContext(ctx).
		Model(&api.ServingInstancePO{}).
		Where("infer_serving_id = ?", servingID).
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
