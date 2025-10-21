package api

import (
	"math"

	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

// ComputingResourceSpec represents the basic specifications of the computing resource.
type ComputingResourceSpec struct {
	// MachineModel represents the type of machine model used in quota management.
	MachineModel string `json:"machine_model"`
	// AcceleratorCount is the number of accelerators, unit: card.
	AcceleratorCount int32 `json:"accelerator_count"`
	// CpuCores is the number of CPU cores.
	CpuCores int32 `json:"cpu_cores"` //nolint:revive // protobuf generated field name
	// HostMemMiB is the host memory in MiB.
	HostMemMiB int64 `json:"host_mem_mib"`
}

// ComputingResourceDetail represents the detailed information of the computing resource.
type ComputingResourceDetail struct {
	// ComputingResourceSpec contains the basic specifications of the computing resource.
	ComputingResourceSpec
	// SharedHostMemMiB is the shared host memory in MiB.
	SharedHostMemMiB int32 `json:"shared_host_mem_mib"`
	// AcceleratorModel is the model of the accelerator.eg. NVIDIA A100.
	AcceleratorResourceName string `json:"accelerator_resource_name"`
	// RDMASharedCount is the number of the RDMA resource.
	RDMASharedCount int32 `json:"rdma_shared_count"`
	// DeviceMemGiB is the device memory in GiB.
	DeviceMemGiB int32 `json:"device_mem_gib"`
	// DeviceMemResourceName is the name of the device memory resource. used for vGPU
	DeviceMemResourceName string `json:"device_mem_resource_name"`
	// DeviceMemUnitMiB is the unit of device memory in MiB. used for vGPU
	DeviceMemUnitMiB int32 `json:"device_mem_unit_mib"`
}

// ComputingQuotaItem represents the computing quota item.
type ComputingQuotaItem struct {
	// ComputingResourceSpec contains the basic specifications of the computing resource.
	ComputingResourceSpec
	// QuotaID is the unique identifier for the quota.
	QuotaID string `json:"quota_id,omitempty"`
	// Replica is the number of replicas for the resource.
	Replica int32 `json:"replica"`
	// Priority is the priority of the resource request, e.g., high/medium/low.
	Priority string `json:"priority,omitempty"`
}

// ComputingQuotaRequestItem represents the computing quota request item.
type ComputingQuotaRequestItem struct {
	// MachineModel is the type of machine model used in quota management.
	MachineModel string `json:"machine_model"`
	// AcceleratorCount is the number of accelerators, unit: card.
	AcceleratorCount int32 `json:"accelerator_count"`
	// CpuCores is the number of CPU cores.
	CpuCores int32 `json:"cpu_cores"` //nolint:revive // protobuf generated field name
	// HostMemMiB is the host memory in MiB.
	HostMemMiB int64 `json:"host_mem_mib"`
	// Priority is the priority of the resource request, e.g., high/medium/low.
	Priority string `json:"priority"`
}

// StorageQuotaDetail represents the storage quota details including asset and development quotas and shares.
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

const (
	_ = iota
	// KiB is the size of 1 KiB
	KiB int64 = 1 << (10 * iota)
	// MiB is the size of 1 MiB
	MiB
	// GiB is the size of 1 GiB
	GiB
	// TiB is the size of 1 TiB
	TiB
)

const (
	// GiB_UNIT Storage's size unit is GiB
	GiB_UNIT = "GiB" //nolint:revive // var-naming: don't use underscores in Go names
	// KiB_UNIT Storage's size unit is KiB
	KiB_UNIT = "KiB" //nolint:revive // var-naming: don't use underscores in Go names
	// MiB_UNIT Storage's size unit is MiB
	MiB_UNIT = "MiB" //nolint:revive // var-naming: don't use underscores in Go names
	// TiB_UNIT Storage's size unit is TiB
	TiB_UNIT = "TiB" //nolint:revive // var-naming: don't use underscores in Go names
)

// BytesToGiB 将字节转换为 GiB (1 GiB = 1024 * 1024 * 1024 字节)
func BytesToGiB(bytes int64) int64 {
	return bytes / GiB
}

// GiBToBytes 将GiB转换成bytes
func GiBToBytes(gib int64) int64 {
	// 检查是否会发生溢出
	if gib > (math.MaxInt64 >> 30) {
		zap.S().Panicf("gib too big: %d", gib)
	}
	return gib * GiB
}

// QuotaSetting holds core params to add/update directory quota
type QuotaSetting struct {
	MaxSize  int64  `json:"maxsize"`  // 最大容量（非负整数，0表示无限制）
	SizeType string `json:"sizeType"` // 容量单位（MiB,GiB,TiB,PiB）
	Soft     bool   `json:"soft"`     // 是否设置为软配额，true软配额可以写超，无限制；false下不可写超。
}

// NewQuotaSetting create QuotaSetting
func NewQuotaSetting(maxSizeGiB int64) *QuotaSetting {
	return &QuotaSetting{
		MaxSize:  maxSizeGiB,
		SizeType: GiB_UNIT,
		Soft:     false,
	}
}
