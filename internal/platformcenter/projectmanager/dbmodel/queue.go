package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gorm.io/gorm"
)

func (*pmDBModel) GetQueueList(db *gorm.DB, queryParams api.QueueQuery) ([]*api.QueueInfo, error) {
	return []*api.QueueInfo{}, nil
}
