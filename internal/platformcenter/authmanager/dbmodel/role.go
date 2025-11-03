package dbmodel

import (
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	pmapi "gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (iamdb *iamDB) GetRoleList(db *gorm.DB, queryParam *api.RoleQuery) ([]*api.Role, int64, error) {
	tx := db.Model(&api.Role{}).
		Select(`
			id,
			role_type,
			name,
			display_name,
			description,
			created_at
		`)

	if queryParam.RoleName != "" {
		nameLike := fmt.Sprintf("%%%s%%", queryParam.RoleName)
		tx = tx.Where("name LIKE ? OR display_name LIKE ?", nameLike, nameLike)
	}
	if queryParam.RoleType != "" {
		tx = tx.Where("role_type = ?", queryParam.RoleType)
	}
	if queryParam.RoleID != 0 {
		tx = tx.Where("id = ?", queryParam.RoleID)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	paging := queryParam.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(10))
	}

	var roles []*api.Role
	tx = tx.Scan(&roles)
	if tx.RowsAffected == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}
	if err := tx.Error; err != nil {
		return nil, 0, err
	}
	return roles, total, nil
}

func (iamdb *iamDB) GetPermissionList(
	db *gorm.DB,
	queryParam *api.PermissionQuery,
) (permissions []*api.Permission, err error) {
	tx := db.Model(&api.Permission{})
	if queryParam != nil {
		if len(queryParam.PermissionIDs) > 0 {
			tx = tx.Where("permissions.id IN (?)", queryParam.PermissionIDs)
		}
		if queryParam.PermissionName != "" {
			likeStr := fmt.Sprintf("%%%s%%", queryParam.PermissionName)
			tx = tx.Where(fmt.Sprintf("permissions.name LIKE '%s' OR permissions.display_name LIKE '%s'",
				likeStr, likeStr))
		}
		if queryParam.RoleID != 0 {
			tx = tx.Joins("inner join role_permissions as rp on rp.permission_id = role_permissions.id").
				Where("rp.role_id = ?", queryParam.RoleID)
		}

	}
	err = tx.Model(&api.Permission{}).Scan(&permissions).Error
	if err != nil {
		return nil, err
	}
	return permissions, nil
}

func (iamdb *iamDB) GetRolePermissions(db *gorm.DB, roleID int64) (permissionIDs []int64, err error) {
	err = db.Model(&api.RolePermission{}).
		Select("permission_id").
		Where("role_id=?", roleID).
		Scan(&permissionIDs).Error
	if err != nil {
		return nil, err
	}
	return permissionIDs, nil
}

func (iamdb *iamDB) GetUserRoleList(
	db *gorm.DB,
	userID int64,
	peerType string,
	peerID types.UUID,
) ([]int64, error) {
	var roleIDs []int64
	tx := db.Model(&pmapi.UserRelationRoles{}).
		Select(`user_relation_roles.role_id`).
		Joins("inner join user_peer_relations as up on up.id = user_relation_roles.user_peer_relation_id").
		Where("up.user_id=? AND up.peer_type = ? AND up.deleted_at IS NULL",
			userID, peerType)
	if peerType != apicommon.Platform {
		tx = tx.Where("up.peer_id = ?", peerID)
	}
	if err := tx.Scan(&roleIDs).
		Error; err != nil {
		return nil, err
	}
	return roleIDs, nil
}

func (iamdb *iamDB) GetUserRoleListWithoutScope(
	db *gorm.DB,
	userID int64,
) ([]int64, error) {
	var roleIDs []int64
	tx := db.Model(&pmapi.UserRelationRoles{}).
		Select(`DISTINCT user_relation_roles.role_id`).
		Joins("inner join user_peer_relations as up on up.id = user_relation_roles.user_peer_relation_id").
		Where("up.user_id=? AND up.deleted_at IS NULL",
			userID)
	if err := tx.Scan(&roleIDs).
		Error; err != nil {
		return nil, err
	}
	return roleIDs, nil
}
