package manager

import (
	"context"
	"errors"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"gorm.io/gorm"
)

// CreateQueue create a queue in the project
func (m *PMCManager) CreateQueue(
	ctx context.Context,
	request *pbcenter.CreateQueueRequest,
) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// todo - call QM to create quota and volcano queue

	// create queue in DB
	queue := api.Queue{
		Name:        request.Name,
		Creator:     request.Header.User.Id,
		Description: request.Description,
		Status:      apicommon.ACTIVE,
		ProjectID:   types.MustParseUUID(request.ProjectId),
	}
	err := m.pmcDBModel.CreateQueue(&queue)
	if err != nil {
		// todo - call QM to delete the quota and volcano queue

		logger.Errorf("failed to create queue %v: %s", queue, err)

		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorrpc.NewRPCError(codes.FailCreateQueue,
				fmt.Sprintf("same queue name already existed in the project %v", request.ProjectId))
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on create queue DB operations, detail: %s", err))
	}
	return &pbcommon.SuccessResponse{Id: queue.ID.String()}, nil
}

// DeleteQueue delete a queue
func (m *PMCManager) DeleteQueue(
	ctx context.Context,
	request *pbcenter.DeleteQueueRequest,
) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	queueID := types.MustParseUUID(request.QueueId)

	if err := m.pmcDBModel.UpdateQueueStatus(
		queueID,
		apicommon.FROZEN,
		[]string{apicommon.ACTIVE, apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("the queue %v does not exist or is in status that cannot be deleted", queueID)
			return nil, errorrpc.NewRPCError(codes.FailDeleteQueueOnStatusFailure, errMsg)
		}

		errMsg := fmt.Sprintf("failed on freeze queue %v DB operations: %s", queueID, err)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}

	// todo - call JM to query if there is running job in the queue

	// todo - put the queue into list to do async deleting

	return &pbcommon.SuccessResponse{}, nil
}
