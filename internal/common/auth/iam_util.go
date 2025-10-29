package auth

import (
	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	auth "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	project "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// CheckManagementPermissions IAM 检查用户是否具备某个权限
// 删除/取消使用
func CheckManagementPermissions(db *gorm.DB, header *pbcommon.Header, authCode api.PlatformPermission) (bool, error) {
	// 最后一个参数为true 关注当前项目是否冻结
	permissionList := []auth.VerifyPermissionItem{
		{
			OrgUnit: project.OrgUnit{Type: "project", ID: types.MustParseUUID(header.GetContext().GetProjectId())},
			PermissionIDs: []int64{
				api.PermissionIDMap[authCode],
			},
		},
	}

	pass, lacks, err := auth.VerifyPermissions(
		db,
		header.GetUser().GetId(),
		permissionList,
		header.GetContext().GetInManagementMode(),
		true,
	)

	zap.S().Info("CheckManagementPermissions",
		zap.Any("permissionList", permissionList),
		zap.Any("pass", pass),
		zap.Any("lacks", lacks),
		zap.Any("err", err),
	)

	return pass, err
}
