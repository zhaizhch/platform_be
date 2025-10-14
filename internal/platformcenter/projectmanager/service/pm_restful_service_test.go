package service

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"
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
}

func TestRestSvc(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{
			"../../../../deploy/platform/schema/iam.sql",
			"../../../../deploy/platform/init/iam.sql",
		},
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
		pmDBModel: dbmodel.NewDBModel(s.DB()),
	}
}

func (s *RestSvcTestSuite) SetupTest() {
	_ = s.DB().Migrator().DropTable(&iamapi.User{}, &api.Organization{}, &api.Project{}, &api.Queue{})
	s.DatabaseSuiteWithData.SetupTest()
}

func (s *RestSvcTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

func (s *RestSvcTestSuite) InitTestData() {
	for i := 0; i < 3; i++ {
		s.organizationIDs[i] = types.NewUUID()
		s.projectIDs[i] = types.NewUUID()
		s.queueIDs[i] = types.NewUUID()
	}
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
	headerWithAdmin := &common.Header{
		User: &common.User{
			Id:       1,
			Username: "admin",
		},
	}

	_, gotErr := s.pmSrv.CreateOrgUnit(context.Background(), &pb.CreateOrgUnitRequest{
		Header:      headerWithAdmin,
		OrgUnitType: api.OrgUnitTypeOrganizations,
		ParentId:    "",
	})
	s.Equal(nil, gotErr)

	// need create organization for followed project create testing
	s.CreateTestOrganization()

	tests := []struct {
		request       *pb.CreateOrgUnitRequest
		expectErrCode *codes.ErrorCode
		expectErrMsg  string
	}{
		{
			request: &pb.CreateOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    s.organizationIDs[0].String(),
			},
			expectErrCode: nil,
		},

		{
			request: &pb.CreateOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				ParentId:    "",
			},
			expectErrCode: &codes.FailCreateProject,
			expectErrMsg:  "organization id must be specified",
		},
	}

	for _, test := range tests {
		_, gotErr := s.pmSrv.CreateOrgUnit(context.Background(), test.request)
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

	headerWithAdmin := &common.Header{
		User: &common.User{
			Id:       1,
			Username: "admin",
		},
	}

	tests := []struct {
		request       *pb.DeleteOrgUnitRequest
		expectErrCode *codes.ErrorCode
	}{
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   testDeleteOrganizations[0].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   testDeleteOrganizations[1].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				OrgUnitId:   testDeleteOrganizations[2].ID.String(),
			},
			expectErrCode: &codes.FailDeleteOnStatusFailure,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   testDeleteProjects[0].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   testDeleteProjects[1].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				OrgUnitId:   testDeleteProjects[2].ID.String(),
			},
			expectErrCode: &codes.FailDeleteOnStatusFailure,
		},
	}

	for _, test := range tests {
		_, gotErr := s.pmSrv.DeleteOrgUnit(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
	}

	tests2 := []struct {
		request       *pb.DeleteQueueRequest
		expectErrCode *codes.ErrorCode
	}{
		{
			request: &pb.DeleteQueueRequest{
				Header:  headerWithAdmin,
				QueueId: testDeleteQueues[0].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  headerWithAdmin,
				QueueId: testDeleteQueues[1].ID.String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.DeleteQueueRequest{
				Header:  headerWithAdmin,
				QueueId: testDeleteQueues[2].ID.String(),
			},
			expectErrCode: &codes.FailDeleteOnStatusFailure,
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

	headerWithAdmin := &common.Header{
		User: &common.User{
			Id:       1,
			Username: "admin",
		},
	}

	tests := []struct {
		request       *pb.CreateQueueRequest
		expectErrCode *codes.ErrorCode
		expectErrMsg  string
	}{
		{
			request: &pb.CreateQueueRequest{
				Header:    headerWithAdmin,
				ProjectId: s.projectIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pb.CreateQueueRequest{
				Header:    headerWithAdmin,
				ProjectId: s.projectIDs[1].String(),
			},
			expectErrCode: &codes.InactiveUserOrOrgUnit,
		},
		{
			request: &pb.CreateQueueRequest{
				Header:    headerWithAdmin,
				ProjectId: s.projectIDs[2].String(),
			},
			expectErrCode: &codes.InactiveUserOrOrgUnit,
		},
		// todo - add permission related cases
	}

	for _, test := range tests {
		_, gotErr := s.pmSrv.CreateQueue(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode != nil {
			s.ErrorContains(gotErr, test.expectErrMsg)
		}
	}
}
