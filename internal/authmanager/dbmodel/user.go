package dbmodel

import (
	"errors"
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
func (s *authDBModel) CreateUser(db *gorm.DB, user *api.User, globalRoleIDs []int64) error {
	rawPwd, err := util.DecodeIncomingPassword(user.Password)
	if err != nil {
		zap.S().Errorf("failed to decode password for user %v: %v", user.Username, err)
		return errorsrpc.NewRPCError(codes.FailedHashPassword,
			fmt.Sprintf("failed to decode password for user %v", user.Username))
	}
	hashed, err := util.BcryptHash(rawPwd)
	if err != nil {
		zap.S().Errorf("failed to hash password for user %v: %v", user.Username, err)
		return errorsrpc.NewRPCError(codes.FailedHashPassword,
			fmt.Sprintf("failed to hash password for user %v", user.Username))
	}
	user.Password = hashed

	globalRoleIDs = filterOutNormalUserRole(globalRoleIDs)
	return db.Transaction(func(tx *gorm.DB) error {
		// create user
		if err := tx.Create(user).Error; err != nil {
			zap.S().Errorf("create user %v failed, error: %s", user, err.Error())
			return err
		}

		// assign global roles to user
		if len(globalRoleIDs) > 0 {
			err := s.UpdateUserGlobalRole(tx, user.ID, globalRoleIDs)
			if err != nil {
				zap.S().Errorf("assign global roles %v to user %v failed, error: %s",
					globalRoleIDs, user.ID, err.Error())
				return err
			}
		}
		return nil
	})
}

func (s *authDBModel) UpdateUserGlobalRole(
	db *gorm.DB,
	userID int64,
	roleIDList []int64,
) error {
	roleIDList = filterOutNormalUserRole(roleIDList)
	return db.Transaction(func(tx *gorm.DB) error {
		// create user-peer relation if not exist
		PlatformPeerID := apicommon.GetPlatformID()
		up := &pmapi.UserPeerRelation{
			UserID:   userID,
			PeerType: types.PlatformLevel,
			PeerID:   PlatformPeerID,
			Status:   apicommon.ACTIVE,
		}

		oldUP := &pmapi.UserPeerRelation{}
		if err := tx.Model(&pmapi.UserPeerRelation{}).
			Where("user_id=? AND peer_type=? AND peer_id=?", userID, up.PeerType, up.PeerID).
			Find(oldUP).Error; err != nil {
			zap.S().Errorf("query user peer relation for user %v failed, error: %s", userID, err.Error())
			return err
		}

		// if roleIDs is [""], it represents a normal user — remove all assigned roles.
		if len(roleIDList) == 0 {
			if oldUP.ID.IsEmpty() {
				return nil
			}
			if err := tx.Model(&pmapi.UserRelationRoles{}).
				Where("user_peer_relation_id=?", oldUP.ID).
				Delete(&pmapi.UserRelationRoles{}).Error; err != nil {
				zap.S().Errorf("remove all roles from user %v failed, error: %s", userID, err.Error())
				return err
			}
			return nil
		}

		if oldUP.ID.IsEmpty() {
			if err := tx.Model(&pmapi.UserPeerRelation{}).
				Where("user_id=? AND peer_type=? AND peer_id=?", userID, up.PeerType, up.PeerID).
				Create(up).Error; err != nil {
				zap.S().Errorf("create user peer relation for user %v failed, error: %s", userID, err.Error())
				return err
			}
		} else {
			up = oldUP
		}

		// assign roles to user
		userRelationRoles := make([]*pmapi.UserRelationRoles, len(roleIDList))
		for i, rid := range roleIDList {
			userRelationRoles[i] = &pmapi.UserRelationRoles{
				UserPeerRelationID: up.ID,
				RoleID:             rid,
			}
		}

		if err := tx.Model(&pmapi.UserRelationRoles{}).Clauses(clause.OnConflict{
			DoNothing: true,
		}).CreateInBatches(userRelationRoles, 5).Error; err != nil {
			zap.S().Errorf("assign roles %v to user %v failed, error: %s", roleIDList, userID, err.Error())
			return err
		}

		// remove roles not in the roleIDs list
		if err := tx.Model(&pmapi.UserRelationRoles{}).
			Where("user_peer_relation_id=? AND role_id NOT IN ?", up.ID, roleIDList).
			Delete(&pmapi.UserRelationRoles{}).Error; err != nil {
			zap.S().Errorf("remove roles not in %v from user %v failed, error: %s", roleIDList, userID, err.Error())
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
		Where("user_id = ? and peer_type = ?", userID, types.PlatformLevel).
		UpdateColumn("status", updatedValues["status"])
	if tx.RowsAffected == 0 {
		// normal user's role relation is not stored in DB, create a new record
		up := &pmapi.UserPeerRelation{
			UserID:   userID,
			PeerType: types.PlatformLevel,
			PeerID:   apicommon.GetPlatformID(),
			Status:   updatedValues["status"].(string),
		}
		if err := db.Model(&pmapi.UserPeerRelation{}).Create(up).Error; err != nil {
			zap.S().Errorf("create user peer relation for user %v failed, error: %s", userID, err.Error())
			return err
		}
	}
	if tx.Error != nil {
		zap.S().Errorf("update user peer relation status for user %v failed, error: %s", userID, tx.Error.Error())
		return tx.Error
	}

	return nil
}

func (s *authDBModel) DeleteUser(db *gorm.DB, userID int64) error {
	return db.Where("id = ?", userID).Delete(&api.User{}).Error
}

func filterOutNormalUserRole(roleIDs []int64) []int64 {
	result := make([]int64, 0, len(roleIDs))
	for _, roleID := range roleIDs {
		if roleID != apicommon.RoleIDMap[apicommon.PlatformRoleUser] {
			result = append(result, roleID)
		}
	}
	return result
}

func (s *authDBModel) CheckUserStatus(db *gorm.DB, userID int64) (string, error) {
	var upr pmapi.UserPeerRelation
	if err := db.Model(&pmapi.UserPeerRelation{}).
		Where("user_id = ? and peer_type = ?", userID, types.PlatformLevel).
		First(&upr).Error; err != nil {
		// normal user's role relation is not stored in DB, retuen it as active
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apicommon.ACTIVE, nil
		}
		zap.S().Errorf("query user peer relation for user %v failed, error: %s", userID, err.Error())
		return "", err
	}
	return upr.Status, nil
}
