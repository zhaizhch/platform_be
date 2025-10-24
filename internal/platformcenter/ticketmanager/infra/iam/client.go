// Package iam provides authentication and authorization utilities for ticket management operations.
<<<<<<< HEAD
package iam

import (
	"context"
	"fmt"

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

	"gorm.io/gorm"
)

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

// CheckTicketProcessPermission checks if user has permission to process tickets
func CheckTicketProcessPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	inManagementMode bool,
	failOnNonActive bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Checking ticket process permission for user %d", userID)

	// Construct permission verification request
	// 管理模式下，只有平台管理员具备查看/处理工单权限
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: platformapi.Platform,
				ID:   platformapi.GetPlatformID(),
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionProcessTicket],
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
		logger.Errorf("Failed to verify ticket process permission for user %d: %v", userID, err)
		return fmt.Errorf("failed to verify ticket process permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks ticket process permission", userID)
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

	logger.Infof("User %d has ticket process permission", userID)
	return nil
}

// GetUserProjectsByPermission gets all projects that the user has the specified permission on
func GetUserProjectsByPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	permission platformapi.PlatformPermission,
	inManagementMode bool,
) (types.UUIDList, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Getting user projects with permission %s for user %d", permission.String(), userID)

	// Get org units where user has the specified permission
	orgUnits, err := internalapi.GetOrgUnitsUserHasPermission(
		db,
		userID,
		platformapi.PermissionIDMap[permission],
		inManagementMode,
	)
	if err != nil {
		logger.Errorf("Failed to get org units with permission %s for user %d: %v", permission.String(), userID, err)
		return nil, fmt.Errorf("failed to get org units with permission: %w", err)
	}

	// Filter to only include projects
	projectIDs := types.NewUUIDList(0)
	for _, orgUnit := range orgUnits {
		if orgUnit != nil && orgUnit.Type == platformapi.Project {
			projectIDs = append(projectIDs, orgUnit.ID)
		}
	}

	logger.Debugf("Found %d projects with permission %s for user %d", len(projectIDs), permission.String(), userID)
	return projectIDs, nil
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

=======
>>>>>>> 8fa53c69 (feat: add dataset auth)
package iam

import (
	"context"
	"fmt"

	platformapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/api"

	"gorm.io/gorm"
)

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

// CheckTicketProcessPermission checks if user has permission to process tickets
func CheckTicketProcessPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	inManagementMode bool,
	failOnNonActive bool,
) error {
	logger := trace.GetLogger(ctx)
	logger.Infof("Checking ticket process permission for user %d", userID)

	// Construct permission verification request
	// 管理模式下，只有平台管理员具备查看/处理工单权限
	permissions := []internalapi.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: platformapi.Platform,
				ID:   platformapi.GetPlatformID(),
			},
			PermissionIDs: []int64{
				platformapi.PermissionIDMap[platformapi.PermissionProcessTicket],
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
		logger.Errorf("Failed to verify ticket process permission for user %d: %v", userID, err)
		return fmt.Errorf("failed to verify ticket process permission: %w", err)
	}

	if !hasPermission {
		logger.Errorf("User %d lacks ticket process permission", userID)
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

	logger.Infof("User %d has ticket process permission", userID)
	return nil
}

// GetUserProjectsByPermission gets all projects that the user has the specified permission on
func GetUserProjectsByPermission(
	ctx context.Context,
	db *gorm.DB,
	userID int64,
	permission platformapi.PlatformPermission,
	inManagementMode bool,
) (types.UUIDList, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("Getting user projects with permission %s for user %d", permission.String(), userID)

	// Get org units where user has the specified permission
	orgUnits, err := internalapi.GetOrgUnitsUserHasPermission(
		db,
		userID,
		platformapi.PermissionIDMap[permission],
		inManagementMode,
	)
	if err != nil {
		logger.Errorf("Failed to get org units with permission %s for user %d: %v", permission.String(), userID, err)
		return nil, fmt.Errorf("failed to get org units with permission: %w", err)
	}

	// Filter to only include projects
	projectIDs := types.NewUUIDList(0)
	for _, orgUnit := range orgUnits {
		if orgUnit != nil && orgUnit.Type == platformapi.Project {
			projectIDs = append(projectIDs, orgUnit.ID)
		}
	}

	logger.Debugf("Found %d projects with permission %s for user %d", len(projectIDs), permission.String(), userID)
	return projectIDs, nil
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
