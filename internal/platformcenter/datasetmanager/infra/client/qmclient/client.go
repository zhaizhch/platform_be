package qmclient

import (
	"context"
	"fmt"

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
)

// Fake is a constant that determines whether to use fake responses
// When set to true, the functions will return fake responses instead of making actual gRPC calls
var Fake = false

// // PreCheckJobQuota pre-checks job quota by calling the quota manager service
// // Parameters:
// //   - ctx: context for the operation
// //   - h: header containing user and request context information
// //   - queueID: the ID of the queue where the job will be scheduled
// //   - quotaItems: list of computing quota items requested by the job
// //   - quotaManagerClient: quota manager service client
// //
// // Returns:
// //   - *qmpb.PrecheckResponse: response from the quota manager service
// //   - error: any error that occurred during the operation
// func PreCheckJobQuota(
// 	ctx context.Context,
// 	h *commonpb.Header,
// 	queueID, priority string,
// 	quotaItems []*commonpb.ComputingQuotaItem,
// 	quotaManagerClient qmpb.QuotaManagerServiceClient,
// ) (*qmpb.PrecheckResponse, error) {
// 	// If Fake is true, return a fake response
// 	if Fake {
// 		return &qmpb.PrecheckResponse{
// 			Pass:    true,
// 			Message: "Fake quota pre-check passed",
// 		}, nil
// 	}

// 	// Prepare the request
// 	request := &qmpb.PreCheckQuotaRequest{
// 		Header: h,
// 		JobQuotaDetail: &commonpb.JobQuotaRequestDetail{
// 			QueueId:    queueID,
// 			QuotaItems: quotaItems,
// 			Priority:   priority,
// 		},
// 	}

// 	// Call the PreCheckJobQuota RPC method
// 	response, err := quotaManagerClient.PreCheckJobQuota(ctx, request)
// 	if err != nil {
// 		return nil, err
// 	}

// 	return response, nil
// }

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

// DeductStorageQuota deducts storage quota for a dataset version
// It checks the dataset ownership and constructs the appropriate StorageQuotaUsage structure
func DeductStorageQuota(
	ctx context.Context,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	sizeBytes int64,
	quotaManagerClient qmpb.QuotaManagerServiceClient,
) error {
	// Create a fake header for the quota call (add apikey/service token)
	header := &commonpb.Header{}

	// Prepare storage quota usage list based on ownership type
	var storageQuotaUsageList []*commonpb.StorageQuotaUsage

	// Check if it's a user private dataset
	if dataset.OwnerType == types.OwnerTypeUser {
		// For user private data, use StorageQuotaUsage_UserInfo
		storageQuotaUsageList = []*commonpb.StorageQuotaUsage{
			{
				EntityOrUserInfo: &commonpb.StorageQuotaUsage_UserInfo{
					UserInfo: &commonpb.UserStorageInfo{
						UserId:    dataset.OwnerID,
						ProjectId: dataset.ProjectID.String(),
					},
				},
				AssetType:  "data",
				AssetId:    version.ID.String(),
				UsageBytes: sizeBytes, // Positive value to deduct quota
				Enforce:    true,
				Precheck:   false,
			},
		}
	} else {
		// For shared data (platform, organization, project), use StorageQuotaUsage_EntityId
		entityID, err := getEntityIDForOwnerType(dataset)
		if err != nil {
			return fmt.Errorf("failed to get entity ID for owner type: %w", err)
		}

		storageQuotaUsageList = []*commonpb.StorageQuotaUsage{
			{
				EntityOrUserInfo: &commonpb.StorageQuotaUsage_EntityId{
					EntityId: entityID,
				},
				AssetType:  "data",
				AssetId:    version.ID.String(),
				UsageBytes: sizeBytes, // Positive value to deduct quota
				Enforce:    true,
				Precheck:   false,
			},
		}
	}

	// Call quota manager to deduct storage quota usage
	response, err := PutStorageQuotaUsage(ctx, header, storageQuotaUsageList, quotaManagerClient)
	if err != nil {
		return fmt.Errorf("failed to deduct storage quota: %w", err)
	}

	// Check if the quota deduction was successful
	if len(response.Items) > 0 {
		for _, item := range response.Items {
			if !item.Pass {
				return fmt.Errorf("quota deduction failed for asset %s: %s", item.AssetId, item.Message)
			}
		}
	}

	return nil
}

// getEntityIDForOwnerType gets the appropriate entity ID based on the owner type
func getEntityIDForOwnerType(dataset *api.Dataset) (string, error) {
	switch dataset.OwnerType {
	case types.OwnerTypeProject:
		return dataset.ProjectID.String(), nil
	case types.OwnerTypeOrganization:
		return dataset.OrganizationID.String(), nil
	case types.OwnerTypePlatform:
		return platformapi.GetPlatformID().String(), nil
	default:
		return "", fmt.Errorf("unsupported owner type: %v", dataset.OwnerType)
	}
}
