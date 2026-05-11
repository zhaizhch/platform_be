// Package dbmodel the db layer of project manager
package dbmodel

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"

	"gorm.io/gorm"
)

// ProjectManagementDBModel organization/project/queue DB query operations' interface
type ProjectManagementDBModel interface {
	GetDB() *gorm.DB

	// GetOrganizationList get organization list with query params
	GetOrganizationList(queryParams *api.OrganizationQuery) ([]*api.OrganizationInfo, int64, error)
	// GetOrganizationsWithIDs get organization list with ID list
	GetOrganizationsWithIDs([]types.UUID) ([]*api.SimplifiedOrgUnitInfo, error)
	GetOrganizationsStatusCount() (map[string]int64, error)

	// GetProjectList get project list with query params
	GetProjectList(queryParams *api.ProjectQuery) ([]*api.ProjectInfo, int64, error)
	// GetProjectsWithIDs get project list with ID list
	GetProjectsWithIDs(ids []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error)
	// GetProjectsInOrg get project list with organization id
	GetProjectsInOrg(ctx context.Context, organizationID types.UUID, includingDeleted bool) (projectIDs []types.UUID,
		err error)
	GetProjectsStatusCount(organizationID types.UUID) (map[string]int64, error)

	// GetUserLocatedOrganizations get user located organizations
	GetUserLocatedOrganizations(
		userID int64,
		queryParam *api.UserInOrgUnitQuery,
		returnRoles bool,
	) ([]*api.UserOrganization, int64, error)
	// GetUserLocatedProjects get user located projects
	GetUserLocatedProjects(
		userID int64,
		queryParam *api.UserInOrgUnitQuery,
		returnRoles bool,
	) ([]*api.UserProject, error)
	// GetUserRecentJoinedProjects lists projects for the user ordered by user_peer_relations.created_at desc.
	// Query uses only user_peer_relations joined to projects
	GetUserRecentJoinedProjects(
		userID int64,
		queryParam *api.UserRecentJoinedProjectsQuery,
	) ([]*api.UserRecentJoinedProject, int64, error)
	// GetUserLocatedQueues get user located queues
	GetUserLocatedQueues(
		userID int64,
		queryParam *api.UserInOrgUnitQuery,
		returnRoles bool,
	) ([]*api.UserQueue, int64, error)

	// GetQueueList get queue list with query params
	GetQueueList(queryParams *api.QueueQuery) ([]*api.QueueInfo, int64, error)
	// GetQueuesWithIDs get queue list with ID list
	GetQueuesWithIDs(ids []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error)
	GetQueuesInOrg(
		organizationID types.UUID,
		projectID types.UUID,
	) (queueIDs []types.UUID, err error)

	// GetMemberList get the user list in the organization / project with query params
	GetMemberList(orgUnitType string, orgUnitID types.UUID, queryParams *api.MemberQuery) (
		[]*api.MemberInfo, int64, error)
	// GetMemberRelation get member's relation(s) with organization / project
	GetMemberRelation(orgUnitType string, orgUnitID types.UUID, userID int64) ([]*api.UserPeerRelation, error)
	// GetMemberRelations get member relations with status
	GetMemberRelations(queryParams *api.QueryMemberRelationParam) ([]*api.UserPeerRelation, int64, error)

	GetOrganizations(queryParams *api.QueryOrgUnitsParam) ([]*api.Organization, int64, error)
	GetProjects(queryParams *api.QueryOrgUnitsParam) ([]*api.Project, int64, error)
	GetQueues(queryParams *api.QueryOrgUnitsParam) ([]*api.Queue, error)
}

type pmDBModel struct {
	db *gorm.DB
}

// NewDBModel new a ProjectManagementDBModel
func NewDBModel(db *gorm.DB) ProjectManagementDBModel {
	return &pmDBModel{
		db: db,
	}
}

func (dbm *pmDBModel) GetDB() *gorm.DB {
	return dbm.db
}
