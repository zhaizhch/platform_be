package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (*pmcDBModel) CreateProject(db *gorm.DB, project *api.Project) error {
	return nil
}

func (*pmcDBModel) UpdateProject(db *gorm.DB, id string, columnValues map[string]interface{}) error {
	return nil
}

func (*pmcDBModel) DeleteProject(db *gorm.DB, id string) error {
	return nil
}
