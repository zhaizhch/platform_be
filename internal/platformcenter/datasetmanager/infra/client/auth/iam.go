// Package auth provides authentication and authorization utilities for dataset management operations.
package auth

import (
	"context"
	"fmt"

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"
	projectAPI "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// CheckPreprocessPermission checks if user has permission to view project metadata
func CheckPreprocessPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	projectID types.UUID,
	inManagementMode bool,
	authCode platformapi.PlatformPermission,
	failOnNonActive bool,
) (bool, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Checking project view permission for user %d on project %s", userID, projectID.String())

	// Construct permission verification request
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "project",
				ID:   projectID,
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[authCode],
			},
		},
	}

	// Verify permissions
	hasPermission, lackedItems, err := internalapi.VerifyPermissions(
		db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	if err != nil {
		logger.Errorf(
			"Failed to verify project view permission for user %d on project %s: %v",
			userID,
			projectID.String(),
			err,
		)
		return hasPermission, fmt.Errorf("failed to verify project view permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks project view permission on project %s", userID, projectID.String())
		// Log details about what permissions are missing
		for _, item := range lackedItems {
			logger.Infof(
				"User %d lacks permissions %v on %s %v",
				userID,
				item.PermissionNames,
				item.OrgUnit.Type,
				item.OrgUnit.ID,
			)
		}
		return hasPermission, fmt.Errorf("failed to verify project view permission: %w", err)
	}

	logger.Infof("User %d has project view permission on project %s", userID, projectID.String())
	return hasPermission, nil
}

// CheckProjectViewPermission checks if user has permission to view project metadata
func CheckProjectViewPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	projectID types.UUID,
	inManagementMode, failOnNonActive bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Checking project view permission for user %d on project %s", userID, projectID.String())

	// Construct permission verification request
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "project",
				ID:   projectID,
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionViewProjectMeta],
			},
		},
	}

	// Verify permissions
	hasPermission, lackedItems, err := internalapi.VerifyPermissions(
		db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	if err != nil {
		logger.Errorf(
			"Failed to verify project view permission for user %d on project %s: %v",
			userID,
			projectID.String(),
			err,
		)
		return fmt.Errorf("failed to verify project view permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks project view permission on project %s", userID, projectID.String())
		// Log details about what permissions are missing
		for _, item := range lackedItems {
			logger.Infof(
				"User %d lacks permissions %v on %s %v",
				userID,
				item.PermissionNames,
				item.OrgUnit.Type,
				item.OrgUnit.ID,
			)
		}
		return api.ErrPermissionDenied
	}

	logger.Infof("User %d has project view permission on project %s", userID, projectID.String())
	return nil
}

// CheckDatasetOperationPermission checks if user has permission to operate on a dataset based on header information
func CheckDatasetOperationPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	organizationID types.UUID,
	projectID types.UUID,
	inManagementMode, failOnNonActive bool,
) error {
	// Check permissions based on the level (project, organization, or platform)
	if !projectID.IsEmpty() {
		return checkProjectLevelPermission(ctx, db, userID, projectID, inManagementMode, failOnNonActive)
	}

	if !organizationID.IsEmpty() {
		return checkOrganizationLevelPermission(ctx, db, userID, organizationID, inManagementMode, failOnNonActive)
	}

	return checkPlatformLevelPermission(ctx, db, userID, inManagementMode, failOnNonActive)
}

// checkProjectLevelPermission checks project level permissions
func checkProjectLevelPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	projectID types.UUID,
	inManagementMode, failOnNonActive bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Checking project level permission for user %d, project %s, management mode %t",
		userID,
		projectID.String(),
		inManagementMode,
	)

	var permissionID int64
	if inManagementMode {
		// In management mode, require ModifySharedDatasetMeta permission
		permissionID = platformapi.PermissionIDMap[platformapi.PermissionModifySharedDatasetMeta]
		logger.Debugf("Checking ModifySharedDatasetMeta permission for user %d in management mode", userID)
	} else {
		// Not in management mode, require ViewProjectMeta permission
		permissionID = platformapi.PermissionIDMap[platformapi.PermissionViewProjectMeta]
		logger.Debugf("Checking ViewProjectMeta permission for user %d in non-management mode", userID)
	}

	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "project",
				ID:   projectID,
			},
			PermissionIDs: []int64{permissionID},
		},
	}

	hasPermission, lackedItems, err := internalapi.VerifyPermissions(
		db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	if err != nil {
		logger.Errorf(
			"Failed to verify project level permission for user %d on project %s: %v",
			userID,
			projectID.String(),
			err,
		)
		return fmt.Errorf("failed to verify project level permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks required permission on project %s", userID, projectID.String())
		for _, item := range lackedItems {
			logger.Infof(
				"User %d lacks permissions %v on %s %v",
				userID,
				item.PermissionNames,
				item.OrgUnit.Type,
				item.OrgUnit.ID,
			)
		}
		return api.ErrPermissionDenied
	}

	logger.Infof("User %d has required project level permission on project %s", userID, projectID.String())
	return nil
}

