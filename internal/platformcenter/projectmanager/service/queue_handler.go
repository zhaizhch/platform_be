package service

import (
	"context"
	"errors"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorsrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	apiqm "gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbqmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"gorm.io/gorm"
)

// GetQueueList query queue list
func (s *PlatformPMService) GetQueueList(
	ctx context.Context,
	request *pb.GetQueueListRequest,
) (reply *pb.QueueInfoList, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorsrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID))
	}

	queryParams := &api.QueueQuery{
		Paging: types.NewPagingFromRequest(request.Page),
		CommonQueryParam: api.CommonQueryParam{
			Name:   request.Name,
			Status: request.Status,
		},
		ProjectID: types.MustParseUUIDContainEmptyStr(request.ProjectId),
	}
	if request.QueueId != "" {
		queryParams.CommonQueryParam.IDs = []types.UUID{types.MustParseUUID(request.QueueId)}
	}

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		// get queue list that user can manage
		orgUnitIDList, err := getOrgUnitListUserHasPermission(
			ctxD,
			&orgUnitListPermCheckReq{
				userID: userID,
				orgUnit: &internalapi.OrgUnit{
					Type: types.QueueLevel,
					ID:   types.MustParseUUIDContainEmptyStr(request.QueueId),
				},
				permissionID:     apicommon.PermissionModifyQueue,
				inManagementMode: true,
			},
		)
		if err != nil {
			return nil, err
		}
		if len(orgUnitIDList) == 0 {
			return &pb.QueueInfoList{
				Page: &common.PagingInfo{
					PageSize: queryParams.PageSize,
					Page:     queryParams.Page,
				},
			}, nil
		}
		queryParams.CommonQueryParam.IDs = orgUnitIDList
	}

	queueInfoList, total, err := s.pmDBModel.GetQueueList(queryParams)
	if err != nil {
		errMsg := fmt.Sprintf("failed on queue query DB operations, detail: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if request.QueueId != "" && total == 0 {
		ctxD.Logger.Infof("no queue is found with query %v", queryParams)

		return nil, errorsrpc.NewRPCError(codes.QueueNotExist,
			i18n.T(request.Header.AcceptLanguage, i18n.QueueNotFound.ID))
	}

	queueInfoListReply := ConvertQueueInfoList(queueInfoList)
	return &pb.QueueInfoList{
		QueueInfoList: queueInfoListReply,
		Page: &common.PagingInfo{
			PageSize: queryParams.PageSize,
			Page:     queryParams.Page,
			Total:    total,
		},
	}, nil
}

// GetQueueMembers get members of queue
func (s *PlatformPMService) GetQueueMembers(ctx context.Context, request *pb.GetQueueMembersRequest) (
	reply *pb.QueueMemberList,
	err error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())
	inManagementMode := request.Header.GetContext().GetInManagementMode()

	orgUnitID := types.MustParseUUID(request.QueueId)
	orgUnitType := types.QueueLevel

	// do permission check
	err = getMembersPermissionCheck(
		ctxD,
		&memberPermCheckReq{
			userID: userID,
			orgUnit: &internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			locatedOrgID:     types.MustParseUUIDContainEmptyStr(request.Header.GetContext().OrganizationId),
			locatedProjID:    types.MustParseUUIDContainEmptyStr(request.Header.GetContext().ProjectId),
			inManagementMode: inManagementMode,
		})
	if err != nil {
		return nil, err
	}

	queryParams := &api.MemberQuery{
		Paging:   types.NewPagingFromRequest(request.Page),
		UserName: request.Name,
	}

	memberInfoList, total, err := s.pmDBModel.GetMemberList(orgUnitType, orgUnitID, queryParams)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("no member is found with query %v in %s %v",
				queryParams, orgUnitType, request.QueueId)
			ctxD.Logger.Errorf(errMsg)

			return nil, errorsrpc.NewRPCError(codes.NoMemberFound,
				i18n.TWithData(request.Header.AcceptLanguage, i18n.NoMemberInQueue.ID,
					map[string]interface{}{
						"id": orgUnitID,
					}),
			)
		}

		errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}

	memberList := make([]*pb.QueueMemberItem, len(memberInfoList))
	// convert the member list to the reply list
	for i, member := range memberInfoList {
		memberList[i] = BuildQueueMemberItem(member)
	}
	return &pb.QueueMemberList{
		MemberList: memberList,
		Page: &common.PagingInfo{
			PageSize: queryParams.PageSize,
			Page:     queryParams.Page,
			Total:    total,
		},
	}, nil
}

