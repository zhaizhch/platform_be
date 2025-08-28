package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
)

func (*pmcDBModel) CreateProject(project *api.Project) error {
	return nil
}

func (*pmcDBModel) UpdateProject(id string, columnValues map[string]interface{}) error {
	return nil
}

func (*pmcDBModel) DeleteProject(id string) error {
	return nil
}
