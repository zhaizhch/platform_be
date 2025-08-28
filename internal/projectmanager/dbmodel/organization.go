package dbmodel

import (
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (dbm *pmcDBModel) CreateOrganization(organization *api.Organization) error {

	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(organization).Error; err != nil {
			return fmt.Errorf("failed to create organization: %w", err)
		}

		//add owner user and organization's relation
		userOrgRelation := &api.UserPeerRelation{
			UserID:   organization.Owner,
			PeerType: string(apicommon.Organization),
			PeerID:   organization.ID,
			Status:   apicommon.ACTIVE,
		}

		if err := tx.Create(userOrgRelation).Error; err != nil {
			return fmt.Errorf("failed to create user organization relation: %w", err)
		}

		// set the owner as the OrganizationAdmin
		//todo - add after roles are added
		/*
			userRoleInRelation := &api.UserRelationRoles{
				UserPeerRelationID: userOrgRelation.ID,
				RoleId:             apicommon.RoleIdMap[apicommon.ORGANIZATION_ROLE_ADMIN],
			}
			if err := tx.Create(userRoleInRelation).Error; err != nil {
				return fmt.Errorf("failed to create user role in relation: %w", err)
			}
		*/

		return nil
	})

	return err
}

func (*pmcDBModel) UpdateOrganization(id string, columnValues map[string]interface{}) error {
	return nil
}

func (*pmcDBModel) DeleteOrganization(id string) error {
	return nil
}
