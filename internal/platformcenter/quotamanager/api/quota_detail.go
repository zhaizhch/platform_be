package api

// ComputingQuotaDetail represents detailed information about computing quotas,
// including the specific quota item and its owner binding.
type ComputingQuotaDetail struct {
	QuotaComputingItem
	QuotaOwnerBinding //nolint:govet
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

// QuotaDetailList is a slice of ComputingQuotaDetail, providing methods to convert
type QuotaDetailList []*ComputingQuotaDetail

// ToPriorityComputingResourceMap converts the QuotaDetailList to a map of job priorities to computing resources.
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
