package api

import (
	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// MachineModelType represents the type of machine model used in quota management.
type MachineModelType = string

// ComputingQuotaMap maps machine model types to their corresponding quota details.
type ComputingQuotaMap map[MachineModelType]*ComputingQuotaDetail

// SubComputingQuotaMap subtracts the quota details in 'subtrahend' from those in 'minuend' and returns the result.
func SubComputingQuotaMap(minuend, subtrahend ComputingQuotaMap) ComputingQuotaMap {
	// 使用泛型map减法，指定元素减法函数为SubComputingQuotaDetail
	return subtractMap(minuend, subtrahend, SubComputingQuotaDetail)
}

// PriorityComputingQuotaMap maps job priorities to their corresponding resource maps.
type PriorityComputingQuotaMap map[types.JobPriority]ComputingQuotaMap

// ComputingQuota aggregates quota information across different job priorities.
type ComputingQuota struct {
	Total     PriorityComputingQuotaMap
	Used      PriorityComputingQuotaMap
	Available PriorityComputingQuotaMap
}

// SubPriorityComputingResourceMap subtracts the resources in 'subtrahend' from those in 'minuend' and returns the result.
func SubPriorityComputingResourceMap(minuend, subtrahend PriorityComputingQuotaMap) PriorityComputingQuotaMap {
	// 使用泛型map减法，指定元素减法函数为SubComputingQuotaMap
	return subtractMap(minuend, subtrahend, SubComputingQuotaMap)
}

// StorageQuota aggregates storage quota information.
type StorageQuota struct {
	Total     api.StorageQuotaDetail
	Used      api.StorageQuotaDetail
	Available api.StorageQuotaDetail
}
