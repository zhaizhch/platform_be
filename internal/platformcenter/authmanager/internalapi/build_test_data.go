//go:build test

package internalapi

import (
	api2 "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// TestData test data used for PM and IAM
type TestData struct {
	db              *gorm.DB
	organizationIDs []types.UUID
	projectIDs      []types.UUID
	queueIDs        []types.UUID
	organizations   []*pmapi.Organization
	projects        []*pmapi.Project
	queues          []*pmapi.Queue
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

// GetIDs get the created organization and project ids
func (s *TestData) GetIDs() (orgIDs []types.UUID, projIDs []types.UUID, queueIDs []types.UUID) {
	return s.organizationIDs, s.projectIDs, s.queueIDs
}

/*
创建以下组织、项目、队列结构树

｜---- 组织1 (a1b2c3d4-e5f6-4890-abcd-ef1234567890)   owner: testuser-1  other-users: testuser-3(OrganizationAdmin) testuser-4(OrganizationNormalUser) testuser-9(OrganizationAnalyst)
      ｜---- 项目A (b2c3d4e5-f6a7-4891-bcde-f23456789012)  owner: testuser-3  other-users: testuser-4(ProjectNormalUser)
            ｜---- queue111 (c3d4e5f6-a7b8-4901-cdef-345678901234) user:  testuser-4(QueuePrivilegedUser)
      ｜---- 项目B (f6a7b8c9-d0e1-4f23-abcd-ef1234567890)  owner: testuser-4
            ｜---- queue121 (5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1) user: testuser-4(QueueUser)

｜---- 组织2 (f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6) owner: testuser-2  other-users: testuser-7(OrganizationAdmin)  testuser-9(OrganizationNormalUser)
      ｜---- 项目A (1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7)  owner: testuser-7  other-users: testuser-9(ProjectNormalUser)
      ｜---- 项目B (a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7)  owner: testuser-9
*/

func (s *TestData) init() {
	s.organizationIDs = make([]types.UUID, 2)
	s.projectIDs = make([]types.UUID, 4)
	s.queueIDs = make([]types.UUID, 2)

	s.organizationIDs[0] = types.MustParseUUID("a1b2c3d4-e5f6-4890-abcd-ef1234567890")
	s.organizationIDs[1] = types.MustParseUUID("f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6")
	s.projectIDs[0] = types.MustParseUUID("b2c3d4e5-f6a7-4891-bcde-f23456789012")
	s.projectIDs[1] = types.MustParseUUID("f6a7b8c9-d0e1-4f23-abcd-ef1234567890")
	s.projectIDs[2] = types.MustParseUUID("1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7")
	s.projectIDs[3] = types.MustParseUUID("a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7")
	s.queueIDs[0] = types.MustParseUUID("c3d4e5f6-a7b8-4901-cdef-345678901234")
	s.queueIDs[1] = types.MustParseUUID("5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1")

	s.initUsers()
	s.initTestOrganizations()
	s.initTestProjects()
	s.initTestQueues()
	s.initTestPeerRelations()
	s.initTestRelationRoles()
}

func (s *TestData) initUsers() {
	users := []api.User{
		{
			BaseModelIntID: types.BaseModelIntID{
				ID: 3,
			},
			Username:    "testuser-1",
			DisplayName: "测试用户1",
			Password:    "$2a$12$RJMnY7mV.j0vrqVcs06ooeBE5VdGHQRKDfW4DCf71xlvsZq0eps9W",
			Email:       "testuser-1@test.com",
		},
		{
			BaseModelIntID: types.BaseModelIntID{
				ID: 5,
			},
			Username:    "testuser-3",
			DisplayName: "测试用户3",
			Password:    "$2a$12$b50ro8IuWKJ.QR1L/N16C.Y2HCSJ9SZQGk7BgOljBv96peC5G9vsC",
			Email:       "testuser-3@test.com",
		},
		{
			BaseModelIntID: types.BaseModelIntID{
				ID: 6,
			},
			Username:    "testuser-4",
			DisplayName: "测试用户4",
			Password:    "$2a$12$xDcMh.J8CC5O9rQbQ8N9beuUaQwTyYk.GAlXuI015oFu16AiRugge",
			Email:       "testuser-4@test.com",
		},
		{
			BaseModelIntID: types.BaseModelIntID{
				ID: 9,
			},
			Username:    "testuser-7",
			DisplayName: "测试用户7",
			Password:    "$2a$12$4gZIQb6dRMqKo8OmmexXBOodrRKzisvyCaBGAs8rAYG/F/KiiqQYK",
			Email:       "testuser-7@test.com",
		},
		{
			BaseModelIntID: types.BaseModelIntID{
				ID: 11,
			},
			Username:    "testuser-9",
			DisplayName: "测试用户9",
			Password:    "$2a$12$2tw4FxGa8fx8p8ZF5NurlO0FwJ.G5nZKWpHi8Nos1GHWWaYya5cnu",
			Email:       "testuser-9@test.com",
		},
	}
	s.db.CreateInBatches(&users, 10)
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
			Owner:          11, // testuser-9
			Description:    "测试组织2中的项目B",
			Status:         "active",
			OrganizationID: s.organizationIDs[1],
		},
	}
	s.db.CreateInBatches(&s.projects, 10)
}

func (s *TestData) initTestQueues() {
	s.queues = []*pmapi.Queue{
		// 组织1项目A的queue111
		{
			BaseModel: types.BaseModel{
				ID: s.queueIDs[0],
			},
			Name:        "queue111",
			Creator:     5, // testuser-3
			Description: "测试组织1-项目A中的队列1",
			Status:      "active",
			ProjectID:   s.projectIDs[0],
		},
		// 组织1项目B的queue121
		{
			BaseModel: types.BaseModel{
				ID: s.queueIDs[1],
			},
			Name:        "queue121",
			Creator:     6, // testuser-4
			Description: "测试组织1-项目B中的队列1",
			Status:      "active",
			ProjectID:   s.projectIDs[1],
		},
	}
	s.db.CreateInBatches(&s.queues, 10)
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
		// queue111
		{
			UserID:   6,
			PeerType: "queue",
			PeerID:   s.queueIDs[0],
			Status:   "active",
		},
		// queue121
		{
			UserID:   6,
			PeerType: "queue",
			PeerID:   s.queueIDs[1],
			Status:   "active",
		},
		{
			UserID:   1,
			PeerType: "platform",
			PeerID:   api2.GetPlatformID(),
			Status:   "active",
		},

		// 组织1
		{
			UserID:   11,
			PeerType: "organization",
			PeerID:   s.organizationIDs[0],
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
		{
			UserPeerRelationID: s.peerRelations[11].ID,
			RoleID:             10, // QueuePrivilegedUser
		},
		{
			UserPeerRelationID: s.peerRelations[12].ID,
			RoleID:             9, // QueueUser
		},
		// build-in Admin
		{
			UserPeerRelationID: s.peerRelations[13].ID,
			RoleID:             1, // Admin
		},
		// 组织1
		{
			UserPeerRelationID: s.peerRelations[14].ID,
			RoleID:             5, // OrganizationAnalyst
		},
	}
	s.db.CreateInBatches(&testRelationRoles, 10)
}
