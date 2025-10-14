package dbmodel

import (
	"errors"
	"fmt"
	"slices"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UpdateMemberRole update a member's roles to new 'roleIDs' in specific organization / project / queue
// input params:
//   - orgUnitType: "organization" / "project" / "queue"
func (dbm *pmcDBModel) UpdateMemberRole(
	orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
	userID int64,
	roleIDs []int64,
) error {
	if len(roleIDs) == 0 {
		return fmt.Errorf("%w. The new roles cannot be empty", ErrOperationConstraintFailed)
	}
	return dbm.db.Transaction(func(tx *gorm.DB) error {
		// check if this user already existed in the org-unit
		var userPeerRelation api.UserPeerRelation
		var err error

		// lock the organization / project before update the member to avoid the owner is changed
		var ownerID int64
		if ownerID, err = dbm.lockAndGetOrgUnitOwner(tx, orgUnitType, orgUnitID); err != nil {
			return fmt.Errorf("failed to lock table for member update: %w", err)
		}
		if ownerID == userID {
			return fmt.Errorf("%w. it is not allowed to update owner", ErrOperationConstraintFailed)
		}

		if err = tx.Model(&api.UserPeerRelation{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Select(`id`).
			Where("peer_type = ? AND peer_id = ? AND user_id = ?", orgUnitType, orgUnitID, userID).
			First(&userPeerRelation).
			Error; err != nil {
			return fmt.Errorf("failed to query user %d relation in %s %v: %w", userID, orgUnitType, orgUnitID, err)
		}

		// update the new roles into DB
		newRelationRoles := make([]api.UserRelationRoles, len(roleIDs))
		for i, roleID := range roleIDs {
			newRelationRoles[i] = api.UserRelationRoles{
				UserPeerRelationID: userPeerRelation.ID,
				RoleID:             roleID,
			}
		}

		if err := tx.Model(&api.UserRelationRoles{}).Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "user_peer_relation_id"},
				{Name: "role_id"},
			},
			// for roles that already existed, do nothing
			DoNothing: true,
		}).CreateInBatches(newRelationRoles, 5).Error; err != nil {
			return fmt.Errorf("failed to update user %d roles in %s %v: %w", userID, orgUnitType, orgUnitID, err)
		}

		// delete the roles that do not exist anymore
		if err := tx.Model(&api.UserRelationRoles{}).
			Where("user_peer_relation_id = ? AND role_id NOT IN ?",
				userPeerRelation.ID, roleIDs).
			Delete(&api.UserRelationRoles{}).
			Error; err != nil {
			return fmt.Errorf("failed to delete user %d original roles from %s %v: %w",
				userID, orgUnitType, orgUnitID, err)
		}

		return nil
	})
}

