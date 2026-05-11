package service

import (
	"context"
	"testing"
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/service"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/dbmodel"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"github.com/stretchr/testify/suite"
)

type RestSvcTestSuite struct {
	*types.DatabaseSuiteWithData

	pmSrv PlatformPMService

	organizationIDs [3]types.UUID
	projectIDs      [3]types.UUID
	queueIDs        [3]types.UUID

	testData       *internalapi.TestData
	origOrgIDs     []types.UUID
	origProjectIDs []types.UUID
	origQueueDs    []types.UUID

	headerWithAdmin *common.Header
}

func TestRestSvc(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{
			"../../../../deploy/platform/init/iam.sql",
		},
		&iamapi.User{},
		&iamapi.Role{},
		&iamapi.Permission{},
		&iamapi.RolePermission{},
		&api.Organization{},
		&api.Project{},
		&api.Queue{},
		&api.UserPeerRelation{},
		&api.UserRelationRoles{},
	)
	suite.Run(t, &RestSvcTestSuite{DatabaseSuiteWithData: ds})
}

func (s *RestSvcTestSuite) SetupSuite() {
	s.DatabaseSuiteWithData.SetupSuite()

	s.pmSrv = PlatformPMService{
		PMCClient: NewFakePMCClient(),
		QMCClient: client.FakeQMInstance,
		pmDBModel: dbmodel.NewDBModel(s.DB()),
	}
}

func (s *RestSvcTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	iamService := service.New(s.DB())
	_ = iamService.LoadBuildInRolePermissions()
	s.InitTestData()
}

func (s *RestSvcTestSuite) InitTestData() {
	for i := 0; i < 3; i++ {
		s.organizationIDs[i] = types.NewUUID()
		s.projectIDs[i] = types.NewUUID()
		s.queueIDs[i] = types.NewUUID()
	}

	s.testData = internalapi.InitAndGetTestData(s.DB())
	s.origOrgIDs, s.origProjectIDs, s.origQueueDs = s.testData.GetIDs()

	s.headerWithAdmin = &common.Header{
		User: &common.User{
			Id:       1,
			Username: "admin",
		},
		Context: &common.Context{
			InManagementMode: true,
		},
	}
}

func getHeaderOfUser(userID int64, userName string) *common.Header {
	return &common.Header{
		User: &common.User{
			Id:       userID,
			Username: userName,
		},
		Context: &common.Context{
			InManagementMode: true,
		},
	}
}

func getHeaderOfUserWithOrgIDs(userID int64, userName string, orgID string, projID string) *common.Header {
	header := getHeaderOfUser(userID, userName)
	header.Context.OrganizationId = orgID
	header.Context.ProjectId = projID
	return header
}

