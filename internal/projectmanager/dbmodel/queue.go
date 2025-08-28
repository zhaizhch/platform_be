package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
)

func (*pmcDBModel) CreateQueue(project *api.Queue) error {
	return nil
}

func (*pmcDBModel) UpdateQueue(id string, columnValues map[string]interface{}) error {
	return nil
}

func (*pmcDBModel) DeleteQueue(id string) error {
	return nil
}

func (*pmcDBModel) DeleteQueues(projectId string) error {
	return nil
}
