// Package dbmodel the db layer of project manager controller
package dbmodel

import (
	"errors"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"gorm.io/gorm"
)

// PMCDBModel organization/project/queue DB create/update/delete operations' interface
type PMCDBModel interface {
	// CreateOrganization create an organization
	CreateOrganization(organization *api.Organization) error
	// UpdateOrganization update an organization's multiple attributes
	UpdateOrganization(id types.UUID, columnValues map[OrgUnitCommonColumn]interface{}) error
	// DeleteOrganization delete an organization by id
	DeleteOrganization(id types.UUID) error

	// CreateProject create a project
	CreateProject(project *api.Project) error
	// UpdateProject update an project's multiple attributes
	UpdateProject(id types.UUID, columnValues map[OrgUnitCommonColumn]interface{}) error
	// DeleteProject delete a project by id
	DeleteProject(id types.UUID) error

	// CreateQueue create a queue
	CreateQueue(project *api.Queue) error
	// UpdateQueue update an queue's multiple attributes
	UpdateQueue(id types.UUID, columnValues map[OrgUnitCommonColumn]interface{}) error
	// DeleteQueue delete a queue by id
	DeleteQueue(id types.UUID) error
	// DeleteQueues delete  queues by project id
	DeleteQueues(projectID types.UUID) error

	// UpdateOrganizationStatus update the organization's status to newStatus when it is in oldStatus
	UpdateOrganizationStatus(id types.UUID, newStatus string, oldStatus []string) error
	// UpdateProjectStatus update a project's status to newStatus when it is in oldStatus
	UpdateProjectStatus(id types.UUID, newStatus string, oldStatus []string) error
	// UpdateQueueStatus update a queue's status to newStatus when it is in oldStatus
	UpdateQueueStatus(id types.UUID, newStatus string, oldStatus []string) error

	// AddMember add a member with the member's roles to the org-unit
	AddMember(apicommon.EntityType, types.UUID, *pb.MemberRoleRequest, *AddMemberParam) error
	// UpdateMemberRole update a member's roles in the org-unit
	UpdateMemberRole(orgUnitType apicommon.EntityType, orgUnitID types.UUID, userID int64, roleIDs []int64) error
	// UpdateMember update a member's basic info (like status) in the org-unit
	UpdateMember(queryParam *UpdMemberParam, colNames []MemberColumn, colValues []interface{}) error
	// RemoveMember remove a member from the org-unit
	RemoveMember(userID int64, orgUnitType apicommon.EntityType, orgUnitID []types.UUID) error
	// RemoveMembersInAllSubs remove one member from the org-unit and all the underlying org-units
	RemoveMembersInAllSubs(orgUnitType apicommon.EntityType, orgUnitID types.UUID, userID int64) error
}

// ErrOperationConstraintFailed fails due to unsatisfied operation constraints
var ErrOperationConstraintFailed = errors.New("operation failed")

type pmcDBModel struct {
	db *gorm.DB
}

// NewDBModel new a PMCDBModel
func NewDBModel(db *gorm.DB) PMCDBModel {
	return &pmcDBModel{
		db: db,
	}
}

// MemberColumn supported member columns
type MemberColumn string

const (
	// Status column "status"
	Status MemberColumn = "status"
	// KeepStorage column "keep_storage_on_delete"
	KeepStorage MemberColumn = "keep_storage_on_delete"
)

// UpdMemberParam the query params for member update
type UpdMemberParam struct {
	OrgUnitType apicommon.EntityType
	OrgUnitID   types.UUID
	UserID      int64
	Status      []string
	IsNotOwner  bool
}

// AddMemberParam the query params for member add
type AddMemberParam struct {
	UserID           int64
	AncestorOrgUnits []*internalapi.OrgUnit
	MemberStatus     []string
}

// OrgUnitCommonColumn the common column name of organization / project/ queue
type OrgUnitCommonColumn string

const (
	// ID column "id"
	ID OrgUnitCommonColumn = "id"
	// Name column "name"
	Name OrgUnitCommonColumn = "name"
	// Creator column "creator"
	Creator OrgUnitCommonColumn = "creator"
	// Owner column "owner"
	Owner OrgUnitCommonColumn = "owner"
	// Description column "description"
	Description OrgUnitCommonColumn = "description"
	// OrgUnitStatus column "status"
	OrgUnitStatus OrgUnitCommonColumn = "status"
	// KeepStorageOnDelete column "keep_storage_on_delete"
	KeepStorageOnDelete OrgUnitCommonColumn = "keep_storage_on_delete"
)
