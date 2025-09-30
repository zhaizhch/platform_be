package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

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
		tx = tx.Where("name LIKE ?", fmt.Sprintf("%%%s%%", queryParam.RoleName))
	}
	if queryParam.RoleType != "" {
		tx = tx.Where("role_type = ?", queryParam.RoleType)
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
