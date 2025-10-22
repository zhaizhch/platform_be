package qmclient

import (
	"context"

	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
)

// Fake is a constant that determines whether to use fake responses
// When set to true, the functions will return fake responses instead of making actual gRPC calls
var Fake = true

// PreCheckJobQuota pre-checks job quota by calling the quota manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - queueID: the ID of the queue where the job will be scheduled
//   - quotaItems: list of computing quota items requested by the job
//   - quotaManagerClient: quota manager service client
//
// Returns:
//   - *qmpb.PrecheckResponse: response from the quota manager service
//   - error: any error that occurred during the operation
func PreCheckJobQuota(
	ctx context.Context,
	h *commonpb.Header,
	queueID string,
	quotaItems []*commonpb.ComputingQuotaItem,
	quotaManagerClient qmpb.QuotaManagerServiceClient,
) (*qmpb.PrecheckResponse, error) {
	// If Fake is true, return a fake response
	if Fake {
		return &qmpb.PrecheckResponse{
			Pass:    true,
			Message: "Fake quota pre-check passed",
		}, nil
	}

	// Prepare the request
	request := &qmpb.PreCheckQuotaRequest{
		Header: h,
		JobQuotaDetail: &commonpb.JobQuotaRequestDetail{
			QueueId:    queueID,
			QuotaItems: quotaItems,
		},
	}

	// Call the PreCheckJobQuota RPC method
	response, err := quotaManagerClient.PreCheckJobQuota(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// PutStorageQuotaUsage updates storage quota usage by calling the quota manager service
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - storageQuotaUsageList: list of storage quota usage information
//   - quotaManagerClient: quota manager service client
//
// Returns:
//   - *qmpb.StorageQuotaResponse: response from the quota manager service
//   - error: any error that occurred during the operation
func PutStorageQuotaUsage(
	ctx context.Context,
	h *commonpb.Header,
	storageQuotaUsageList []*commonpb.StorageQuotaUsage,
	quotaManagerClient qmpb.QuotaManagerServiceClient,
) (*qmpb.StorageQuotaResponse, error) {
	// If Fake is true, return a fake response
	if Fake {
		// Create fake response items based on the input storageQuotaUsageList
		items := make([]*qmpb.StorageQuotaResponseDetail, len(storageQuotaUsageList))
		for i, usage := range storageQuotaUsageList {
			items[i] = &qmpb.StorageQuotaResponseDetail{
				AssetId: usage.AssetId,
				Pass:    true,
				Message: "Fake quota check passed",
			}
		}

		return &qmpb.StorageQuotaResponse{
			Items: items,
		}, nil
	}

	// Prepare the request
	request := &qmpb.StorageQuotaUsageRequest{
		Header:                h,
		StorageQuotaUsageList: storageQuotaUsageList,
	}

	// Call the PutStorageQuotaUsage RPC method
	response, err := quotaManagerClient.PutStorageQuotaUsage(ctx, request)
	if err != nil {
		return nil, err
	}

	return response, nil
}
