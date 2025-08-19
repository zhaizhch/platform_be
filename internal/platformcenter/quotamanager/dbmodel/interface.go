package dbmodel

import (
	"gorm.io/gorm"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

type QuotaAccessor interface {
	// quota
	// CreateQuota  create a new quota in the database
	CreateQuota(db *gorm.DB, quota *api.Quota) error
	// DeleteQuota  delete an existing quota from the database
	DeleteQuota(db *gorm.DB, quota *api.Quota) error

	// quota item
	// CreateComputeQuotaItems creates computing quota items in the database
	CreateComputeQuotaItems(db *gorm.DB, quotaItems []*api.QuotaComputingItem) error
	// ListComputeQuotaItems lists computing quota items based on various parameters
	ListComputeQuotaItems(db *gorm.DB, params *QuotaQueryParams) ([]*api.QuotaComputingItem, error)
	// UpdateComputeQuotaItems updates computing quota items in the database
	UpdateComputeQuotaItems(db *gorm.DB, quotaItems []*api.QuotaComputingItem) error
	// DeleteComputeQuotaItems deletes computing quota items from the database
	DeleteComputeQuotaItems(db *gorm.DB, quotaItems []*api.QuotaComputingItem) error

	//relationship
	// CreateQuotaOwnerBinding creates a new quota owner binding in the database
	CreateQuotaOwnerBinding(db *gorm.DB, quotaOwnerBinding *api.QuotaOwnerBinding) error
	// ListQuotaOwnerBindings lists quota owner bindings based on various parameters
	ListQuotaOwnerBindings(db *gorm.DB, params *QuotaQueryParams) ([]*api.QuotaOwnerBinding, error)
	// DeleteQuotaOwnerBinding deletes an existing quota owner binding from the database
	DeleteQuotaOwnerBinding(db *gorm.DB, quotaOwnerBinding *api.QuotaOwnerBinding) error

	// quota package
	// ListQuotaPackages lists quota packages based on various parameters
	ListQuotaPackages(db *gorm.DB, params *QuotaPackageQueryParam) ([]*api.QuotaPackage, error)

	// physical machine
	// UpdatePhysicalMachines updates physical-machine's machine-count
	UpdatePhysicalMachines(db *gorm.DB, physicalMachineList []*api.PhysicalMachine) error
	// ListPhysicalMachines lists physical machines based on the machine model
	ListPhysicalMachines(db *gorm.DB, machineModel string, paging types.Paging) ([]*api.PhysicalMachine, error)

	// storage quota
	// SaveStorageQuotas saves storage quotas in the database
	SaveStorageQuotas(db *gorm.DB, storageQuotas []*api.QuotaStorageItem) error
	// ListStorageQuotas lists storage quotas based on various parameters
	ListStorageQuotas(db *gorm.DB, param *StorageQuotaQueryParam) ([]*api.QuotaStorageItem, error)
	// DeleteStorageQuotas deletes storage quotas from the database
	DeleteStorageQuotas(db *gorm.DB, param *StorageQuotaQueryParam) error

	// ListQuotaDetailByOwner lists quota item and rel quota owner binding by owner_id and owner_type
	ListQuotaDetailByOwner(tx *gorm.DB, params *QuotaQueryParams) (items api.QuotaDetailList, err error)
	// SumQuotaDetail sums quota item by owner_id and owner_type
	SumQuotaDetail(db *gorm.DB, params *QuotaQueryParams) (items api.ComputingQuotaItemList, err error)
}
type quotaAccessor struct {
}

// NewQuotaAccessor creates a new instance of QuotaAccessor
func NewQuotaAccessor() QuotaAccessor {
	return &quotaAccessor{}
}

// BatchSize defines the size of batches for database operations
const (
	BatchSize = 100
)
