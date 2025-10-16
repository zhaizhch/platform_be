// Package clients 包含连接其他模块或服务的客户端实现
package clients

import (
	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	projectAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"

	"gorm.io/gorm"
)

// IAMClient 是与IAM服务交互的客户端，函数调用
type IAMClient struct {
	db *gorm.DB
}

// NewIAMClient 创建IAMClient，内部函数调用，传入db连接
func NewIAMClient(db *gorm.DB) *IAMClient {
	return &IAMClient{
		db: db,
	}
}

// IsProjectMember 检查用户是否是项目成员
func (c *IAMClient) IsProjectMember(userID int64, projectID types.UUID, failOnNonActive bool) (bool, error) {
	// 构造请求参数
	inManagementMode := false
	permissions := []iamAPI.VerifyPermissionItem{
		{
			OrgUnit: projectAPI.OrgUnit{
				Type: api.Project,
				ID:   projectID,
			},
			PermissionIDs: []int64{
				int64(api.PermissionViewProjectMeta),
			},
		},
	}
	res, _, err := iamAPI.VerifyPermissions(c.db, userID, permissions, inManagementMode, failOnNonActive)
	return res, err
}
