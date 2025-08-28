package dbmodel

import (
	"gorm.io/gorm"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
)

var testProjects []api.Project

type ProjectTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestProject(t *testing.T) {
	s := types.NewDatabaseWithDataSuite("../../../../deploy/platform/init/iam.sql",
		&iamapi.User{},
		&iamapi.Role{},
		&api.Organization{},
		&api.Project{})

	suite.Run(t, &ProjectTestSuite{DatabaseSuiteWithData: s})
}

func (s *ProjectTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

func (s *ProjectTestSuite) InitTestData() {
	db := s.DB()

	testOrganizations = []api.Organization{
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
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:    "Test-org-2",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
	}

	testProjects = []api.Project{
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
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:           "Test-proj-2",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-proj-2",
			Status:         "active",
			OrganizationID: testOrganizations[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second * 2),
			},
			Name:           "测试项目-1",
			Creator:        1,
			Owner:          2,
			Description:    "处于frozen状态的测试项目-1",
			Status:         "frozen",
			OrganizationID: testOrganizations[1].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second * 3),
			},
			Name:           "测试项目-2",
			Creator:        1,
			Owner:          2,
			Description:    "处于deleting状态的测试项目-2",
			Status:         "deleting",
			OrganizationID: testOrganizations[1].ID,
		},
	}

	db.CreateInBatches(&testOrganizations, 10)
	db.CreateInBatches(&testProjects, 10)

}
func (s *ProjectTestSuite) TestProject() {
	db := s.DB()
	pmDB := NewDBModel(db)

	tests := []struct {
		query               api.ProjectQuery
		returnErrOnNotExist bool
		expectedErr         error
		expectedIDList      []string
		expectedCreator     []authmanager.UserBasicInfo
		expectedOwner       []authmanager.UserBasicInfo
		expectTotal         int64
	}{
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test-proj-1",
				},
			},
			expectedIDList: []string{
				testProjects[0].ID.String(),
			},
			expectedCreator: []authmanager.UserBasicInfo{
				{
					UserId:      testProjects[0].Creator,
					UserName:    "admin",
					DisplayName: "admin",
					Email:       "admin@test.com",
				},
			},
			expectedOwner: []authmanager.UserBasicInfo{
				{
					UserId:      testProjects[0].Owner,
					UserName:    "admin",
					DisplayName: "admin",
					Email:       "admin@test.com",
				},
			},
			expectTotal: 1,
		},
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test-proj",
				},
			},
			expectedIDList: []string{
				testProjects[1].ID.String(),
				testProjects[0].ID.String(),
			},
			expectTotal: 2,
		},
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "-1",
				},
			},
			expectedIDList: []string{
				testProjects[2].ID.String(),
				testProjects[0].ID.String(),
			},
			expectTotal: 2,
		},
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "测试",
				},
			},
			expectedIDList: []string{
				testProjects[3].ID.String(),
				testProjects[2].ID.String(),
			},
			expectTotal: 2,
		},
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen"},
				},
			},
			expectedIDList: []string{
				testProjects[2].ID.String(),
			},
			expectedCreator: []authmanager.UserBasicInfo{
				{
					UserId:      testProjects[2].Creator,
					UserName:    "admin",
					DisplayName: "admin",
					Email:       "admin@test.com",
				},
			},
			expectedOwner: []authmanager.UserBasicInfo{
				{
					UserId:      testProjects[2].Owner,
					UserName:    "guest",
					DisplayName: "guest",
					Email:       "guest@test.com",
				},
			},
			expectTotal: 1,
		},
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
			},
			expectedIDList: []string{
				testProjects[2].ID.String(),
				testProjects[1].ID.String(),
				testProjects[0].ID.String(),
			},
			expectTotal: 3,
		},
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Id: testProjects[2].ID,
				},
			},
			expectedIDList: []string{
				testProjects[2].ID.String(),
			},
			expectTotal: 1,
		},
		{
			query: api.ProjectQuery{
				PageOrderQueryParam: api.PageOrderQueryParam{
					PageNo:   1,
					PageSize: 3,
					Order:    "name",
					Sort:     "asc",
				},
			},
			expectedIDList: []string{
				testProjects[0].ID.String(),
				testProjects[1].ID.String(),
				testProjects[2].ID.String(),
			},
			expectTotal: 4,
		},
		{
			query: api.ProjectQuery{
				PageOrderQueryParam: api.PageOrderQueryParam{
					PageNo:   2,
					PageSize: 2,
					Order:    "name",
				},
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
			},
			expectedIDList: []string{
				testProjects[0].ID.String(),
			},
			expectTotal: 3,
		},
		{
			query: api.ProjectQuery{
				PageOrderQueryParam: api.PageOrderQueryParam{
					PageNo:   1,
					PageSize: 2,
					Order:    "name",
				},
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
				OrganizationId: testOrganizations[0].ID,
			},
			expectedIDList: []string{
				testProjects[1].ID.String(),
				testProjects[0].ID.String(),
			},
			expectTotal: 2,
		},
		{
			query: api.ProjectQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"deleting"},
					Name:   "Test",
				},
			},
			returnErrOnNotExist: true,
			expectedErr:         gorm.ErrRecordNotFound,
			expectedIDList:      nil,
			expectTotal:         0,
		},
	}

	for _, test := range tests {
		gotList, gotTotal, gotErr := pmDB.GetProjectList(&test.query, test.returnErrOnNotExist)
		s.Equal(test.expectedErr, gotErr)
		s.Equal(len(test.expectedIDList), len(gotList))
		for i, id := range test.expectedIDList {
			s.Equal(id, gotList[i].Project.ID.String())
		}
		for i := range test.expectedCreator {
			user := &test.expectedCreator[i]
			s.Equal(user.UserId, gotList[i].CreatorID)
			s.Equal(user.UserName, gotList[i].CreatorName)
			s.Equal(user.DisplayName, gotList[i].CreatorDisplayName)
			s.Equal(user.Email, gotList[i].CreatorEmail)
		}
		for i := range test.expectedOwner {
			user := &test.expectedOwner[i]
			s.Equal(user.UserId, gotList[i].OwnerID)
			s.Equal(user.UserName, gotList[i].OwnerName)
			s.Equal(user.DisplayName, gotList[i].OwnerDisplayName)
			s.Equal(user.Email, gotList[i].OwnerEmail)
		}
		s.Equal(test.expectTotal, gotTotal)
	}
}
