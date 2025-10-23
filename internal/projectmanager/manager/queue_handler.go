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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectmanager/dbmodel"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"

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
		logger.Errorf("failed to create queue %v: %s", queue, err)

		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorrpc.NewRPCError(codes.FailCreateQueue,
				fmt.Sprintf("same queue name already existed in the project %v", request.ProjectId))
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on create queue DB operations, detail: %s", err))
	}
	_, rpcErr := m.qmcClient.CreateQuota(ctx, &pbqm.CreateQuotaRequest{
		Header: request.Header,
		EntityQuota: &pbqm.EntityQuota{
			EntityType: apicommon.Queue,
			EntityId:   queue.ID.String(),
			QuotaInfo: &pbcommon.QuotaInfo{
				ComputingQuotaItemList: []*pbcommon.ComputingQuotaRequestItem{request.ComputingQuota},
			},
			ProjectId: request.ProjectId,
		},
	})
	if rpcErr != nil {
		logger.Errorf("failed to create quota for newly created queue: %s", rpcErr)

		// delete the created queue
		retryCount := 0
		for retryCount < 3 {
			err := m.pmcDBModel.DeleteQueue(queue.ID)
			if err == nil {
				break
			}
			retryCount++
		}
		if retryCount == 3 {
			m.orgUnitsDelHandler.AddOrgUnitDelItem(apicommon.Queue, queue.ID, false)
		}
		return nil, rpcErr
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
			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		}

		errMsg := fmt.Sprintf("failed on freeze queue %v DB operations: %s", queueID, err)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}

	// call JM to check if there is active jobs
	numActiveJob, err := m.GetActiveJobInOrgUnit(ctx, apicommon.Queue, queueID)
	if err != nil {
		errMsg := fmt.Sprintf("failed to query active jobs in queue %v: %s", queueID, err)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteQueue, errMsg)
	}
	if numActiveJob > 0 {
		errMsg := fmt.Sprintf("there are %d active jobs in queue %v", numActiveJob, queueID)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteQueueWithActiveJob, errMsg)
	}

	// update status to "deleting", then do async delete
	if err := m.pmcDBModel.UpdateQueueStatus(
		queueID,
		apicommon.DELETING,
		[]string{apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := "failed to update queue to 'deleting' status because the queue is not in frozen status"
			logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		}

		errMsg := fmt.Sprintf("failed on update queue status DB operations, detail: %s", err)
		logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}

	m.orgUnitsDelHandler.AddOrgUnitDelItem(apicommon.Queue, queueID, false)

	return &pbcommon.SuccessResponse{}, nil
}

// AddQueueMembers add multiple queue members as privileged or normal queue user
func (m *PMCManager) AddQueueMembers(ctx context.Context, request *pbcenter.ManageQueueMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	queueID := types.MustParseUUID(request.QueueId)
	ancestorOrgUnits, err := internalapi.GetAncestorOrgUnits(m.pmDBModel.GetDB(), &internalapi.OrgUnit{
		Type: string(apicommon.Queue),
		ID:   queueID,
	})
	if err != nil {
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, err.Error())
	}
	addMemberParam := &dbmodel.AddMemberParam{
		AncestorOrgUnits: ancestorOrgUnits,
		MemberStatus:     []string{apicommon.ACTIVE},
	}

	failedUserIDs := make([]int64, 0, len(request.MemberList))
	containUserErr := false
	for _, member := range request.MemberList {
		// convert to role name based on the user is privileged or not
		roleID := apicommon.RoleIdMap[apicommon.QueueUser]
		if member.IsPrivilegedUser {
			roleID = apicommon.RoleIdMap[apicommon.QueuePrivilegedUser]
		}

		memberRoleRequest := &pbcenter.MemberRoleRequest{
			UserId:     member.UserId,
			RoleIdList: []int64{roleID},
		}
		addMemberParam.UserID = member.UserId

		// add the member to DB and record the failed users' id
		if err := m.pmcDBModel.AddMember(apicommon.Queue, queueID, memberRoleRequest, addMemberParam); err != nil {
			logger.Errorf("failed to add user %d into queue %v: %s",
				member.UserId,
				queueID,
				err)
			failedUserIDs = append(failedUserIDs, member.UserId)

			if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
				containUserErr = true
			}
		}
	}

	if len(failedUserIDs) > 0 {
		// failed to add some queue members
		if len(failedUserIDs) != len(request.MemberList) {
			if containUserErr {
				return nil, errorrpc.NewRPCError(
					codes.FailAddSomeMembers,
					fmt.Sprintf(
						"failed to add following users %v: some user(s) already exist in the queue with different roles,"+
							"or users are not active in project or organization.",
						failedUserIDs,
					),
				)
			}
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed to add following users %v due to failed DB operation",
					failedUserIDs))
		}
		// failed to add all queue members
		if containUserErr {
			return nil, errorrpc.NewRPCError(codes.FailAddAllMembers,
				"failed to add all users: some user(s) already exist in the queue with different roles,"+
					"or users are not active in project or organization.")
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			"failed to add all users due to failed DB operation")
	}
	return &pbcommon.SuccessResponse{}, nil
}

