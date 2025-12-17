package dbmodel

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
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
		tx = tx.Where("projects.name like ?", fmt.Sprintf("%%%s%%", util.EscapeLikePattern(commonQuery.Name)))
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

func (dbm *pmDBModel) GetProjectsInOrg(
	ctx context.Context,
	organizationID types.UUID,
	includingDeleted bool,
) (projectIDs []types.UUID, err error) {
	// 使用 Model(&api.Project{}) 以便 GORM 自动过滤软删除的记录
	tx := dbm.db.WithContext(ctx).
		Model(&api.Project{}).
		Select("id").
		Where("organization_id = ?", organizationID)

	if includingDeleted {
		tx = tx.Unscoped()
	}

	err = tx.Pluck("id", &projectIDs).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get projects in organization %s: %w", organizationID.String(), err)
	}
	return projectIDs, nil
}

// GetProjects query projects based on the query
func (dbm *pmDBModel) GetProjects(queryParams *api.QueryOrgUnitsParam) ([]*api.Project, int64, error) {
	return getOrgUnits(dbm.db, queryParams, &api.Project{})
}

// GetProjectsStatusCount query an organization's all projects count by status
func (dbm *pmDBModel) GetProjectsStatusCount(organizationID types.UUID) (map[string]int64, error) {
	queryColumns := make(map[string]interface{}, 1)
	queryColumns["organization_id"] = organizationID
	return getOrgUnitsStatusCount(dbm.db, queryColumns, &api.Project{})
}
