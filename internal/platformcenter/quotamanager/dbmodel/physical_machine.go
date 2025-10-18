package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"

	"gorm.io/gorm"
)

// UpdatePhysicalMachines  defines a method to update physical-machine's machine-count
func (q *quotaAccessor) UpdatePhysicalMachines(db *gorm.DB, physicalMachineList []*api.PhysicalMachine) error {
	return db.Save(physicalMachineList).Error
}

// ListPhysicalMachines defines a method to list physical machines based on the machine model
func (q *quotaAccessor) ListPhysicalMachines(
	db *gorm.DB,
	machineModel string,
	paging types.Paging,
) ([]*api.PhysicalMachine, error) {
	var physicalMachines []*api.PhysicalMachine
	query := db.Model(&api.PhysicalMachine{})
	if machineModel != "" {
		query = query.Where("machine_model = ?", machineModel)
	}
	// if pageSize is less than 0, it can query all records
	// if pageSize is 0, it will return the first 10 records
	if paging.PageSize >= 0 && paging.Page >= 0 {
		query = query.Offset(paging.Offset()).Limit(paging.LimitOrDefault(10))
	}

	query = query.Order(fmt.Sprintf("%s %s", paging.SortOrDefault("created_at"), paging.OrderOrDefault("desc")))
	err := query.Find(&physicalMachines).Error
	return physicalMachines, err
}
