// Package manager
package manager

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	dbmodelapiserver "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/projectmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"github.com/stretchr/testify/suite"
)

type OrgProHandlerTestSuite struct {
	*types.DatabaseSuiteWithData

	pmcManager PMCManager

	organizationIDs [3]types.UUID
	projectIDs      [3]types.UUID
	queueIDs        [3]types.UUID
}

func TestOrgProjHandler(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{
			"../../../deploy/platform/schema/iam.sql",
			"../../../deploy/platform/init/iam.sql",
		},
		&api.Organization{},
		&api.Project{},
		&api.Queue{},
		&api.UserPeerRelation{},
		&api.UserRelationRoles{},
	)
	suite.Run(t, &OrgProHandlerTestSuite{DatabaseSuiteWithData: ds})
}

func (s *OrgProHandlerTestSuite) SetupSuite() {
	s.DatabaseSuiteWithData.SetupSuite()

	s.pmcManager = PMCManager{
		pmDBModel:  dbmodelapiserver.NewDBModel(s.DB()),
		pmcDBModel: dbmodel.NewDBModel(s.DB()),
		qmcClient:  client.FakeQMInstance,
		jmClient:   client.NewFakeJMClient(),
	}
	s.pmcManager.orgUnitsDelHandler = NewSafeDeletingHandler(&s.pmcManager)
	s.pmcManager.orgUnitsDelHandler.setFakeClients()
}

func (s *OrgProHandlerTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

func (s *OrgProHandlerTestSuite) InitTestData() {
	for i := 0; i < 3; i++ {
		s.organizationIDs[i] = types.NewUUID()
		s.projectIDs[i] = types.NewUUID()
		s.queueIDs[i] = types.NewUUID()
	}
}

func (s *OrgProHandlerTestSuite) TestCreateDeleteOrgUnit() {
	headerWithAdmin := &common.Header{
		User: &common.User{
			Id:       1,
			Username: "admin",
		},
	}

	orgTests := []struct {
		request       *pbcenter.CreateOrgUnitRequest
		expectErrCode *codes.ErrorCode
	}{
		{
			request: &pbcenter.CreateOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				Name:        "Test-org1",
				OwnerId:     1,
				Description: "Test org1",
			},
			expectErrCode: nil,
		},
		{
			request: &pbcenter.CreateOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeOrganizations,
				Name:        "Test-org1",
				OwnerId:     1,
				Description: "Test org1",
			},
			expectErrCode: &codes.FailOnDBOperations,
		},
	}

	var orgIDs []types.UUID
	for _, test := range orgTests {
		reply, gotErr := s.pmcManager.CreateOrgUnit(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode == nil {
			id, err := types.ParseUUID(reply.Id)
			s.Nil(err)
			orgIDs = append(orgIDs, id)
		}
	}

	projectTests := []struct {
		request       *pbcenter.CreateOrgUnitRequest
		expectErrCode *codes.ErrorCode
	}{
		{
			request: &pbcenter.CreateOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				Name:        "Test-org1-proj1",
				OwnerId:     1,
				ParentId:    orgIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pbcenter.CreateOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				Name:        "Test-org1-proj2",
				OwnerId:     1,
				ParentId:    orgIDs[0].String(),
			},
			expectErrCode: nil,
		},
		{
			request: &pbcenter.CreateOrgUnitRequest{
				Header:      headerWithAdmin,
				OrgUnitType: api.OrgUnitTypeProjects,
				Name:        "Test-org1-proj3",
				OwnerId:     0,
				ParentId:    orgIDs[0].String(),
			},
			// 通过gorm创建的表无法验证字段相关的限制，disable该case
			// expectErrCode: &codes.FailOnDBOperations,
			expectErrCode: nil,
		},
	}

	var projectIDs []types.UUID
	for _, test := range projectTests {
		reply, gotErr := s.pmcManager.CreateOrgUnit(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode == nil {
			id, err := types.ParseUUID(reply.Id)
			s.Nil(err)
			projectIDs = append(projectIDs, id)
		}
	}

	// delete an organization which has projects
	_, gotErr := s.pmcManager.DeleteOrgUnit(context.Background(), &pbcenter.DeleteOrgUnitRequest{
		Header:      headerWithAdmin,
		OrgUnitType: string(api.OrgUnitTypeOrganizations),
		OrgUnitId:   orgIDs[0].String(),
	})
	s.NotNil(gotErr)
	s.Equal(&codes.FailDeleteOrganizationWithProjects, errors.ErrorCode(gotErr))

	_, gotErr = s.pmcManager.DeleteOrgUnit(context.Background(), &pbcenter.DeleteOrgUnitRequest{
		Header:      headerWithAdmin,
		OrgUnitType: string(api.OrgUnitTypeProjects),
		OrgUnitId:   projectIDs[0].String(),
	})
	s.Nil(gotErr)

	gotErr = s.pmcManager.pmcDBModel.UpdateProjectStatus(projectIDs[1], "frozen", nil)
	s.Nil(gotErr)

	_, gotErr = s.pmcManager.DeleteOrgUnit(context.Background(), &pbcenter.DeleteOrgUnitRequest{
		Header:      headerWithAdmin,
		OrgUnitType: string(api.OrgUnitTypeProjects),
		OrgUnitId:   projectIDs[1].String(),
	})
	s.Nil(gotErr)

	_, gotErr = s.pmcManager.DeleteOrgUnit(context.Background(), &pbcenter.DeleteOrgUnitRequest{
		Header:      headerWithAdmin,
		OrgUnitType: string(api.OrgUnitTypeOrganizations),
		OrgUnitId:   orgIDs[0].String(),
	})
	s.NotNil(gotErr)
	s.Equal(&codes.FailDeleteOrganizationWithProjects, errors.ErrorCode(gotErr))
}
