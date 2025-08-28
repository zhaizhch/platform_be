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

var testOrganizations []api.Organization

type OrganizationTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestOrganization(t *testing.T) {
	s := types.NewDatabaseWithDataSuite("../../../../deploy/platform/init/iam.sql",
		&iamapi.User{},
		&iamapi.Role{},
		&api.Organization{})
	suite.Run(t, &OrganizationTestSuite{DatabaseSuiteWithData: s})
}

func (s *OrganizationTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

func (s *OrganizationTestSuite) InitTestData() {
	db := s.DB()

	testOrganizations = []api.Organization{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:        "Test-org-1",
			Creator:     1,
			Owner:       1,
			Description: "处于active状态的Test-org-1",
			Status:      "active",
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:        "Test-org-2",
			Creator:     1,
			Owner:       1,
			Description: "处于active状态的Test-org-2",
			Status:      "active",
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second * 2),
			},
			Name:        "测试组织-1",
			Creator:     1,
			Owner:       2,
			Description: "处于frozen状态的测试组织-1",
			Status:      "frozen",
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second * 3),
			},
			Name:        "测试组织-2",
			Creator:     1,
			Owner:       2,
			Description: "处于deleting状态的测试组织-2",
			Status:      "deleting",
		},
	}

	db.CreateInBatches(&testOrganizations, 10)
}
func (s *OrganizationTestSuite) TestOrganization() {
	db := s.DB()
	pmDB := NewDBModel(db)

	tests := []struct {
		query               api.OrganizationQuery
		returnErrOnNotExist bool
		expectedErr         error
		expectedIDList      []string
		expectedCreator     []authmanager.UserBasicInfo
		expectedOwner       []authmanager.UserBasicInfo
		expectTotal         int64
	}{
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test-org-1",
				},
			},
			expectedIDList: []string{
				testOrganizations[0].ID.String(),
			},
			expectedCreator: []authmanager.UserBasicInfo{
				{
					UserId:      testOrganizations[0].Creator,
					UserName:    "admin",
					DisplayName: "admin",
					Email:       "admin@test.com",
				},
			},
			expectedOwner: []authmanager.UserBasicInfo{
				{
					UserId:      testOrganizations[0].Owner,
					UserName:    "admin",
					DisplayName: "admin",
					Email:       "admin@test.com",
				},
			},
			expectTotal: 1,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test-org",
				},
			},
			expectedIDList: []string{
				testOrganizations[1].ID.String(),
				testOrganizations[0].ID.String(),
			},
			expectTotal: 2,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "-1",
				},
			},
			expectedIDList: []string{
				testOrganizations[2].ID.String(),
				testOrganizations[0].ID.String(),
			},
			expectTotal: 2,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "测试",
				},
			},
			expectedIDList: []string{
				testOrganizations[3].ID.String(),
				testOrganizations[2].ID.String(),
			},
			expectTotal: 2,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen"},
				},
			},
			expectedIDList: []string{
				testOrganizations[2].ID.String(),
			},
			expectedCreator: []authmanager.UserBasicInfo{
				{
					UserId:      testOrganizations[2].Creator,
					UserName:    "admin",
					DisplayName: "admin",
					Email:       "admin@test.com",
				},
			},
			expectedOwner: []authmanager.UserBasicInfo{
				{
					UserId:      testOrganizations[2].Owner,
					UserName:    "guest",
					DisplayName: "guest",
					Email:       "guest@test.com",
				},
			},
			expectTotal: 1,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
			},
			expectedIDList: []string{
				testOrganizations[2].ID.String(),
				testOrganizations[1].ID.String(),
				testOrganizations[0].ID.String(),
			},
			expectTotal: 3,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Id: testOrganizations[2].ID,
				},
			},
			expectedIDList: []string{
				testOrganizations[2].ID.String(),
			},
			expectTotal: 1,
		},
		{
			query: api.OrganizationQuery{
				PageOrderQueryParam: api.PageOrderQueryParam{
					PageNo:   1,
					PageSize: 3,
					Order:    "name",
					Sort:     "asc",
				},
			},
			expectedIDList: []string{
				testOrganizations[0].ID.String(),
				testOrganizations[1].ID.String(),
				testOrganizations[2].ID.String(),
			},
			expectTotal: 4,
		},
		{
			query: api.OrganizationQuery{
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
				testOrganizations[0].ID.String(),
			},
			expectTotal: 3,
		},
		{
			query: api.OrganizationQuery{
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
		gotList, gotTotal, gotErr := pmDB.GetOrganizationList(&test.query, test.returnErrOnNotExist)
		s.Equal(test.expectedErr, gotErr)
		s.Equal(len(test.expectedIDList), len(gotList))
		for i, id := range test.expectedIDList {
			s.Equal(id, gotList[i].Organization.ID.String())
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
