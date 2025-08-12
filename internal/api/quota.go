package api

import pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

type ComputingResourceSpec struct {
	// MachineModel represents the type of machine model used in quota management.
	MachineModel string `json:"machine_model"`
	// AcceleratorCount is the number of accelerators, unit: card.
	AcceleratorCount int32 `json:"accelerator_count"`
	// CPUCores is the number of CPU cores.
	CPUCores int32 `json:"cpu_cores"`
	// HostMemMiB is the host memory in MiB.
	HostMemMiB int64 `json:"host_mem_mib"`
}

type ComputingResourceDetail struct {
	// ComputingResourceSpec contains the basic specifications of the computing resource.
	ComputingResourceSpec
	// SharedHostMemMiB is the shared host memory in MiB.
	SharedHostMemMiB int32 `json:"shared_host_mem_mib"`
	// AcceleratorModel is the model of the accelerator.eg. NVIDIA A100.
	AcceleratorResourceName string `json:"accelerator_resource_name"`
	//RDMASharedCount is the number of the RDMA resource.
	RDMASharedCount int32 `json:"rdma_shared_count"`
	// DeviceMemGiB is the device memory in GiB.
	DeviceMemGiB int32 `json:"device_mem_gib"`
	// DeviceMemResourceName is the name of the device memory resource. used for vGPU
	DeviceMemResourceName string `json:"device_mem_resource_name"`
	// DeviceMemUnitMiB is the unit of device memory in MiB. used for vGPU
	DeviceMemUnitMiB int32 `json:"device_mem_unit_mib"`
}

type ComputingQuotaItem struct {
	// ComputingResourceSpec contains the basic specifications of the computing resource.
	ComputingResourceSpec
	// QuotaID is the unique identifier for the quota.
	QuotaID string `json:"quota_id"`
	// Replica is the number of replicas for the resource.
	Replica int32 `json:"replica"`
	// Priority is the priority of the resource request, e.g., high/medium/low.
	Priority string `json:"priority"`
}

type ComputingQuotaRequestItem struct {
	// MachineModel is the type of machine model used in quota management.
	MachineModel string `json:"machine_model"`
	// AcceleratorCount is the number of accelerators, unit: card.
	AcceleratorCount int32 `json:"accelerator_count"`
	// CPUCores is the number of CPU cores.
	CPUCores int32 `json:"cpu_cores"`
	// HostMemMiB is the host memory in MiB.
	HostMemMiB int64 `json:"host_mem_mib"`
	// Priority is the priority of the resource request, e.g., high/medium/low.
	Priority string `json:"priority"`
}

// StorageQuotaDetail represents storage quota details including asset and development quotas and shares.
type StorageQuotaDetail struct {
	// AssetQuota is the total storage quota for assets.
	AssetQuota int64
	// DevelopQuota is the total storage quota for development.
	DevelopQuota int64
	// AssetShare is the share of the asset storage quota.
	AssetShare int64
	// DevelopShare is the share of the development storage quota.
	DevelopShare int64
}

// ToPbStorageQuota converts StorageQuotaDetail to its protobuf representation pbcommon.StorageQuota.
func (s *StorageQuotaDetail) ToPbStorageQuota() *pbcommon.StorageQuota {
	if s == nil {
		return nil
	}
	return &pbcommon.StorageQuota{
		DevelopmentQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: s.DevelopQuota,
			ShareQuota: s.DevelopShare,
		},
		AssetQuota: &pbcommon.StorageQuotaMeta{
			TotalQuota: s.AssetQuota,
			ShareQuota: s.AssetShare,
		},
	}
}
