package domain

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// RecommendTypeModel 本期仅支持模型推荐。
const RecommendTypeModel = "model"

// RecommendationEntity 映射表 recommendations（不含 recommend_score）。
type RecommendationEntity struct {
	ID            types.UUID  `json:"id"             gorm:"type:uuid;primaryKey"`
	RecommendType string      `json:"recommend_type" gorm:"size:32;not null;uniqueIndex:idx_rec_type_entity,priority:1"`
	EntityID      types.UUID  `json:"entity_id"      gorm:"type:uuid;not null;uniqueIndex:idx_rec_type_entity,priority:2"`
	Slogan        *string     `json:"slogan"         gorm:"size:60"`
	ImageID       *types.UUID `json:"image_id"       gorm:"type:uuid"`
	Operator      int64       `json:"operator"       gorm:"not null"`
	RecommendedAt time.Time   `json:"recommended_at" gorm:"not null"`
}

// TableName 返回 GORM 映射的表名。
func (RecommendationEntity) TableName() string {
	return "recommendations"
}

// RecommendedModelRow ListRecommendedModels 查询结果（模型 + 可选运营字段）。
type RecommendedModelRow struct {
	Model         *ModelEntity
	Slogan        *string
	ImageID       *types.UUID
	RecommendedAt *time.Time
	Operator      *int64
}
