package repo

import (
	"context"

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
		// 使用通用函数检测约束冲突错误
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
	// 此函数需要业务层起事务，先select for update再更新
	return tx.WithContext(ctx).
		Model(&api.ServingTaskPO{}).
		Where("id = ?", service.ID).
		Select("*").
		Updates(service).Error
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
	param *api.InferServiceQueryParams,
) ([]*api.InferServicePO, error) {
	_, _, _ = ctx, tx, param // 等待实际实现
	return []*api.InferServicePO{}, nil
}

// Count 按过滤条件查询发布服务的数量
func (r *InferServiceRepo) Count(ctx context.Context, tx *gorm.DB, param *api.InferServiceQueryParams) (int64, error) {
	_, _, _ = ctx, tx, param // 等待实际实现
	return 0, nil
}
