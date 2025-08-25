package usecase

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"

	"gorm.io/gorm"
)

// inferServiceMgr 服务服务
type inferServiceMgr struct {
	db *gorm.DB //需要保留数据库对象，用于开启复杂事务
}

// NewInferServiceMgr 创建服务发布对象管理器
func NewInferServiceMgr(db *gorm.DB) *inferServiceMgr {
	return &inferServiceMgr{db: db}
}

// CreateInferService 新发布推理服务
func (s *inferServiceMgr) ListInferService(ctx context.Context, params *api.InferServiceQueryParams) ([]*api.InferService, int32, error) {
	return []*api.InferService{}, 0, nil
}

// GetInferService 获取指定ID的推理服务发布详情
func (s *inferServiceMgr) GetInferService(ctx context.Context, id types.UUID) (*api.InferService, error) {
	return nil, nil
}

// UpdateInferService 更新指定ID的推理服务发布属性
func (s *inferServiceMgr) UpdateInferService(ctx context.Context, id types.UUID, update *api.InferService) error {
	return nil
}

// DeleteInferService 删除指定ID的推理服务发布
func (s *inferServiceMgr) DeleteInferService(ctx context.Context, id types.UUID) error {
	return nil
}

// DeleteScopedInferService 批量删除指定范围(scopeType, scopeID)内的推理服务发布
func (s *inferServiceMgr) DeleteScopedInferService(ctx context.Context, scopeType int32, scopeID string) error {
	return nil
}

// ReportScopedInferServices 统计指定范围(scopeType, scopeID)内的推理服务发布数量
func (s *inferServiceMgr) ReportScopedInferServices(ctx context.Context, scopeType int32, scopeID string) (map[string]int32, error) {
	return nil, nil
}
