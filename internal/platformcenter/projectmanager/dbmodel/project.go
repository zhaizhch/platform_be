package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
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

	if !queryParams.OrganizationID.IsEmpty() {
		tx = tx.Where("projects.organization_id = ?", queryParams.OrganizationID)
	}
	commonQuery := queryParams.CommonQueryParam
	if len(commonQuery.IDs) > 0 {
		tx = tx.Where("projects.id IN ?", commonQuery.IDs)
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

	paging := queryParams.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}

	tx = tx.Order("projects." + getOrderSort(paging))

	var projectInfo []*api.ProjectInfo
	if err := tx.Scan(&projectInfo).Error; err != nil {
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
				organization_id as parent_id,
				owner as owner_id
			`).
			Where("projects.id IN (?)", ids).
			Scan(&projects)
		if err := tx.Error; err != nil {
			return nil, err
		}

		return projects, nil
	}

	return nil, nil
}

// GetProjects query projects based on the query
func (dbm *pmDBModel) GetProjects(queryParams *api.QueryOrgUnitsParam) ([]*api.Project, error) {
	tx := dbm.db.Table("projects").
		Select("*")

	if queryParams.Status != "" {
		tx = tx.Where("status = ?", queryParams.Status)
	}
	if queryParams.KeepStorageOnDelete {
		tx = tx.Where("keep_storage_on_delete = ?", true)
	}
	if queryParams.Deleted {
		tx = tx.Where("deleted_at IS NOT NULL")
	} else {
		tx = tx.Where("deleted_at IS NULL")
	}

	var projects []*api.Project
	if err := tx.Scan(&projects).Error; err != nil {
		return nil, err
	}
	return projects, nil
}
