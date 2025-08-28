package dbmodel

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
)

func (*pmDBModel) GetQueueList(queryParams *api.QueueQuery) ([]*api.QueueInfo, int64, error) {
	return []*api.QueueInfo{}, 0, nil
}
