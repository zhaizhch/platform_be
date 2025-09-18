package dbmodel

import (
	"testing"
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"github.com/stretchr/testify/suite"
)

type MemberSuite struct {
	*types.DatabaseSuiteWithData

	testOrganizations []*api.Organization
	testProjects      []*api.Project
	testQueues        []*api.Queue
}

func TestOrgMember(t *testing.T) {
	s := types.NewDatabaseWithDataSuite([]string{
		"../../../deploy/platform/schema/iam.sql",
		"../../../deploy/platform/schema/project.sql",
		"../../../deploy/platform/init/iam.sql",
	})

	suite.Run(t, &MemberSuite{DatabaseSuiteWithData: s})
}

func (s *MemberSuite) SetupTest() {
	_ = s.DB().Migrator().DropTable(&iamapi.User{}, &api.Organization{}, &api.Project{}, &api.Queue{})
	s.DatabaseSuiteWithData.SetupTest()
}

func (s *MemberSuite) BeforeTest(suiteName, testName string) {
	s.DatabaseSuiteWithData.BeforeTest(suiteName, testName)
	s.InitTestData()
}

// InitTestData initialize the following test data
/*
--Test-org1 (user: 1,owner)
 |----Test-org1-proj1 (user: 1,owner)
    |----Test-org1-proj1-queue1
 |----test-org1-proj2 (user: 1,owner)
    |----Test-org1-proj2-queue1
*/

func (s *MemberSuite) InitTestData() {
	db := s.DB()

	s.testOrganizations = []*api.Organization{
		{
			BaseModel: types.BaseModel{
				ID: types.NewUUID(),
			},
			Name:    "Test-org1",
			Creator: 1,
			Owner:   1,
			Status:  "active",
		},
	}
	db.CreateInBatches(&s.testOrganizations, 5)

	s.testProjects = []*api.Project{
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now(),
			},
			Name:           "Test-org1-proj1",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-org1-proj1",
			Status:         "active",
			OrganizationID: s.testOrganizations[0].ID,
		},
		{
			BaseModel: types.BaseModel{
				ID:        types.NewUUID(),
				CreatedAt: time.Now().Add(time.Second),
			},
			Name:           "Test-org1-proj2",
			Creator:        1,
			Owner:          1,
			Description:    "处于active状态的Test-org1-proj2",
			Status:         "active",
			OrganizationID: s.testOrganizations[0].ID,
		},
	}
	db.CreateInBatches(&s.testProjects, 10)

	s.testQueues = []*api.Queue{
		{
			Name:        "Test-org1-proj1-queue1",
			Creator:     1,
			Description: "在Test-proj1中创建Test-queue1",
			ProjectID:   s.testProjects[0].ID,
		},
		{
			Name:        "Test-org1-proj2-queue1",
			Creator:     1,
			Description: "在Test-proj2中创建Test-queue1",
			ProjectID:   s.testProjects[1].ID,
		},
	}
	db.CreateInBatches(&s.testQueues, 10)
}

