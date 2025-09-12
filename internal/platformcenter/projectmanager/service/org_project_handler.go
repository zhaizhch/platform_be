package service

import (
	"context"
	"fmt"
	"slices"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorsrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
)

// this file defines the organization and project related business logic of api-server side

// GetOrgUnitList - get organization list or project list
func (s *PlatformPMService) GetOrgUnitList(
	ctx context.Context,
	request *pb.GetOrgUnitListRequest,
) (reply *pb.OrgUnitInfoList, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		// todo - do permission check

		queryParams := &api.OrganizationQuery{
			Paging:           types.NewPagingFromRequest(request.Page),
			CommonQueryParam: api.GetCommonQueryParam(request),
		}

		organizationInfoList, total, err := s.pmDBModel.GetOrganizationList(queryParams)
		if err != nil {
			errMsg := fmt.Sprintf("failed on query organization DB operations: %s", err)
			logger.Errorf(errMsg)

			return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
		}
		if request.OrgUnitId != "" && total == 0 {
			logger.Infof("no organization is found with query %v", queryParams)

			return nil, errorsrpc.NewRPCError(codes.OrganizationNotExist,
				"No organization is found with the query condition")
		}

		//convert the organization list to reply list
		orgUnitInfoList := ConvertOrganizationInfoList(organizationInfoList)
		return &pb.OrgUnitInfoList{
			OrgUnitType: string(apicommon.Organization),
			OrgUnitList: orgUnitInfoList,
			Page: &common.PagingInfo{
				PageSize: queryParams.PageSize,
				Page:     queryParams.Page,
				Total:    total,
			},
		}, nil

	} else {
		// todo - do permission check
		queryParams := &api.ProjectQuery{
			Paging:           types.NewPagingFromRequest(request.Page),
			CommonQueryParam: api.GetCommonQueryParam(request),
			OrganizationId:   types.MustParseUUIDContainEmptyStr(request.ParentId),
		}

		projectInfoList, total, err := s.pmDBModel.GetProjectList(queryParams)
		if err != nil {
			return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed on DB operations, detail: %s", err))
		}
		if request.OrgUnitId != "" && total == 0 {
			return nil, errorsrpc.NewRPCError(codes.ProjectNotExist,
				"No project is found with the query condition")
		}

		//convert the project list to reply list
		orgUnitInfoList := ConvertProjectInfoList(projectInfoList)
		return &pb.OrgUnitInfoList{
			OrgUnitType: string(apicommon.Project),
			OrgUnitList: orgUnitInfoList,
			Page: &common.PagingInfo{
				PageSize: queryParams.PageSize,
				Page:     queryParams.Page,
				Total:    total,
			},
		}, nil
	}
}

// GetMembers - get organization / project members info
func (s *PlatformPMService) GetMembers(ctx context.Context, request *pb.GetMembersRequest) (*pb.MemberList, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	isProject := true
	orgUnitType := ""
	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		orgUnitType = string(apicommon.Organization)
		isProject = false
	} else {
		orgUnitType = string(apicommon.Project)
	}

	// todo - lxj add permission related check

	// get the orgUnit's basic info
	var err error
	var orgUnitInfo []*api.SimplifiedOrgUnitInfo
	if isProject {
		orgUnitInfo, err = s.pmDBModel.GetProjectsWithIDs([]types.UUID{orgUnitID})
	} else {
		orgUnitInfo, err = s.pmDBModel.GetOrganizationsWithIDs([]types.UUID{orgUnitID})
	}
	if err != nil {
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on %s query DB operations: %s", orgUnitType, err))
	}
	if len(orgUnitInfo) == 0 {
		if isProject {
			return nil, errorsrpc.NewRPCError(codes.ProjectNotExist,
				fmt.Sprintf("project with id %v is not found", orgUnitID))
		}
		return nil, errorsrpc.NewRPCError(codes.OrganizationNotExist,
			fmt.Sprintf("organization with id %v is not found", orgUnitID))
	}

	// get members with roles' id
	queryParams := &api.MemberQuery{
		Paging:   types.NewPagingFromRequest(request.Page),
		UserName: request.Name,
	}
	memberInfoList, total, err := s.pmDBModel.GetMemberList(orgUnitType, orgUnitID, queryParams)
	if err != nil {
		errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
		logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}

	memberRolesList := make([]*pb.MemberRoleItem, len(memberInfoList))
	// get the reply info with the members info and orgUnit info, including the owner and roles' details info
	for i, member := range memberInfoList {
		memberRolesList[i] = BuildMemberRoleItem(orgUnitInfo[0], member)
	}
	return &pb.MemberList{
		MemberRolesList: memberRolesList,
		Page: &common.PagingInfo{
			PageSize: queryParams.PageSize,
			Page:     queryParams.Page,
			Total:    total,
		},
	}, nil
}

// GetAndCheckInStatus query the organization / project /queue's current status and check if it is with expected status
func (s *PlatformPMService) GetAndCheckInStatus(
	orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
	expectStatus []string,
) (string, error) {
	var status string
	var err error

	var queryResult []*api.SimplifiedOrgUnitInfo

	switch orgUnitType {
	case apicommon.Organization:
		queryResult, err = s.pmDBModel.GetOrganizationsWithIDs([]types.UUID{orgUnitID})
	case apicommon.Project:
		queryResult, err = s.pmDBModel.GetProjectsWithIDs([]types.UUID{orgUnitID})
	case apicommon.Queue:
		queryResult, err = s.pmDBModel.GetQueuesWithIDs([]types.UUID{orgUnitID})
	}

	if err != nil {
		return "", errorsrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on query %s DB operations, detail: %s", orgUnitType, err))
	}

	if !slices.Contains(expectStatus, queryResult[0].Status) {
		return status, fmt.Errorf("the status %v is not in expected status [%v]", status, expectStatus)
	}
	return queryResult[0].Status, nil
}
