package service

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
)

type IamRoleSuite struct {
	*types.DatabaseSuiteWithData
	iamService IAMService
}

func TestIamRoleSuite(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{"../../../../deploy/platform/init/iam.sql"},
		&iamapi.User{},
		&iamapi.Role{},
		&iamapi.Permission{},
		&iamapi.RolePermission{},
	)
	suite.Run(t, &IamRoleSuite{DatabaseSuiteWithData: ds})
}

func (suite *IamRoleSuite) SetupSuite() {
	suite.DatabaseSuite.SetupSuite()
	suite.iamService = New(suite.DB())
}

func (suite *IamRoleSuite) BeforeTest(suiteName, testName string) {
	suite.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	err := suite.iamService.LoadBuildInRolePermissions()
	suite.Nil(err)
}

func (suite *IamRoleSuite) TearDownSuite() {
	suite.DatabaseSuite.TearDownSuite()
}

func (suite *IamRoleSuite) TestCreateAndGetRole() {
	response, err := suite.iamService.GetPermissions(&pb.GetPermissionsRequest{
		PermissionName: "View",
	})
	suite.Nil(err)
	suite.Greater(len(response.PermissionInfoList), 0)
	suite.Equal(18, len(response.PermissionInfoList))
	response2, err := suite.iamService.GetPermissions(&pb.GetPermissionsRequest{
		PermissionName: "用户",
	})
	suite.Nil(err)
	suite.Greater(len(response2.PermissionInfoList), 0)
	suite.Equal(14, len(response2.PermissionInfoList))
	response, err = suite.iamService.GetRolePermissions(1)
	suite.Nil(err)
	suite.Greater(len(response.PermissionInfoList), 0)
	suite.Equal(35, len(response.PermissionInfoList))
	response3, err := suite.iamService.GetRoles(&pb.GetRolesRequest{
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
		RoleName:        "Admin",
		RoleType:        "",
		ListPermissions: false,
	})
	suite.Nil(err)
	suite.Greater(len(response3.RoleInfoList), 0)
	suite.Equal(3, len(response3.RoleInfoList))
	suite.Equal(0, len(response3.RoleInfoList[0].PermissionInfoList))
	response4, err := suite.iamService.GetRoles(&pb.GetRolesRequest{
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
		RoleName:        "ProjectAdmin",
		RoleType:        "",
		ListPermissions: true,
	})
	suite.Nil(err)
	suite.Greater(len(response4.RoleInfoList), 0)
	suite.Equal(1, len(response4.RoleInfoList))
	suite.Greater(len(response4.RoleInfoList[0].PermissionInfoList), 0)
	suite.Equal(40, len(response4.RoleInfoList[0].PermissionInfoList))
	suite.T().Log(response4.RoleInfoList[0].PermissionInfoList)

	response5, err := suite.iamService.GetRoles(&pb.GetRolesRequest{
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
		RoleName:        "项目管理员",
		RoleType:        "",
		ListPermissions: true,
	})
	suite.Nil(err)
	suite.Greater(len(response5.RoleInfoList), 0)
	suite.Equal(1, len(response5.RoleInfoList))
	suite.Greater(len(response5.RoleInfoList[0].PermissionInfoList), 0)
	suite.Equal(40, len(response5.RoleInfoList[0].PermissionInfoList))
	suite.T().Log(response5.RoleInfoList[0].PermissionInfoList)
}
