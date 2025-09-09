package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
)

func (dbm *pmDBModel) GetQueueList(queryParams *api.QueueQuery) ([]*api.QueueInfo, int64, error) {
	tx := dbm.db.Model(&api.Queue{})

	tx = tx.
		Select(`
            queues.*,
            creator.id as creator_id,
            creator.username as creator_name,
            creator.display_name as creator_display_name,
            creator.email as creator_email,
            (creator.deleted_at IS NOT NULL) as creator_deleted,
			p.id as project_id,
			p.name as project_name,
			org.id as organization_id,
			org.name as organization_name
        `)

	tx = tx.Joins("LEFT JOIN users as creator ON creator.id = queues.creator AND creator.deleted_at IS NULL").
		Joins("LEFT JOIN projects p ON p.id = queues.project_id AND p.deleted_at IS NULL").
		Joins("LEFT JOIN organizations org ON org.id = p.organization_id AND org.deleted_at IS NULL")

	if !queryParams.ProjectId.IsEmpty() {
		tx = tx.Where("queues.project_id = ?", queryParams.ProjectId)
	}

	commonQuery := queryParams.CommonQueryParam
	if !commonQuery.Id.IsEmpty() {
		tx = tx.Where("queues.id = ?", commonQuery.Id)
	}
	if commonQuery.Name != "" {
		tx = tx.Where("queues.name like ?", fmt.Sprintf("%%%s%%", commonQuery.Name))
	}
	if len(commonQuery.Status) > 0 {
		tx = tx.Where("queues.status IN ?", commonQuery.Status)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	paging := queryParams.PageOrderQueryParam
	if paging.PageNo > 0 && paging.PageSize > 0 {
		tx = tx.Offset(int((paging.PageNo - 1) * paging.PageSize)).Limit(int(paging.PageSize))
	}

	tx = tx.Order("queues." + getOrderSort(paging.Order, paging.Sort))

	var queueInfo []*api.QueueInfo
	tx = tx.Scan(&queueInfo)

	if !queryParams.ProjectId.IsEmpty() && tx.RowsAffected == 0 {
		return nil, 0, gorm.ErrRecordNotFound
	}
	if err := tx.Error; err != nil {
		return nil, 0, err
	}

	return queueInfo, total, nil
}

func (dbm *pmDBModel) GetQueuesWithIDs(ids []types.UUID) ([]*api.SimplifiedOrgUnitInfo, error) {
	if len(ids) > 0 {
		var queues []*api.SimplifiedOrgUnitInfo
		tx := dbm.db.Model(&api.Queue{}).
			Select(`
				id, name, status, 
				project_id as parent_id
			`).
			Where("queues.id IN ?", ids).
			Scan(&queues)
		if err := tx.Error; err != nil {
			return nil, err
		}
		if tx.RowsAffected == 0 {
			return nil, gorm.ErrRecordNotFound
		}

		return queues, nil
	}

	return nil, nil
}
