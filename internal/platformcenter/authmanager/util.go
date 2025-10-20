package authmanager

import (
	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
)

func getRoleInfoFromIDs(roleIDs []int64) []*api.RoleSimplifiedInfo {
	roleInfo := make([]*api.RoleSimplifiedInfo, len(roleIDs))
	for index, roleID := range roleIDs {
		roleBasicInfo := apicommon.RoleInfoMap[roleID]
		roleInfo[index] = &api.RoleSimplifiedInfo{
			RoleID:          roleBasicInfo.Id,
			RoleName:        roleBasicInfo.Name,
			RoleDisplayName: roleBasicInfo.DisplayName,
		}
	}
	return roleInfo
}
