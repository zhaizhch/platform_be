package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gorm.io/gorm"
)

// ServingTaskRepo 默认实现，方法仅返回零值或nil。
// 注意：该实现仅用于占位或测试，不包含任何实际数据库操作。
type ServingTaskRepo struct{}

// NewServingTaskRepo 创建默认的在线推理任务仓库实现。
func NewServingTaskRepo() *ServingTaskRepo { return &ServingTaskRepo{} }

// Add 新增一条在线推理任务记录。
func (r *ServingTaskRepo) Add(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	return nil
}

// Delete 删除一条在线推理任务记录。
func (r *ServingTaskRepo) Delete(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	return nil
}

// Update 更新一条在线推理任务记录。
func (r *ServingTaskRepo) Update(ctx context.Context, tx *gorm.DB, task *api.ServingTaskPO) error {
	return nil
}

// Get 根据主键ID查询任务。
func (r *ServingTaskRepo) Get(ctx context.Context, tx *gorm.DB, id string) (*api.ServingTaskPO, error) {
	return nil, nil
}

// GetForUpdate 根据主键ID查询任务并加行级锁。
func (r *ServingTaskRepo) GetForUpdate(ctx context.Context, tx *gorm.DB, id string) (*api.ServingTaskPO, error) {
	return nil, nil
}

// List 按过滤条件、分页与排序查询任务列表。
func (r *ServingTaskRepo) List(ctx context.Context, tx *gorm.DB, param api.ServingTaskQueryParams) ([]*api.ServingTaskPO, int64, error) {
	return []*api.ServingTaskPO{}, 0, nil
}

// Count 按过滤条件查询推理任务的数量。
func (r *ServingTaskRepo) Count(ctx context.Context, tx *gorm.DB, param api.ServingTaskQueryParams) (int, error) {
	return 0, nil
}
