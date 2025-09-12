package dbmodel

import (
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (dbm *pmcDBModel) CreateOrganization(organization *api.Organization) error {
	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(organization).Error; err != nil {
			return fmt.Errorf("failed to create organization: %w", err)
		}

		// add owner user and organization's relation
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
		userRoleInRelation := &api.UserRelationRoles{
			UserPeerRelationID: userOrgRelation.ID,
			RoleId:             apicommon.RoleIdMap[apicommon.OrganizationRoleAdmin],
		}
		if err := tx.Create(userRoleInRelation).Error; err != nil {
			return fmt.Errorf("failed to create user role in relation: %w", err)
		}

		return nil
	})

	return err
}

func (*pmcDBModel) UpdateOrganization(id string, columnValues map[string]interface{}) error {
	return nil
}

func (dbm *pmcDBModel) DeleteOrganization(id types.UUID) error {
	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		// delete users' roles in relation with deleted organization
		if err := tx.
			Where("user_peer_relation_id IN (SELECT id FROM user_peer_relations WHERE peer_type = ? AND peer_id = ?)",
				apicommon.Organization, id).
			Delete(&api.UserRelationRoles{}).
			Error; err != nil {
			return fmt.Errorf("failed to delete users' roles in organization %v: %w", id, err)
		}

		if err := tx.Delete(&api.UserPeerRelation{},
			"peer_type=? and peer_id=?",
			apicommon.Organization, id).Error; err != nil {
			return fmt.Errorf("failed to delete user's relation with organization %v: %w", id, err)
		}

		// delete the organization
		if err := tx.Delete(&api.Organization{}, "id = ?", id).Error; err != nil {
			return fmt.Errorf("failed to delete organization %v: %w", id, err)
		}
		return nil
	})
	return err
}

func (dbm *pmcDBModel) UpdateOrganizationStatus(id types.UUID, newStatus string, oldStatus []string) error {
	return dbm.db.Transaction(func(tx *gorm.DB) error {
		// lock the record as the back-ground routine which do async deleting may also update queue status
		tx = tx.Model(&api.Organization{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? ", id)

		if len(oldStatus) > 0 {
			tx = tx.Where("status IN ?", oldStatus)
		}

		tx = tx.Update("status", newStatus)
		if err := tx.Error; err != nil {
			return err
		}
		if tx.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		return nil
	})
}

func (dbm *pmcDBModel) AddMember(orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
	addRequest *pb.MemberRoleRequest,
) error {
	return dbm.db.Transaction(func(tx *gorm.DB) error {
		// add user peer relation
		userOrgRelation := &api.UserPeerRelation{
			UserID:   addRequest.UserId,
			PeerType: string(orgUnitType),
			PeerID:   orgUnitID,
			Status:   apicommon.ACTIVE,
		}

		if err := tx.Create(userOrgRelation).Error; err != nil {
			return err
		}

		for _, roleID := range addRequest.RoleIdList {
			// add user's role
			userRoleInRelation := &api.UserRelationRoles{
				UserPeerRelationID: userOrgRelation.ID,
				RoleId:             roleID,
			}
			if err := tx.Create(userRoleInRelation).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
