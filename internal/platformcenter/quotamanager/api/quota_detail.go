package api

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	cmap "github.com/orcaman/concurrent-map/v2"
)

// ComputingQuotaDetail represents detailed information about computing quotas,
// including the specific quota item and its owner binding.
type ComputingQuotaDetail struct {
	QuotaComputingItem
	QuotaOwnerBinding //nolint // govet
}

// NewQuotaDetailByMachineModelAndPriority creates a new ComputingQuotaDetail with the specified machine model and priority.
func NewQuotaDetailByMachineModelAndPriority(machineModel string, priority string) *ComputingQuotaDetail {
	return &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			MachineModel: machineModel,
			Priority:     priority,
		},
	}
}

// Add adds the resources of the addends ComputingQuotaDetail to the current one.
func (qd *ComputingQuotaDetail) Add(addends *ComputingQuotaDetail) {
	if addends == nil || qd.MachineModel != addends.MachineModel || qd.Priority != addends.Priority {
		return
	}
	qd.AcceleratorCount += addends.AcceleratorCount
	qd.CpuCores += addends.CpuCores
	qd.HostMemMiB += addends.HostMemMiB
}

// Sub subtracts the resources of the subtrahend ComputingQuotaDetail from the current one.
func (qd *ComputingQuotaDetail) Sub(subtrahend *ComputingQuotaDetail) {
	if subtrahend == nil || qd.MachineModel != subtrahend.MachineModel || qd.Priority != subtrahend.Priority {
		return
	}
	qd.AcceleratorCount -= subtrahend.AcceleratorCount
	qd.CpuCores -= subtrahend.CpuCores
	qd.HostMemMiB -= subtrahend.HostMemMiB
}

// DeepCopy func
func (qd *ComputingQuotaDetail) DeepCopy() *ComputingQuotaDetail {
	return &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			BaseModel: types.BaseModel{
				ID:        qd.QuotaComputingItem.ID,
				CreatedAt: qd.QuotaComputingItem.CreatedAt,
				UpdatedAt: qd.QuotaComputingItem.UpdatedAt,
				DeletedAt: qd.QuotaComputingItem.DeletedAt,
			},
			QuotaID:          qd.QuotaComputingItem.QuotaID,
			Priority:         qd.Priority,
			MachineModel:     qd.MachineModel,
			AcceleratorCount: qd.AcceleratorCount,
			CpuCores:         qd.CpuCores,
			HostMemMiB:       qd.HostMemMiB,
			CreatorID:        qd.QuotaComputingItem.CreatorID,
		},
		QuotaOwnerBinding: QuotaOwnerBinding{
			BaseModel: types.BaseModel{
				ID:        qd.QuotaOwnerBinding.ID,
				CreatedAt: qd.QuotaOwnerBinding.CreatedAt,
				UpdatedAt: qd.QuotaOwnerBinding.UpdatedAt,
				DeletedAt: qd.QuotaOwnerBinding.DeletedAt,
			},
			QuotaID:        qd.QuotaOwnerBinding.QuotaID,
			OwnerID:        qd.OwnerID,
			OwnerType:      qd.OwnerType,
			OrganizationID: qd.OrganizationID,
			ProjectID:      qd.ProjectID,
			QueueID:        qd.QueueID,
			CreatorID:      qd.QuotaOwnerBinding.CreatorID,
		},
	}
}

// HasEnoughResource check request resource
func (qd *ComputingQuotaDetail) HasEnoughResource(request *ComputingQuotaDetail) (bool, error) {
	if qd.MachineModel != request.MachineModel || qd.Priority != request.Priority {
		return false, fmt.Errorf(
			"machine model or priority mismatch: available=%v request=%v available priority=%v request priority=%v",
			qd.MachineModel,
			request.MachineModel,
			qd.Priority,
			request.Priority,
		)
	}
	if request.AcceleratorCount > qd.AcceleratorCount {
		return false, fmt.Errorf("insufficient AcceleratorCount. available=%v request:%v",
			qd.AcceleratorCount, request.AcceleratorCount)
	}

	if request.CpuCores > qd.CpuCores {
		return false, fmt.Errorf("insufficient CpuCores. available=%v request:%v", qd.CpuCores, request.CpuCores)
	}

	if request.HostMemMiB > qd.HostMemMiB {
		return false, fmt.Errorf("insufficient MemGib. available=%v request:%v", qd.HostMemMiB, request.HostMemMiB)
	}

	return true, nil
}

// IsEqual checks if the current ComputingQuotaDetail is equal to comparator.
func (qd *ComputingQuotaDetail) IsEqual(comparator *ComputingQuotaDetail) bool {
	if qd.MachineModel != comparator.MachineModel || qd.Priority != comparator.Priority {
		return false
	}

	if qd.AcceleratorCount != comparator.AcceleratorCount ||
		qd.CpuCores != comparator.CpuCores ||
		qd.HostMemMiB != comparator.HostMemMiB {
		return false
	}

	return true
}

