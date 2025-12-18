// Package business provides shared utility functions for dataset management business logic.
package business

import (
	"context"
	"fmt"
	"strconv"

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/auth"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"gorm.io/gorm"
)

// CheckDatasetOwnership checks if the dataset ownership matches the header information
// based on the dataset owner type
func CheckDatasetOwnership(
	header *pbcommon.Header,
	dataset *api.Dataset,
) error {
	// Extract organization and project IDs from header
	_, organizationID, projectID, _ := types.GetHeaderInfo(header)

	// Check if dataset ownership matches header information based on dataset owner type
	switch dataset.OwnerType {
	case types.OwnerTypePlatform:
		// For platform shared datasets, both organization ID and project ID in header should be empty
		if !organizationID.IsEmpty() || !projectID.IsEmpty() {
			return NewErrPermissionDenied("dataset ownership mismatch for platform shared dataset", dataset.ID.String())
		}
	case types.OwnerTypeOrganization:
		// For organization shared datasets, header organization ID must match dataset's organization ID
		// and project ID in header should be empty
		if organizationID.IsEmpty() || dataset.OrganizationID != organizationID || !projectID.IsEmpty() {
			return NewErrPermissionDenied(
				"dataset ownership mismatch for organization shared dataset",
				dataset.ID.String(),
			)
		}
	case types.OwnerTypeProject, types.OwnerTypeUser:
		// For project shared and private datasets, header project ID must match dataset's project ID
		if projectID.IsEmpty() || dataset.ProjectID != projectID {
			return NewErrPermissionDenied("dataset ownership mismatch for project or user dataset", dataset.ID.String())
		}
	}

	return nil
}

// CheckGetDatasetPermission checks if the user has permission to access the dataset based on its ownership type
// This is a shared utility function that can be used by dataset manager
func CheckGetDatasetPermission(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	dataset *api.Dataset,
) error {
	// Get context from ctx to extract user info
	traceInfo, ok := trace.GetTraceInfo(ctx)
	if !ok {
		return NewErrInternal(fmt.Errorf("failed to get trace info from context"))
	}

	userID := traceInfo.User

	// Check permissions based on dataset ownership type
	switch dataset.OwnerType {
	case types.OwnerTypeOrganization:
		return auth.CheckViewSharedDatasetPermission(
			ctx,
			db,
			userID,
			"organization",
			dataset.OrganizationID,
			header.GetContext().GetInManagementMode(),
		)
	case types.OwnerTypeProject:
		return auth.CheckViewSharedDatasetPermission(
			ctx,
			db,
			userID,
			"project",
			dataset.ProjectID,
			header.GetContext().GetInManagementMode(),
		)
	case types.OwnerTypeUser:
		return checkPersonalDatasetPermission(ctx, db, userID, dataset, header)
	case types.OwnerTypePlatform:
		// For platform shared datasets (OwnerTypePlatform), no additional permission check needed
		return nil
	default:
		return platformapi.ErrPermissionDenied
	}
}

// checkPersonalDatasetPermission checks permission for personal datasets
func checkPersonalDatasetPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	dataset *api.Dataset,
	header *pbcommon.Header,
) error {
	// Condition 1: User is owner AND has ViewProjectMeta permission
	if dataset.OwnerID == userID {
		err := auth.CheckProjectViewPermission(
			ctx,
			db,
			userID,
			dataset.ProjectID,
			header.GetContext().GetInManagementMode(),
			false,
		)
		if err == nil {
			return nil
		}
	}

	// Condition 2: User has PermissionViewUserDataset permission
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: types.ProjectLevel,
				ID:   dataset.ProjectID,
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionViewUserDataset],
			},
		},
	}

	hasPermission, _, err := internalapi.VerifyPermissions(
		db,
		userID,
		permissions,
		header.GetContext().GetInManagementMode(),
		false,
	)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to verify view user dataset permission: %w", err))
	}

	if hasPermission {
		return nil
	}

	return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
}

