package dbmodel

import (
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (dbm *pmcDBModel) CreateProject(project *api.Project) error {
	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(project).Error; err != nil {
			return fmt.Errorf("failed to create project: %w", err)
		}

		// add owner user and organization's relation
		userProjRelation := &api.UserPeerRelation{
			UserID:   project.Owner,
			PeerType: types.ProjectLevel,
			PeerID:   project.ID,
			Status:   apicommon.ACTIVE,
		}

		if err := tx.Create(userProjRelation).Error; err != nil {
			return fmt.Errorf("failed to create user project relation: %w", err)
		}

		// set the owner as the ProjectAdmin
		userRoleInRelation := &api.UserRelationRoles{
			UserPeerRelationID: userProjRelation.ID,
			RoleID:             apicommon.RoleIDMap[apicommon.ProjectRoleAdmin],
		}
		if err := tx.Create(userRoleInRelation).Error; err != nil {
			return fmt.Errorf("failed to create user role in relation: %w", err)
		}

		return nil
	})

	return err
}

func (dbm *pmcDBModel) UpdateProject(
	id types.UUID,
	columnValues map[OrgUnitCommonColumn]interface{},
	isDeleted bool,
	deleteOldOwner bool,
) error {
	updatedValues := make(map[string]interface{})
	for key, value := range columnValues {
		updatedValues[string(key)] = value
	}

	return dbm.db.Transaction(func(tx *gorm.DB) error {
		if newOwner, exist := updatedValues[string(Owner)]; exist {
			err := dbm.handleOwnerChange(tx, types.ProjectLevel, id, newOwner.(int64), deleteOldOwner)
			if err != nil {
				return err
			}
		}
		if !isDeleted {
			return tx.Model(&api.Project{}).Where("id=?", id).UpdateColumns(updatedValues).Error
		}
		return tx.Model(&api.Project{}).
			Unscoped().
			Where("id=? AND deleted_at IS NOT NULL", id).
			UpdateColumns(updatedValues).
			Error
	})
}

func (dbm *pmcDBModel) handleOwnerChange(tx *gorm.DB, orgUnitType string, orgUnitID types.UUID, newOwnerID int64,
	deleteOldOwner bool,
) error {
	oldOwnerID, err := dbm.lockAndGetOrgUnitOwner(tx, orgUnitType, orgUnitID)
	if err != nil {
		return err
	}

	if newOwnerID == oldOwnerID {
		return nil
	}

	if deleteOldOwner {
		err = dbm.RemoveMember(oldOwnerID, orgUnitType, []types.UUID{orgUnitID})
		if err != nil {
			return err
		}
	}

	return dbm.updateOwnerRoles(tx, orgUnitType, orgUnitID, newOwnerID)
}

func (dbm *pmcDBModel) DeleteProject(id types.UUID) error {
	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		// delete users' roles in relation with deleted project
		if err := tx.Where("user_peer_relation_id IN (SELECT id FROM user_peer_relations WHERE peer_type = ? AND peer_id = ?)",
			types.ProjectLevel, id).
			Delete(&api.UserRelationRoles{}).
			Error; err != nil {
			return fmt.Errorf("failed to delete users' roles in project %v: %w", id, err)
		}

		if err := tx.Delete(&api.UserPeerRelation{},
			"peer_type=? and peer_id=?",
			types.ProjectLevel, id).Error; err != nil {
			return fmt.Errorf("failed to delete user's relation with project %v: %w", id, err)
		}

		// delete the project
		if err := tx.Delete(&api.Project{}, "id = ?", id).Error; err != nil {
			return fmt.Errorf("failed to delete project %v: %w", id, err)
		}
		return nil
	})
	return err
}

func (dbm *pmcDBModel) UpdateProjectStatus(id types.UUID, newStatus string, oldStatus []string) error {
	// lock the record as the background routine which do async deleting may also update queue status
	tx := dbm.db.Model(&api.Project{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? ", id)

	if len(oldStatus) > 0 {
		tx = tx.Where("status IN ?", oldStatus)
	}

	if err := tx.Update("status", newStatus).Error; err != nil {
		return err
	}

	return nil
}
