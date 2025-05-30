package db

import "gitlab.bjuci.io/platform-be/internal/api"

func (jmdba *jobManagerDBManager) CreateQueue(queue *api.QueueInfo) error {
	return jmdba.accessor.CreateQueueInfo(jmdba.db, queue)
}
