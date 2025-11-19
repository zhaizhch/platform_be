package service

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iamdb "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/dbmodel"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"gorm.io/gorm"
)

// IAMService interface
type IAMService interface {
	// CheckUserPass check user's password and return user's info if succeed
	CheckUserPass(username, password string) (*api.User, *api.AuthErr)
	GetAllRoles() ([]*pb.RoleBasicInfo, error)
	LoadBuildInRolePermissions() error

	// Permissions related
	GetPermissions(request *pb.GetPermissionsRequest) (*pb.PermissionInfoList, error)
	GetRoles(query *api.RoleQuery) (*pb.RoleInfoList, error)
	GetRolePermissions(roleID int64) (*pb.PermissionInfoList, error)

	GetUserDetail(userID int64) (*api.UserDetailResponse, error)
	GetUserList(request *pb.GetUserListRequest) (*pb.UserBasicInfoList, error)
	GetUserStatus(userID int64) (string, error)
}

type iamService struct {
	DB    *gorm.DB
	IAMDB iamdb.IAMDB
}

// New func
func New(db *gorm.DB) IAMService {
	return &iamService{
		DB:    db,
		IAMDB: iamdb.NewIAMDB(),
	}
}