// GetUserQueueList get queues which the current user belongs to
func (s *PlatformPMService) GetUserQueueList(
	ctx context.Context,
	request *pb.GetUserQueueListRequest,
) (*pb.UserQueueList, error) {
	userID, _, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	queryParam := &api.UserInOrgUnitQuery{
		Paging: types.NewPagingFromRequest(request.Page),
	}
	if !projectID.IsEmpty() {
		// only query queues in the specified project
		ctxD.Logger.Debugf("project_id is not specified, will query all queues of user %d", userID)
		queryParam.Parents = append(queryParam.Parents, projectID)
	}

	// do not need permission check as this request will only return queues
	// that the user locates. If a user locates in a queue, then he/she should
	// be able to list it.

	userQueues, total, err := s.pmDBModel.GetUserLocatedQueues(userID, queryParam, request.ReturnUserRoles)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query user located queues DB operations: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if total == 0 {
		return &pb.UserQueueList{}, nil
	}

	resultQueueInfo := BuildUserQueueInfo(userQueues)
	err = s.getAndFillQueuesQuota(ctx, request.Header, resultQueueInfo)
	if err != nil {
		ctxD.Logger.Errorf("failed on get and fill queues quota: %s", err)
		return nil, err
	}

	return &pb.UserQueueList{
		UserId: userID,
		Page: &common.PagingInfo{
			PageSize: queryParam.PageSize,
			Page:     queryParam.Page,
			Total:    total,
		},
		QueueInfoList: resultQueueInfo,
	}, nil
}

func (s *PlatformPMService) getAndFillQueuesQuota(
	ctx context.Context,
	header *common.Header,
	queuesInfo []*pb.UserQueueInfo,
) error {
	queuesIDs := make([]string, len(queuesInfo))
	for index, queue := range queuesInfo {
		queuesIDs[index] = queue.QueueInfo.Id
	}

	quotaMap, rpcErr := s.QMCClient.ListComputingQuota(ctx, &pbqmc.ListComputingQuotaRequest{
		Header:    header,
		EntityIds: queuesIDs,
	})
	if rpcErr != nil {
		return rpcErr
	}

	for index, queueID := range queuesIDs {
		queueQuota := quotaMap.EntityQuotaMap[queueID]
		queueInfo := queuesInfo[index]
		fillQueueQuota(queueInfo, queueQuota)
	}

	return nil
}

func fillQueueQuota(
	queueInfo *pb.UserQueueInfo,
	quotaDetail *pbqm.QuotaDetail,
) {
	quotaTotal := quotaDetail.Quota
	quotaAvailable := quotaDetail.Available

	queueInfo.AvailableComputingQuota = make([]*common.ComputingResourceSpec, 3)
	queueInfo.TotalComputingQuota = make([]*common.ComputingResourceSpec, 3)

	for _, queueQuota := range quotaTotal.ComputingQuotaMap {
		// for queue, there will be at most one item in quotaTotal.ComputingQuotaMap.
		// so fill with the first one if it exists. Same for following quotaAvailable.
		queueInfo.TotalComputingQuota[0] = queueQuota.PriorityQuotaMap[apiqm.High]
		queueInfo.TotalComputingQuota[1] = queueQuota.PriorityQuotaMap[apiqm.Guaranteed]
		queueInfo.TotalComputingQuota[2] = queueQuota.PriorityQuotaMap[apiqm.NonGuaranteed]
	}

	for _, queueQuota := range quotaAvailable.ComputingQuotaMap {
		queueInfo.AvailableComputingQuota[0] = queueQuota.PriorityQuotaMap[apiqm.High]
		queueInfo.AvailableComputingQuota[1] = queueQuota.PriorityQuotaMap[apiqm.Guaranteed]
		queueInfo.AvailableComputingQuota[2] = queueQuota.PriorityQuotaMap[apiqm.NonGuaranteed]
	}
	return
}
