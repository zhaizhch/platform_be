package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

// GetOrganizationList query organization list based on the queryParams
func (dbm *pmDBModel) GetOrganizationList(queryParams *api.OrganizationQuery) ([]*api.OrganizationInfo, int64, error) {
	tx := dbm.db.Model(&api.Organization{})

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
		tx = tx.Offset(int((paging.PageNo - 1) * paging.PageSize)).Limit(int(paging.PageSize))
	}

	tx = tx.Order("organizations." + getOrderSort(paging.Order, paging.Sort))

	var organizationInfo []*api.OrganizationInfo
	tx = tx.Scan(&organizationInfo)

	if tx.RowsAffected == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}
	if err := tx.Error; err != nil {
		return nil, 0, err
	}

	return organizationInfo, total, nil
}

// GetOrganizationsWithIDs query organization simplified info list with organization ids
func (dbm *pmDBModel) GetOrganizationsWithIDs(ids []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error) {
	if len(ids) > 0 {
		var organizations []*api.SimplifiedOrgUnitInfo
		tx := dbm.db.Model(&api.Organization{}).
			Select(`id, name, status`).
			Where("id IN ?", ids).
			Scan(&organizations)
		if err := tx.Error; err != nil {
			return nil, err
		}
		if tx.RowsAffected == 0 {
			return nil, gorm.ErrRecordNotFound
		}

		return organizations, nil
	}

	return nil, nil
}
