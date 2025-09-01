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

	"go.uber.org/zap"
	"gorm.io/gorm"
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
			PageOrderQueryParam: api.GetPageOrderQuery(request.Page),
			CommonQueryParam:    api.GetCommonQueryParam(request),
		}

		organizationInfoList, total, err := s.pmDBModel.GetOrganizationList(queryParams)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logger.Infof("no organization is found with query %v", queryParams)

				return nil, errorsrpc.NewRPCError(codes.OrganizationNotExist,
					"No organization is found with the query condition")
			}
			errMsg := fmt.Sprintf("failed on query organization DB operations: %s", err.Error())
			logger.Errorf(errMsg)

			return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
		}

		//convert the organization list to reply list
		orgUnitInfoList := ConvertOrganizationInfoList(organizationInfoList)
		return &pb.OrgUnitInfoList{
			OrgUnitType: string(apicommon.Organization),
			OrgUnitList: orgUnitInfoList,
			Page: &common.PagingInfo{
				PageSize: queryParams.PageSize,
				Page:     queryParams.PageNo,
				Total:    total,
			},
		}, nil

	} else {
		// todo - do permission check
		queryParams := &api.ProjectQuery{
			PageOrderQueryParam: api.GetPageOrderQuery(request.Page),
			CommonQueryParam:    api.GetCommonQueryParam(request),
			OrganizationId:      types.MustParseUUIDContainEmptyStr(request.ParentId),
		}

		projectInfoList, total, err := s.pmDBModel.GetProjectList(queryParams)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errorsrpc.NewRPCError(codes.ProjectNotExist,
					"No project is found with the query condition")
			}
			return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed on DB operations, detail: %s", err.Error()))
		}

		//convert the project list to reply list
		orgUnitInfoList := ConvertProjectInfoList(projectInfoList)
		return &pb.OrgUnitInfoList{
			OrgUnitType: string(apicommon.Project),
			OrgUnitList: orgUnitInfoList,
			Page: &common.PagingInfo{
				PageSize: queryParams.PageSize,
				Page:     queryParams.PageNo,
				Total:    total,
			},
		}, nil
	}
}

// GetMembers - get organization / project members info
func (s *PlatformPMService) GetMembers(ctx context.Context, request *pb.GetMembersRequest) (reply *pb.MemberList, err error) {
	return &pb.MemberList{}, nil
}

// GetAndCheckInStatus query the organization / project /queue's current status and check if it is with expected status
func (s *PlatformPMService) GetAndCheckInStatus(
	logger *zap.SugaredLogger,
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
		if logger != nil {
			logger.Errorf("failed to query %s with id %v: %s", orgUnitType, orgUnitID, err.Error())
		}

		return "", errorsrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on query %s DB operations, detail: %s", orgUnitType, err.Error()))
	}

	if !contains(expectStatus, queryResult[0].Status) {
		if logger != nil {
			logger.Errorf(" the queried %s with id %v is in %s status", orgUnitType, orgUnitID, status)
		}
		return status, fmt.Errorf("the status %v is not in expected status [%v]", status, expectStatus)

	}
	return queryResult[0].Status, nil
}
