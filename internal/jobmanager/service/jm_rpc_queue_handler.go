package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/jobmanager"

	"go.uber.org/zap"
)

// CreateQueue func
func (s *Service) CreateQueue(ctx context.Context, req *jobmanager.CreateQueueRequest) (*jobmanager.CreateQueueResponse, error) {
	if len(req.ProjId) == 0 || len(req.OrgId) == 0 {
		return nil, errors.NewRPCErrorf(codes.MissProjectOrOrganizationID, "miss organization or project id")
	}

	queueID, err := cache.GetInstance().CreateQueue(req)

	if err != nil {
		zap.S().Errorf("CreateQueue failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateQueueFailed, "create queue failed: %v", err)
	}

	zap.S().Infof("Create queue<%v>", queueID)

	return &jobmanager.CreateQueueResponse{
		QueueId:   queueID.String(),
		QueueName: req.Name,
	}, nil
}
