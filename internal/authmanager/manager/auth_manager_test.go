//go:build test

package manager

import (
	"testing"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	svc "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
)

type AuthTestSuite struct {
	*types.DatabaseSuiteWithData
	testData internalapi.TestData

	iamService  svc.IAMService
	authManager *AuthManager
}

func TestAuth(t *testing.T) {
	s := types.NewDatabaseWithDataSuite(
		[]string{
			"../../../deploy/platform/init/iam.sql",
		},
		&api.User{},
		&api.Role{},
		&api.Permission{},
		&api.RolePermission{},
		&pmapi.Organization{},
		&pmapi.Project{},
		&pmapi.Queue{},
		&pmapi.UserPeerRelation{},
		&pmapi.UserRelationRoles{})
	suite.Run(t, &AuthTestSuite{DatabaseSuiteWithData: s})
}

func (s *AuthTestSuite) SetupTest() {
	s.DatabaseSuiteWithData.SetupTest()
	s.testData = *internalapi.InitAndGetTestData(s.DB())
	s.iamService = svc.New(s.DB())
	s.authManager = NewAuthManager(s.DB(), nil)
}

func (s *AuthTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	_ = s.iamService.LoadBuildInRolePermissions()
}

func (s *AuthTestSuite) TestAuthUser() {
	// create first user test-user-1
	phone1 := "13800000001"
	user1, err := s.authManager.CreateUser(&pb.CreateUserRequest{
		UserName:    "test-user-1",
		DisplayName: "Test User 1",
		Password:    "cGFzc3dvcmQx",
		Phone:       &phone1,
		Email:       "test-user-1@test.com",
		GlobalRoleIdList: []int64{
			apicommon.RoleIDMap[apicommon.PlatformRoleAdmin],
			apicommon.RoleIDMap[apicommon.PlatformRoleAnalyst],
		},
	},
	)
	s.Nil(err)
	s.NotZero(user1.UserId)

	resp, err := s.iamService.GetUserList(&pb.GetUserListRequest{
		UserName: "test-user-1",
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
	})

	s.Nil(err)
	s.Equal("test-user-1", resp.UserInfoList[0].UserName)
	s.Equal("Test User 1", resp.UserInfoList[0].DisplayName)
	s.Equal("test-user-1@test.com", resp.UserInfoList[0].Email)
	s.Equal("13800000001", resp.UserInfoList[0].Phone)

	// create second user test-user-2
	phone2 := "13800000002"
	user2, err := s.authManager.CreateUser(&pb.CreateUserRequest{
		UserName:    "test-user-2",
		DisplayName: "Test User 2",
		Password:    "cGFzc3dvcmQy",
		Phone:       &phone2,
		Email:       "test-user-2@test.com",
		GlobalRoleIdList: []int64{
			apicommon.RoleIDMap[apicommon.PlatformRoleAnalyst],
		},
	})
	s.Nil(err)
	s.NotZero(user2.UserId)

	resp, err = s.iamService.GetUserList(&pb.GetUserListRequest{
		UserName: "test-user-2",
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
	})

	s.Nil(err)
	s.Equal("test-user-2", resp.UserInfoList[0].UserName)
	s.Equal("Test User 2", resp.UserInfoList[0].DisplayName)
	s.Equal("test-user-2@test.com", resp.UserInfoList[0].Email)
	s.Equal("13800000002", resp.UserInfoList[0].Phone)

	// create user test-user-3 failed with deplicate username
	phone3 := "13800000003"
	user3, err := s.authManager.CreateUser(&pb.CreateUserRequest{
		UserName:    "test-user-2",
		DisplayName: "Test User 3",
		Password:    "cGFzc3dvcmQz",
		Phone:       &phone3,
		Email:       "test-user-3@test.com",
		GlobalRoleIdList: []int64{
			apicommon.RoleIDMap[apicommon.PlatformRoleAnalyst],
		},
	})
	s.Nil(user3)
	s.Error(err)

	// count total users
	resp, err = s.iamService.GetUserList(&pb.GetUserListRequest{
		UserName: "",
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
	})
	s.Nil(err)
	s.Equal(int64(9), resp.Page.Total)

	// update test-user-1
	err = s.authManager.UpdateUser(&pb.UpdateUserRequest{
		UserId:      user1.UserId,
		DisplayName: "Updated User 1",
		Password:    "cHdkMQ==",
		Phone:       "12345678909",
		Email:       "updatedUser@test.com",
	})
	s.Nil(err)

	resp, err = s.iamService.GetUserList(&pb.GetUserListRequest{
		UserName: "test-user-1",
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
	})

	s.Nil(err)
	s.Equal("Updated User 1", resp.UserInfoList[0].DisplayName)

	// update test-user-1's global role
	err = s.authManager.UpdateUserGlobalRole(&pb.UpdateUserRolesRequest{
		UserId: user1.UserId,
		RoleIdList: []int64{
			apicommon.RoleIDMap[apicommon.PlatformRoleAnalyst],
		},
	})
	s.Nil(err)
}