func (s *RestSvcTestSuite) CreateTestOrganization() {
	organizations := []*api.Organization{
		{
			BaseModel: types.BaseModel{
				ID: s.organizationIDs[0],
			},
			Name:    "Test-org-1",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
		{
			BaseModel: types.BaseModel{
				ID: s.organizationIDs[1],
			},
			Name:    "Test-org-2",
			Creator: 1,
			Owner:   1,
			Status:  "deleting",
		},
	}
	s.DB().CreateInBatches(organizations, 10)

	// 为组织1的owner添加成员关系
	peerRelation := &api.UserPeerRelation{
		UserID:   1,
		PeerType: "organization",
		PeerID:   s.organizationIDs[0],
		Status:   "active",
	}
	s.DB().Create(peerRelation)
}

func (s *RestSvcTestSuite) CreateTestProject() {
	s.CreateTestOrganization()

	projects := []*api.Project{
		{
			BaseModel: types.BaseModel{
				ID: s.projectIDs[0],
			},
			Name:           "Test-org1-proj1",
			Creator:        1,
			Owner:          1,
			Status:         "active",
			OrganizationID: s.organizationIDs[0],
		},
		{
			BaseModel: types.BaseModel{
				ID: s.projectIDs[1],
			},
			Name:           "Test-org1-proj2",
			Creator:        1,
			Owner:          1,
			Status:         "frozen",
			OrganizationID: s.organizationIDs[0],
		},
		{
			BaseModel: types.BaseModel{
				ID: s.projectIDs[2],
			},
			Name:           "Test-org2-proj1",
			Creator:        1,
			Owner:          1,
			Status:         "active",
			OrganizationID: s.organizationIDs[1],
		},
	}
	s.DB().CreateInBatches(projects, 10)
}

func (s *RestSvcTestSuite) TestCreateOrgUnit() {
	_, gotErr := s.pmSrv.CreateOrgUnit(context.Background(), &pb.CreateOrgUnitRequest{
		Header:      s.headerWithAdmin,
		OrgUnitType: api.OrgUnitTypeOrganizations,
		ParentId:    apicommon.GetPlatformID().String(),
	})
	s.Equal(nil, gotErr)

	// need create organization for followed project create testing
	s.CreateTestOrganization()

	tests := []struct {
		request           *pb.CreateOrgUnitRequest
		expectErrCode     *codes.ErrorCode
		expectErrMsg      string
		nonManagementMode bool
	}{
		// 组织成员可以作为项目负责人
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    s.organizationIDs[0].String(),
				OwnerId:     1,
			},
			expectErrCode: nil,
		},
		// 非组织成员不能作为项目负责人
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    s.organizationIDs[0].String(),
				OwnerId:     9,
			},
			expectErrCode: &codes.InvalidParams,
		},
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    "",
			},
			expectErrCode: &codes.FailCreateProject,
			expectErrMsg:  "parent_id must be specified",
		},
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      getHeaderOfUser(3, "testuser-1"),
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    s.origOrgIDs[0].String(),
				OwnerId:     3,
			},
			expectErrCode: nil,
		},
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      getHeaderOfUser(3, "testuser-1"),
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    s.organizationIDs[0].String(),
				OwnerId:     1,
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      getHeaderOfUser(5, "testuser-2"),
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    s.organizationIDs[0].String(),
				OwnerId:     1,
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      getHeaderOfUser(1, "admin"),
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    s.organizationIDs[0].String(),
			},
			expectErrCode:     &codes.PermissionDenied,
			nonManagementMode: true,
		},
	}

	for _, test := range tests {
		if test.nonManagementMode {
			test.request.Header.Context.InManagementMode = false
		}
		_, gotErr = s.pmSrv.CreateOrgUnit(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode != nil {
			s.ErrorContains(gotErr, test.expectErrMsg)
		}
	}
}

