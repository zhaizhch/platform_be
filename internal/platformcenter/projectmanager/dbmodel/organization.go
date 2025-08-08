package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (*pmDBModel) GetOrganizationList(db *gorm.DB, queryParams api.OrganizationQuery) ([]*api.Organization, error) {
	return []*api.Organization{}, nil
}
