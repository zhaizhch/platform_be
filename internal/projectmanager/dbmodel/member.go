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
	orgUnitType string,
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
			// do not update roles of owner
			return nil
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

// AddMember add a member with its roles into the org-unit
// When the user has been a member with same roles in the org-unit, do nothing; and if the user
// already existed with different roles, returns error.
func (dbm *pmcDBModel) AddMember(orgUnitType string,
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
			PeerType: orgUnitType,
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

// RemoveMember remove one member from the organizations / projects/ queues
// When orgUnitType is "", query based on orgUnitID only
func (dbm *pmcDBModel) RemoveMember(
	userID int64,
	orgUnitType string,
	orgUnitIDs []types.UUID,
) error {
	return dbm.db.Transaction(func(tx *gorm.DB) error {
		// remove member's roles in the orgUnit
		baseQuery := tx.
			Model(&api.UserPeerRelation{}).
			Where("user_id = ?", userID)
		if len(orgUnitIDs) > 0 {
			baseQuery = baseQuery.Where("peer_id IN ?", orgUnitIDs)
		}
		if orgUnitType != "" {
			baseQuery = baseQuery.Where("peer_type = ?", orgUnitType)
		}

		if err := tx.
			Where("user_peer_relation_id IN (?)",
				baseQuery.Select("id")).
			Delete(&api.UserRelationRoles{}).
			Error; err != nil {
			return fmt.Errorf("failed to delete users' roles in %s %v: %w", orgUnitType, orgUnitIDs, err)
		}

		// remove member's relation with the orgUnit
		relationDeleteQuery := tx.Model(&api.UserPeerRelation{}).
			Where("user_id = ?", userID)
		if len(orgUnitIDs) > 0 {
			relationDeleteQuery = relationDeleteQuery.Where("peer_id IN ? ", orgUnitIDs)
		}
		if orgUnitType != "" {
			relationDeleteQuery = relationDeleteQuery.Where("peer_type = ?", orgUnitType)
		}
		if err := relationDeleteQuery.Delete(&api.UserPeerRelation{}).Error; err != nil {
			return fmt.Errorf("failed to delete user's relation with %s %v: %w", orgUnitType, orgUnitIDs, err)
		}

		return nil
	})
}

// RemoveMembersInAllSubs remove one member from the organization / project and all its under projects and queues
func (dbm *pmcDBModel) RemoveMembersInAllSubs(
	orgUnitType string,
	orgUnitID types.UUID,
	userID int64,
) error {
	fullPeerIDs := make([]types.UUID, 0)
	fullPeerIDs = append(fullPeerIDs, orgUnitID)

	return dbm.db.Transaction(func(tx *gorm.DB) error {
		var projectIDs []types.UUID
		// if it is removing organization's member, get all projects under this organization
		if orgUnitType == types.PlatformLevel {
			// remove all relations of this user
			fullPeerIDs = []types.UUID{}
		} else if orgUnitType == types.OrganizationLevel {
			if err := tx.Model(&api.Project{}).Select("id").
				Where("projects.organization_id = ?", orgUnitID).
				Scan(&projectIDs).
				Error; err != nil {
				return fmt.Errorf("failed to query projects in organization %v: %w", orgUnitID, err)
			}
			fullPeerIDs = append(fullPeerIDs, projectIDs...)
		} else if orgUnitType == types.ProjectLevel {
			projectIDs = append(projectIDs, orgUnitID)
		}
		// when removing organization or project's member, get all queues under this organization / project
		if len(projectIDs) > 0 {
			var queueIDs []types.UUID
			if err := tx.Model(&api.Queue{}).Select("id").
				Where("queues.project_id IN ?", projectIDs).
				Scan(&queueIDs).
				Error; err != nil {
				return fmt.Errorf("failed to query queues in projects (%v): %w", projectIDs, err)
			}
			fullPeerIDs = append(fullPeerIDs, queueIDs...)
		}

		// remove all members in the orgUnit and all its under orgUnits
		if err := dbm.RemoveMember(userID, "", fullPeerIDs); err != nil {
			return err
		}
		return nil
	})
}

func (dbm *pmcDBModel) lockAndGetOrgUnitOwner(tx *gorm.DB, orgUnitType string, orgUnitID types.UUID) (
	int64,
	error,
) {
	if orgUnitType == types.ProjectLevel {
		var project api.Project
		if err := tx.Model(&api.Project{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", orgUnitID).
			First(&project).Error; err != nil {
			return 0, err
		}
		return project.Owner, nil
	} else if orgUnitType == types.OrganizationLevel {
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
	isDeleted bool,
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
		if isDeleted {
			tx = tx.Unscoped().Where("deleted_at IS NOT NULL")
		}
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
	orgUnitType string,
	orgUnitID types.UUID,
	newOwnerID int64,
) error {
	// add new owner into org-unit if it is not in
	userOrgRelation := &api.UserPeerRelation{
		UserID:   newOwnerID,
		PeerType: orgUnitType,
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
	roleID := apicommon.RoleIDMap[apicommon.ProjectRoleAdmin]
	if orgUnitType == types.OrganizationLevel {
		roleID = apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin]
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
	roleID = apicommon.RoleIDMap[apicommon.ProjectRoleUser]
	if orgUnitType == types.OrganizationLevel {
		roleID = apicommon.RoleIDMap[apicommon.OrganizationRoleUser]
	}
	if err := tx.Delete(&api.UserRelationRoles{},
		"user_peer_relation_id=? and role_id=?",
		userRoleInRelation.UserPeerRelationID, roleID).Error; err != nil {
		return fmt.Errorf("failed to delete user's role in %s %v: %w", orgUnitType, orgUnitID, err)
	}
	return nil
}
