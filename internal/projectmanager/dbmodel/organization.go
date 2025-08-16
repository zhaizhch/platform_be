package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (*pmcDBModel) CreateOrganization(db *gorm.DB, organization *api.Organization) error {
	return nil
}

func (*pmcDBModel) UpdateOrganization(db *gorm.DB, id string, columnValues map[string]interface{}) error {
	return nil
}

func (*pmcDBModel) DeleteOrganization(db *gorm.DB, id string) error {
	return nil
}
