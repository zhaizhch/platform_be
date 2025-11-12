package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	api2 "gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// StorageQuotaQueryParam defines the parameters for querying storage quotas
type StorageQuotaQueryParam struct {
	BaseQueryParams
	UserID           int64
	StorageQuotaType api.StorageQuotaType
}

// SaveStorageQuotas defines a method to save storage quotas in the database,
// If value doesn't contain a matching primary key, value is inserted.
func (q *quotaAccessor) SaveStorageQuotas(db *gorm.DB, storageQuotas []*api.QuotaStorageItem) error {
	if len(storageQuotas) == 0 {
		return nil
	}
	return db.Save(storageQuotas).Error
}

// DeleteStorageQuotas defines a method to delete storage quotas based on various parameters
func (q *quotaAccessor) DeleteStorageQuotas(db *gorm.DB, param *StorageQuotaQueryParam) error {
	query := db.Model(api.QuotaStorageItem{})
	if !param.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", param.OrganizationID)
	}
	if !param.ProjectID.IsEmpty() {
		query = query.Where("project_id = ?", param.ProjectID)
	}
	if param.EntityType != "" {
		query = query.Where("owner_type = ?", param.EntityType)
	}
	if !param.EntityID.IsEmpty() {
		query = query.Where("owner_id = ?", param.EntityID.String())
	}
	if param.EntityIDStr != "" {
		query = query.Where("owner_id = ?", param.EntityIDStr)
	}
	// Development Asset Share
	if param.StorageQuotaType != "" {
		query = query.Where("storage_quota_type = ?", param.StorageQuotaType)
	}
	if param.UserID != 0 {
		query = query.Where("user_id = ?", param.UserID)
	}
	return query.Delete(&api.QuotaStorageItem{}).Error
}

// ListStorageQuotas defines a method to list storage quotas based on various parameters
func (q *quotaAccessor) ListStorageQuotas(db *gorm.DB, param *StorageQuotaQueryParam) ([]*api.QuotaStorageItem, error) {
	var items []*api.QuotaStorageItem
	if param.EntityType == api2.QueueLevel {
		return nil, errors.NewRPCError(codes.InvalidArguments, "EntityType cannot be Queue for QuotaStorageItem query")
	}
	query := db.Model(api.QuotaStorageItem{})
	if !param.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", param.OrganizationID)
	}
	if !param.ProjectID.IsEmpty() {
		query = query.Where("project_id = ?", param.ProjectID)
	}
	if !param.EntityID.IsEmpty() {
		query = query.Where("owner_id = ?", param.EntityID.String())
	}
	if param.EntityType != "" {
		query = query.Where("owner_type = ?", param.EntityType)
	}
	if param.EntityIDStr != "" {
		query = query.Where("owner_id = ?", param.EntityIDStr)
	}
	if param.StorageQuotaType != "" {
		query = query.Where("storage_quota_type = ?", param.StorageQuotaType)
	}
	if param.UserID != 0 {
		query = query.Where("user_id = ?", param.UserID)
	}
	err := query.Find(&items).Error
	return items, err
}
