package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ServingTaskRepo 在线推理任务的数据仓库
type ServingTaskRepo struct{}

// NewServingTaskRepo 创建默认的在线推理任务仓库实现。
func NewServingTaskRepo() *ServingTaskRepo { return &ServingTaskRepo{} }

// Add 新增一条在线推理任务记录。
func (r *ServingTaskRepo) Add(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	//gorm 创建时会自动处理 task == nil 的情况，返回ErrInvalidValue
	return tx.WithContext(ctx).Create(task).Error
}

// Delete 删除一条在线推理任务记录（软删除）。
func (r *ServingTaskRepo) Delete(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	if tx == nil {
		return gorm.ErrInvalidDB
	}
	if task == nil || task.ID.IsEmpty() {
		//需要处理入参，防止panic
		return ErrInvalidTask
	}
	return tx.WithContext(ctx).Where("id = ?", task.ID).Delete(&api.ServingTaskPO{}).Error
}

// Update 更新一条在线推理任务记录。
func (r *ServingTaskRepo) Update(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	return nil
}

// get private function for querying tasks by ID, supporting custom query options.
func (r *ServingTaskRepo) get(ctx context.Context, tx *gorm.DB, id types.UUID, clauses ...clause.Expression) (*api.ServingTaskPO, error) {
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

// List 按过滤条件、分页与排序查询任务列表。
func (r *ServingTaskRepo) List(ctx context.Context, tx *gorm.DB, param api.ServingTaskQueryParams) ([]*api.ServingTaskPO, int64, error) {
	return []*api.ServingTaskPO{}, 0, nil
}

// Count 按过滤条件查询推理任务的数量。
func (r *ServingTaskRepo) Count(ctx context.Context, tx *gorm.DB, param api.ServingTaskQueryParams) (int64, error) {
	return 0, nil
}
