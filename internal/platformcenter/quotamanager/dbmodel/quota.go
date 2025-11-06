package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// CreateQuota defines a method to create a new quota in the database
func (q *quotaAccessor) CreateQuota(db *gorm.DB, quota *api.Quota) error {
	return db.Create(quota).Error
}

// DeleteQuota defines a method to delete an existing quota from the database
func (q *quotaAccessor) DeleteQuota(db *gorm.DB, ids []types.UUID) error {
	if len(ids) == 0 {
		return nil // No IDs provided
	}
	query := db.Model(&api.Quota{})
	query = query.Where("id IN ?", ids)
	query = query.Delete(&api.Quota{})
	return query.Error
}
