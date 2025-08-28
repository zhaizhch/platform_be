package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// PMCDBModel organization/project/queue DB create/update/delete operations' interface
type PMCDBModel interface {
	CreateOrganization(organization *api.Organization) error
	// UpdateOrganization update an organization's multiple attributes
	UpdateOrganization(id string, columnValues map[string]interface{}) error
	// DeleteOrganization delete an organization by id
	DeleteOrganization(id string) error

	CreateProject(project *api.Project) error
	// UpdateProject update an project's multiple attributes
	UpdateProject(id string, columnValues map[string]interface{}) error
	// DeleteProject delete a project by id
	DeleteProject(id string) error

	CreateQueue(project *api.Queue) error
	// UpdateQueue update an queue's multiple attributes
	UpdateQueue(id string, columnValues map[string]interface{}) error
	// DeleteQueue delete a queue by id
	DeleteQueue(id string) error
	// DeleteQueues delete  queues by project id
	DeleteQueues(projectId string) error
}

type pmcDBModel struct {
	db *gorm.DB
}

func NewDBModel(db *gorm.DB) PMCDBModel {
	return &pmcDBModel{
		db: db,
	}
}
