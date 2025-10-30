// Package computingquotacache computing quota related cache
package computingquotacache

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// ConsumerInfo basic info of quota consumer，only used for cache
type ConsumerInfo struct {
	// Priority string
	Priority types.JobPriority
	// ConsumerID id of consumer, job/ws etc.
	ConsumerID types.UUID
	// QuotaID quota id
	QuotaID types.QuotaID
	// AggregatedRequestedResources requested resources aggregated by accelerator
	AggregatedRequestedResources []*api.ComputingQuotaDetail
	// RawRequestResources raw request resources
	RawRequestResources *pbcommon.JobQuotaRequestDetail
}

// CalculateComputingQuota calculate resource stats grouped by machine model
func (info *ConsumerInfo) CalculateComputingQuota() api.ComputingQuotaMap {
	res := make(api.ComputingQuotaMap)
	if info == nil || len(info.AggregatedRequestedResources) == 0 {
		return res
	}
	for _, resource := range info.AggregatedRequestedResources {
		if _, exists := res[resource.MachineModel]; !exists {
			res[resource.MachineModel] = api.NewQuotaDetailByMachineModelAndPriority(
				resource.MachineModel,
				resource.Priority,
			)
		}
		res[resource.MachineModel].Add(resource)
	}
	return res
}

// PbJobRequestToConsumerInfo convert pb.JobQuotaRequestDetail to *ConsumerInfo
func PbJobRequestToConsumerInfo(req *pbcommon.JobQuotaRequestDetail, quotaID types.UUID) *ConsumerInfo {
	if req == nil {
		return nil
	}
	priority := req.Priority
	if len(req.QuotaItems) > 0 && req.QuotaItems[0].Priority != "" {
		priority = req.QuotaItems[0].Priority
	}
	return &ConsumerInfo{
		Priority:                     priority,
		ConsumerID:                   types.MustParseUUIDContainEmptyStr(req.JobId),
		QuotaID:                      quotaID,
		AggregatedRequestedResources: api.PbQuotaItemsToQuotaDetails(req.QuotaItems, priority),
		RawRequestResources:          req,
	}
}

// ConsumerID consumer-id
type ConsumerID = types.UUID
