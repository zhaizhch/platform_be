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
	CreateOrganization(organization *api.Organization) error
	// UpdateOrganization update an organization's multiple attributes
	UpdateOrganization(id types.UUID, columnValues map[OrgUnitCommonColumn]interface{}) error
	// DeleteOrganization delete an organization by id
	DeleteOrganization(id types.UUID) error

	CreateProject(project *api.Project) error
	// UpdateProject update an project's multiple attributes
	UpdateProject(id types.UUID, columnValues map[OrgUnitCommonColumn]interface{}) error
	// DeleteProject delete a project by id
	DeleteProject(id types.UUID) error

	CreateQueue(project *api.Queue) error
	// UpdateQueue update an queue's multiple attributes
	UpdateQueue(id types.UUID, columnValues map[OrgUnitCommonColumn]interface{}) error
	// DeleteQueue delete a queue by id
	DeleteQueue(id types.UUID) error
	// DeleteQueues delete  queues by project id
	DeleteQueues(projectID types.UUID) error

	UpdateOrganizationStatus(id types.UUID, newStatus string, oldStatus []string) error
	UpdateProjectStatus(id types.UUID, newStatus string, oldStatus []string) error
	UpdateQueueStatus(id types.UUID, newStatus string, oldStatus []string) error

	AddMember(apicommon.EntityType, types.UUID, *pb.MemberRoleRequest, *AddMemberParam) error
	UpdateMemberRole(orgUnitType apicommon.EntityType, orgUnitID types.UUID, userID int64, roleIDs []int64) error
	UpdateMember(queryParam *UpdMemberParam, colNames []MemberColumn, colValues []interface{}) error
	RemoveMember(userID int64, orgUnitType apicommon.EntityType, orgUnitID []types.UUID) error
	RemoveMembersInAllSubs(orgUnitType apicommon.EntityType, orgUnitID types.UUID, userID int64) error
}

// ErrOperationConstraintFailed fails due to unsatisfied operation constraints
var ErrOperationConstraintFailed = errors.New("operation failed")

type pmcDBModel struct {
	db *gorm.DB
}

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
)
