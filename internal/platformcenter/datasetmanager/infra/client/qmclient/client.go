// Package qmclient provides client functions for interacting with the quota manager service.
package qmclient

import (
	"context"
	"fmt"

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/cache/node"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
)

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
	log := trace.GetLogger(ctx)

	// Debug log to print the storageQuotaUsageList
	log.Debugf("PutStorageQuotaUsage - storageQuotaUsageList: %+v", storageQuotaUsageList)

	// Prepare the request
	request := &qmpb.StorageQuotaUsageRequest{
		Header: &commonpb.Header{
			Token: env.GetServiceTokenWithPrefix(),
		},
		StorageQuotaUsageList: storageQuotaUsageList,
	}

	// Call the PutStorageQuotaUsage RPC method
	return quotaManagerClient.PutStorageQuotaUsage(ctx, request)
}

// DeductStorageQuota deducts storage quota for a dataset version
// It checks the dataset ownership and constructs the appropriate StorageQuotaUsage structure
func DeductStorageQuota(
	ctx context.Context,
	dataset *api.Dataset,
	version *api.DatasetVersion,
	sizeBytes int64,
	quotaManagerClient qmpb.QuotaManagerServiceClient,
	enforce bool,
	precheck bool,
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
				AssetType:  node.AssetTypeData,
				AssetId:    version.ID.String(),
				UsageBytes: sizeBytes, // Positive value to deduct quota
				Enforce:    enforce,
				Precheck:   precheck,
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
				AssetType:  node.AssetTypeData,
				AssetId:    version.ID.String(),
				UsageBytes: sizeBytes, // Positive value to deduct quota
				Enforce:    enforce,
				Precheck:   precheck,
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

// QuotaCheck checks if there is sufficient quota for a given version.
// Parameters:
//   - ctx: context for the operation
//   - h: header containing user and request context information
//   - versionID: the ID of the version for which quota is being checked
//   - size: the size of quota needed
//   - userID: the user ID for quota check
//   - projectID: the project ID for quota check
//   - quotaManagerClient: quota manager service client
//
// Returns:
//   - bool: indicates if there is sufficient quota
//   - error: any error that occurred during the quota check
func QuotaCheck(
	ctx context.Context,
	h *commonpb.Header,
	versionID types.UUID,
	size int64,
	userID int64,
	projectID string,
	quotaManagerClient qmpb.QuotaManagerServiceClient,
) (success bool, err error) {
	log := trace.GetLogger(ctx)

	// Create storage quota usage for precheck (checking without enforcing)
	// Use UserInfo with userId and projectId for precheck
	storageQuotaUsageList := []*commonpb.StorageQuotaUsage{
		{
			EntityOrUserInfo: &commonpb.StorageQuotaUsage_UserInfo{
				UserInfo: &commonpb.UserStorageInfo{
					UserId:    userID,
					ProjectId: projectID,
				},
			},
			AssetType:  node.AssetTypeData,
			AssetId:    versionID.String(),
			UsageBytes: size,
			Enforce:    false,
			Precheck:   true,
		},
	}

	log.Infof(
		"QuotaCheck - userID: %d, projectID: %s, versionID: %s, size: %d",
		userID,
		projectID,
		versionID.String(),
		size,
	)
	h.Token = env.GetServiceTokenWithPrefix()
	// Call quota manager to check quota
	response, err := PutStorageQuotaUsage(ctx, h, storageQuotaUsageList, quotaManagerClient)
	if err != nil {
		return false, errors.NewRPCErrorf(codes.QuotaCheckErr, "failed to check quota: %v", err)
	}

	// Check if the quota check was successful
	for _, item := range response.Items {
		if !item.Pass {
			return false, errors.NewRPCErrorf(codes.QuotaNotEnough, "quota check failed for asset %s: %s",
				item.AssetId, item.Message)
		}
	}

	return true, nil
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
