package dbmodel

import (
	"gorm.io/gorm"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
)

// UpdatePhysicalMachines  defines a method to update physical-machine's machine-count
func (q *quotaAccessor) UpdatePhysicalMachines(db *gorm.DB, physicalMachineList []*api.PhysicalMachine) error {
	return db.Save(physicalMachineList).Error
}

// ListPhysicalMachines defines a method to list physical machines based on the machine model
func (q *quotaAccessor) ListPhysicalMachines(db *gorm.DB, machineModel string) ([]*api.PhysicalMachine, error) {
	var physicalMachines []*api.PhysicalMachine
	query := db.Model(&api.PhysicalMachine{})
	if machineModel != "" {
		query = query.Where("machine_model = ?", machineModel)
	}
	err := query.Find(&physicalMachines).Error
	return physicalMachines, err
}
