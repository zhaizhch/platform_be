// Package service roles API related handlers
package service

import (
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
)

// GetAllRoles get all build-in roles
func (iams *iamService) GetAllRoles() ([]*pb.RoleBasicInfo, error) {
	roles, _, err := iams.IAMDB.GetRoleList(iams.DB, &api.RoleQuery{
		Paging: types.Paging{
			Page:     -1,
			PageSize: -1,
			Order:    "id",
			Sort:     "asc",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get all roles: %w", err)
	}

	result := make([]*pb.RoleBasicInfo, len(roles))
	for i, role := range roles {
		result[i] = &pb.RoleBasicInfo{
			Id:          role.ID,
			Name:        role.Name,
			DisplayName: role.DisplayName,
			RoleType:    role.RoleType,
		}
	}
	return result, nil
}

// LoadBuildInUsersAndRoles load the build-in oles during startup stage
func (iams *iamService) LoadBuildInRoles() error {
	rolesInDB, err := iams.GetAllRoles()
	if err != nil {
		return fmt.Errorf("failed to get all roles: %w", err)
	}

	// update the roles in global params
	for _, roleInDB := range rolesInDB {
		for roleIDKey := range commonapi.RoleIdMap {
			if roleInDB.Name == roleIDKey.String() {
				commonapi.RoleIdMap[roleIDKey] = roleInDB.Id
				commonapi.RoleInfoMap[roleInDB.Id] = roleInDB
			}
		}
	}
	return nil
}