func (s *RestSvcTestSuite) TestDelete() {
	testDeleteOrganizations := []api.Organization{
		{
			BaseModel: types.BaseModel{ID: s.organizationIDs[0]},
			Name:      "test-org1",
			Creator:   1,
			Owner:     1,
			Status:    "active",
		},
		{
			BaseModel: types.BaseModel{ID: s.organizationIDs[1]},
			Name:      "test-org2",
			Creator:   1,
			Owner:     1,
			Status:    "frozen",
		},
		{
			BaseModel: types.BaseModel{ID: s.organizationIDs[2]},
			Name:      "test-org3",
			Creator:   1,
			Owner:     1,
			Status:    "deleting",
		},
	}
	testDeleteProjects := []api.Project{
		{
			BaseModel:      types.BaseModel{ID: s.projectIDs[0]},
			Name:           "test-org1-proj1",
			Creator:        1,
			Owner:          1,
			Status:         "active",
			OrganizationID: s.organizationIDs[0],
		},
		{
			BaseModel:      types.BaseModel{ID: s.projectIDs[1]},
			Name:           "test-org1-proj2",
			Creator:        1,
			Owner:          1,
			Status:         "frozen",
			OrganizationID: s.organizationIDs[0],
		},
		{
			BaseModel:      types.BaseModel{ID: s.projectIDs[2]},
			Name:           "test-org1-proj3",
			Creator:        1,
			Owner:          1,
			Status:         "deleting",
			OrganizationID: s.organizationIDs[0],
		},
	}

	testDeleteQueues := []api.Queue{
		{
			BaseModel: types.BaseModel{ID: s.queueIDs[0]},
			Name:      "test-org1-proj1-queue1",
			Creator:   1,
			Status:    "active",
			ProjectID: s.projectIDs[0],
		},
		{
			BaseModel: types.BaseModel{ID: s.queueIDs[1]},
			Name:      "test-org1-proj1-queue2",
			Creator:   1,
			Status:    "frozen",
			ProjectID: s.projectIDs[0],
		},
		{
			BaseModel: types.BaseModel{ID: s.queueIDs[2]},
			Name:      "test-org1-proj1-queue3",
			Creator:   1,
			Status:    "deleting",
			ProjectID: s.projectIDs[0],
		},
	}

	s.DB().CreateInBatches(&testDeleteOrganizations, len(testDeleteOrganizations))
	s.DB().CreateInBatches(&testDeleteProjects, len(testDeleteProjects))
	s.DB().CreateInBatches(&testDeleteQueues, len(testDeleteQueues))

	tests := []struct {
		request           *pb.DeleteOrgUnitRequest
		expectErrCode     *codes.ErrorCode
		nonManagementMode bool
	}{
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   testDeleteOrganizations[0].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   testDeleteOrganizations[1].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   testDeleteOrganizations[2].ID.String(),
			},
			expectErrCode: &codes.FailDeleteOnStatusFailure,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   testDeleteProjects[0].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   testDeleteProjects[1].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   testDeleteProjects[2].ID.String(),
			},
			expectErrCode: &codes.FailDeleteOnStatusFailure,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      getHeaderOfUser(9, "testuser-7"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[3].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      getHeaderOfUser(9, "testuser-7"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[3].String(),
			},
			expectErrCode:     &codes.PermissionDenied,
			nonManagementMode: true,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      getHeaderOfUser(11, "testuser-9"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[3].String(),
			},
			expectErrCode: &codes.PermissionDenied,
		},
	}

	for _, test := range tests {
		if test.nonManagementMode {
			test.request.Header.Context.InManagementMode = false
		}
		_, gotErr := s.pmSrv.DeleteOrgUnit(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
	}

	tests2 := []struct {
		request       *pb.DeleteQueueRequest
		expectErrCode *codes.ErrorCode
	}{
		{
			request: &pb.DeleteQueueRequest{
				Header:  s.headerWithAdmin,
				QueueId: testDeleteQueues[0].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  s.headerWithAdmin,
				QueueId: testDeleteQueues[1].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  s.headerWithAdmin,
				QueueId: testDeleteQueues[2].ID.String(),
			},
			expectErrCode: &codes.FailDeleteOnStatusFailure,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  getHeaderOfUser(5, "testuser-3"),
				QueueId: s.origQueueDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  getHeaderOfUser(3, "testuser-1"),
				QueueId: s.origQueueDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  getHeaderOfUser(6, "testuser-4"),
				QueueId: s.origQueueDs[0].String(),
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  getHeaderOfUser(6, "testuser-4"),
				QueueId: s.origQueueDs[1].String(),
			},
			expectErrCode: nil,
		},
	}
	for _, test := range tests2 {
		_, gotErr := s.pmSrv.DeleteQueue(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
	}
}

