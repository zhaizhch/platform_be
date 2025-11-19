package api

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
)

// MachineModelType represents the type of machine model used in quota management.
type MachineModelType = string

// ComputingQuotaMap maps machine model types to their corresponding quota details.
type ComputingQuotaMap map[MachineModelType]*ComputingQuotaDetail

// HasEnoughQuota checks if the current quota detail has enough resources to satisfy the requested quota detail.
func (cqm ComputingQuotaMap) HasEnoughQuota(request ComputingQuotaMap) (err error) {
	for machineModel, requestQuotaDetail := range request {
		quotaDetail, ok := cqm[machineModel]
		if !ok {
			return fmt.Errorf("accelerator(%v) not found", machineModel)
		}
		_, err = quotaDetail.HasEnoughResource(requestQuotaDetail)
		if err != nil {
			return fmt.Errorf("accelerator(%v) %w", machineModel, err)
		}
	}
	return nil
}

// DeepCopy func
func (cqm ComputingQuotaMap) DeepCopy() ComputingQuotaMap {
	result := make(ComputingQuotaMap)
	for machineModel, resource := range cqm {
		result[machineModel] = resource.DeepCopy()
	}
	return result
}

// Add adds requested resources to the existing quota map.
func (cqm ComputingQuotaMap) Add(addends ComputingQuotaMap) {
	for machineModel, resource := range addends {
		if _, exists := cqm[machineModel]; !exists {
			cqm[machineModel] = NewQuotaDetailByMachineModelAndPriority(machineModel, resource.Priority)
		}
		cqm[machineModel].Add(resource)
	}
}

// Sub subtracts used quota from total quota. minuend is superset of subtrahend.
func (cqm ComputingQuotaMap) Sub(subtrahend ComputingQuotaMap) {
	for machineModel, subtrahendQuotaDetail := range subtrahend {
		quotaDetail, err := cqm[machineModel]
		if !err {
			panic(fmt.Sprintf("subtrahend accelerator(%v) not found in minuend", machineModel))
		}
		quotaDetail.Sub(subtrahendQuotaDetail)
	}
}

// IsZero checks if all quota details in the map are zero.
func (cqm ComputingQuotaMap) IsZero() bool {
	for _, quotaDetail := range cqm {
		if quotaDetail.AcceleratorCount > 0 || quotaDetail.CpuCores > 0 || quotaDetail.HostMemMiB > 0 {
			return false
		}
	}
	return true
}

// IsEqual checks if the current ComputingQuotaMap is equal to another ComputingQuotaMap.
func (cqm ComputingQuotaMap) IsEqual(comparator ComputingQuotaMap) bool {
	// 查看 cqm 是否包含 comparator 的所有 machineModel，并且资源值相等
	if len(cqm) != len(comparator) {
		return false
	}
	for machineModel, quotaDetail := range cqm {
		newQuotaDetail, ok := comparator[machineModel]
		if !ok || !quotaDetail.IsEqual(newQuotaDetail) {
			return false
		}
	}
	return true
}

// SubComputingQuotaMap subtracts the quota details in 'subtrahend' from those in 'minuend' and returns the result.
func SubComputingQuotaMap(minuend, subtrahend ComputingQuotaMap) ComputingQuotaMap {
	// 使用泛型map减法，指定元素减法函数为SubComputingQuotaDetail
	return subtractMap(minuend, subtrahend, SubComputingQuotaDetail)
}

// PriorityComputingQuotaMap maps job priorities to their corresponding resource maps.
type PriorityComputingQuotaMap map[QuotaPriority]ComputingQuotaMap

// DeepCopy func
func (pcqm PriorityComputingQuotaMap) DeepCopy() PriorityComputingQuotaMap {
	result := make(PriorityComputingQuotaMap)
	for p, computingQuotaMap := range pcqm {
		result[p] = computingQuotaMap.DeepCopy()
	}
	return result
}

// HasEnoughQuota checks if the current priority computing quota map has enough quota to satisfy the requested quota map.
func (pcqm PriorityComputingQuotaMap) HasEnoughQuota(request PriorityComputingQuotaMap) error {
	request.convertPriority()
	for priority, reqQuota := range request {
		currentQuota, ok := pcqm[priority]
		if !ok {
			return fmt.Errorf("priority(%v) not found", priority)
		}
		if err := currentQuota.HasEnoughQuota(reqQuota); err != nil {
			return fmt.Errorf("priority(%v) %w", priority, err)
		}
	}
	return nil
}

