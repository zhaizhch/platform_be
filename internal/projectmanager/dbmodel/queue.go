package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (*pmcDBModel) CreateQueue(db *gorm.DB, project *api.Queue) error {
	return nil
}

func (*pmcDBModel) UpdateQueue(db *gorm.DB, id string, columnValues map[string]interface{}) error {
	return nil
}

func (*pmcDBModel) DeleteQueue(db *gorm.DB, id string) error {
	return nil
}

func (*pmcDBModel) DeleteQueues(db *gorm.DB, projectId string) error {
	return nil
}
