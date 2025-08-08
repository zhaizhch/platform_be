package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// ProjectManagementDBModel organization/project/queue DB query operations' interface
type ProjectManagementDBModel interface {
	// GetOrganizationList get organization list with query params
	GetOrganizationList(db *gorm.DB, queryParams api.OrganizationQuery) ([]*api.Organization, error)

	// GetProjectList get project list with query params
	GetProjectList(db *gorm.DB, queryParams api.ProjectQuery) ([]*api.Project, error)

	// GetQueueList get queue list with query params
	GetQueueList(db *gorm.DB, queryParams api.QueueQuery) ([]*api.QueueInfo, error)
}

type pmDBModel struct{}

func New() ProjectManagementDBModel {
	return &pmDBModel{}
}
