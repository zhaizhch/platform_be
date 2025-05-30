package accessor

import (
	"gitlab.bjuci.io/platform-be/internal/api"

	"gorm.io/gorm"
)

func (jmac *jobManagerDBAccessor) CreateQueueInfo(db *gorm.DB, queue *api.QueueInfo) error {
	return db.Create(queue).Error
}