// CheckDeleteDatasetPermission checks if the user has permission to delete the dataset based on its ownership type
// This is a shared utility function that can be used by dataset manager
func CheckDeleteDatasetPermission(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	dataset *api.Dataset,
) error {
	// Get context from ctx to extract user info
	traceInfo, ok := trace.GetTraceInfo(ctx)
	if !ok {
		return NewErrInternal(fmt.Errorf("failed to get trace info from context"))
	}

	userID := traceInfo.User
	inManagementMode := header.GetContext().GetInManagementMode()

	// Check permissions based on dataset ownership type
	switch dataset.OwnerType {
	case types.OwnerTypeOrganization:
		return checkDeleteOrganizationDatasetPermission(db, userID, dataset, inManagementMode)
	case types.OwnerTypeProject:
		return checkDeleteProjectDatasetPermission(db, userID, dataset, inManagementMode)
	case types.OwnerTypeUser:
		return checkDeletePersonalDatasetPermission(ctx, db, userID, dataset, inManagementMode, header)
	case types.OwnerTypePlatform:
		return checkDeletePlatformDatasetPermission(db, userID, inManagementMode)
	default:
		return platformapi.ErrPermissionDenied
	}
}

// checkDeleteOrganizationDatasetPermission checks delete permission for organization shared datasets
func checkDeleteOrganizationDatasetPermission(
	db *gorm.DB,
	userID int64,
	dataset *api.Dataset,
	inManagementMode bool,
) error {
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "organization",
				ID:   dataset.OrganizationID,
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionDeleteSharedDataset],
			},
		},
	}

	hasPermission, _, err := internalapi.VerifyPermissions(db, userID, permissions, inManagementMode, false)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to verify organization delete permission: %w", err))
	}
	if !hasPermission {
		return platformapi.ErrPermissionDenied
	}
	return nil
}

// checkDeleteProjectDatasetPermission checks delete permission for project shared datasets
func checkDeleteProjectDatasetPermission(
	db *gorm.DB,
	userID int64,
	dataset *api.Dataset,
	inManagementMode bool,
) error {
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "project",
				ID:   dataset.ProjectID,
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionDeleteSharedDataset],
			},
		},
	}

	hasPermission, _, err := internalapi.VerifyPermissions(db, userID, permissions, inManagementMode, false)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to verify project delete permission: %w", err))
	}
	if !hasPermission {
		return platformapi.ErrPermissionDenied
	}
	return nil
}

// checkDeletePersonalDatasetPermission checks delete permission for personal datasets
func checkDeletePersonalDatasetPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	dataset *api.Dataset,
	inManagementMode bool,
	header *pbcommon.Header,
) error {
	_ = header
	// First check if user is the owner
	if !inManagementMode && dataset.OwnerID != userID {
		return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
	}

	// Check permissions based on management mode
	if inManagementMode {
		// In management mode, check DeleteSharedDataset permission
		permissions := []internalapi.VerifyPermissionItem{
			{
				OrgUnit: projectAPI.OrgUnit{
					Type: "project",
					ID:   dataset.ProjectID,
				},
				PermissionIDs: []int64{
					platformapi.PermissionIDMap[platformapi.PermissionDeleteSharedDataset],
				},
			},
		}

		hasPermission, _, err := internalapi.VerifyPermissions(db, userID, permissions, inManagementMode, false)
		if err != nil {
			return NewErrInternal(fmt.Errorf("failed to verify admin delete permission: %w", err))
		}
		if !hasPermission {
			return platformapi.ErrPermissionDenied
		}
	} else {
		// Not in management mode, check ViewProjectMeta permission
		return auth.CheckProjectViewPermission(ctx, db, userID, dataset.ProjectID, inManagementMode, false)
	}
	return nil
}

