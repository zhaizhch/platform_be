package dbmodel

import (
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorsrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CreateUser create a new user
func (s *authDBModel) CreateUser(db *gorm.DB, user *api.User, globalRoleNames []string) error {
	user.Password, _ = util.BcryptHash(user.Password)
	if user.Password == "" {
		err := fmt.Errorf("failed to hash password for user %v", user)
		zap.S().Errorf(err.Error())

		return errorsrpc.NewRPCError(codes.FailedHashPassword,
			fmt.Sprintf("failed to hash password for user %v", user))
	}

	return db.Transaction(func(tx *gorm.DB) error {
		// create user
		if err := tx.Create(user).Error; err != nil {
			zap.S().Errorf("create user %v failed, error: %s", user, err.Error())
			return err
		}

		// assign global roles to user
		if len(globalRoleNames) > 0 {
			err := s.UpdateUserGlobalRole(tx, user.ID, globalRoleNames)
			if err != nil {
				zap.S().Errorf("assign global roles %v to user %v failed, error: %s",
					globalRoleNames, user.ID, err.Error())
				return err
			}
		}
		return nil
	})
}

func (s *authDBModel) UpdateUserGlobalRole(
	db *gorm.DB,
	userID int64,
	roleNameList []string,
) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// create user-peer relation if not exist
		PlatformPeerID := types.MustParseUUID(apicommon.PlatformEntityID)
		up := &pmapi.UserPeerRelation{
			UserID:   userID,
			PeerType: apicommon.Platform,
			PeerID:   PlatformPeerID,
			Status:   apicommon.ACTIVE,
		}

		if err := tx.Model(&pmapi.UserPeerRelation{}).
			Where("user_id=? AND peer_type=? AND peer_id=?", userID, up.PeerType, up.PeerID).
			FirstOrCreate(up).Error; err != nil {
			zap.S().Errorf("create user peer relation for user %v failed, error: %s", userID, err.Error())
			return err
		}
		// if roleNameList is [""], it represents a normal user — remove all assigned roles.
		if len(roleNameList) == 1 && roleNameList[0] == "" {
			if err := tx.Model(&pmapi.UserRelationRoles{}).
				Where("user_peer_relation_id=?", up.ID).
				Delete(&pmapi.UserRelationRoles{}).Error; err != nil {
				zap.S().Errorf("remove all roles from user %v failed, error: %s", userID, err.Error())
				return err
			}
			return nil
		}
		// get role ids
		var roleIDs []int64
		if err := tx.Model(&api.Role{}).
			Select("id").Where("name IN ?", roleNameList).Scan(&roleIDs).Error; err != nil {
			zap.S().Errorf("check roleIDs of %v failed, error: %s", roleNameList, err.Error())
			return err
		}

		// assign roles to user
		userRelationRoles := make([]*pmapi.UserRelationRoles, len(roleIDs))
		for i, rid := range roleIDs {
			userRelationRoles[i] = &pmapi.UserRelationRoles{
				UserPeerRelationID: up.ID,
				RoleID:             rid,
			}
		}

		if err := tx.Model(&pmapi.UserRelationRoles{}).Clauses(clause.OnConflict{
			DoNothing: true,
		}).CreateInBatches(userRelationRoles, 5).Error; err != nil {
			zap.S().Errorf("assign roles %v to user %v failed, error: %s", roleIDs, userID, err.Error())
			return err
		}

		// remove roles not in the roleIDs list
		if err := tx.Model(&pmapi.UserRelationRoles{}).
			Where("user_peer_relation_id=? AND role_id NOT IN ?", up.ID, roleIDs).
			Delete(&pmapi.UserRelationRoles{}).Error; err != nil {
			zap.S().Errorf("remove roles not in %v from user %v failed, error: %s", roleIDs, userID, err.Error())
			return err
		}
		return nil
	})
}

func (s *authDBModel) UpdateUser(
	db *gorm.DB,
	userID int64,
	colNames []UserColumn,
	colValues []interface{},
) error {
	if len(colNames) != len(colValues) {
		return fmt.Errorf("%w. The colNames and colValues must have the same length", ErrOperationConstraintFailed)
	}

	updatedValues := make(map[string]interface{})
	for i, name := range colNames {
		updatedValues[string(name)] = colValues[i]
	}

	// update user
	if _, ok := updatedValues["status"]; !ok {
		tx := db.Model(&api.User{}).Where("id = ?", userID).Updates(updatedValues)
		if tx.Error != nil {
			zap.S().Errorf("update user %v failed, error: %s", userID, tx.Error.Error())
			return tx.Error
		}
		return nil
	}

	// update user status of user peer relation
	tx := db.Model(&pmapi.UserPeerRelation{}).
		Where("user_id = ?", userID).
		UpdateColumn("status", updatedValues["status"])
	if tx.Error != nil {
		zap.S().Errorf("update user peer relation status for user %v failed, error: %s", userID, tx.Error.Error())
		return tx.Error
	}

	return nil
}

func (s *authDBModel) DeleteUser(db *gorm.DB, userID int64) error {
	_, _ = db, userID
	// TODO：lijie
	return nil
}
