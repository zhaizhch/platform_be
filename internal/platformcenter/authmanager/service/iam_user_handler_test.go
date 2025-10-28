package service

import (
	"fmt"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
)

type IamUserTestSuite struct {
	*types.DatabaseSuite
	testData internalapi.TestData
}

func TestIamUser(t *testing.T) {
	s := types.NewDatabaseSuite(
		&api.User{},
		&api.Role{},
		&api.Permission{},
		&api.RolePermission{},
		&pmapi.Organization{},
		&pmapi.Project{},
		&pmapi.Queue{},
		&pmapi.UserPeerRelation{},
		&pmapi.UserRelationRoles{})
	suite.Run(t, &IamUserTestSuite{DatabaseSuite: s})
}

func (s *IamUserTestSuite) SetupTest() {
	s.DatabaseSuite.SetupTest()
	s.testData = *internalapi.InitAndGetTestData(s.DB())
	fmt.Println(s.testData)
}

func (s *IamUserTestSuite) TestGetUserList() {
	iamService := New(s.DB())

	// Test case: no user found
	request := &pb.GetUserListRequest{
		UserName: "test-user",
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     1,
		},
	}
	resp, err := iamService.GetUserList(request)
	s.Nil(err)
	s.Equal(int32(1), resp.Page.Page)
	s.Equal(int32(10), resp.Page.PageSize)
	s.Equal(int64(0), resp.Page.Total)
	s.Equal(0, len(resp.UserInfoList))

	// Test case： multiple users found
	request = &pb.GetUserListRequest{
		UserName: "testuser",
		Page: &pbcommon.PagingRequest{
			PageSize: 10,
			Page:     2,
		},
	}
	resp, err = iamService.GetUserList(request)
	s.Nil(err)
	s.Equal(int32(2), resp.Page.Page)
	s.Equal(int32(10), resp.Page.PageSize)
	s.Equal(int64(5), resp.Page.Total)
	s.Equal(0, len(resp.UserInfoList))

	// Test case： no paging
	request = &pb.GetUserListRequest{
		UserName: "testuser",
	}
	resp, err = iamService.GetUserList(request)
	s.Nil(err)
	s.Equal(int32(1), resp.Page.Page)
	s.Equal(int32(20), resp.Page.PageSize)
	s.Equal(int64(5), resp.Page.Total)
	s.Equal(5, len(resp.UserInfoList))
}
