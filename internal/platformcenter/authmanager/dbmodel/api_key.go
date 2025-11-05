package dbmodel

import (
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type apikeyImpl struct{}

// NewAPIKeyDBModel 创建APIKeyInterface实例
func NewAPIKeyDBModel() APIKeyInterface {
	return &apikeyImpl{}
}

// InsertAPIKey 向apikey表中插入一条数据
func (apikey *apikeyImpl) InsertAPIKey(db *gorm.DB, key *api.APIKey) error {
	err := db.Model(&api.APIKey{}).Create(key).Error
	return err
}

// SelectAPIKey 从apikey表中根据列和值查询
func (apikey *apikeyImpl) SelectAPIKey(db *gorm.DB, keyID types.UUID) (*api.APIKey, error) {
	result := api.APIKey{}
	err := db.Where("id = ?", keyID).First(&result).Error
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (apikey *apikeyImpl) ListAPIKeys(db *gorm.DB, userID int64, paging types.Paging) (int64, []*api.APIKey, error) {
	var results []*api.APIKey
	query := db.Model(&api.APIKey{}).Where("user_id = ?", userID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	if paging.PageSize >= 0 {
		query = query.Offset(paging.Offset()).Limit(paging.LimitOrDefault(10))
	}
	query = query.Order(fmt.Sprintf("%s %s", paging.SortOrDefault("created_at"),
		paging.OrderOrDefault("desc")))
	err := db.Where("user_id = ?", userID).Find(&results).Error
	if err != nil {
		return 0, nil, err
	}
	return total, results, nil
}

// DeleteAPIKey 从apikey表中删除指定记录
func (apikey *apikeyImpl) DeleteAPIKey(db *gorm.DB, id types.UUID) error {
	err := db.Where("id = ?", id).Delete(&api.APIKey{}).Error
	return err
}

// UpdAPIKey 更新apikey
func (apikey *apikeyImpl) UpdAPIKey(db *gorm.DB, keyID types.UUID, newKey *api.APIKey) error {
	err := db.Model(&api.APIKey{}).Where("id = ?", keyID).UpdateColumns(newKey).Error
	return err
}

// InsertOrUpdTaskKey 向job apikey表中插入一条数据或更新一条现有数据
func (apikey *apikeyImpl) InsertOrUpdTaskKey(db *gorm.DB, key *api.TaskAPIKey) error {
	// 当该Job id已经存在API Key时，仅更新Key的内容；否则创建一条新的记录
	err := db.Transaction(func(tx *gorm.DB) error {
		var existingKey api.TaskAPIKey
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", key.ID).
			First(&existingKey).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 执行Assign + FirstOrCreate
		if err := tx.Model(&api.TaskAPIKey{}).
			Where("id = ?", key.ID).
			Assign(api.TaskAPIKey{
				KeyID:      key.KeyID,
				Key:        key.Key,
				Iv:         key.Iv,
				ExpireTime: key.ExpireTime,
			}).FirstOrCreate(key).Error; err != nil {
			return err
		}

		return nil
	})
	return err
}

// SelectTaskKey 从apikey表中根据列和值查询
func (apikey *apikeyImpl) SelectTaskKey(db *gorm.DB, id types.UUID) (*api.TaskAPIKey, error) {
	result := &api.TaskAPIKey{}
	err := db.Where("id = ?", id).First(&result).Error
	if err != nil {
		return nil, err
	}
	return result, err
}

// DeleteTaskKey 从taskapikey表中删除指定记录
func (apikey *apikeyImpl) DeleteTaskKey(db *gorm.DB, id types.UUID) error {
	err := db.Where("id = ?", id).Delete(&api.TaskAPIKey{}).Error
	return err
}
