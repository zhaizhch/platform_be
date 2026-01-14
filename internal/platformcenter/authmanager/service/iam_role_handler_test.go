package service

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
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
	suite.Equal(19, len(response.PermissionInfoList))
	response2, err := suite.iamService.GetPermissions(&pb.GetPermissionsRequest{
		PermissionName: "用户",
	})
	suite.Nil(err)
	suite.Greater(len(response2.PermissionInfoList), 0)
	suite.Equal(14, len(response2.PermissionInfoList))
	response, err = suite.iamService.GetRolePermissions(1)
	suite.Nil(err)
	suite.Greater(len(response.PermissionInfoList), 0)
	suite.Equal(53, len(response.PermissionInfoList))
	response3, err := suite.iamService.GetRoles(&iamapi.RoleQuery{
		Paging: types.Paging{
			PageSize: 10,
			Page:     1,
		},
		RoleName:        "Admin",
		ListPermissions: false,
	})
	suite.Nil(err)
	suite.Greater(len(response3.RoleInfoList), 0)
	suite.Equal(3, len(response3.RoleInfoList))
	suite.Equal(0, len(response3.RoleInfoList[0].PermissionInfoList))
	response4, err := suite.iamService.GetRoles(&iamapi.RoleQuery{
		Paging: types.Paging{
			Page:     1,
			PageSize: 10,
		},
		RoleName:        "ProjectAdmin",
		ListPermissions: true,
	})
	suite.Nil(err)
	suite.Greater(len(response4.RoleInfoList), 0)
	suite.Equal(1, len(response4.RoleInfoList))
	suite.Greater(len(response4.RoleInfoList[0].PermissionInfoList), 0)
	suite.Equal(40, len(response4.RoleInfoList[0].PermissionInfoList))
	suite.T().Log(response4.RoleInfoList[0].PermissionInfoList)

	response5, err := suite.iamService.GetRoles(&iamapi.RoleQuery{
		Paging: types.Paging{
			PageSize: 10,
			Page:     1,
		},
		RoleName:        "项目管理员",
		ListPermissions: true,
	})
	suite.Nil(err)
	suite.Greater(len(response5.RoleInfoList), 0)
	suite.Equal(1, len(response5.RoleInfoList))
	suite.Greater(len(response5.RoleInfoList[0].PermissionInfoList), 0)
	suite.Equal(40, len(response5.RoleInfoList[0].PermissionInfoList))
	suite.T().Log(response5.RoleInfoList[0].PermissionInfoList)

	response6, err := suite.iamService.GetRoles(&iamapi.RoleQuery{
		Paging: types.Paging{
			Page:     1,
			PageSize: 20,
		},
	})
	suite.Nil(err)
	suite.Equal(11, len(response6.RoleInfoList))
	suite.Equal(api.PlatformRoleAnalyst.String(), response6.RoleInfoList[1].Name)
	suite.Equal(api.PlatformRoleUser.String(), response6.RoleInfoList[2].Name)
	suite.Equal(api.OrganizationRoleAdmin.String(), response6.RoleInfoList[3].Name)
	suite.Equal(api.OrganizationRoleAnalyst.String(), response6.RoleInfoList[4].Name)
	suite.Equal(api.OrganizationRoleUser.String(), response6.RoleInfoList[5].Name)
	suite.Equal(api.ProjectRoleAdmin.String(), response6.RoleInfoList[6].Name)
	suite.Equal(api.ProjectRoleAnalyst.String(), response6.RoleInfoList[7].Name)
	suite.Equal(api.ProjectRoleUser.String(), response6.RoleInfoList[8].Name)
	suite.Equal(api.QueuePrivilegedUser.String(), response6.RoleInfoList[9].Name)

	response7, err := suite.iamService.GetRoles(&iamapi.RoleQuery{
		RoleType: "project",
	})
	suite.Nil(err)
	suite.Equal(3, len(response7.RoleInfoList))
	suite.Equal(api.ProjectRoleAdmin.String(), response7.RoleInfoList[0].Name)
	suite.Equal(api.ProjectRoleAnalyst.String(), response7.RoleInfoList[1].Name)
	suite.Equal(api.ProjectRoleUser.String(), response7.RoleInfoList[2].Name)
}
