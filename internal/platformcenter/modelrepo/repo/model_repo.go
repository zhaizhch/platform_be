package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
)

// ModelRepo 模型数据访问接口
type ModelRepo interface {
	// CreateModel 创建模型
	CreateModel(ctx context.Context, tx *gorm.DB, model *domain.ModelEntity) (*domain.ModelEntity, error)

	// GetModelByID 根据ID获取模型
	GetModelByID(ctx context.Context, tx *gorm.DB, id *types.UUID) (*domain.ModelEntity, error)

	// UpdateModel 更新模型
	UpdateModel(ctx context.Context, tx *gorm.DB, model *domain.ModelEntity) (*domain.ModelEntity, error)

	// DeleteModel 删除模型
	DeleteModel(ctx context.Context, tx *gorm.DB, id *types.UUID) error

	// ListModels 列出模型
	ListModels(ctx context.Context, tx *gorm.DB, req *api.ListModelsRequest) ([]*domain.ModelEntity, int64, error)

	// GetModelByName 根据名称获取模型
	GetModelByName(ctx context.Context, tx *gorm.DB, name string) (*domain.ModelEntity, error)

	// GetModelsByOwner 根据所有者获取模型列表
	GetModelsByOwner(ctx context.Context, tx *gorm.DB, owner string) ([]*domain.ModelEntity, error)
}