// checkDeletePlatformDatasetPermission checks delete permission for platform shared datasets
func checkDeletePlatformDatasetPermission(
	db *gorm.DB,
	userID int64,
	inManagementMode bool,
) error {
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "platform",
				ID:   types.UUID{}, // Empty UUID for platform level
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionDeleteSharedDataset],
			},
		},
	}

	hasPermission, _, err := internalapi.VerifyPermissions(db, userID, permissions, inManagementMode, false)
	if err != nil {
		return NewErrInternal(fmt.Errorf("failed to verify platform delete permission: %w", err))
	}
	if !hasPermission {
		return platformapi.ErrPermissionDenied
	}
	return nil
}

// CheckBatchGetDatasetsPermissions checks permissions for a list of datasets
// This is a helper function that separates the permission checking logic
func CheckBatchGetDatasetsPermissions(
	ctx context.Context,
	db *gorm.DB,
	header *pbcommon.Header,
	datasets []*api.Dataset,
) error {
	_ = ctx

	userID := header.GetUser().GetId()
	inManagementMode := header.GetContext().GetInManagementMode()

	// Group datasets by ownership type for batch permission checking
	personalDatasets := make([]*api.Dataset, 0)
	checkPermissions := make([]internalapi.VerifyPermissionItem, 0)

	// Process each dataset based on its ownership type
	for _, dataset := range datasets {
		switch dataset.OwnerType {
		case types.OwnerTypeOrganization:
			// For organization shared datasets, check ViewSharedDataset permission
			checkPermissions = append(checkPermissions, internalapi.VerifyPermissionItem{
				OrgUnit: projectAPI.OrgUnit{
					Type: "organization",
					ID:   dataset.OrganizationID,
				},
				PermissionIDs: []int64{
					platformapi.PermissionIDMap[platformapi.PermissionViewSharedDataset],
				},
			})
		case types.OwnerTypeProject:
			// For project shared datasets, check ViewSharedDataset permission
			checkPermissions = append(checkPermissions, internalapi.VerifyPermissionItem{
				OrgUnit: projectAPI.OrgUnit{
					Type: "project",
					ID:   dataset.ProjectID,
				},
				PermissionIDs: []int64{
					platformapi.PermissionIDMap[platformapi.PermissionViewSharedDataset],
				},
			})
		case types.OwnerTypeUser:
			// For personal datasets, we need to check both project permission and ownership
			checkPermissions = append(checkPermissions, internalapi.VerifyPermissionItem{
				OrgUnit: projectAPI.OrgUnit{
					Type: "project",
					ID:   dataset.ProjectID,
				},
				PermissionIDs: []int64{
					platformapi.PermissionIDMap[platformapi.PermissionViewProjectMeta],
				},
			})

			personalDatasets = append(personalDatasets, dataset)
			// OwnerTypePlatform doesn't need permission checking
		case types.OwnerTypePlatform:
			continue
		default:
			// Handle unexpected owner types
			return NewErrInternal(fmt.Errorf("unexpected dataset owner type: %v", dataset.OwnerType))
		}
	}

	// Check personal dataset permissions individually
	for _, dataset := range personalDatasets {
		// First check if user is the owner
		if dataset.OwnerType == types.OwnerTypeUser && dataset.OwnerID != userID {
			return NewErrPermissionDenied("dataset", strconv.FormatInt(userID, 10))
		}
	}

	// Check permissions in batch
	if len(checkPermissions) > 0 {
		hasPermission, lackedItems, err := internalapi.VerifyPermissions(
			db,
			userID,
			checkPermissions,
			inManagementMode,
			false,
		)
		if err != nil {
			return NewErrInternal(fmt.Errorf("failed to verify permissions: %w", err))
		}
		if !hasPermission {
			// Return the first permission error
			if len(lackedItems) > 0 {
				_ = lackedItems[0] // Just to show we're accessing the first item
				return platformapi.ErrPermissionDenied
			}
			return platformapi.ErrPermissionDenied
		}
	}

	return nil
}
