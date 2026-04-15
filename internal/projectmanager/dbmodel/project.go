package dbmodel

import (
	"errors"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// validateAndLockOwnerInOrganization 原子性地校验并锁定 Owner 是否为指定组织的活跃成员
func validateAndLockOwnerInOrganization(tx *gorm.DB, organizationID types.UUID, ownerID int64) error {
	var parentMemberRelation api.UserPeerRelation
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
		Where("peer_type = ? AND peer_id = ? AND user_id = ? AND status = ?",
			types.OrganizationLevel, organizationID, ownerID, apicommon.ACTIVE).
		First(&parentMemberRelation).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("owner %d is not an active member of organization %s", ownerID, organizationID)
		}
		return fmt.Errorf("failed to validate owner membership in organization: %w", err)
	}
	return nil
}

func (dbm *pmcDBModel) CreateProject(project *api.Project) error {
	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		// 在并发场景下，需要原子性地校验 Owner 是否为父级组织的成员
		if err := validateAndLockOwnerInOrganization(tx, project.OrganizationID, project.Owner); err != nil {
			return err
		}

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

	// 在并发场景下，需要原子性地校验新 Owner 是否为父级组织的成员
	if orgUnitType == types.ProjectLevel {
		var project api.Project
		if err := tx.Where("id = ?", orgUnitID).First(&project).Error; err != nil {
			return err
		}

		// 校验并锁定新 Owner 在父级组织中的成员关系
		if err := validateAndLockOwnerInOrganization(tx, project.OrganizationID, newOwnerID); err != nil {
			return err
		}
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
