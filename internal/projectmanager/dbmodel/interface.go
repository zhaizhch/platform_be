package dbmodel

import (
	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"gorm.io/gorm"
)

// PMCDBModel organization/project/queue DB create/update/delete operations' interface
type PMCDBModel interface {
	CreateOrganization(organization *api.Organization) error
	// UpdateOrganization update an organization's multiple attributes
	UpdateOrganization(id string, columnValues map[string]interface{}) error
	// DeleteOrganization delete an organization by id
	DeleteOrganization(id types.UUID) error

	CreateProject(project *api.Project) error
	// UpdateProject update an project's multiple attributes
	UpdateProject(id string, columnValues map[string]interface{}) error
	// DeleteProject delete a project by id
	DeleteProject(id types.UUID) error

	CreateQueue(project *api.Queue) error
	// UpdateQueue update an queue's multiple attributes
	UpdateQueue(id string, columnValues map[string]interface{}) error
	// DeleteQueue delete a queue by id
	DeleteQueue(id types.UUID) error
	// DeleteQueues delete  queues by project id
	DeleteQueues(projectID types.UUID) error

	UpdateOrganizationStatus(id types.UUID, newStatus string, oldStatus []string) error
	UpdateProjectStatus(id types.UUID, newStatus string, oldStatus []string) error
	UpdateQueueStatus(id types.UUID, newStatus string, oldStatus []string) error

	AddMember(orgUnitType apicommon.EntityType, orgUnitID types.UUID, addRequest *pb.MemberRoleRequest) error
}

type pmcDBModel struct {
	db *gorm.DB
}

func NewDBModel(db *gorm.DB) PMCDBModel {
	return &pmcDBModel{
		db: db,
	}
}