// checkOrganizationLevelPermission checks organization level permissions
func checkOrganizationLevelPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	organizationID types.UUID,
	inManagementMode, failOnNonActive bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"Checking organization level permission for user %d, organization %s",
		userID,
		organizationID.String(),
	)

	// For organization level, always require ModifySharedDatasetMeta permission
	permissionID := platformapi.PermissionIDMap[platformapi.PermissionModifySharedDatasetMeta]
	logger.Debugf("Checking ModifySharedDatasetMeta permission for user %d at organization level", userID)

	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "organization",
				ID:   organizationID,
			},
			PermissionIDs: []int64{permissionID},
		},
	}

	hasPermission, lackedItems, err := internalapi.VerifyPermissions(
		db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	if err != nil {
		logger.Errorf(
			"Failed to verify organization level permission for user %d on organization %s: %v",
			userID,
			organizationID.String(),
			err,
		)
		return fmt.Errorf("failed to verify organization level permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks required permission on organization %s", userID, organizationID.String())
		for _, item := range lackedItems {
			logger.Infof(
				"User %d lacks permissions %v on %s %v",
				userID,
				item.PermissionNames,
				item.OrgUnit.Type,
				item.OrgUnit.ID,
			)
		}
		return api.ErrPermissionDenied
	}

	logger.Infof(
		"User %d has required organization level permission on organization %s",
		userID,
		organizationID.String(),
	)
	return nil
}

// checkPlatformLevelPermission checks platform level permissions
func checkPlatformLevelPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	inManagementMode, failOnNonActive bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Checking platform level permission for user %d", userID)

	// For platform level, require ModifySharedDatasetMeta permission
	permissionID := platformapi.PermissionIDMap[platformapi.PermissionModifySharedDatasetMeta]
	logger.Debugf("Checking ModifySharedDatasetMeta permission for user %d at platform level", userID)

	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: "platform",
				ID:   platformapi.GetPlatformID(),
			},
			PermissionIDs: []int64{permissionID},
		},
	}

	hasPermission, lackedItems, err := internalapi.VerifyPermissions(
		db,
		userID,
		permissions,
		inManagementMode,
		failOnNonActive,
	)
	if err != nil {
		logger.Errorf("Failed to verify platform level permission for user %d: %v", userID, err)
		return fmt.Errorf("failed to verify platform level permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks required permission at platform level", userID)
		for _, item := range lackedItems {
			logger.Infof(
				"User %d lacks permissions %v on %s %v",
				userID,
				item.PermissionNames,
				item.OrgUnit.Type,
				item.OrgUnit.ID,
			)
		}
		return api.ErrPermissionDenied
	}

	logger.Infof("User %d has required platform level permission", userID)
	return nil
}

// CheckViewSharedDatasetPermission checks if user has ViewSharedModel permission for the specified org unit
func CheckViewSharedDatasetPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	orgUnitType string,
	orgUnitID types.UUID,
	mgmtMode bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Checking shared dataset permission for user %d on %s %s", userID, orgUnitType, orgUnitID.String())

	// Construct permission verification request
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionViewSharedDataset],
			},
		},
	}

	// Verify permissions
	hasPermission, lackedItems, err := internalapi.VerifyPermissions(db, userID, permissions, mgmtMode, false)
	if err != nil {
		logger.Errorf(
			"Failed to verify shared dataset permission for user %d on %s %s: %v",
			userID,
			orgUnitType,
			orgUnitID.String(),
			err,
		)
		return fmt.Errorf("failed to verify shared model permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks shared dataset permission on %s %s", userID, orgUnitType, orgUnitID.String())
		// Log details about what permissions are missing
		for _, item := range lackedItems {
			logger.Infof(
				"User %d lacks permissions %v on %s %v",
				userID,
				item.PermissionNames,
				item.OrgUnit.Type,
				item.OrgUnit.ID,
			)
		}
		return platformapi.ErrPermissionDenied
	}

	logger.Infof("User %d has shared dataset permission on %s %s", userID, orgUnitType, orgUnitID.String())
	return nil
}

