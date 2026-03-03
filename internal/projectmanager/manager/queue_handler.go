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
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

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
		ctxD.Logger.Errorf("failed to create queue %v: %s", queue, err)

		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, errorrpc.NewRPCError(codes.FailCreateQueue,
				i18n.T(ctxD.Lang, i18n.DuplicatedQueueName.ID))
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	_, rpcErr := m.qmcClient.CreateQuota(ctx, &pbqm.CreateQuotaRequest{
		Header: request.Header,
		EntityQuota: &pbqm.EntityQuota{
			EntityType: types.QueueLevel,
			EntityId:   queue.ID.String(),
			QuotaInfo: &pbcommon.QuotaInfo{
				ComputingQuotaItemList: request.ComputingQuota,
			},
			ProjectId: request.ProjectId,
		},
	})
	if rpcErr != nil {
		ctxD.Logger.Errorf("failed to create quota for newly created queue: %s", rpcErr)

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
			m.orgUnitsDelHandler.AddOrgUnitDelItem(types.QueueLevel, queue.ID, false)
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	queueID := types.MustParseUUID(request.QueueId)

	if err := m.pmcDBModel.UpdateQueueStatus(
		queueID,
		apicommon.FROZEN,
		[]string{apicommon.ACTIVE, apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ctxD.Logger.Errorf("the queue %v does not exist or is in status that cannot be deleted", queueID)
			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure,
				i18n.T(ctxD.Lang, i18n.QueueCannotBeDeleted.ID))
		}

		errMsg := fmt.Sprintf("failed on freeze queue %v DB operations: %s", queueID, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	// call JM to check if there is active jobs
	numActiveJob, err := m.GetActiveJobInOrgUnit(ctx, types.QueueLevel, queueID)
	if err != nil {
		errMsg := fmt.Sprintf("failed to query active jobs in queue %v: %s", queueID, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteQueue,
			i18n.T(ctxD.Lang, i18n.FailQueryJobsInQueue.ID))
	}
	if numActiveJob > 0 {
		errMsg := fmt.Sprintf("there are %d active jobs in queue %v", numActiveJob, queueID)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteQueueWithActiveJob,
			i18n.T(ctxD.Lang, i18n.QueueWithActiveJobsCannotBeDeleted.ID))
	}

	// update status to "deleting", then do async delete
	if err := m.pmcDBModel.UpdateQueueStatus(
		queueID,
		apicommon.DELETING,
		[]string{apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := "failed to update queue to 'deleting' status because the queue is not in frozen status"
			ctxD.Logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure,
				i18n.T(ctxD.Lang, i18n.QueueCannotBeDeleted.ID))
		}

		errMsg := fmt.Sprintf("failed on update queue status DB operations, detail: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	m.orgUnitsDelHandler.AddOrgUnitDelItem(types.QueueLevel, queueID, false)

	return &pbcommon.SuccessResponse{}, nil
}

// AddQueueMembers add multiple queue members as privileged or normal queue user
func (m *PMCManager) AddQueueMembers(ctx context.Context, request *pbcenter.ManageQueueMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	queueID := types.MustParseUUID(request.QueueId)
	ancestorOrgUnits, err := internalapi.GetAncestorOrgUnits(m.pmDBModel.GetDB(), &internalapi.OrgUnit{
		Type: types.QueueLevel,
		ID:   queueID,
	})
	if err != nil {
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	addMemberParam := &dbmodel.AddMemberParam{
		AncestorOrgUnits: ancestorOrgUnits,
		MemberStatus:     []string{apicommon.ACTIVE},
	}

	failedUserIDs := make([]int64, 0, len(request.MemberList))
	containUserErr := false
	orgUnit := &internalapi.OrgUnit{
		Type: types.QueueLevel,
		ID:   queueID,
	}
	for _, member := range request.MemberList {
		var hasUserErr bool
		hasUserErr, err = m.validateBeforeAddMember(orgUnit, addMemberParam.AncestorOrgUnits[0], member.UserId)
		if err != nil {
			ctxD.Logger.Errorf("failed to validate before add member: %v", err)
			failedUserIDs = append(failedUserIDs, member.UserId)
			if hasUserErr {
				containUserErr = true
			}
			continue
		}

		// convert to role name based on the user is privileged or not
		roleID := apicommon.RoleIDMap[apicommon.QueueUser]
		if member.IsPrivilegedUser {
			roleID = apicommon.RoleIDMap[apicommon.QueuePrivilegedUser]
		}

		memberRoleRequest := &pbcenter.MemberRoleRequest{
			UserId:     member.UserId,
			RoleIdList: []int64{roleID},
		}
		addMemberParam.UserID = member.UserId

		// add the member to DB and record the failed users' id
		if err := m.pmcDBModel.AddMember(types.QueueLevel, queueID, memberRoleRequest, addMemberParam); err != nil {
			ctxD.Logger.Errorf("failed to add user %d into queue %v: %s",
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
		return nil, generateErrorForBatchUserOperations(ctxD, len(request.MemberList), failedUserIDs, containUserErr,
			apicommon.AddMemberOperation)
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	queueID := types.MustParseUUID(request.QueueId)
	failedUserIDs := make([]int64, 0, len(request.MemberList))
	containUserErr := false
	// allow removing the member only when member's status is in active / frozen status
	updateMemberParam := &dbmodel.UpdMemberParam{
		OrgUnitType: types.QueueLevel,
		OrgUnitID:   queueID,
		Status:      []string{apicommon.ACTIVE, apicommon.FROZEN},
	}
	// for queue member update, only need update "status"
	updateColNames := []dbmodel.MemberColumn{dbmodel.Status}
	var updateColValues []interface{}
	updateColValues = append(updateColValues, apicommon.DELETING)
	for _, member := range request.MemberList {
		updateMemberParam.UserID = member.UserId
		if err := m.pmcDBModel.UpdateMember(updateMemberParam, updateColNames, updateColValues, false); err != nil {
			failedUserIDs = append(failedUserIDs, member.UserId)
			ctxD.Logger.Errorf("failed to remove user %d from queue %v: %s", member.UserId, queueID, err)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				containUserErr = true
			}
		} else {
			// put the member to list to do async deleting
			m.orgUnitsDelHandler.AddOrgMemberDelItem(types.QueueLevel, queueID, member.UserId, false)
		}
	}
	if len(failedUserIDs) > 0 {
		return nil, generateErrorForBatchUserOperations(ctxD, len(request.MemberList), failedUserIDs, containUserErr,
			apicommon.RemoveMemberOperation)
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	queueID := types.MustParseUUID(request.QueueId)
	member := request.MemberList[0]
	roleID := apicommon.RoleIDMap[apicommon.QueueUser]
	if member.IsPrivilegedUser {
		roleID = apicommon.RoleIDMap[apicommon.QueuePrivilegedUser]
	}

	if err := m.pmcDBModel.UpdateMemberRole(types.QueueLevel, queueID, member.UserId, []int64{roleID}); err != nil {
		ctxD.Logger.Errorf("failed to update member role: %s", err)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorrpc.NewRPCError(codes.NoMemberFound,
				i18n.TWithData(request.Header.AcceptLanguage,
					i18n.InvalidMemberID.ID,
					map[string]interface{}{
						"id": member.UserId,
					}))
		}

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	ctxD.Logger.Debugf("update queue %s", request.QueueId)

	if err := m.pmcDBModel.UpdateQueue(types.MustParseUUIDContainEmptyStr(request.QueueId),
		map[dbmodel.OrgUnitCommonColumn]interface{}{
			dbmodel.Description: request.Description,
		}); err != nil {
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	return &pbcommon.SuccessResponse{}, nil
}
