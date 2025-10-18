package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// CreateQuota defines a method to create a new quota in the database
func (q *quotaAccessor) CreateQuota(db *gorm.DB, quota *api.Quota) error {
	return db.Create(quota).Error
}

// DeleteQuota defines a method to delete an existing quota from the database
func (q *quotaAccessor) DeleteQuota(db *gorm.DB, quota *api.Quota) error {
	return db.Delete(quota).Error
}