// GetNamesByUserIDs 根据用户ID列表获取用户名称
func GetNamesByUserIDs(ctx context.Context, db *gorm.DB, userIDs []int64) (names map[int64]string, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Fetch names on User IDs: %v", userIDs)
	result, err := internalapi.GetUsersSimplifiedInfo(db, userIDs, false)
	if err != nil {
		logger.Errorf("Failed to fetch names on User: %v", err)
		return nil, err
	}

	names = make(map[int64]string)
	for _, user := range result {
		names[user.ID] = user.DisplayName
	}
	return names, err
}

// GetParentInfoByIDs 根据ID列表获取父级信息
// 组织/项目/队列的父级信息
func GetParentInfoByIDs(ctx context.Context,
	db *gorm.DB,
	orgUnits []*projectAPI.OrgUnit,
) (orgUnitMap map[string]*projectAPI.OrgUnitInTree, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Fetch parent info for org units: %v", orgUnits)

	// Call the internal API to get org units with their parent information
	// Using 'true' for the 'withParent' parameter to include parent information
	orgUnitMap, badIDs, err := projectAPI.GetOrgUnitsWithIDs(db, orgUnits, true)
	if err != nil {
		logger.Errorf("Failed to fetch parent info for org units: %v, error: %v", orgUnits, err)
		return nil, fmt.Errorf("failed to fetch parent info: %w", err)
	}

	// Log any bad IDs that couldn't be found
	if len(badIDs) > 0 {
		logger.Warnf("Some org units could not be found: %v", badIDs)
	}

	return orgUnitMap, nil
}

// GetNamesByTypeIDs 根据TypeID列表获取Type名称
// 组织/项目/队列
func GetNamesByTypeIDs(ctx context.Context,
	db *gorm.DB,
	orgUnits []*projectAPI.OrgUnit,
) (orgUnitMap map[string]*projectAPI.OrgUnitInTree, err error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Fetch names on User IDs: %v", orgUnits)
	nameMap, _, err := projectAPI.GetOrgUnitsWithIDs(db, orgUnits, false)
	if err != nil {
		logger.Errorf("Failed to fetch names on User: %v", err)
		return nil, err
	}

	if len(nameMap) == 0 {
		return nil, fmt.Errorf("no names found")
	}

	return nameMap, err
}

// GetUsersSimplifiedInfo gets simplified user information for a list of user IDs
func GetUsersSimplifiedInfo(
	ctx context.Context,
	db *gorm.DB,
	userIDs []int64,
) (map[int64]*platformapi.SimplifiedUserInfo, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Getting simplified user info for %d users", len(userIDs))

	userInfo, err := internalapi.GetUsersSimplifiedInfo(db, userIDs, false)
	if err != nil {
		logger.Errorf("Failed to get simplified user info for %d users: %v", len(userIDs), err)
		return nil, fmt.Errorf("failed to get users simplified info: %w", err)
	}

	logger.Debugf("Successfully retrieved simplified user info for %d users", len(userInfo))
	return userInfo, nil
}

// CheckQueueWithParentID QueueManager 获取队列和项目关系
// 创建使用
func CheckQueueWithParentID(
	ctx context.Context,
	db *gorm.DB,
	projectID types.UUID,
	queueID types.UUID,
) (string, error) {
	if db == nil || queueID.IsEmpty() {
		return "", fmt.Errorf("input parameters are invalid")
	}
	logger := trace.GetLogger(ctx)
	logger.Debugf("[ProjectManager] fetch Queue %s information", queueID)

	orgUnitMap, badIDs, err := projectAPI.GetOrgUnitsWithIDs(db, []*projectAPI.OrgUnit{
		{
			Type: types.QueueLevel,
			ID:   queueID,
		},
	}, true)
	if err != nil {
		logger.Errorf("[ProjectManager] failed to fetch Queue %s information: %v", queueID, err)
		return "", fmt.Errorf("queue %s not available: %w", queueID, err)
	}

	if len(orgUnitMap) == 0 {
		return "", fmt.Errorf("queue %s not found, badIDs: %v", queueID, badIDs)
	}

	orgUnit := orgUnitMap[queueID.String()]
	if orgUnit.Parent == nil || orgUnit.Parent.ID != projectID {
		return "", fmt.Errorf("queue %s has no parent or parent is not project %s", queueID, projectID)
	}

	logger.Debugf("[ProjectManager] fetch Queue %s information: %s", queueID, orgUnit.Name)
	return orgUnit.Name, nil // Return the name of the queue organization unit
}

