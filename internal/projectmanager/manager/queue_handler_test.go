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

type QueueHandlerTestSuite struct {
	*types.DatabaseSuiteWithData
	pmcManager PMCManager
}

func TestQueueHandler(t *testing.T) {
	ds := types.NewDatabaseWithDataSuite(
		[]string{
			"../../../deploy/platform/schema/iam.sql",
			"../../../deploy/platform/schema/project.sql",
			"../../../deploy/platform/init/iam.sql",
		},
	)
	suite.Run(t, &QueueHandlerTestSuite{DatabaseSuiteWithData: ds})
}

func (s *QueueHandlerTestSuite) SetupSuite() {
	s.DatabaseSuiteWithData.SetupSuite()

	s.pmcManager = PMCManager{
		pmDBModel:  dbmodelapiserver.NewDBModel(s.DB()),
		pmcDBModel: dbmodel.NewDBModel(s.DB()),
		qmcClient:  client.FakeQMInstance,
	}
}

func (s *QueueHandlerTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
}

func (s *QueueHandlerTestSuite) TestCreateDeleteQueue() {
	headerWithAdmin := &common.Header{
		User: &common.User{
			Id:       1,
			Username: "admin",
		},
	}

	// create an organization
	org := struct {
		request       *pbcenter.CreateOrgUnitRequest
		expectErrCode *codes.ErrorCode
	}{
		request: &pbcenter.CreateOrgUnitRequest{
			Header:      headerWithAdmin,
			OrgUnitType: api.OrgUnitTypeOrganizations,
			Name:        "Test-org2",
			OwnerId:     1,
			Description: "Test org2",
		},
		expectErrCode: nil,
	}
	var orgID types.UUID
	reply, gotErr := s.pmcManager.CreateOrgUnit(context.Background(), org.request)
	s.Equal(org.expectErrCode, errors.ErrorCode(gotErr))
	if org.expectErrCode == nil {
		id, err := types.ParseUUID(reply.Id)
		s.Nil(err)
		orgID = id
	}

	// create a project
	proj := struct {
		request       *pbcenter.CreateOrgUnitRequest
		expectErrCode *codes.ErrorCode
	}{
		request: &pbcenter.CreateOrgUnitRequest{
			Header:      headerWithAdmin,
			OrgUnitType: api.OrgUnitTypeProjects,
			Name:        "Test-org2-proj1",
			OwnerId:     1,
			ParentId:    orgID.String(),
		},
		expectErrCode: nil,
	}
	var projID types.UUID
	reply, gotErr = s.pmcManager.CreateOrgUnit(context.Background(), proj.request)
	s.Equal(proj.expectErrCode, errors.ErrorCode(gotErr))
	if proj.expectErrCode == nil {
		id, err := types.ParseUUID(reply.Id)
		s.Nil(err)
		projID = id
	}

	// test queues
	queueTests := []struct {
		request       *pbcenter.CreateQueueRequest
		expectErrCode *codes.ErrorCode
	}{
		{
			request: &pbcenter.CreateQueueRequest{
				Header:      headerWithAdmin,
				ProjectId:   projID.String(),
				Name:        "Test-queue1",
				Description: "Test queue1",
			},
			expectErrCode: nil,
		},

		{
			request: &pbcenter.CreateQueueRequest{
				Header:      headerWithAdmin,
				ProjectId:   projID.String(),
				Name:        "Test-queue2",
				Description: "Test queue2",
			},
			expectErrCode: nil,
		},
		{
			request: &pbcenter.CreateQueueRequest{
				Header:      headerWithAdmin,
				ProjectId:   projID.String(),
				Name:        "Test-queue1",
				Description: "Test queue1",
			},
			expectErrCode: &codes.FailOnDBOperations,
		},
	}

	var quenueIDs []types.UUID
	for _, test := range queueTests {
		reply, gotErr := s.pmcManager.CreateQueue(context.Background(), test.request)
		s.Equal(test.expectErrCode, errors.ErrorCode(gotErr))
		if test.expectErrCode == nil {
			id, err := types.ParseUUID(reply.Id)
			s.Nil(err)
			quenueIDs = append(quenueIDs, id)
		}
	}
	s.Equal(2, len(quenueIDs))

	_, gotErr = s.pmcManager.DeleteQueue(context.Background(), &pbcenter.DeleteQueueRequest{
		Header:  headerWithAdmin,
		QueueId: quenueIDs[0].String(),
	})
	s.Nil(gotErr)

	_, gotErr = s.pmcManager.DeleteQueue(context.Background(), &pbcenter.DeleteQueueRequest{
		Header:  headerWithAdmin,
		QueueId: quenueIDs[1].String(),
	})
	s.Nil(gotErr)

	_, gotErr = s.pmcManager.DeleteQueue(context.Background(), &pbcenter.DeleteQueueRequest{
		Header:  headerWithAdmin,
		QueueId: types.NewUUID().String(),
	})
	s.Nil(gotErr)
}
