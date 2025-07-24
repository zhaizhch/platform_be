package client

import (
	"gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/jobmanager"

	"volcano.sh/apis/pkg/apis/scheduling/v1beta1"
)

func (rc *resourceClient) CreateQueue(req *jobmanager.CreateQueueRequest) (*v1beta1.Queue, error) {
	return &v1beta1.Queue{}, nil
}