// BuildQueuePermissionItem builds a VerifyPermissionItem for queue quota permission check.
// It returns the appropriate permission item based on the priority level:
// - High priority: PermissionUseQueueHighPriorityQuota
// - Other priorities: PermissionUseQueueQuota
func BuildQueuePermissionItem(queueID types.UUID, priority string) internalapi.VerifyPermissionItem {
	var queueAuthCode platformapi.PlatformPermission
	if priority == types.High {
		queueAuthCode = platformapi.PermissionUseQueueHighPriorityQuota
	} else {
		queueAuthCode = platformapi.PermissionUseQueueQuota
	}

	return internalapi.VerifyPermissionItem{
		OrgUnit: projectAPI.OrgUnit{
			Type: types.QueueLevel,
			ID:   queueID,
		},
		PermissionIDs: []int64{
			platformapi.PermissionIDMap[queueAuthCode],
		},
	}
}

// CheckManagementPermissions checks if user has the specified project permission and optional additional permissions.
// This is used for operations that require both project-level and resource-level permissions.
// Parameters:
//   - db: database connection
//   - header: request header containing user and project info
//   - userAuthCode: the project-level permission to check
//   - otherPermission: optional additional permission to check (e.g., queue quota permission)
//   - needFrozenState: whether to check if the project is frozen
//
// Returns:
//   - bool: whether the user has all required permissions
//   - error: error if permission verification fails
func CheckManagementPermissions(
	db *gorm.DB,
	header *pbcommon.Header,
	userAuthCode platformapi.PlatformPermission,
	otherPermission *internalapi.VerifyPermissionItem,
	needFrozenState bool,
) (bool, error) {
	permissionList := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: types.ProjectLevel,
				ID:   types.MustParseUUID(header.GetContext().GetProjectId()),
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[userAuthCode],
			},
		},
	}
	if otherPermission != nil {
		permissionList = append(permissionList, *otherPermission)
	}

	// Verify permissions
	pass, lacks, err := internalapi.VerifyPermissions(
		db,
		header.GetUser().GetId(),
		permissionList,
		header.GetContext().GetInManagementMode(),
		needFrozenState,
	)

	logger := trace.GetLogger(context.Background())
	logger.Info("CheckManagementPermissions",
		zap.Any("permissionList", permissionList),
		zap.Any("pass", pass),
		zap.Any("lacks", lacks),
		zap.Any("err", err),
	)
	return pass, err
}

// CheckShareDatasetPermission checks if user has CreateSharedDataset permission for the specified target org unit
// based on the owner type (project, organization, or platform)
func CheckShareDatasetPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	ownerType types.OwnerType,
	targetOrgUnitID types.UUID,
	mgmtMode bool,
	failOnNonActive bool,
) error {
	logger := trace.GetLogger(ctx)

	var orgUnitType string
	var orgUnitID types.UUID

	// Determine the org unit type and ID based on owner type
	switch ownerType {
	case types.OwnerTypeProject:
		orgUnitType = "project"
		orgUnitID = targetOrgUnitID
		logger.Infof("Checking CreateSharedDataset permission for user %d on project %s", userID, orgUnitID.String())
	case types.OwnerTypeOrganization:
		orgUnitType = "organization"
		orgUnitID = targetOrgUnitID
		logger.Infof(
			"Checking CreateSharedDataset permission for user %d on organization %s",
			userID,
			orgUnitID.String(),
		)
	case types.OwnerTypePlatform:
		orgUnitType = "platform"
		orgUnitID = platformapi.GetPlatformID()
		logger.Infof("Checking CreateSharedDataset permission for user %d on platform", userID)
	default:
		return fmt.Errorf("unsupported owner type: %v", ownerType)
	}

	// Construct permission verification request
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionCreateSharedDataset],
			},
		},
	}

	// Verify permissions
	hasPermission, lackedItems, err := internalapi.VerifyPermissions(db, userID, permissions, mgmtMode, failOnNonActive)
	if err != nil {
		logger.Errorf(
			"Failed to verify CreateSharedDataset permission for user %d on %s %s: %v",
			userID,
			orgUnitType,
			orgUnitID.String(),
			err,
		)
		return fmt.Errorf("failed to verify CreateSharedDataset permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks CreateSharedDataset permission on %s %s", userID, orgUnitType, orgUnitID.String())
		// Log details about what permissions are missing
		for _, item := range lackedItems {
			logger.Infof(
				"User %d lacks permissions %v on %s %v",
				userID,
				item.PermissionNames,
				item.OrgUnit.Type,
				item.OrgUnit.ID,
			)
		}
		return platformapi.ErrPermissionDenied
	}

	logger.Infof("User %d has CreateSharedDataset permission on %s %s", userID, orgUnitType, orgUnitID.String())
	return nil
}

