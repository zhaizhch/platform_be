package dbmodel

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

var testQueues []*api.Queue

type QueueTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestQueue(t *testing.T) {
	s := types.NewDatabaseWithDataSuite([]string{"../../../../deploy/platform/init/iam.sql"},
		&iamapi.User{},
		&iamapi.Role{},
		&api.Organization{},
		&api.Project{},
		&api.Queue{})

	suite.Run(t, &QueueTestSuite{DatabaseSuiteWithData: s})
}

func (s *QueueTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

type QueueInfo struct {
	Creator          authmanager.UserSimplifiedInfo
	ProjectID        string
	ProjectName      string
	OrganizationID   string
	OrganizationName string
}

var QueueInfoMap map[string]*QueueInfo

func (s *QueueTestSuite) InitTestData() {
	db := s.DB()

	testOrganizations = []*api.Organization{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:    "Test-org-1",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
	}

	testProjects = []*api.Project{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:           "Test-proj-1",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-proj-1",
			Status:         "active",
			OrganizationID: testOrganizations[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:           "Test-proj-2",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-proj-2",
			Status:         "active",
			OrganizationID: testOrganizations[0].ID,
		},
	}

	testQueues = []*api.Queue{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:        "Test-queue-1",
			Creator:     1,
			Description: "处于active状态的Test-queue-1",
			Status:      "active",
			ProjectID:   testProjects[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:        "Test-queue-2",
			Creator:     1,
			Description: "处于active状态的Test-queue-2",
			Status:      "active",
			ProjectID:   testProjects[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second * 2),
			},
			Name:        "Test-queue-3",
			Creator:     1,
			Description: "处于frozen状态的Test-queue-3",
			Status:      "frozen",
			ProjectID:   testProjects[1].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second * 3),
			},
			Name:        "Test-queue-4",
			Creator:     2,
			Description: "处于deleting状态的Test-queue-4",
			Status:      "deleting",
			ProjectID:   testProjects[1].ID,
		},
	}

	db.CreateInBatches(&testOrganizations, 10)
	db.CreateInBatches(&testProjects, 10)
	db.CreateInBatches(&testQueues, 10)

	QueueInfoMap = map[string]*QueueInfo{
		testQueues[0].ID.String(): &QueueInfo{
			Creator: authmanager.UserSimplifiedInfo{
				UserId:      testQueues[0].Creator,
				DisplayName: "admin",
				Email:       "admin@test.com",
			},
			ProjectID:        testProjects[0].ID.String(),
			ProjectName:      testProjects[0].Name,
			OrganizationID:   testOrganizations[0].ID.String(),
			OrganizationName: testOrganizations[0].Name,
		},
		testQueues[1].ID.String(): &QueueInfo{
			Creator: authmanager.UserSimplifiedInfo{
				UserId:      testQueues[1].Creator,
				DisplayName: "admin",
				Email:       "admin@test.com",
			},
			ProjectID:        testProjects[0].ID.String(),
			ProjectName:      testProjects[0].Name,
			OrganizationID:   testOrganizations[0].ID.String(),
			OrganizationName: testOrganizations[0].Name,
		},
		testQueues[2].ID.String(): &QueueInfo{
			Creator: authmanager.UserSimplifiedInfo{
				UserId:      testQueues[2].Creator,
				DisplayName: "admin",
				Email:       "admin@test.com",
			},
			ProjectID:        testProjects[1].ID.String(),
			ProjectName:      testProjects[1].Name,
			OrganizationID:   testOrganizations[0].ID.String(),
			OrganizationName: testOrganizations[0].Name,
		},
		testQueues[3].ID.String(): &QueueInfo{
			Creator: authmanager.UserSimplifiedInfo{
				UserId:      testQueues[3].Creator,
				DisplayName: "guest",
				Email:       "guest@test.com",
			},
			ProjectID:        testProjects[1].ID.String(),
			ProjectName:      testProjects[1].Name,
			OrganizationID:   testOrganizations[0].ID.String(),
			OrganizationName: testOrganizations[0].Name,
		},
	}
}

