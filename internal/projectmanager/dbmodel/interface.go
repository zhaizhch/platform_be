package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// PMCDBModel organization/project/queue DB create/update/delete operations' interface
type PMCDBModel interface {
	CreateOrganization(db *gorm.DB, organization *api.Organization) error
	// UpdateOrganization update an organization's multiple attributes
	UpdateOrganization(db *gorm.DB, id string, columnValues map[string]interface{}) error
	// DeleteOrganization delete an organization by id
	DeleteOrganization(db *gorm.DB, id string) error

	CreateProject(db *gorm.DB, project *api.Project) error
	// UpdateProject update an project's multiple attributes
	UpdateProject(db *gorm.DB, id string, columnValues map[string]interface{}) error
	// DeleteProject delete a project by id
	DeleteProject(db *gorm.DB, id string) error

	CreateQueue(db *gorm.DB, project *api.Queue) error
	// UpdateQueue update an queue's multiple attributes
	UpdateQueue(db *gorm.DB, id string, columnValues map[string]interface{}) error
	// DeleteQueue delete a queue by id
	DeleteQueue(db *gorm.DB, id string) error
	// DeleteQueues delete  queues by project id
	DeleteQueues(db *gorm.DB, projectId string) error
}

type pmcDBModel struct{}

func New() PMCDBModel {
	return &pmcDBModel{}
}
