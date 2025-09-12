package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// ProjectManagementDBModel organization/project/queue DB query operations' interface
type ProjectManagementDBModel interface {
	GetDB() *gorm.DB

	// GetOrganizationList get organization list with query params
	GetOrganizationList(queryParams *api.OrganizationQuery) ([]*api.OrganizationInfo, int64, error)
	// GetOrganizationsWithIDs get organization list with ID list
	GetOrganizationsWithIDs([]types.UUID) ([]*api.SimplifiedOrgUnitInfo, error)

	// GetProjectList get project list with query params
	GetProjectList(queryParams *api.ProjectQuery) ([]*api.ProjectInfo, int64, error)
	// GetProjectsWithIDs get project list with ID list
	GetProjectsWithIDs(ids []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error)

	// GetUserLocatedOrgUnits gt user located projects and organizations
	GetUserLocatedOrgUnits(userId int64) ([]*api.Organization, []*api.Project, error)

	// GetQueueList get queue list with query params
	GetQueueList(queryParams *api.QueueQuery) ([]*api.QueueInfo, int64, error)
	// GetQueuesWithIDs get queue list with ID list
	GetQueuesWithIDs(ids []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error)

	// GetMemberList get the user list in the organization / project with query params
	GetMemberList(orgUnitType string, orgUnitID types.UUID, queryParams *api.MemberQuery) (
		[]*api.MemberInfo, int64, error)
	// GetMemberRelation get member's relation(s) with organization / project
	GetMemberRelation(orgUnitType string, orgUnitID types.UUID, userID int64) ([]*api.UserPeerRelation, error)
}

type pmDBModel struct {
	db *gorm.DB
}

func NewDBModel(db *gorm.DB) ProjectManagementDBModel {
	return &pmDBModel{
		db: db,
	}
}

func (dbm *pmDBModel) GetDB() *gorm.DB {
	return dbm.db
}