func (s *QueueTestSuite) TestQueue() {
	db := s.DB()
	pmDB := NewDBModel(db)

	tests := []*struct {
		query             api.QueueQuery
		expectedErr       error
		expectQueueIDList []types.UUID
		expectTotal       int64
	}{
		{
			query: api.QueueQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test-queue-1",
				},
			},
			expectQueueIDList: []types.UUID{testQueues[0].ID},
			expectTotal:       1,
		},
		{
			query: api.QueueQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test-queue",
				},
			},
			expectQueueIDList: []types.UUID{
				testQueues[3].ID,
				testQueues[2].ID,
				testQueues[1].ID,
				testQueues[0].ID,
			},
			expectTotal: 4,
		},
		{
			query: api.QueueQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen"},
				},
			},
			expectQueueIDList: []types.UUID{testQueues[2].ID},
			expectTotal:       1,
		},
		{
			query: api.QueueQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
			},
			expectQueueIDList: []types.UUID{
				testQueues[2].ID,
				testQueues[1].ID,
				testQueues[0].ID,
			},
			expectTotal: 3,
		},
		{
			query: api.QueueQuery{
				CommonQueryParam: api.CommonQueryParam{
					Id: testQueues[2].ID,
				},
			},
			expectQueueIDList: []types.UUID{
				testQueues[2].ID,
			},
			expectTotal: 1,
		},
		{
			query: api.QueueQuery{
				PageOrderQueryParam: api.PageOrderQueryParam{
					PageNo:   1,
					PageSize: 3,
					Order:    "name",
					Sort:     "asc",
				},
			},
			expectQueueIDList: []types.UUID{
				testQueues[0].ID,
				testQueues[1].ID,
				testQueues[2].ID,
			},
			expectTotal: 4,
		},
		{
			query: api.QueueQuery{
				PageOrderQueryParam: api.PageOrderQueryParam{
					PageNo:   2,
					PageSize: 2,
					Order:    "name",
				},
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
			},
			expectQueueIDList: []types.UUID{
				testQueues[0].ID,
			},
			expectTotal: 3,
		},
		{
			query: api.QueueQuery{
				PageOrderQueryParam: api.PageOrderQueryParam{
					PageNo:   1,
					PageSize: 2,
					Order:    "name",
				},
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
				ProjectId: testProjects[0].ID,
			},
			expectQueueIDList: []types.UUID{
				testQueues[1].ID,
				testQueues[0].ID,
			},
			expectTotal: 2,
		},
		{
			query: api.QueueQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"deleting"},
					Name:   "Test",
				},
				ProjectId: testProjects[1].ID,
			},
			expectQueueIDList: []types.UUID{testQueues[3].ID},
			expectTotal:       1,
		},
		{
			query: api.QueueQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"active"},
					Name:   "Test",
				},
				ProjectId: testProjects[1].ID,
			},
			expectedErr:       gorm.ErrRecordNotFound,
			expectQueueIDList: nil,
			expectTotal:       0,
		},
	}

	for _, test := range tests {
		gotList, gotTotal, gotErr := pmDB.GetQueueList(&test.query)
		s.Equal(test.expectedErr, gotErr)
		s.Equal(len(test.expectQueueIDList), len(gotList))
		for i, id := range test.expectQueueIDList {
			s.Equal(id, gotList[i].Queue.ID)
		}
		for i := range gotList {
			expectQueueInfo := QueueInfoMap[gotList[i].ID.String()]
			expectCreator := &expectQueueInfo.Creator

			s.Equal(expectCreator.UserId, gotList[i].CreatorID)
			s.Equal(expectCreator.DisplayName, gotList[i].CreatorDisplayName)
			s.Equal(expectCreator.Email, gotList[i].CreatorEmail)

			s.Equal(expectQueueInfo.ProjectID, gotList[i].ProjectId.String())
			s.Equal(expectQueueInfo.ProjectName, gotList[i].ProjectName)
			s.Equal(expectQueueInfo.OrganizationID, gotList[i].OrganizationId.String())
			s.Equal(expectQueueInfo.OrganizationName, gotList[i].OrganizationName)

		}
		s.Equal(test.expectTotal, gotTotal)

		gotList2, gotErr2 := pmDB.GetQueuesWithIDs(test.expectQueueIDList)
		s.Equal(nil, gotErr2)
		s.Equal(len(test.expectQueueIDList), len(gotList2))
	}
}
