package dbmodel

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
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

	if !queryParams.ProjectID.IsEmpty() {
		tx = tx.Where("queues.project_id = ?", queryParams.ProjectID)
	}

	commonQuery := queryParams.CommonQueryParam
	if len(commonQuery.IDs) > 0 {
		tx = tx.Where("queues.id IN ?", commonQuery.IDs)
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

	paging := queryParams.Paging
	if paging.PageSize >= 0 && paging.Page >= 0 {
		tx = tx.Offset(paging.Offset()).Limit(paging.LimitOrDefault(20))
	}

	tx = tx.Order("queues." + getOrderSort(paging))

	var queueInfo []*api.QueueInfo
	if err := tx.Scan(&queueInfo).Error; err != nil {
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

		return queues, nil
	}

	return nil, nil
}

// GetQueues query queues based on the query
func (dbm *pmDBModel) GetQueues(queryParams *api.QueryOrgUnitsParam) ([]*api.Queue, error) {
	tx := dbm.db.Table("queues").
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

	var queues []*api.Queue
	if err := tx.Scan(&queues).Error; err != nil {
		return nil, err
	}
	return queues, nil
}