func (dbm *pmcDBModel) AddMember(orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
	addRequest *pb.MemberRoleRequest,
	param *AddMemberParam,
) error {
	return dbm.db.Transaction(func(tx *gorm.DB) error {
		// check if user's status satisfies in ancestor org-units
		if param != nil {
			for _, orgUnit := range param.AncestorOrgUnits {
				if err := tx.Model(&api.UserPeerRelation{}).Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("peer_type = ? AND peer_id = ? AND user_id = ? AND status IN ?",
						orgUnit.Type, orgUnit.ID, param.UserID, param.MemberStatus).
					First(nil).
					Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return fmt.Errorf(
							"user %d is not active in %s %v. %w",
							param.UserID,
							orgUnit.Type,
							orgUnit.ID,
							ErrOperationConstraintFailed,
						)
					}
					return err
				}
			}
		}

		// add user peer relation
		userOrgRelation := &api.UserPeerRelation{
			UserID:   addRequest.UserId,
			PeerType: string(orgUnitType),
			PeerID:   orgUnitID,
			Status:   apicommon.ACTIVE,
		}

		subTx := tx.
			Where("peer_type = ? AND peer_id = ? AND user_id = ?",
				orgUnitType, orgUnitID, addRequest.UserId).
			FirstOrCreate(userOrgRelation)
		if err := subTx.Error; err != nil {
			return err
		}
		if subTx.RowsAffected == 0 {
			// same user already exist in the current org-unit, check if roles are same
			var roleIDs []int64
			if err := tx.Model(&api.UserRelationRoles{}).
				Select("role_id").
				Where("user_peer_relation_id = ?", userOrgRelation.ID).
				Scan(&roleIDs).Error; err != nil {
				return err
			}
			if slices.Equal(addRequest.RoleIdList, roleIDs) {
				// same roles, do nothing
				return nil
			}

			return fmt.Errorf(
				"user %d already exist in %s %v with different roles %v. %w",
				param.UserID,
				orgUnitType,
				orgUnitID,
				roleIDs,
				ErrOperationConstraintFailed,
			)
		}

		for _, roleID := range addRequest.RoleIdList {
			// add user's role
			userRoleInRelation := &api.UserRelationRoles{
				UserPeerRelationID: userOrgRelation.ID,
				RoleID:             roleID,
			}
			if err := tx.Create(userRoleInRelation).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// RemoveMember remove one member from the organization / project/ queue
func (dbm *pmcDBModel) RemoveMember(
	orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
	rmRequest *pb.MemberRoleRequest,
) error {
	return dbm.db.Transaction(func(tx *gorm.DB) error {
		// remove member's roles in the orgUnit
		if err := tx.
			Where("user_peer_relation_id IN (SELECT id FROM user_peer_relations WHERE peer_type = ? AND peer_id = ? AND user_id = ?)",
				orgUnitType, orgUnitID, rmRequest.UserId).
			Delete(&api.UserRelationRoles{}).
			Error; err != nil {
			return fmt.Errorf("failed to delete users' roles in %s %v: %w", orgUnitType, orgUnitID, err)
		}

		if err := tx.Delete(&api.UserPeerRelation{},
			"peer_type = ? AND peer_id = ? AND user_id = ?",
			orgUnitType, orgUnitID, rmRequest.UserId).Error; err != nil {
			return fmt.Errorf("failed to delete user's relation with %s %v: %w", orgUnitType, orgUnitID, err)
		}

		return nil
	})
}

func (dbm *pmcDBModel) lockAndGetOrgUnitOwner(tx *gorm.DB, orgUnitType apicommon.EntityType, orgUnitID types.UUID) (
	int64,
	error,
) {
	if orgUnitType == apicommon.Project {
		var project api.Project
		if err := tx.Model(&api.Project{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", orgUnitID).
			First(&project).Error; err != nil {
			return 0, err
		}
		return project.Owner, nil
	} else if orgUnitType == apicommon.Organization {
		var organization api.Organization
		if err := tx.Model(&api.Organization{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", orgUnitID).
			First(&organization).Error; err != nil {
			return 0, err
		}
		return organization.Owner, nil
	}
	return 0, nil
}

// UpdateMember update attributes of one member with one org-unit.
// Support update "status" and "keep_storage_on_delete" now.
func (dbm *pmcDBModel) UpdateMember(
	queryParam *UpdMemberParam,
	colNames []MemberColumn,
	colValues []interface{},
) error {
	if len(colNames) != len(colValues) {
		return fmt.Errorf("%w. The colNames and colValues must have the same length", ErrOperationConstraintFailed)
	}

	updatedValues := make(map[string]interface{})
	for i, name := range colNames {
		updatedValues[string(name)] = colValues[i]
	}

	return dbm.db.Transaction(func(tx *gorm.DB) (err error) {
		// when "IsNotOwner" is true, need ensure the member is not owner of the org-unit
		if queryParam.IsNotOwner {
			// lock the organization / project before update the member to avoid the owner is changed
			var ownerID int64
			if ownerID, err = dbm.lockAndGetOrgUnitOwner(tx, queryParam.OrgUnitType, queryParam.OrgUnitID); err != nil {
				return fmt.Errorf("failed to lock table for member update: %w", err)
			}
			if ownerID == queryParam.UserID {
				return fmt.Errorf("it is not allowed to update owner. %w", ErrOperationConstraintFailed)
			}
		}
		tx = tx.Model(&api.UserPeerRelation{})
		if !queryParam.OrgUnitID.IsEmpty() && queryParam.OrgUnitType != "" {
			tx = tx.Where("peer_type = ? AND peer_id = ?",
				queryParam.OrgUnitType,
				queryParam.OrgUnitID)
		}
		if queryParam.UserID > 0 {
			tx = tx.Where("user_id = ?", queryParam.UserID)
		}
		if len(queryParam.Status) > 0 {
			tx = tx.Where("status IN ?", queryParam.Status)
		}

		return tx.UpdateColumns(updatedValues).Error
	})
}

func (dbm *pmcDBModel) updateOwnerRoles(
	tx *gorm.DB,
	orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
	newOwnerID int64,
) error {
	// add new owner into org-unit if it is not in
	userOrgRelation := &api.UserPeerRelation{
		UserID:   newOwnerID,
		PeerType: string(orgUnitType),
		PeerID:   orgUnitID,
		Status:   apicommon.ACTIVE,
	}

	if err := tx.
		Where("peer_type = ? AND peer_id = ? AND user_id = ?",
			orgUnitType, orgUnitID, newOwnerID).
		FirstOrCreate(userOrgRelation).Error; err != nil {
		return fmt.Errorf("failed to create user's relation with %s %v: %w", orgUnitType, orgUnitID, err)
	}

	// set the owner as the Admin
	roleID := apicommon.RoleIdMap[apicommon.ProjectRoleAdmin]
	if orgUnitType == apicommon.Organization {
		roleID = apicommon.RoleIdMap[apicommon.OrganizationRoleAdmin]
	}
	userRoleInRelation := &api.UserRelationRoles{
		UserPeerRelationID: userOrgRelation.ID,
		RoleID:             roleID,
	}
	if err := tx.
		Where("user_peer_relation_id = ? AND role_id = ?",
			userRoleInRelation.UserPeerRelationID, userRoleInRelation.RoleID).
		FirstOrCreate(userRoleInRelation).Error; err != nil {
		return fmt.Errorf("failed to add user's role in %s %v: %w", orgUnitType, orgUnitID, err)
	}

	// delete the normal user role if there is
	roleID = apicommon.RoleIdMap[apicommon.ProjectRoleUser]
	if orgUnitType == apicommon.Organization {
		roleID = apicommon.RoleIdMap[apicommon.OrganizationRoleUser]
	}
	if err := tx.Delete(&api.UserRelationRoles{},
		"user_peer_relation_id=? and role_id=?",
		userRoleInRelation.UserPeerRelationID, roleID).Error; err != nil {
		return fmt.Errorf("failed to delete user's role in %s %v: %w", orgUnitType, orgUnitID, err)
	}
	return nil
}