func (s *RestSvcTestSuite) TestCreateQueue() {
	// need create project for followed queue create testing
	s.CreateTestProject()

	tests := []struct {
		request           *pb.CreateQueueRequest
		expectErrCode     *codes.ErrorCode
		expectErrMsg      string
		nonManagementMode bool
	}{
		{
			request: &pb.CreateQueueRequest{
				Header:    s.headerWithAdmin,
				ProjectId: s.projectIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.CreateQueueRequest{
				Header:    s.headerWithAdmin,
				ProjectId: s.projectIDs[1].String(),
			},
			expectErrCode: &codes.InactiveUserOrOrgUnit,
		},
		{
			request: &pb.CreateQueueRequest{
				Header:    s.headerWithAdmin,
				ProjectId: s.projectIDs[2].String(),
			},
			expectErrCode: &codes.InactiveUserOrOrgUnit,
		},
		{
			request: &pb.CreateQueueRequest{
				Header:    getHeaderOfUser(5, "testuser-3"),
				ProjectId: s.origProjectIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.CreateQueueRequest{
				Header:    getHeaderOfUser(6, "testuser-4"),
				ProjectId: s.origProjectIDs[0].String(),
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.CreateQueueRequest{
				Header:    getHeaderOfUser(5, "testuser-3"),
				ProjectId: s.origProjectIDs[0].String(),
			},
			nonManagementMode: true,
			expectErrCode:     &codes.PermissionDenied,
		},
	}

	for _, test := range tests {
		if test.nonManagementMode {
			test.request.Header.Context.InManagementMode = false
		}
		_, gotErr := s.pmSrv.CreateQueue(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode != nil {
			s.ErrorContains(gotErr, test.expectErrMsg)
		}
	}
}

func (s *RestSvcTestSuite) TestModifyOrganization() {
	tests := []struct {
		request           *pb.UpdateOrgUnitRequest
		expectErrCode     *codes.ErrorCode
		nonManagementMode bool
	}{
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
				Description: "update description and owner",
				OwnerId:     5,
			},
			expectErrCode: nil,
		},
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      getHeaderOfUser(3, "testuser-1"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
				Description: "update description and owner",
				OwnerId:     5,
			},
			expectErrCode: nil,
		},
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
				Description: "update description and owner",
				OwnerId:     5,
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      getHeaderOfUser(3, "testuser-1"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
				Description: "update description",
				OwnerId:     5,
			},
			nonManagementMode: true,
			expectErrCode:     &codes.PermissionDenied,
		},
	}

	for _, test := range tests {
		if test.nonManagementMode {
			test.request.Header.Context.InManagementMode = false
		}
		_, gotErr := s.pmSrv.UpdateOrgUnit(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
	}
}

func (s *RestSvcTestSuite) TestModifyProject() {
	tests := []struct {
		request       *pb.UpdateOrgUnitRequest
		expectErrCode *codes.ErrorCode
	}{
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
				Description: "update description and owner",
				OwnerId:     5,
			},
			expectErrCode: nil,
		},

		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      getHeaderOfUser(3, "testuser-1"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
				Description: "update description and owner",
				OwnerId:     5,
			},
			expectErrCode: nil,
		},
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
				Description: "update description and owner",
				OwnerId:     5,
			},
			expectErrCode: nil,
		},
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
				Description: "update description and owner",
				OwnerId:     6,
			},
			expectErrCode: nil,
		},
		// 更新项目时,非组织成员不能作为项目负责人
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
				Description: "update owner to non-member",
				OwnerId:     9,
			},
			expectErrCode: &codes.InvalidParams,
		},
		// 更新项目时,组织成员可以作为项目负责人
		{
			request: &pb.UpdateOrgUnitRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
				Description: "update owner to member",
				OwnerId:     6,
			},
			expectErrCode: nil,
		},
	}

	for _, test := range tests {
		_, gotErr := s.pmSrv.UpdateOrgUnit(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
	}
}