// RemoveQueueMembers remove members from queue
func (m *PMCManager) RemoveQueueMembers(ctx context.Context, request *pbcenter.ManageQueueMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	queueID := types.MustParseUUID(request.QueueId)
	failedUserIDs := make([]int64, 0, len(request.MemberList))
	containUserErr := false
	// allow removing the member only when member's status is in active / frozen status
	updateMemberParam := &dbmodel.UpdMemberParam{
		OrgUnitType: apicommon.Queue,
		OrgUnitID:   queueID,
		Status:      []string{apicommon.ACTIVE, apicommon.FROZEN},
	}
	// for queue member update, only need update "status"
	updateColNames := []dbmodel.MemberColumn{dbmodel.Status}
	var updateColValues []interface{}
	updateColValues = append(updateColValues, apicommon.DELETING)
	for _, member := range request.MemberList {
		updateMemberParam.UserID = member.UserId
		if err := m.pmcDBModel.UpdateMember(updateMemberParam, updateColNames, updateColValues); err != nil {
			failedUserIDs = append(failedUserIDs, member.UserId)
			logger.Errorf("failed to remove user %d from queue %v: %s", member.UserId, queueID, err)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				containUserErr = true
			} else {
				// put the member to list to do async deleting
				m.orgUnitsDelHandler.AddOrgMemberDelItem(apicommon.Queue, queueID, member.UserId, false)
			}
		}
	}
	if len(failedUserIDs) > 0 {
		// failed to remove some queue members
		if len(failedUserIDs) != len(request.MemberList) {
			if containUserErr {
				return nil, errorrpc.NewRPCError(
					codes.FailRemoveSomeMembers,
					fmt.Sprintf(
						"failed to remove following users %v: some user(s) does not exist in the queue or cannot be removed",
						failedUserIDs,
					),
				)
			}
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed to remove following users %v due to failed DB operation",
					failedUserIDs))
		}
		// failed to remove all queue members
		if containUserErr {
			return nil, errorrpc.NewRPCError(codes.FailRemoveAllMembers,
				"failed to remove all users: some or all user(s) does not exist in the queue or cannot be removed")
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			"failed to remove all users due to failed DB operation")
	}

	return &pbcommon.SuccessResponse{}, nil
}

// UpdateQueueMember update member's role to privileged or normal queue user
func (m *PMCManager) UpdateQueueMember(ctx context.Context, request *pbcenter.ManageQueueMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	queueID := types.MustParseUUID(request.QueueId)
	member := request.MemberList[0]
	roleID := apicommon.RoleIdMap[apicommon.QueueUser]
	if member.IsPrivilegedUser {
		roleID = apicommon.RoleIdMap[apicommon.QueuePrivilegedUser]
	}

	if err := m.pmcDBModel.UpdateMemberRole(apicommon.Queue, queueID, member.UserId, []int64{roleID}); err != nil {
		logger.Errorf("failed to update member role: %s", err)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorrpc.NewRPCError(codes.NoMemberFound,
				fmt.Sprintf("the user %d does not exist in the queue %v",
					member.UserId, queueID))
		}

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on update member role DB operations: %s", err))
	}

	return &pbcommon.SuccessResponse{}, nil
}

// UpdateQueue update a queue
func (m *PMCManager) UpdateQueue(
	ctx context.Context,
	request *pbcenter.UpdateQueueRequest,
) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Debugf("update queue %s", request.QueueId)

	if err := m.pmcDBModel.UpdateQueue(types.MustParseUUIDContainEmptyStr(request.QueueId),
		map[dbmodel.OrgUnitCommonColumn]interface{}{
			dbmodel.Description: request.Description,
		}); err != nil {
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on update queue %v DB operations: %s",
				request.QueueId, err))
	}

	return &pbcommon.SuccessResponse{}, nil
}
