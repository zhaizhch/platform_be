package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// CreateQuotaOwnerBinding defines a method to create a new quota owner binding in the database
func (q *quotaAccessor) CreateQuotaOwnerBinding(db *gorm.DB, quotaOwnerBinding *api.QuotaOwnerBinding) error {
	if quotaOwnerBinding == nil {
		return nil // No binding to create
	}
	return db.Create(quotaOwnerBinding).Error
}

// ListQuotaOwnerBindings defines a method to list quota owner bindings based on various parameters
func (q *quotaAccessor) ListQuotaOwnerBindings(
	db *gorm.DB,
	params *QuotaQueryParams,
) (quotaOwnerBindings []*api.QuotaOwnerBinding, err error) {
	query := db.Model(&api.QuotaOwnerBinding{})
	if !params.QuotaID.IsEmpty() {
		query = query.Where("quota_id = ?", params.QuotaID)
	}
	if !params.EntityID.IsEmpty() {
		query = query.Where("owner_id = ?", params.EntityID)
	}
	if params.EntityType != "" {
		query = query.Where("owner_type = ?", params.EntityType)
	}
	if !params.OrganizationID.IsEmpty() {
		query = query.Where("organization_id = ?", params.OrganizationID)
	}
	if !params.ProjectID.IsEmpty() {
		query = query.Where("project_id = ?", params.ProjectID)
	}
	if !params.QueueID.IsEmpty() {
		query = query.Where("queue_id = ?", params.QueueID)
	}
	err = query.Find(&quotaOwnerBindings).Error
	return quotaOwnerBindings, err
}

// DeleteQuotaOwnerBinding defines a method to delete quota owner bindings based on various parameters
func (q *quotaAccessor) DeleteQuotaOwnerBinding(db *gorm.DB, params *QuotaQueryParams) error {
	if params.QuotaID.IsEmpty() && params.EntityID.IsEmpty() && len(params.QuotaIDs) == 0 {
		return nil
	}
	query := db.Model(&api.QuotaOwnerBinding{})
	if !params.QuotaID.IsEmpty() {
		query = query.Where("quota_id = ?", params.QuotaID)
	}
	if !params.EntityID.IsEmpty() {
		query = query.Where("owner_id = ?", params.EntityID)
	}
	if len(params.QuotaIDs) > 0 {
		query = query.Where("quota_id IN ?", params.QuotaIDs)
	}
	query = query.Delete(&api.QuotaOwnerBinding{})
	return query.Error
}