func (s *RestSvcTestSuite) TestFreezeOrgUnits() {
	tests := []struct {
		request           *pb.FreezeUnFreezeRequest
		expectErrCode     *codes.ErrorCode
		nonManagementMode bool
	}{
		{
			request: &pb.FreezeUnFreezeRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.FreezeUnFreezeRequest{
				Header:      getHeaderOfUser(3, "testuser-1"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.FreezeUnFreezeRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.FreezeUnFreezeRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
			},
			nonManagementMode: true,
			expectErrCode:     &codes.PermissionDenied,
		},
	}

	for _, test := range tests {
		if test.nonManagementMode {
			test.request.Header.Context.InManagementMode = false
		}
		_, gotErr := s.pmSrv.Freeze(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
	}
}

func (s *RestSvcTestSuite) TestGetOrgUnits() {
	tests := []*struct {
		request         *pb.GetOrgUnitListRequest
		expectErrCode   *codes.ErrorCode
		expectResultNum int64
	}{
		{
			request: &pb.GetOrgUnitListRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetOrgUnitListRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[1].String(),
			},
			expectErrCode:   &codes.PermissionDenied,
			expectResultNum: 0,
		},
		{
			request: &pb.GetOrgUnitListRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetOrgUnitListRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
			},
			expectErrCode:   nil,
			expectResultNum: 2,
		},
		{
			request: &pb.GetOrgUnitListRequest{
				Header:      getHeaderOfUser(6, "testuser-4"),
				OrgUnitType: api.OrgUnitTypeProjects,
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetOrgUnitListRequest{
				Header:      getHeaderOfUser(6, "testuser-4"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.GetOrgUnitListRequest{
				Header:      getHeaderOfUser(6, "testuser-4"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[1].String(),
				Status:      []string{apicommon.FROZEN},
			},
			expectErrCode:   &codes.ProjectNotExist,
			expectResultNum: 0,
		},
	}

	for _, test := range tests {
		gotReply, gotErr := s.pmSrv.GetOrgUnitList(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode == nil {
			s.Equal(test.expectResultNum, gotReply.Page.Total)
		}
		if gotReply != nil && gotReply.OrgUnitType == types.ProjectLevel {
			for _, orgUnit := range gotReply.OrgUnitList {
				if orgUnit.Id == s.origProjectIDs[0].String() ||
					orgUnit.Id == s.origProjectIDs[1].String() {
					s.Equal(s.origOrgIDs[0].String(), orgUnit.ParentId)
					s.Equal("组织1", orgUnit.ParentName)

				} else {
					s.Equal(s.origOrgIDs[1].String(), orgUnit.ParentId)
					s.Equal("组织2", orgUnit.ParentName)
				}
			}
		}
	}
}

func (s *RestSvcTestSuite) TestGetQueueList() {
	tests := []*struct {
		request         *pb.GetQueueListRequest
		expectErrCode   *codes.ErrorCode
		expectResultNum int64
	}{
		{
			request: &pb.GetQueueListRequest{
				Header: s.headerWithAdmin,
			},
			expectErrCode:   nil,
			expectResultNum: 2,
		},

		{
			request: &pb.GetQueueListRequest{
				Header:  s.headerWithAdmin,
				QueueId: s.origQueueDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetQueueListRequest{
				Header: getHeaderOfUser(6, "testuser-4"),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetQueueListRequest{
				Header:  getHeaderOfUser(6, "testuser-4"),
				QueueId: s.origQueueDs[1].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetQueueListRequest{
				Header: getHeaderOfUser(9, "testuser-7"),
			},
			expectErrCode:   nil,
			expectResultNum: 0,
		},
		{
			request: &pb.GetQueueListRequest{
				Header:  getHeaderOfUser(9, "testuser-7"),
				QueueId: s.origQueueDs[0].String(),
			},
			expectErrCode:   &codes.PermissionDenied,
			expectResultNum: 0,
		},
	}

	for _, test := range tests {
		gotReply, gotErr := s.pmSrv.GetQueueList(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode == nil {
			s.Equal(test.expectResultNum, gotReply.Page.Total)
		}
	}
}

func (s *RestSvcTestSuite) TestGetMembers() {
	tests := []*struct {
		request         *pb.GetMembersRequest
		expectErrCode   *codes.ErrorCode
		expectResultNum int64
	}{
		{
			request: &pb.GetMembersRequest{
				Header:      s.headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 4,
		},
		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(6, "testuser-4"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.GetMembersRequest{
				Header: getHeaderOfUserWithOrgIDs(6, "testuser-4", s.origOrgIDs[0].String(),
					s.origProjectIDs[1].String()),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 4,
		},

		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(6, "testuser-4"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
				Name:        "testuser-3",
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(6, "testuser-4"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
				Name:        "testuser",
			},
			expectErrCode: &codes.PermissionDenied,
		},
		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 4,
		},
		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   s.origOrgIDs[1].String(),
			},
			expectErrCode:   &codes.PermissionDenied,
			expectResultNum: 0,
		},
		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(6, "testuser-4"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
			},
			expectErrCode:   &codes.PermissionDenied,
			expectResultNum: 0,
		},
		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 2,
		},
		{
			request: &pb.GetMembersRequest{
				// testuser-3 is organization admin and can view projects' member under the org
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[1].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetMembersRequest{
				Header:      getHeaderOfUser(5, "testuser-3"),
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   s.origProjectIDs[2].String(),
			},
			expectErrCode:   &codes.PermissionDenied,
			expectResultNum: 0,
		},
	}

	for _, test := range tests {
		gotReply, gotErr := s.pmSrv.GetMembers(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode == nil {
			s.Equal(test.expectResultNum, gotReply.Page.Total)
		}
	}
}

func (s *RestSvcTestSuite) TestGetQueueMembers() {
	tests := []*struct {
		request           *pb.GetQueueMembersRequest
		expectErrCode     *codes.ErrorCode
		expectResultNum   int64
		nonManagementMode bool
	}{
		{
			request: &pb.GetQueueMembersRequest{
				Header:    s.headerWithAdmin,
				ProjectId: s.origProjectIDs[0].String(),
				QueueId:   s.origQueueDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetQueueMembersRequest{
				Header:    getHeaderOfUser(6, "testuser-4"),
				ProjectId: s.origProjectIDs[0].String(),
				QueueId:   s.origQueueDs[0].String(),
			},
			expectErrCode:   &codes.PermissionDenied,
			expectResultNum: 0,
		},
		{
			request: &pb.GetQueueMembersRequest{
				Header:    getHeaderOfUser(5, "testuser-3"),
				ProjectId: s.origProjectIDs[0].String(),
				QueueId:   s.origQueueDs[0].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetQueueMembersRequest{
				Header:    getHeaderOfUser(6, "testuser-4"),
				ProjectId: s.origProjectIDs[1].String(),
				QueueId:   s.origQueueDs[1].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetQueueMembersRequest{
				Header:    getHeaderOfUser(5, "testuser-3"),
				ProjectId: s.origProjectIDs[1].String(),
				QueueId:   s.origQueueDs[1].String(),
			},
			expectErrCode:   nil,
			expectResultNum: 1,
		},
		{
			request: &pb.GetQueueMembersRequest{
				Header:    getHeaderOfUser(4, "testuser-2"),
				ProjectId: s.origProjectIDs[1].String(),
				QueueId:   s.origQueueDs[1].String(),
			},
			expectErrCode:   &codes.PermissionDenied,
			expectResultNum: 0,
		},
		{
			request: &pb.GetQueueMembersRequest{
				Header:    getHeaderOfUser(5, "testuser-3"),
				ProjectId: s.origProjectIDs[0].String(),
				QueueId:   s.origQueueDs[0].String(),
			},
			nonManagementMode: true,
			expectErrCode:     &codes.PermissionDenied,
			expectResultNum:   0,
		},
	}
	for _, test := range tests {
		if test.nonManagementMode {
			test.request.Header.Context.InManagementMode = false
		}
		gotReply, gotErr := s.pmSrv.GetQueueMembers(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode == nil {
			s.Equal(test.expectResultNum, gotReply.Page.Total)
		}
	}
}

func (s *RestSvcTestSuite) seedUserProjectMembershipForRecentJoined() {
	s.CreateTestProject()
	db := s.DB()
	tOlder := time.Now().Add(-2 * time.Hour)
	tNewer := time.Now().Add(-30 * time.Minute)

	for i, projID := range []types.UUID{s.projectIDs[0], s.projectIDs[1]} {
		pr := &api.UserPeerRelation{
			UserID:   1,
			PeerType: types.ProjectLevel,
			PeerID:   projID,
			Status:   apicommon.ACTIVE,
		}
		s.Require().NoError(db.Create(pr).Error)
		if i == 0 {
			s.Require().NoError(db.Model(pr).Update("created_at", tOlder).Error)
		} else {
			s.Require().NoError(db.Model(pr).Update("created_at", tNewer).Error)
		}
		role := &api.UserRelationRoles{
			UserPeerRelationID: pr.ID,
			RoleID:             apicommon.RoleIDMap[apicommon.ProjectRoleAdmin],
		}
		s.Require().NoError(db.Create(role).Error)
	}
}

func (s *RestSvcTestSuite) TestGetUserRecentJoinedProjects() {
	s.seedUserProjectMembershipForRecentJoined()

	hdr := getHeaderOfUser(1, "admin")
	hdr.Context.InManagementMode = false

	reply, err := s.pmSrv.GetUserRecentJoinedProjects(context.Background(), &pb.GetUserRecentJoinedProjectsRequest{
		Header: hdr,
		Page: &common.PagingRequest{
			Page:     1,
			PageSize: 10,
		},
	})
	s.Equal(nil, err)
	s.Equal(int64(2), reply.Page.Total)
	s.Len(reply.RecentProjectList, 2)
	s.Equal(s.projectIDs[1].String(), reply.RecentProjectList[0].ProjectInfo.Id)
	s.Equal(s.projectIDs[0].String(), reply.RecentProjectList[1].ProjectInfo.Id)
	s.NotEmpty(reply.RecentProjectList[0].JoinedAt)
}
