package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gorm.io/gorm"
)

func (*pmDBModel) GetProjectList(db *gorm.DB, queryParams api.ProjectQuery) ([]*api.Project, error) {
	return []*api.Project{}, nil
}
