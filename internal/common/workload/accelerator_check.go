// Package workload provides utility functions for checking workload resource requirements.
package workload

import (
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// AcceleratorCheck checks if a training workload requests GPU accelerators.
// trainDetail.RuntimeConfig.ResourceGroups is a map of role -> ComputingQuotaItem.
// Returns true if any role requests at least one accelerator card.
func AcceleratorCheck(resourceGroups map[string]*commonpb.ComputingQuotaItem) bool {
	if resourceGroups == nil {
		return false
	}

	for _, quotaItem := range resourceGroups {
		if quotaItem != nil && quotaItem.GetComputingResourceSpec() != nil {
			if quotaItem.GetComputingResourceSpec().GetAcceleratorCount() > 0 {
				return true
			}
		}
	}
	return false
}

// AcceleratorCheckByRole checks if a specific role in the workload requests GPU accelerators.
// trainDetail.RuntimeConfig.ResourceGroups is a map of role -> ComputingQuotaItem.
// Returns true if the specified role requests at least one accelerator card.
func AcceleratorCheckByRole(resourceGroups map[string]*commonpb.ComputingQuotaItem, role string) bool {
	if resourceGroups == nil {
		return false
	}

	quotaItem, exists := resourceGroups[role]
	if !exists || quotaItem == nil {
		return false
	}

	if quotaItem.GetComputingResourceSpec() == nil {
		return false
	}

	return quotaItem.GetComputingResourceSpec().GetAcceleratorCount() > 0
}
