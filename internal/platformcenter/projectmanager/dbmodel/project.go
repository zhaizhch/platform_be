package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (dbm *pmDBModel) GetProjectList(queryParams *api.ProjectQuery) ([]*api.ProjectInfo, int64, error) {
	tx := dbm.db.Model(&api.Project{})

	tx = tx.
		Select(`
            projects.*,
            creator.id as creator_id,
            creator.username as creator_name,
            creator.display_name as creator_display_name,
            creator.email as creator_email,
            (creator.deleted_at IS NOT NULL) as creator_deleted,
            owner.id as owner_id,
            owner.username as owner_name,
            owner.display_name as owner_display_name,
            owner.email as owner_email
        `)
	tx = tx.Joins("LEFT JOIN users as creator ON creator.id = projects.creator").
		Joins("LEFT JOIN users as owner ON owner.id = projects.owner")

	if !queryParams.OrganizationId.IsEmpty() {
		tx = tx.Where("projects.organization_id = ?", queryParams.OrganizationId)
	}
	commonQuery := queryParams.CommonQueryParam
	if !commonQuery.Id.IsEmpty() {
		tx = tx.Where("projects.id = ?", commonQuery.Id)
	}
	if commonQuery.Name != "" {
		tx = tx.Where("projects.name like ?", fmt.Sprintf("%%%s%%", commonQuery.Name))
	}
	if len(commonQuery.Status) > 0 {
		tx = tx.Where("projects.status IN ?", commonQuery.Status)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	paging := queryParams.PageOrderQueryParam
	if paging.PageNo > 0 && paging.PageSize > 0 {
		tx = tx.Offset(int((paging.PageNo - 1) * paging.PageSize)).Limit(int(paging.PageSize))
	}

	tx = tx.Order("projects." + getOrderSort(paging.Order, paging.Sort))

	var projectInfo []*api.ProjectInfo
	tx = tx.Scan(&projectInfo)

	if tx.RowsAffected == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}
	if err := tx.Error; err != nil {
		return nil, 0, err
	}

	return projectInfo, total, nil
}

func (dbm *pmDBModel) GetProjectsWithIDs(ids []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error) {
	if len(ids) > 0 {
		var projects []*api.SimplifiedOrgUnitInfo
		tx := dbm.db.Model(&api.Project{}).
			Select(`
				id, name, status, 
				organization_id as parent_id
			`).
			Where("projects.id IN ?", ids).
			Scan(&projects)
		if err := tx.Error; err != nil {
			return nil, err
		}
		if tx.RowsAffected == 0 {
			return nil, gorm.ErrRecordNotFound
		}

		return projects, nil
	}

	return nil, nil
}
