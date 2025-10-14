//go:build test

package internalapi

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// TestData test data used for PM and IAM
type TestData struct {
	db              *gorm.DB
	organizationIDs []types.UUID
	projectIDs      []types.UUID
	organizations   []*pmapi.Organization
	projects        []*pmapi.Project
	peerRelations   []*pmapi.UserPeerRelation
}

// InitAndGetTestData init and return the test data
func InitAndGetTestData(db *gorm.DB) *TestData {
	testData := &TestData{
		db: db,
	}
	testData.init()
	return testData
}

func (s *TestData) getIDs() (orgIDs []types.UUID, projIDs []types.UUID) {
	return s.organizationIDs, s.projectIDs
}

func (s *TestData) init() {
	s.organizationIDs = make([]types.UUID, 2)
	s.projectIDs = make([]types.UUID, 4)

	s.organizationIDs[0] = types.MustParseUUID("a1b2c3d4-e5f6-4890-abcd-ef1234567890")
	s.organizationIDs[1] = types.MustParseUUID("f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6")
	s.projectIDs[0] = types.MustParseUUID("b2c3d4e5-f6a7-4891-bcde-f23456789012")
	s.projectIDs[1] = types.MustParseUUID("f6a7b8c9-d0e1-4f23-abcd-ef1234567890")
	s.projectIDs[2] = types.MustParseUUID("1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7")
	s.projectIDs[3] = types.MustParseUUID("a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7")

	s.initTestOrganizations()
	s.initTestProjects()
	s.initTestPeerRelations()
	s.initTestRelationRoles()
}

func (s *TestData) initTestOrganizations() {
	s.organizations = []*pmapi.Organization{
		{
			BaseModel: types.BaseModel{
				ID: s.organizationIDs[0],
			},
			Name:        "组织1",
			Creator:     1, // admin
			Owner:       3, // testuser-1
			Description: "测试组织1",
			Status:      "active",
		},
		{
			BaseModel: types.BaseModel{
				ID: s.organizationIDs[1],
			},
			Name:        "组织2",
			Creator:     1, // admin
			Owner:       4, // testuser-2
			Description: "测试组织2",
			Status:      "active",
		},
	}
	s.db.CreateInBatches(&s.organizations, 10)
}

func (s *TestData) initTestProjects() {
	s.projects = []*pmapi.Project{
		// 组织1的项目
		{
			BaseModel: types.BaseModel{
				ID: s.projectIDs[0],
			},
			Name:           "项目A",
			Creator:        3, // testuser-1
			Owner:          5, // testuser-3
			Description:    "测试组织1中的项目A",
			Status:         "active",
			OrganizationID: s.organizationIDs[0],
		},
		{
			BaseModel: types.BaseModel{
				ID: s.projectIDs[1],
			},
			Name:           "项目B",
			Creator:        3, // testuser-1
			Owner:          6, // testuser-4
			Description:    "测试组织1中的项目B",
			Status:         "active",
			OrganizationID: s.organizationIDs[0],
		},
		// 组织2的项目
		{
			BaseModel: types.BaseModel{
				ID: s.projectIDs[2],
			},
			Name:           "项目A",
			Creator:        4, // testuser-2
			Owner:          9, // testuser-7
			Description:    "测试组织2中的项目A",
			Status:         "active",
			OrganizationID: s.organizationIDs[1],
		},
		{
			BaseModel: types.BaseModel{
				ID: s.projectIDs[3],
			},
			Name:           "项目B",
			Creator:        4,  // testuser-2
			Owner:          10, // testuser-8
			Description:    "测试组织2中的项目B",
			Status:         "active",
			OrganizationID: s.organizationIDs[1],
		},
	}
	s.db.CreateInBatches(&s.projects, 10)
}

func (s *TestData) initTestPeerRelations() {
	s.peerRelations = []*pmapi.UserPeerRelation{
		// 组织1的关系
		{
			UserID:   3,
			PeerType: "organization",
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},
		{
			UserID:   5,
			PeerType: "organization",
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},
		{
			UserID:   6,
			PeerType: "organization",
			PeerID:   s.organizationIDs[0],
			Status:   "active",
		},

		{
			UserID:   9,
			PeerType: "organization",
			PeerID:   s.organizationIDs[1],
			Status:   "active",
		},
		{
			UserID:   11,
			PeerType: "organization",
			PeerID:   s.organizationIDs[1],
			Status:   "active",
		},
		// 项目关系 - 组织1-项目A
		{
			UserID:   5,
			PeerType: "project",
			PeerID:   s.projectIDs[0],
			Status:   "active",
		},
		{
			UserID:   6,
			PeerType: "project",
			PeerID:   s.projectIDs[0],
			Status:   "active",
		},
		{
			UserID:   6,
			PeerType: "project",
			PeerID:   s.projectIDs[1],
			Status:   "active",
		},
		// 组织2-项目A
		{
			UserID:   9,
			PeerType: "project",
			PeerID:   s.projectIDs[2],
			Status:   "active",
		},
		{
			UserID:   11,
			PeerType: "project",
			PeerID:   s.projectIDs[2],
			Status:   "active",
		},
		// 组织2-项目B
		{
			UserID:   11,
			PeerType: "project",
			PeerID:   s.projectIDs[3],
			Status:   "active",
		},
	}
	s.db.CreateInBatches(&s.peerRelations, 10)
}

func (s *TestData) initTestRelationRoles() {
	testRelationRoles := []*pmapi.UserRelationRoles{
		// 组织1的角色
		{
			UserPeerRelationID: s.peerRelations[0].ID,
			RoleID:             3, // OrganizationAdmin
		},
		{
			UserPeerRelationID: s.peerRelations[1].ID,
			RoleID:             3, // OrganizationAdmin
		},
		{
			UserPeerRelationID: s.peerRelations[2].ID,
			RoleID:             4, // OrganizationNormalUser
		},
		// 组织2的角色
		{
			UserPeerRelationID: s.peerRelations[3].ID,
			RoleID:             3, // OrganizationAdmin
		},
		{
			UserPeerRelationID: s.peerRelations[4].ID,
			RoleID:             4, // OrganizationNormalUser
		},
		// 项目角色 - 组织1-项目A
		{
			UserPeerRelationID: s.peerRelations[5].ID,
			RoleID:             6, // ProjectAdmin
		},
		{
			UserPeerRelationID: s.peerRelations[6].ID,
			RoleID:             7, // ProjectNormalUser
		},
		{
			UserPeerRelationID: s.peerRelations[7].ID,
			RoleID:             6, // ProjectAdmin
		},
		// 组织2-项目A
		{
			UserPeerRelationID: s.peerRelations[8].ID,
			RoleID:             6, // ProjectAdmin
		},
		{
			UserPeerRelationID: s.peerRelations[9].ID,
			RoleID:             7, // ProjectNormalUser
		},
		// 组织2-项目B
		{
			UserPeerRelationID: s.peerRelations[10].ID,
			RoleID:             6, // ProjectAdmin
		},
	}
	s.db.CreateInBatches(&testRelationRoles, 10)
}
