package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	
	"gorm.io/gorm"
)

// GetOrganizationList query organization list based on the queryParams
// input params:
// - returnErrOnNotExist: when specified to "true", return gorm.ErrRecordNotFound if no records found
func (dbm *pmDBModel) GetOrganizationList(queryParams *api.OrganizationQuery, returnErrOnNotExist bool) ([]*api.OrganizationInfo, int64, error) {
	tx := dbm.db.Table("organizations")

	tx = tx.
		Select(`
            organizations.*,
            creator.id as creator_id,
            creator.username as creator_name,
            creator.display_name as creator_display_name,
            creator.email as creator_email,
            (creator.deleted_at IS NOT NULL) as creator_deleted,
            owner.id as owner_id,
            owner.username as owner_name,
            owner.display_name as owner_display_name,
            owner.email as owner_email
        `).
		Joins("LEFT JOIN users as creator ON creator.id = organizations.creator").
		Joins("LEFT JOIN users as owner ON owner.id = organizations.owner")

	commonQuery := queryParams.CommonQueryParam
	if !commonQuery.Id.IsEmpty() {
		tx = tx.Where("organizations.id = ?", commonQuery.Id)
	}
	if commonQuery.Name != "" {
		tx = tx.Where("organizations.name like ?", fmt.Sprintf("%%%s%%", commonQuery.Name))
	}
	if len(commonQuery.Status) > 0 {
		tx = tx.Where("organizations.status IN ?", commonQuery.Status)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	paging := queryParams.PageOrderQueryParam
	if paging.PageNo > 0 && paging.PageSize > 0 {
		tx = tx.Offset((paging.PageNo - 1) * paging.PageSize).Limit(paging.PageSize)
	}

	tx = tx.Order("organizations." + getOrderSort(paging.Order, paging.Sort))

	var organizationInfo []*api.OrganizationInfo
	tx = tx.Scan(&organizationInfo)

	if returnErrOnNotExist && tx.RowsAffected == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}
	if err := tx.Error; err != nil {
		return nil, 0, err
	}

	return organizationInfo, total, nil
}