// GetUserVisibleProjects gets all projects that the user has ViewProjectMeta permission on
func GetUserVisibleProjects(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	permission platformapi.PlatformPermission,
	inManagementMode bool,
) (types.UUIDList, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Getting visible projects for user %d", userID)

	// Get org units where user has ViewProjectMeta permission
	orgUnits, err := internalapi.GetOrgUnitsUserHasPermission(
		db,
		userID,
		platformapi.PermissionIDMap[permission],
		inManagementMode,
		false,
	)
	if err != nil {
		logger.Errorf("Failed to get org units with ViewProjectMeta permission for user %d: %v", userID, err)
		return nil, fmt.Errorf("failed to get org units with permission: %w", err)
	}

	// Filter to only include projects
	projectIDs := types.NewUUIDList(0)
	for _, orgUnit := range orgUnits {
		if orgUnit != nil && orgUnit.Type == types.ProjectLevel {
			projectIDs = append(projectIDs, orgUnit.ID)
		}
	}

	logger.Debugf("Found %d visible projects for user %d", len(projectIDs), userID)
	return projectIDs, nil
}

// GetUserVisibleOrganizations gets all organizations that the user has ViewOrganizationMeta permission on
func GetUserVisibleOrganizations(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	inManagementMode bool,
) (types.UUIDList, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Getting visible organizations for user %d", userID)

	// Get org units where user has ViewOrganizationMeta permission
	orgUnits, err := internalapi.GetOrgUnitsUserHasPermission(
		db,
		userID,
		platformapi.PermissionIDMap[platformapi.PermissionViewOrganizationMeta],
		inManagementMode,
		false,
	)
	if err != nil {
		logger.Errorf("Failed to get org units with ViewOrganizationMeta permission for user %d: %v", userID, err)
		return nil, fmt.Errorf("failed to get org units with permission: %w", err)
	}

	// Filter to only include organizations
	organizationIDs := types.NewUUIDList(0)
	for _, orgUnit := range orgUnits {
		if orgUnit != nil && orgUnit.Type == types.OrganizationLevel {
			organizationIDs = append(organizationIDs, orgUnit.ID)
		}
	}

	logger.Debugf("Found %d visible organizations for user %d", len(organizationIDs), userID)
	return organizationIDs, nil
}

// GetProjectIDsByOrganization gets all project IDs under the specified organization (excluding soft-deleted projects)
func GetProjectIDsByOrganization(
	ctx context.Context,
	db *gorm.DB,
	organizationID types.UUID,
) (types.UUIDList, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Getting project IDs for organization %s", organizationID.String())

	// Get project IDs from projectmanager internal API
	projectIDMap, err := projectAPI.GetProjectIDsByOrganization(ctx, db, organizationID)
	if err != nil {
		logger.Errorf("Failed to get project IDs for organization %s: %v", organizationID.String(), err)
		return nil, fmt.Errorf("failed to get project IDs for organization: %w", err)
	}

	// Convert map to slice
	projectIDs := make(types.UUIDList, 0, len(projectIDMap))
	for projectID := range projectIDMap {
		projectIDs = append(projectIDs, projectID)
	}

	logger.Debugf("Found %d projects in organization %s", len(projectIDs), organizationID.String())
	return projectIDs, nil
}