// 高优作业申请高优资源，中优作业申请保障型资源，低优作业申请非保障+保障型资源
func (pcqm PriorityComputingQuotaMap) convertPriority() {
	for priority, reqQuota := range pcqm {
		if priority == types.Medium {
			for _, quotaDetail := range reqQuota {
				quotaDetail.Priority = Guaranteed
			}
			delete(pcqm, types.Medium)
			pcqm[Guaranteed] = reqQuota
		} else if priority == types.Low {
			for _, quotaDetail := range reqQuota {
				quotaDetail.Priority = NonGuaranteed
			}
			delete(pcqm, types.Low)
			pcqm[NonGuaranteed] = reqQuota
		}
	}
}

// SumGuaranteedAndNonGuaranteedQuota 计算队列中当前可分配给任务的资源量或任务已使用的资源量。
// 资源分配遵循以下规则：
// - 高优任务占用高优资源
// - 高优任务和中优任务占用保障型资源
// - 低优任务占用非保障型资源
//
// 剩余资源分配规则：
// - 高优剩余资源可继续分配给高优任务
// - 保障型剩余资源可分配给中优任务
// - 非保障型剩余资源与保障型剩余资源可共同分配给低优任务
func (pcqm PriorityComputingQuotaMap) SumGuaranteedAndNonGuaranteedQuota() PriorityComputingQuotaMap {
	res := pcqm.DeepCopy()
	if _, exist := res[NonGuaranteed]; !exist {
		res[NonGuaranteed] = make(ComputingQuotaMap)
	}
	guaranteedRes := res[Guaranteed].DeepCopy()
	for _, quotaItem := range guaranteedRes {
		quotaItem.Priority = NonGuaranteed
	}
	res[NonGuaranteed].Add(guaranteedRes)
	return res
}

// ToPbEntityQuota converts the PriorityComputingQuotaMap to a protobuf EntityQuota.
func (pcqm PriorityComputingQuotaMap) ToPbEntityQuota() *pbcenter.EntityQuota {
	entityQuota := &pbcenter.EntityQuota{
		QuotaInfo: &pbcommon.QuotaInfo{
			StorageQuota:           &pbcommon.StorageQuota{},
			ComputingQuotaItemList: make([]*pbcommon.ComputingQuotaRequestItem, 0),
		},
	}
	for _, ar := range pcqm {
		for _, quotaDetail := range ar {
			entityQuota.QuotaInfo.ComputingQuotaItemList = append(entityQuota.QuotaInfo.ComputingQuotaItemList,
				&pbcommon.ComputingQuotaRequestItem{
					ResourceSpec: &pbcommon.ComputingResourceSpec{
						MachineModel:     quotaDetail.MachineModel,
						AcceleratorCount: quotaDetail.AcceleratorCount,
						CpuCores:         quotaDetail.CpuCores,
						HostMemMib:       quotaDetail.HostMemMiB,
					},
					Priority: quotaDetail.Priority,
				})
			if entityQuota.QuotaInfo.QuotaId == "" {
				entityQuota.QuotaInfo.QuotaId = quotaDetail.QuotaComputingItem.QuotaID.String()
			}
		}
	}
	return entityQuota
}

// Add adds requested resources to the existing priority computing quota map.
func (pcqm PriorityComputingQuotaMap) Add(addends PriorityComputingQuotaMap) {
	for priority, computingQuotaMap := range addends {
		if _, exists := pcqm[priority]; !exists {
			pcqm[priority] = make(ComputingQuotaMap)
		}
		pcqm[priority].Add(computingQuotaMap)
	}
}

// Sub subtracts used quota from total quota. minuend is superset of subtrahend.
func (pcqm PriorityComputingQuotaMap) Sub(subtrahend PriorityComputingQuotaMap) {
	for priority, subtrahendQuota := range subtrahend {
		minuendQuota, ok := pcqm[priority]
		if !ok {
			panic(fmt.Sprintf("subtrahend priority(%v) not found in minuend", priority))
		}
		minuendQuota.Sub(subtrahendQuota)
	}
}

// ToPbComputingQuota converts the PriorityComputingQuotaMap to a map of AvailableComputingQuota protobuf messages.
func (pcqm PriorityComputingQuotaMap) ToPbComputingQuota() map[string]*pbcenter.ComputingQuota {
	reply := make(map[string]*pbcenter.ComputingQuota)
	for priority, computingQuotaMap := range pcqm {
		for machineModel, quotaDetail := range computingQuotaMap {
			if _, ok := reply[machineModel]; !ok {
				reply[machineModel] = &pbcenter.ComputingQuota{
					PriorityQuotaMap: make(map[string]*pbcommon.ComputingResourceSpec),
				}
			}
			reply[machineModel].PriorityQuotaMap[priority] = &pbcommon.ComputingResourceSpec{
				MachineModel:     quotaDetail.MachineModel,
				AcceleratorCount: quotaDetail.AcceleratorCount,
				CpuCores:         quotaDetail.CpuCores,
				HostMemMib:       quotaDetail.HostMemMiB,
			}
		}
	}
	return reply
}

