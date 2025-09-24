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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"gorm.io/gorm"
)

// GetQueueList query queue list
func (s *PlatformPMService) GetQueueList(
	ctx context.Context,
	request *pb.GetQueueListRequest,
) (reply *pb.QueueInfoList, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// todo - do permission check

	queryParams := &api.QueueQuery{
		Paging: types.NewPagingFromRequest(request.Page),
		CommonQueryParam: api.CommonQueryParam{
			Id:     types.MustParseUUIDContainEmptyStr(request.QueueId),
			Name:   request.Name,
			Status: request.Status,
		},
		ProjectId: types.MustParseUUIDContainEmptyStr(request.ProjectId),
	}

	queueInfoList, total, err := s.pmDBModel.GetQueueList(queryParams)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Infof("no queue is found with query %v", queryParams)
			return nil, errorsrpc.NewRPCError(codes.ProjectNotExist,
				"No queue is found with the query condition")
		}

		errMsg := fmt.Sprintf("failed on queue query DB operations, detail: %s", err)
		logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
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
	logger := trace.GetLogger(ctx)

	orgUnitID := types.MustParseUUID(request.QueueId)
	orgUnitType := string(apicommon.Queue)

	queryParams := &api.MemberQuery{
		Paging:   types.NewPagingFromRequest(request.Page),
		UserName: request.Name,
	}
	memberInfoList, total, err := s.pmDBModel.GetMemberList(orgUnitType, orgUnitID, queryParams)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("no member is found with query %v in %s %v",
				queryParams, orgUnitType, request.QueueId)
			logger.Errorf(errMsg)

			return nil, errorsrpc.NewRPCError(codes.NoMemberFound,
				"No member is found with the query condition")
		}

		errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
		logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}

	memberList := make([]*pb.QueueMemberItem, len(memberInfoList))
	// convert the member list to reply list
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