func (s *MemberSuite) TestMember() {
	db := s.DB()
	pmDB := NewDBModel(db)

	orgUnitOrganization := &internalapi.OrgUnit{
		Type: string(apicommon.Organization),
		ID:   s.testOrganizations[0].ID,
	}
	orgUnitProjects := []*internalapi.OrgUnit{
		{
			Type: string(apicommon.Project),
			ID:   s.testProjects[0].ID,
		},
		{
			Type: string(apicommon.Project),
			ID:   s.testProjects[1].ID,
		},
	}

	// create members
	/*
		--Test-org1 (user: 1,owner user: 2,OrganizationUser)
		 |----Test-org1-proj1 (user: 1,owner user: 2,ProjectAdmin)
		    |----Test-org1-proj1-queue1 (user: 1,privileged  user: 2,normal)
		 |----test-org1-proj2 (user: 1,owner user: 2 ProjectUser,ProjectAnalyst)
		    |----Test-org1-proj2-queue1 (user: 2,privileged)
	*/
	gotErr := pmDB.AddMember(apicommon.Organization, s.testOrganizations[0].ID, &pb.MemberRoleRequest{
		UserId:     1,
		RoleIdList: []int64{apicommon.RoleIdMap[apicommon.OrganizationRoleAdmin]},
	}, nil)
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Project, s.testProjects[0].ID,
		&pb.MemberRoleRequest{
			UserId:     1,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.ProjectRoleAdmin]},
		},
		&AddMemberParam{
			UserID:           1,
			AncestorOrgUnits: []*internalapi.OrgUnit{orgUnitOrganization},
			MemberStatus:     []string{apicommon.ACTIVE},
		},
	)
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Project, s.testProjects[1].ID,
		&pb.MemberRoleRequest{
			UserId:     1,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.ProjectRoleAdmin]},
		},
		&AddMemberParam{
			UserID:           1,
			AncestorOrgUnits: []*internalapi.OrgUnit{orgUnitOrganization},
			MemberStatus:     []string{apicommon.ACTIVE},
		})
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Organization, s.testOrganizations[0].ID,
		&pb.MemberRoleRequest{
			UserId:     2,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.OrganizationRoleUser]},
		},
		nil)
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Project, s.testProjects[0].ID,
		&pb.MemberRoleRequest{
			UserId:     2,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.ProjectRoleAdmin]},
		},
		&AddMemberParam{
			UserID:           2,
			AncestorOrgUnits: []*internalapi.OrgUnit{orgUnitOrganization},
			MemberStatus:     []string{apicommon.ACTIVE},
		})
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Project, s.testProjects[1].ID,
		&pb.MemberRoleRequest{
			UserId:     2,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.ProjectRoleUser], apicommon.RoleIdMap[apicommon.ProjectRoleAnalyst]},
		},
		&AddMemberParam{
			UserID:           1,
			AncestorOrgUnits: []*internalapi.OrgUnit{orgUnitOrganization},
			MemberStatus:     []string{apicommon.ACTIVE},
		})
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Queue, s.testQueues[0].ID,
		&pb.MemberRoleRequest{
			UserId:     1,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.QueuePrivilegedUser]},
		},
		&AddMemberParam{
			UserID:           1,
			AncestorOrgUnits: []*internalapi.OrgUnit{orgUnitOrganization, orgUnitProjects[0]},
			MemberStatus:     []string{apicommon.ACTIVE},
		})
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Queue, s.testQueues[0].ID,
		&pb.MemberRoleRequest{
			UserId:     2,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.QueueUser]},
		},
		&AddMemberParam{
			UserID:           2,
			AncestorOrgUnits: []*internalapi.OrgUnit{orgUnitOrganization, orgUnitProjects[0]},
			MemberStatus:     []string{apicommon.ACTIVE},
		})
	s.Equal(nil, gotErr)

	gotErr = pmDB.AddMember(apicommon.Queue, s.testQueues[1].ID,
		&pb.MemberRoleRequest{
			UserId:     2,
			RoleIdList: []int64{apicommon.RoleIdMap[apicommon.QueuePrivilegedUser]},
		},
		&AddMemberParam{
			UserID:           1,
			AncestorOrgUnits: []*internalapi.OrgUnit{orgUnitOrganization, orgUnitProjects[1]},
			MemberStatus:     []string{apicommon.ACTIVE, apicommon.DELETING},
		})
	s.Equal(nil, gotErr)

	// update members to following
	/*
		--Test-org1 (user: 1,owner user: 2,OrganizationUser)
		 |----Test-org1-proj1 (user: 1,owner user: 2,ProjectNormalUser)
		    |----Test-org1-proj1-queue1 (user: 1,normal  user: 2,privileged)
		 |----test-org1-proj2 (user: 1,owner user: 2 ProjectAdmin)
		    |----Test-org1-proj2-queue1 (user: 2,normal)
	*/

	gotErr = pmDB.UpdateMemberRole(apicommon.Queue, s.testQueues[0].ID, 1,
		[]int64{apicommon.RoleIdMap[apicommon.QueueUser]})
	s.Equal(nil, gotErr)

	gotErr = pmDB.UpdateMemberRole(apicommon.Queue, s.testQueues[0].ID, 2,
		[]int64{apicommon.RoleIdMap[apicommon.QueuePrivilegedUser]})
	s.Equal(nil, gotErr)

	gotErr = pmDB.UpdateMemberRole(apicommon.Project, s.testProjects[0].ID, 2,
		[]int64{apicommon.RoleIdMap[apicommon.ProjectRoleUser], apicommon.RoleIdMap[apicommon.ProjectRoleAnalyst]})
	s.Equal(nil, gotErr)

	gotErr = pmDB.UpdateMemberRole(apicommon.Project, s.testProjects[0].ID, 2,
		[]int64{apicommon.RoleIdMap[apicommon.ProjectRoleUser]})
	s.Equal(nil, gotErr)

	gotErr = pmDB.UpdateMemberRole(apicommon.Project, s.testProjects[1].ID, 2,
		[]int64{apicommon.RoleIdMap[apicommon.PlatformRoleAdmin]})
	s.Equal(nil, gotErr)

	gotErr = pmDB.UpdateMemberRole(apicommon.Project, s.testProjects[0].ID, 1,
		[]int64{apicommon.RoleIdMap[apicommon.ProjectRoleUser]})
	s.ErrorIs(gotErr, ErrOperationConstraintFailed)

	gotErr = pmDB.UpdateMemberRole(apicommon.Organization, s.testOrganizations[0].ID, 1,
		[]int64{apicommon.RoleIdMap[apicommon.OrganizationRoleAdmin]})
	s.ErrorIs(gotErr, ErrOperationConstraintFailed)
}
