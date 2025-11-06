package dbmodel

import (
	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// BaseQueryParams base parameters for querying quota items
type BaseQueryParams struct {
	OrganizationID types.UUID
	ProjectID      types.UUID
	QueueID        types.UUID
	EntityType     api2.EntityType
	EntityID       types.UUID
	EntityIDStr    string
}

// QuotaQueryParams parameters for querying quota items
type QuotaQueryParams struct {
	BaseQueryParams
	QuotaID      types.QuotaID
	QuotaIDs     []types.QuotaID
	Priority     types.JobPriority
	MachineModel string
	IDs          []types.UUID
}

// CreateComputeQuotaItems defines the method to create computing quota items in the database
func (q *quotaAccessor) CreateComputeQuotaItems(db *gorm.DB, quotaItems []*api.QuotaComputingItem) error {
	if len(quotaItems) == 0 {
		return nil // No items to create
	}
	return db.CreateInBatches(quotaItems, BatchSize).Error
}

// ListComputeQuotaItems defines the method to list computing quota items based on various parameters
func (q *quotaAccessor) ListComputeQuotaItems(
	db *gorm.DB,
	params *QuotaQueryParams,
) (quotaItems []*api.QuotaComputingItem, err error) {
	query := db.Model(&api.QuotaComputingItem{})
	if !params.QuotaID.IsEmpty() {
		query = query.Where("quota_id = ?", params.QuotaID)
	}
	if params.MachineModel != "" {
		query = query.Where("machine_model = ?", params.MachineModel)
	}
	if params.Priority != "" {
		query = query.Where("priority = ?", params.Priority)
	}
	err = query.Find(&quotaItems).Error
	return quotaItems, err
}

// UpdateComputeQuotaItems defines the method to update computing quota items in the database
func (q *quotaAccessor) UpdateComputeQuotaItems(db *gorm.DB, quotaItems []*api.QuotaComputingItem) error {
	if len(quotaItems) == 0 {
		return nil // No items to delete
	}
	return db.Save(quotaItems).Error
}

// DeleteComputeQuotaItems defines the method to delete computing quota items based on various parameters
func (q *quotaAccessor) DeleteComputeQuotaItems(db *gorm.DB, params *QuotaQueryParams) error {
	query := db.Model(&api.QuotaComputingItem{})
	if params.QuotaID.IsEmpty() && len(params.IDs) == 0 && len(params.QuotaIDs) == 0 {
		return nil
	}
	if !params.QuotaID.IsEmpty() {
		query = query.Where("quota_id = ?", params.QuotaID)
	}
	if len(params.IDs) != 0 {
		query = query.Where("id IN ?", params.IDs)
	}
	if len(params.QuotaIDs) != 0 {
		query = query.Where("quota_id IN ?", params.QuotaIDs)
	}
	query = query.Delete(&api.QuotaComputingItem{})
	return query.Error
}
