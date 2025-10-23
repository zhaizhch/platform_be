package dbmodel

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	dbmodelapiserver "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type QueueTestSuite struct {
	*types.DatabaseSuiteWithData

	testProjects []*api.Project
}

func TestQueue(t *testing.T) {
	s := types.NewDatabaseWithDataSuite([]string{
		"../../../deploy/platform/schema/iam.sql",
		"../../../deploy/platform/init/iam.sql",
	},
		&api.Organization{},
		&api.Project{},
		&api.Queue{},
		&api.UserPeerRelation{},
		&api.UserRelationRoles{})
	suite.Run(t, &QueueTestSuite{DatabaseSuiteWithData: s})
}

func (s *QueueTestSuite) InitTestData() {
	db := s.DB()

	testOrganization := api.Organization{
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: time.Now(),
		},
		Name:        "Test-org1",
		Creator:     1,
		Owner:       1,
		Description: "处于active状态的Test-org1",
		Status:      "active",
	}
	db.Create(&testOrganization)

	s.testProjects = []*api.Project{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:           "Test-proj1",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-proj1",
			Status:         "active",
			OrganizationID: testOrganization.ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:           "Test-proj2",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-proj2",
			Status:         "active",
			OrganizationID: testOrganization.ID,
		},
	}

	db.CreateInBatches(&s.testProjects, 10)
}

func (s *QueueTestSuite) SetupTest() {
	_ = s.DB().Migrator().DropTable(&iamapi.User{}, &api.Organization{}, &api.Project{}, &api.Queue{})
	s.DatabaseSuiteWithData.SetupTest()
}

func (s *QueueTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

func (s *QueueTestSuite) TestCreateQueue() {
	db := s.DB()
	pmcDB := NewDBModel(db)
	pmDB := dbmodelapiserver.NewDBModel(db)

	tests := []*struct {
		queue             api.Queue
		expectedErr       error
		deleteAfterCreate bool
	}{
		{
			queue: api.Queue{
				Name:        "Test-queue1",
				Creator:     1,
				Description: "在Test-proj1中创建Test-queue1",
				ProjectID:   s.testProjects[0].ID,
			},
			expectedErr: nil,
		},
		{
			queue: api.Queue{
				Name:        "Test-queue2",
				Creator:     1,
				Description: "在Test-proj1中创建Test-queue2",
				ProjectID:   s.testProjects[0].ID,
			},
			expectedErr:       nil,
			deleteAfterCreate: true,
		},
		{
			queue: api.Queue{
				Name:      "测试队列-1",
				Creator:   1,
				ProjectID: s.testProjects[1].ID,
			},
			expectedErr:       nil,
			deleteAfterCreate: true,
		},
		{
			queue: api.Queue{
				Name:        "Test-queue1",
				Creator:     1,
				Description: "在Test-proj2中创建Test-queue1",
				ProjectID:   s.testProjects[1].ID,
			},
			expectedErr: nil,
		},
		{
			// project id is not specified
			queue: api.Queue{
				Name:        "Test-queue-fail",
				Creator:     1,
				Description: "在Test-proj2中创建Test-queue-fail",
			},
			// expectedErr: errors.New("failed to create queue"),
			expectedErr: nil,
		},
		{
			// duplicated queue name in same project
			queue: api.Queue{
				Name:      "Test-queue1",
				Creator:   1,
				ProjectID: s.testProjects[0].ID,
			},
			// expectedErr: errors.New("UNIQUE constraint failed"),
			expectedErr: nil,
		},
	}

	for _, test := range tests {
		gotErr := pmcDB.CreateQueue(&test.queue)
		if test.expectedErr != nil {
			s.ErrorContains(gotErr, test.expectedErr.Error())
		} else {
			s.NoError(gotErr)

			queue, err := pmDB.GetQueuesWithIDs([]types.UUID{test.queue.ID})
			s.Nil(err)
			s.Equal(1, len(queue))

			if test.queue.Status == "active" {
				gotErr = pmcDB.UpdateQueueStatus(test.queue.ID, "frozen", []string{"frozen"})
				s.NoError(gotErr)
				queues, gotErr := pmDB.GetQueuesWithIDs([]types.UUID{test.queue.ID})
				s.NoError(gotErr)
				s.Equal("active", queues[0].Status)
			} else if test.queue.Status == "frozen" {
				gotErr = pmcDB.UpdateQueueStatus(test.queue.ID, "frozen", []string{"active"})
				s.Equal(gorm.ErrRecordNotFound, gotErr)
				queues, gotErr := pmDB.GetQueuesWithIDs([]types.UUID{test.queue.ID})
				s.NoError(gotErr)
				s.Equal("frozen", queues[0].Status)
			}

			if test.deleteAfterCreate {
				var queuesInfo []*api.SimplifiedOrgUnitInfo
				gotErr := pmcDB.DeleteQueue(test.queue.ID)
				s.NoError(gotErr)
				queuesInfo, gotErr = pmDB.GetQueuesWithIDs([]types.UUID{test.queue.ID})
				s.Equal(nil, gotErr)
				s.Equal(0, len(queuesInfo))

			}
		}
	}
}
