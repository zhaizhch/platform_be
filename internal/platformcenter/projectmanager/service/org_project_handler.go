package service

import (
	"context"
	"errors"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorsrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

	"gorm.io/gorm"
)

// this file defines the organization and project related business logic of api-server side

// GetOrgUnitList - get organization list or project list
func (s *PlatformPMService) GetOrgUnitList(ctx context.Context, request *pb.GetOrgUnitListRequest) (reply *pb.OrgUnitInfoList, err error) {
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		//todo - do permission check

		queryParams := &api.OrganizationQuery{
			PageOrderQueryParam: api.GetPageOrderQuery(request.Page),
			CommonQueryParam:    api.GetCommonQueryParam(request),
		}

		returnErrOnNotExist := false
		if !queryParams.Id.IsEmpty() {
			//if user is querying a specific organization, return error if not exist
			returnErrOnNotExist = true
		}
		organizationInfoList, total, err := s.pmDBModel.GetOrganizationList(queryParams, returnErrOnNotExist)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errorsrpc.NewRPCError(codes.OrganizationNotExist,
					"No organization is found with the query condition")
			}
			return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed on DB operations, detail: %s", err.Error()))
		}

		//convert the organization list to reply list
		orgUnitInfoList := ConvertOrganizationInfoList(organizationInfoList)
		return &pb.OrgUnitInfoList{
			OrgUnitType: string(apicommon.Organization),
			OrgUnitList: orgUnitInfoList,
			Page: &common.PagingInfo{
				PageSize: int32(queryParams.PageSize),
				Page:     int32(queryParams.PageNo),
				Total:    int32(total),
			},
		}, nil

	} else {
		//todo - do permission check
		queryParams := &api.ProjectQuery{
			PageOrderQueryParam: api.GetPageOrderQuery(request.Page),
			CommonQueryParam:    api.GetCommonQueryParam(request),
			OrganizationId:      types.MustParseUUIDContainEmptyStr(request.ParentId),
		}

		returnErrOnNotExist := false
		if !queryParams.Id.IsEmpty() {
			//if user is querying a specific organization, return error if not exist
			returnErrOnNotExist = true
		}

		projectInfoList, total, err := s.pmDBModel.GetProjectList(queryParams, returnErrOnNotExist)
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
				PageSize: int32(queryParams.PageSize),
				Page:     int32(queryParams.PageNo),
				Total:    int32(total),
			},
		}, nil
	}
}

// GetMembers - get organization / project members info
func (s *PlatformPMService) GetMembers(ctx context.Context, request *pb.GetMembersRequest) (reply *pb.MemberList, err error) {
	return &pb.MemberList{}, nil
}
