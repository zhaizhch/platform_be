package dbmodel

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"github.com/stretchr/testify/suite"
)

var testOrganizations []*api.Organization

type OrganizationTestSuite struct {
	*types.DatabaseSuiteWithData
}

func TestOrganization(t *testing.T) {
	s := types.NewDatabaseWithDataSuite([]string{"../../../../deploy/platform/init/iam.sql"},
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

	testOrganizations = []*api.Organization{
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
			Owner:       1,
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
			Owner:       1,
			Description: "处于deleting状态的测试组织-2",
			Status:      "deleting",
		},
	}

	db.CreateInBatches(&testOrganizations, 10)
}

func (s *OrganizationTestSuite) TestOrganization() {
	db := s.DB()
	pmDB := NewDBModel(db)

	tests := []*struct {
		query           api.OrganizationQuery
		expectedErr     error
		expectedIDList  []types.UUID
		expectedCreator []authmanager.UserBasicInfo
		expectedOwner   []authmanager.UserBasicInfo
		expectTotal     int64
	}{
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test-org-1",
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[0].ID,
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
			expectedIDList: []types.UUID{
				testOrganizations[1].ID,
				testOrganizations[0].ID,
			},
			expectTotal: 2,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test_org",
				},
			},
			expectTotal: 0,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "Test%",
				},
			},
			expectTotal: 0,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "-1",
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[2].ID,
				testOrganizations[0].ID,
			},
			expectTotal: 2,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Name: "测试",
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[3].ID,
				testOrganizations[2].ID,
			},
			expectTotal: 2,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen"},
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[2].ID,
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
					Status: []string{"frozen", "active"},
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[2].ID,
				testOrganizations[1].ID,
				testOrganizations[0].ID,
			},
			expectTotal: 3,
		},
		{
			query: api.OrganizationQuery{
				CommonQueryParam: api.CommonQueryParam{
					IDs: []types.UUID{testOrganizations[2].ID},
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[2].ID,
			},
			expectTotal: 1,
		},
		{
			query: api.OrganizationQuery{
				Paging: types.Paging{
					Page:     1,
					PageSize: 3,
					Order:    "asc",
					Sort:     "name",
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[0].ID,
				testOrganizations[1].ID,
				testOrganizations[2].ID,
			},
			expectTotal: 4,
		},
		{
			query: api.OrganizationQuery{
				Paging: types.Paging{
					Page:     2,
					PageSize: 2,
					Sort:     "name",
				},
				CommonQueryParam: api.CommonQueryParam{
					Status: []string{"frozen", "active"},
				},
			},
			expectedIDList: []types.UUID{
				testOrganizations[0].ID,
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
			expectedErr:    nil,
			expectedIDList: nil,
			expectTotal:    0,
		},
	}

	for i := range tests {
		test := tests[i]
		gotList, gotTotal, gotErr := pmDB.GetOrganizationList(&test.query)
		s.Equal(test.expectedErr, gotErr)
		s.Equal(len(test.expectedIDList), len(gotList))
		for i, id := range test.expectedIDList {
			s.Equal(id, gotList[i].Organization.ID)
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

		gotList2, gotErr2 := pmDB.GetOrganizationsWithIDs(test.expectedIDList)
		s.Equal(nil, gotErr2)
		s.Equal(len(test.expectedIDList), len(gotList2))

	}
}
