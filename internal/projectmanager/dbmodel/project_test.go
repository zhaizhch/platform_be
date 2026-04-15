package dbmodel

import (
	"errors"
	"log"
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	dbmodelprojcommon "gitlab.bjuci.io/platform-be/internal/projectcommon/dbmodel"

	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"
)

type ProjectTestSuite struct {
	*types.DatabaseSuiteWithData

	testOrganizations []*api.Organization
}

func TestProject(t *testing.T) {
	s := types.NewDatabaseWithDataSuite([]string{
		"../../../deploy/platform/schema/iam.sql",
		"../../../deploy/platform/init/iam.sql",
	},
		&api.Organization{},
		&api.Project{},
		&api.Queue{},
		&api.UserPeerRelation{},
		&api.UserRelationRoles{})
	suite.Run(t, &ProjectTestSuite{DatabaseSuiteWithData: s})
}

func (s *ProjectTestSuite) InitTestData() {
	db := s.DB()

	s.testOrganizations = []*api.Organization{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:        "Test-org1",
			Creator:     1,
			Owner:       1,
			Description: "处于active状态的Test-org1",
			Status:      "active",
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:        "Test-org2",
			Creator:     1,
			Owner:       1,
			Description: "处于active状态的Test-org2",
			Status:      "active",
		},
	}

	db.CreateInBatches(&s.testOrganizations, 10)

	// 添加成员关系,使其通过项目owner必须属于其组织的检查
	peerRelations := []*api.UserPeerRelation{
		{
			UserID:   1,
			PeerType: "organization",
			PeerID:   s.testOrganizations[0].ID,
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: "organization",
			PeerID:   s.testOrganizations[0].ID,
			Status:   "active",
		},
		{
			UserID:   1,
			PeerType: "organization",
			PeerID:   s.testOrganizations[1].ID,
			Status:   "active",
		},
		{
			UserID:   2,
			PeerType: "organization",
			PeerID:   s.testOrganizations[1].ID,
			Status:   "active",
		},
	}
	db.CreateInBatches(&peerRelations, 10)
}

func (s *ProjectTestSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

func (s *ProjectTestSuite) TestCreateProject() {
	db := s.DB()
	pmcDB := NewDBModel(db)
	pmDB := dbmodelprojcommon.NewDBModel(db)

	tests := []*struct {
		project           api.Project
		expectedErr       error
		deleteAfterCreate bool
	}{
		{
			project: api.Project{
				Name:           "Test-proj1",
				Creator:        1,
				Owner:          1,
				Description:    "在Test-org1中创建Test-proj1",
				OrganizationID: s.testOrganizations[0].ID,
			},
			expectedErr: nil,
		},
		{
			project: api.Project{
				Name:           "Test-proj2",
				Creator:        1,
				Owner:          2,
				Description:    "在Test-org1中创建Test-proj2",
				OrganizationID: s.testOrganizations[0].ID,
			},
			expectedErr:       nil,
			deleteAfterCreate: true,
		},
		{
			project: api.Project{
				Name:           "测试项目1",
				Creator:        1,
				Owner:          2,
				OrganizationID: s.testOrganizations[1].ID,
			},
			expectedErr:       nil,
			deleteAfterCreate: true,
		},
		{
			project: api.Project{
				Name:           "Test-proj1",
				Creator:        1,
				Owner:          2,
				Description:    "在Test-org2中创建Test-proj1",
				OrganizationID: s.testOrganizations[1].ID,
			},
			expectedErr: nil,
		},
		{
			// organization id is not specified
			project: api.Project{
				Name:        "Test-proj-fail",
				Creator:     1,
				Owner:       2,
				Description: "在Test-org2中创建Test-proj-fail",
			},
			expectedErr: errors.New("not an active member of organization"),
			// expectedErr: nil,
		},
		{
			// duplicated project name in same organization
			project: api.Project{
				Name:           "Test-proj1",
				Owner:          1,
				Creator:        1,
				OrganizationID: s.testOrganizations[0].ID,
			},
			// expectedErr: errors.New("UNIQUE constraint failed"),
			expectedErr: nil,
		},
		{
			project: api.Project{
				Name:           "Test-proj3",
				Creator:        1,
				Owner:          3,
				Description:    "项目owner为不存在用户",
				OrganizationID: s.testOrganizations[0].ID,
			},
			expectedErr: errors.New("not an active member of organization"),
			// expectedErr: nil,
		},
	}

	for _, test := range tests {
		gotErr := pmcDB.CreateProject(&test.project)
		if test.expectedErr != nil {
			log.Printf(
				"test project: %v, gotErr %v, test.expectedErr.Error %v",
				test.project,
				gotErr,
				test.expectedErr.Error(),
			)
			s.ErrorContains(gotErr, test.expectedErr.Error())
		} else {
			s.NoError(gotErr)

			org, err := pmDB.GetProjectsWithIDs([]types.UUID{test.project.ID})
			s.Nil(err)
			s.Equal(1, len(org))

			if test.project.Status == "active" {
				project, gotErr := pmDB.GetProjectsWithIDs([]types.UUID{test.project.ID})
				s.NoError(gotErr)
				s.Equal("active", project[0].Status)
				gotErr = pmcDB.UpdateProjectStatus(test.project.ID, "frozen", []string{"active", "frozen"})
				s.NoError(gotErr)
				project, gotErr = pmDB.GetProjectsWithIDs([]types.UUID{test.project.ID})
				s.NoError(gotErr)
				s.Equal("frozen", project[0].Status)
			} else if test.project.Status == "frozen" {
				project, gotErr := pmDB.GetProjectsWithIDs([]types.UUID{test.project.ID})
				s.NoError(gotErr)
				s.Equal("frozen", project[0].Status)
				gotErr = pmcDB.UpdateProjectStatus(test.project.ID, "frozen", []string{"active"})
				s.Equal(gorm.ErrRecordNotFound, gotErr)
				project, gotErr = pmDB.GetProjectsWithIDs([]types.UUID{test.project.ID})
				s.NoError(gotErr)
				s.Equal("frozen", project[0].Status)
			}

			if test.deleteAfterCreate {
				gotErr := pmcDB.DeleteProject(test.project.ID)
				s.NoError(gotErr)
				var orgUnits []*api.SimplifiedOrgUnitInfo
				orgUnits, gotErr = pmDB.GetProjectsWithIDs([]types.UUID{test.project.ID})
				s.Equal(nil, gotErr)
				s.Equal(0, len(orgUnits))
			}

		}
	}
}