// PbEntityQuotaToPriorityComputingQuotaMap converts a protobuf EntityQuota to a PriorityComputingQuotaMap.
func PbEntityQuotaToPriorityComputingQuotaMap(entityQuota *pbcenter.EntityQuota) PriorityComputingQuotaMap {
	par := make(PriorityComputingQuotaMap)
	for _, item := range entityQuota.QuotaInfo.ComputingQuotaItemList {
		if _, ok := par[item.Priority]; !ok {
			par[item.Priority] = make(ComputingQuotaMap)
		}
		par[item.Priority][item.ResourceSpec.MachineModel] = &ComputingQuotaDetail{
			QuotaComputingItem: QuotaComputingItem{
				QuotaID:          types.MustParseUUIDContainEmptyStr(entityQuota.QuotaInfo.QuotaId),
				MachineModel:     item.ResourceSpec.MachineModel,
				AcceleratorCount: item.ResourceSpec.AcceleratorCount,
				CpuCores:         item.ResourceSpec.CpuCores,
				HostMemMiB:       item.ResourceSpec.HostMemMib,
				Priority:         item.Priority,
			},
		}
	}
	return par
}

// PbQuotaResponseToPriorityComputingQuotaMap converts a protobuf QuotaDetailInfo to a PriorityComputingQuotaMap.
func PbQuotaResponseToPriorityComputingQuotaMap(computingQuota *pbcenter.QuotaResponse,
) PriorityComputingQuotaMap {
	par := make(PriorityComputingQuotaMap)
	for machineModel, priorityQuotaInfo := range computingQuota.ComputingQuotaMap {
		for priority, resourceSpec := range priorityQuotaInfo.PriorityQuotaMap {
			if _, ok := par[priority]; !ok {
				par[priority] = make(ComputingQuotaMap)
			}
			par[priority][machineModel] = &ComputingQuotaDetail{
				QuotaComputingItem: QuotaComputingItem{
					MachineModel:     resourceSpec.MachineModel,
					AcceleratorCount: resourceSpec.AcceleratorCount,
					CpuCores:         resourceSpec.CpuCores,
					HostMemMiB:       resourceSpec.HostMemMib,
					Priority:         priority,
				},
			}
		}
	}
	return par
}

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

// QPComputingQuotaMap maps quota IDs to their corresponding priority computing quota maps.
// map[types.QuotaID]map[types.JobPriority]map[types.MachineModelType]*ComputingQuotaDetail
type QPComputingQuotaMap map[types.QuotaID]PriorityComputingQuotaMap

// DeepCopy func
func (r QPComputingQuotaMap) DeepCopy() QPComputingQuotaMap {
	result := QPComputingQuotaMap{}
	for id, priorityAcceleratorResource := range r {
		result[id] = priorityAcceleratorResource.DeepCopy()
	}
	return result
}

// PbComputingQuotaItemToQuotaComputingItem converts a pbcommon.ComputingQuotaItem to a QuotaComputingItem.
func PbComputingQuotaItemToQuotaComputingItem(quotaItem *pbcommon.ComputingQuotaRequestItem) *QuotaComputingItem {
	return &QuotaComputingItem{
		Priority:         quotaItem.Priority,
		MachineModel:     quotaItem.ResourceSpec.MachineModel,
		CpuCores:         quotaItem.ResourceSpec.CpuCores,
		HostMemMiB:       quotaItem.ResourceSpec.HostMemMib,
		AcceleratorCount: quotaItem.ResourceSpec.AcceleratorCount,
	}
}

// PbComputingQuotaItemsToQuotaComputingItems converts a slice of pbcommon.ComputingQuotaItem to
// a slice of QuotaComputingItem.
func PbComputingQuotaItemsToQuotaComputingItems(
	quotaItems []*pbcommon.ComputingQuotaRequestItem,
) []*QuotaComputingItem {
	quotaComputingItems := make([]*QuotaComputingItem, len(quotaItems))
	for _, quotaItem := range quotaItems {
		quotaComputingItem := PbComputingQuotaItemToQuotaComputingItem(quotaItem)
		quotaComputingItems = append(quotaComputingItems, quotaComputingItem)
	}
	return quotaComputingItems
}
