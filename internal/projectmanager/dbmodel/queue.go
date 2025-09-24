package dbmodel

import (
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (dbm *pmcDBModel) CreateQueue(queue *api.Queue) error {
	if err := dbm.db.Create(&queue).Error; err != nil {
		return fmt.Errorf("failed to create queue: %w", err)
	}
	return nil
}

func (dbm *pmcDBModel) UpdateQueue(id types.UUID, columnValues map[OrgUnitCommonColumn]interface{}) error {
	updatedValues := make(map[string]interface{})
	for key, value := range columnValues {
		updatedValues[string(key)] = value
	}

	return dbm.db.Model(&api.Queue{}).Where("id=?", id).UpdateColumns(updatedValues).Error
}

func (dbm *pmcDBModel) DeleteQueue(id types.UUID) error {
	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		// delete users' roles in relation with deleted queue
		if err := tx.
			Where("user_peer_relation_id IN (SELECT id FROM user_peer_relations WHERE peer_type=? and peer_id=?)",
				apicommon.Queue, id).
			Delete(&api.UserRelationRoles{}).
			Error; err != nil {
			return fmt.Errorf("failed to delete users' roles in queue %v: %w", id, err)
		}

		if err := tx.Delete(&api.UserPeerRelation{},
			"peer_type=? and peer_id=?",
			apicommon.Queue, id).Error; err != nil {
			return fmt.Errorf("failed to delete user's relation with queue %v: %w", id, err)
		}

		// delete the queue
		if err := tx.Delete(&api.Queue{}, "id = ?", id).Error; err != nil {
			return fmt.Errorf("failed to delete queue %v: %w", id, err)
		}
		return nil
	})
	return err
}

func (dbm *pmcDBModel) DeleteQueues(projectID types.UUID) error {
	err := dbm.db.Transaction(func(tx *gorm.DB) error {
		// select all queues ids
		// When delete queues, the project must have been frozen and there should be no new queues be created
		// during this period
		var ids []types.UUID
		if err := tx.Model(&api.Queue{}).
			Select("id").
			Where("project_id = ?", projectID).Find(&ids).Error; err != nil {
			return fmt.Errorf("failed to query queues in project %v: %w", projectID, err)
		}

		// delete users' roles in relation with deleted queues
		if err := tx.Delete(&api.UserRelationRoles{},
			"user_peer_relation_id IN (SELECT id FROM user_peer_relations WHERE peer_type=? and peer_id IN ?",
			apicommon.Queue, ids).Error; err != nil {
			return fmt.Errorf("failed to delete users' roles in queues %v: %w", ids, err)
		}

		if err := tx.Delete(&api.UserPeerRelation{},
			"peer_type=? and peer_id IN ?",
			apicommon.Organization, ids).Error; err != nil {
			return fmt.Errorf("failed to delete user's relation with queues %v: %w", ids, err)
		}

		// delete the queues
		if err := tx.Delete(&api.Queue{}, "id IN ?", ids).Error; err != nil {
			return fmt.Errorf("failed to delete queues %v: %w", ids, err)
		}
		return nil
	})
	return err
}

func (dbm *pmcDBModel) UpdateQueueStatus(id types.UUID, newStatus string, oldStatus []string) error {
	// lock the record as the back-ground routine which do async deleting may also update queue status
	tx := dbm.db.Model(&api.Queue{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? ", id)

	if len(oldStatus) > 0 {
		tx = tx.Where("status IN ?", oldStatus)
	}

	if err := tx.Update("status", newStatus).Error; err != nil {
		return err
	}

	return nil
}