// SubComputingQuotaDetail subtracts the resources of 'subtrahend' from 'minuend' and returns a new ComputingQuotaDetail.
func SubComputingQuotaDetail(minuend *ComputingQuotaDetail, subtrahend *ComputingQuotaDetail) *ComputingQuotaDetail {
	return &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			QuotaID:          minuend.QuotaComputingItem.QuotaID,
			Priority:         minuend.Priority,
			MachineModel:     minuend.MachineModel,
			AcceleratorCount: minuend.AcceleratorCount - subtrahend.AcceleratorCount,
			CpuCores:         minuend.CpuCores - subtrahend.CpuCores,
			HostMemMiB:       minuend.HostMemMiB - subtrahend.HostMemMiB,
		},
		QuotaOwnerBinding: minuend.QuotaOwnerBinding,
	}
}

// PbQuotaItemToQuotaDetail converts a pbcommon.ComputingQuotaItem to a ComputingQuotaDetail.
func PbQuotaItemToQuotaDetail(quotaItem *pbcommon.ComputingQuotaItem, priority string) *ComputingQuotaDetail {
	replica := quotaItem.Replica
	if quotaItem.Priority != "" {
		priority = quotaItem.Priority
	}
	return &ComputingQuotaDetail{
		QuotaComputingItem: QuotaComputingItem{
			MachineModel:     quotaItem.ComputingResourceSpec.MachineModel,
			CpuCores:         quotaItem.ComputingResourceSpec.CpuCores * replica,
			HostMemMiB:       quotaItem.ComputingResourceSpec.HostMemMib * int64(replica),
			AcceleratorCount: quotaItem.ComputingResourceSpec.AcceleratorCount * replica,
			Priority:         priority,
		},
	}
}

// PbQuotaItemsToQuotaDetails converts a slice of pbcommon.ComputingQuotaItem to a QuotaDetailList.
func PbQuotaItemsToQuotaDetails(quotaItems []*pbcommon.ComputingQuotaItem, priority string) QuotaDetailList {
	quotaDetailListMap := cmap.New[*ComputingQuotaDetail]()
	for _, quotaItem := range quotaItems {
		quotaDetail := PbQuotaItemToQuotaDetail(quotaItem, priority)
		machineModel := quotaItem.ComputingResourceSpec.MachineModel
		if originalQuotaDetail, ok := quotaDetailListMap.Get(machineModel); ok {
			quotaDetail.Add(originalQuotaDetail)
		}
		quotaDetailListMap.Set(machineModel, quotaDetail)
	}
	return func() QuotaDetailList {
		result := make(QuotaDetailList, 0, quotaDetailListMap.Count())
		for _, v := range quotaDetailListMap.Items() {
			result = append(result, v)
		}
		return result
	}()
}

// QuotaDetailList is a slice of ComputingQuotaDetail, providing methods to convert
type QuotaDetailList []*ComputingQuotaDetail

// ToPriorityComputingResourceMap converts the QuotaDetailList to a map of job priorities to computing resources.
// If multiple quota details have the same priority and machine model, their resources are aggregated (summed).
func (qdl *QuotaDetailList) ToPriorityComputingResourceMap() PriorityComputingQuotaMap {
	par := make(PriorityComputingQuotaMap)
	for _, quotaDetail := range *qdl {
		if _, ok := par[quotaDetail.Priority]; !ok {
			par[quotaDetail.Priority] = make(ComputingQuotaMap)
		}
		par[quotaDetail.Priority][quotaDetail.MachineModel] = quotaDetail
	}
	return par
}

// GroupQuotaItemByQuotaID group quota item by quotaID
func GroupQuotaItemByQuotaID(items QuotaDetailList) map[types.QuotaID]QuotaDetailList {
	groups := make(map[types.QuotaID]QuotaDetailList, len(items))
	for _, item := range items {
		groups[item.QuotaComputingItem.QuotaID] = append(groups[item.QuotaComputingItem.QuotaID], item)
	}
	return groups
}

// GroupQuotaItemByEntityType group quota item by quotaID first and then by entity type
func GroupQuotaItemByEntityType(items QuotaDetailList) map[string]map[types.QuotaID]QuotaDetailList {
	reply := make(map[string]map[types.QuotaID]QuotaDetailList, 4)
	for _, item := range items {
		entityType := item.OwnerType
		if _, ok := reply[entityType]; !ok {
			reply[entityType] = make(map[types.QuotaID]QuotaDetailList, len(items))
		}
		reply[entityType][item.QuotaComputingItem.QuotaID] = append(reply[entityType][item.QuotaComputingItem.QuotaID],
			item)
	}
	return reply
}

// ComputingQuotaItemList is a slice of QuotaComputingItem, providing methods to convert
type ComputingQuotaItemList []*QuotaComputingItem

// ToPriorityComputingResourceMap converts the ComputingQuotaItemList to a map of pbcenter.QuotaComputingItem.
func (qil *ComputingQuotaItemList) ToPriorityComputingResourceMap() PriorityComputingQuotaMap {
	par := make(PriorityComputingQuotaMap)
	for _, item := range *qil {
		if _, ok := par[item.Priority]; !ok {
			par[item.Priority] = make(ComputingQuotaMap)
		}
		par[item.Priority][item.MachineModel] = &ComputingQuotaDetail{
			QuotaComputingItem: *item,
		}
	}
	return par
}
