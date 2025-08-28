package repo

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"gorm.io/gorm"
)

// ModelRevisionRepo 模型版本数据访问接口
type ModelRevisionRepo interface {
	// CreateModelRevision 创建模型版本
	CreateModelRevision(ctx context.Context, tx *gorm.DB, revision *domain.ModelRevisionEntity) (*domain.ModelRevisionEntity, error)

	// GetModelRevisionByID 根据ID获取模型版本
	GetModelRevisionByID(ctx context.Context, tx *gorm.DB, id *types.UUID) (*domain.ModelRevisionEntity, error)

	// UpdateModelRevision 更新模型版本
	UpdateModelRevision(ctx context.Context, tx *gorm.DB, revision *domain.ModelRevisionEntity) (*domain.ModelRevisionEntity, error)

	// DeleteModelRevision 删除模型版本
	DeleteModelRevision(ctx context.Context, tx *gorm.DB, id *types.UUID) error

	// ListModelRevisions 列出模型版本
	ListModelRevisions(ctx context.Context, tx *gorm.DB, req *api.ListModelRevisionsRequest) ([]*domain.ModelRevisionEntity, int64, error)

	// GetModelRevisionsByModelID 根据模型ID获取版本列表
	GetModelRevisionsByModelID(ctx context.Context, tx *gorm.DB, modelID *types.UUID) ([]*domain.ModelRevisionEntity, error)

	// GetLatestModelRevision 获取模型的最新版本
	GetLatestModelRevision(ctx context.Context, tx *gorm.DB, modelID *types.UUID) (*domain.ModelRevisionEntity, error)

	// GetModelRevisionByVersion 根据模型ID和版本号获取版本
	GetModelRevisionByVersion(ctx context.Context, tx *gorm.DB, modelID *types.UUID, version string) (*domain.ModelRevisionEntity, error)
}
