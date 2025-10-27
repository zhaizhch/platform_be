// Package service roles API related handlers
package service

import (
	"fmt"

	commonapi "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"go.uber.org/zap"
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

// LoadBuildInUsersAndRoles load the build-in roles during startup stage
func (iams *iamService) LoadBuildInRolePermissions() error {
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

	permissions, err := iams.IAMDB.GetPermissionList(iams.DB, nil)
	if err != nil {
		return fmt.Errorf("failed to get all permissions: %w", err)
	}
	// fill the permissions in global params
	for _, permissionInDB := range permissions {
		commonapi.PermissionInfoMap[permissionInDB.ID] = &pb.PermissionInfo{
			Id:          permissionInDB.ID,
			Name:        permissionInDB.Name,
			DisplayName: permissionInDB.DisplayName,
			Description: permissionInDB.Description,
		}
		// fill the map from PlatformPermission to actual id in DB
		for permissionIDKey := range commonapi.PermissionNameMap {
			if permissionInDB.Name == permissionIDKey.String() {
				commonapi.PermissionIDMap[permissionIDKey] = permissionInDB.ID
			}
		}
	}

	// fill the permission ids for all roles
	for roleID := range commonapi.RoleInfoMap {
		permissionIDs, err := iams.IAMDB.GetRolePermissions(iams.DB, roleID)
		if err != nil {
			return fmt.Errorf("failed to get role permissions: %w", err)
		}
		commonapi.RolePermissionsMap[roleID] = permissionIDs
	}

	return nil
}

// GetPermissions get permissions by permission name
func (iams *iamService) GetPermissions(request *pb.GetPermissionsRequest) (*pb.PermissionInfoList, error) {
	permissionList, err := iams.IAMDB.GetPermissionList(iams.DB, &api.PermissionQuery{
		PermissionName: request.GetPermissionName(),
	})
	if err != nil {
		zap.S().Errorf("get permissions by name %s failed: %v", request.GetPermissionName(), err)
		return nil, errors.NewRPCErrorf(codes.FailedQueryPermissions, "failed to get permission list")
	}
	permissionInfos := make([]*pb.PermissionInfo, 0, len(permissionList))
	for _, permission := range permissionList {
		permissionInfos = append(permissionInfos, &pb.PermissionInfo{
			Id:          permission.ID,
			Name:        permission.Name,
			DisplayName: permission.DisplayName,
			Description: permission.Description,
		})
	}
	return &pb.PermissionInfoList{
		PermissionInfoList: permissionInfos,
	}, nil
}

// GetRoles get roles by role name and type
func (iams *iamService) GetRoles(req *pb.GetRolesRequest) (*pb.RoleInfoList, error) {
	roles, total, err := iams.IAMDB.GetRoleList(iams.DB, &api.RoleQuery{
		RoleName: req.GetRoleName(),
		RoleType: req.GetRoleType(),
		Paging: types.Paging{
			Page:     req.Page.Page,
			PageSize: req.Page.PageSize,
		},
	})
	if err != nil {
		zap.S().Errorf("get roles failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.FailedQueryRoles, "failed to get role list: %v", err)
	}
	result := make([]*pb.RoleInfo, 0, len(roles))
	for _, role := range roles {
		roleInfo := &pb.RoleInfo{
			Id:          role.ID,
			Name:        role.Name,
			DisplayName: role.DisplayName,
			RoleType:    role.RoleType,
			Description: role.Description,
			CreatedAt:   role.CreatedAt.String(),
			UpdatedAt:   role.UpdatedAt.String(),
		}
		if req.ListPermissions {
			permList, err := iams.GetRolePermissions(role.ID)
			if err != nil {
				zap.S().Errorf("failed to get role permissions for role id %d: %v", role.ID, err)
				return nil, errors.NewRPCErrorf(codes.FailedQueryRoles,
					"failed to get role permissions for role id %d: %v", role.ID, err)
			}
			roleInfo.PermissionInfoList = permList.PermissionInfoList
		}
		result = append(result, roleInfo)
	}
	return &pb.RoleInfoList{
		Page: &pbcommon.PagingInfo{
			PageSize: req.Page.PageSize,
			Page:     req.Page.Page,
			Total:    total,
		},
		RoleInfoList: result,
	}, nil
}

// GetRolePermissions get permissions for a specified role
func (iams *iamService) GetRolePermissions(roleID int64) (*pb.PermissionInfoList, error) {
	permissionInfoList := make([]*pb.PermissionInfo, 0)
	permissions, exist := commonapi.RolePermissionsMap[roleID]
	if !exist { // 如果内存中没有，则去数据库中查询
		perIDs, err := iams.IAMDB.GetRolePermissions(iams.DB, roleID)
		if err != nil {
			zap.S().Errorf("failed to get role permissions for role id %d: %v", roleID, err)
			return nil, errors.NewRPCErrorf(codes.FailedQueryRoles,
				"failed to get role permissions for role id %d: %v", roleID, err)
		}
		permissions = perIDs
		// 更新内存中的数据
		commonapi.RolePermissionsMap[roleID] = permissions
	}
	var missedPermissionIDs []int64
	for _, permID := range permissions {
		if permInfo, ok := commonapi.PermissionInfoMap[permID]; ok {
			permissionInfoList = append(permissionInfoList, permInfo)
		} else {
			// 内存中没有，则去数据库中查询
			missedPermissionIDs = append(missedPermissionIDs, permID)
		}
	}
	if len(missedPermissionIDs) != 0 {
		permInDB, err := iams.IAMDB.GetPermissionList(iams.DB, &api.PermissionQuery{
			PermissionIDs: missedPermissionIDs,
		})
		if err != nil {
			zap.S().Errorf("failed to get permission id %d from DB: %v", missedPermissionIDs, err)
			return nil, errors.NewRPCErrorf(codes.FailedQueryRoles,
				"failed to get permission id %d from DB: %v", missedPermissionIDs, err)
		}
		for _, perm := range permInDB {
			permissionInfo := &pb.PermissionInfo{
				Id:          perm.ID,
				Name:        perm.Name,
				DisplayName: perm.DisplayName,
				Description: perm.Description,
			}
			permissionInfoList = append(permissionInfoList, permissionInfo)
			// 更新内存中的数据
			commonapi.PermissionInfoMap[perm.ID] = permissionInfo
		}
	}
	return &pb.PermissionInfoList{
		PermissionInfoList: permissionInfoList,
	}, nil
}
