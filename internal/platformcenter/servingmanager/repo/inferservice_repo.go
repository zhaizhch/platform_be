package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
	"gorm.io/gorm"
)

// InferServiceRepo 默认实现，方法仅返回零值或nil。
// 注意：该实现仅用于占位或测试，不包含任何实际数据库操作。
type InferServiceRepo struct{}

// NewInferServiceRepo 创建默认的发布服务仓库实现。
func NewInferServiceRepo() *InferServiceRepo { return &InferServiceRepo{} }

// Add 新增一条已发布推理服务记录（默认实现：返回nil）。
func (r *InferServiceRepo) Add(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	return nil
}

// Delete 删除一条已发布推理服务记录。
func (r *InferServiceRepo) Delete(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	return nil
}

// Update 更新一条已发布推理服务记录。
func (r *InferServiceRepo) Update(ctx context.Context, tx *gorm.DB, service *api.InferServicePO) error {
	return nil
}

// Get 根据主键ID查询已发布推理服务。
func (r *InferServiceRepo) Get(ctx context.Context, tx *gorm.DB, id string) (*api.InferServicePO, error) {
	return nil, nil
}

// List 查询发布服务列表。
func (r *InferServiceRepo) List(ctx context.Context, tx *gorm.DB, param api.InferServiceQueryParams) ([]*api.InferServicePO, error) {
	return []*api.InferServicePO{}, nil
}

// Count 按过滤条件查询发布服务的数量
func (r *InferServiceRepo) Count(ctx context.Context, tx *gorm.DB, param api.InferServiceQueryParams) (int, error) {
	return 0, nil
}
