package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// Quota related db struct
type Quota struct {
	types.BaseModel `      json:",inline"`
	CreatorID       int64 `json:"creator_id" gorm:"column:creator_id"`
}

// TableName func
func (q *Quota) TableName() string {
	return "quota"
}

// QuotaComputingItem db related struct
type QuotaComputingItem struct {
	types.BaseModel
	QuotaID          types.UUID `gorm:"column:quota_id"          json:"quota_id"`
	Priority         string     `gorm:"column:priority"          json:"priority"`
	MachineModel     string     `gorm:"column:machine_model"     json:"machine_model"`
	AcceleratorCount int32      `gorm:"column:accelerator_count" json:"accelerator_count"`
	CpuCores         int32      `gorm:"column:cpu_cores"         json:"cpu_cores"` //nolint:revive // protobuf generated field name
	HostMemMiB       int64      `gorm:"column:host_mem_mib"      json:"host_mem_mib"`
	CreatorID        int64      `gorm:"column:creator_id"        json:"creator_id"`
}

// TableName func
func (qi *QuotaComputingItem) TableName() string {
	return "quota_computing_item"
}

// QuotaOwnerBinding struct of related db
type QuotaOwnerBinding struct {
	types.BaseModel
	QuotaID        types.UUID `gorm:"column:quota_id"        json:"quota_id"`
	OwnerID        types.UUID `gorm:"column:owner_id"        json:"owner_id"`
	OwnerType      string     `gorm:"column:owner_type"      json:"owner_type"`
	OrganizationID types.UUID `gorm:"column:organization_id" json:"organization_id"`
	ProjectID      types.UUID `gorm:"column:project_id"      json:"project_id"`
	QueueID        types.UUID `gorm:"column:queue_id"        json:"queue_id"`
	CreatorID      int64      `gorm:"column:creator_id"      json:"creator_id"`
}

// TableName func
func (r *QuotaOwnerBinding) TableName() string {
	return "quota_owner_binding"
}

// QuotaStorageItem related struct
type QuotaStorageItem struct {
	types.BaseModel
	OrganizationID   types.UUID `gorm:"column:organization_id"    json:"organization_id"`
	ProjectID        types.UUID `gorm:"column:project_id"         json:"project_id"`
	UserID           int64      `gorm:"column:user_id"            json:"user_id"`
	StorageQuotaGiB  int64      `gorm:"column:storage_quota_gib"  json:"storage_quota_gib"`
	OwnerType        string     `gorm:"column:owner_type"         json:"owner_type"`
	OwnerID          string     `gorm:"column:owner_id"           json:"owner_id"`
	StorageQuotaType string     `gorm:"column:storage_quota_type" json:"storage_quota_type"`
	CreatorID        int64      `gorm:"column:creator_id"         json:"creator_id"`
}

// TableName func
func (s *QuotaStorageItem) TableName() string {
	return "quota_storage_item"
}

// StorageQuotaType represents the type of storage quota.
type StorageQuotaType = string

// StorageQuotaType constants represent different types of storage quotas.
const (
	StorageQuotaTypeAsset            StorageQuotaType = "asset"
	StorageQuotaTypeDevelopment      StorageQuotaType = "development"
	StorageQuotaTypeAssetShare       StorageQuotaType = "asset_share"
	StorageQuotaTypeDevelopmentShare StorageQuotaType = "development_share"
)
