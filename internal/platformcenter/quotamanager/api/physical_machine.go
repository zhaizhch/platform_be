// Package api of quota
package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

// PhysicalMachine related db struct
type PhysicalMachine struct {
	types.BaseModel
	ClusterID               types.UUID `gorm:"column:cluster_id"                json:"cluster_id"`
	MachineModel            string     `gorm:"column:machine_model"             json:"machine_model"`
	MachineCount            int32      `gorm:"column:machine_count"             json:"machine_count"`
	AcceleratorResourceName string     `gorm:"column:accelerator_resource_name" json:"accelerator_resource_name"`
	AcceleratorModel        string     `gorm:"column:accelerator_model"         json:"accelerator_model"`
	AcceleratorCount        int32      `gorm:"column:accelerator_count"         json:"accelerator_count"`
	CpuCores                int32      `gorm:"column:cpu_cores"                 json:"cpu_cores"` //nolint:revive // protobuf generated field name
	HostMemMiB              int64      `gorm:"column:host_mem_mib"              json:"host_mem_mib"`
	DeviceMemGiB            int32      `gorm:"column:device_mem_gib"            json:"device_mem_gib"`
	CpuCoresLimit           int32      `gorm:"column:cpu_cores_limit"           json:"cpu_cores_limit"` //nolint:revive // protobuf generated field name
	HostMemMiBLimit         int32      `gorm:"column:host_mem_mib_limit"        json:"host_mem_mib_limit"`
	CreatorID               int64      `gorm:"column:creator_id"                json:"creator_id"`
	DeviceMemoryName        string     `gorm:"column:device_memory_name"        json:"device_memory_name"`
	DeviceMemoryUnit        int64      `gorm:"column:device_memory_unit"        json:"device_memory_unit"`
	Vendor                  string     `gorm:"column:vendor"                    json:"vendor"`
	Arch                    string     `gorm:"column:arch"                      json:"arch"`
	RDMASharedCount         int32      `gorm:"column:rdma_shared_count"         json:"rdma_shared_count"`
}

// TableName func
func (pm *PhysicalMachine) TableName() string {
	return "physical_machine"
}

// QuotaPackage related db struct
type QuotaPackage struct {
	types.BaseModel
	PackageModel     string `gorm:"column:package_model"     json:"package_model"`
	MachineModel     string `gorm:"column:machine_model"     json:"machine_model"`
	AcceleratorCount int32  `gorm:"column:accelerator_count" json:"accelerator_count"`
	CpuCores         int32  `gorm:"column:cpu_cores"         json:"cpu_cores"` //nolint:revive // protobuf generated field name
	HostMemMiB       int64  `gorm:"column:host_mem_mib"      json:"host_mem_mib"`
	CreatorID        int64  `gorm:"column:creator_id"        json:"creator_id"`
}

// TableName func
func (qp *QuotaPackage) TableName() string {
	return "quota_package"
}
