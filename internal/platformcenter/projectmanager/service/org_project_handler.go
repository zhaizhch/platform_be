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
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbqmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"
)

// this file defines the organization and project related business logic of api-server side

// GetOrgUnitList - get organization list or project list
func (s *PlatformPMService) GetOrgUnitList(
	ctx context.Context,
	request *pb.GetOrgUnitListRequest,
) (reply *pb.OrgUnitInfoList, err error) {
	if request.OrgUnitType == api.OrgUnitTypeOrganizations {
		return s.getOrganizationList(ctx, request)
	}

	return s.getProjectList(ctx, request)
}

func (s *PlatformPMService) getOrganizationList(
	ctx context.Context,
	request *pb.GetOrgUnitListRequest,
) (reply *pb.OrgUnitInfoList, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()

	queryParams := &api.OrganizationQuery{
		Paging:           types.NewPagingFromRequest(request.Page),
		CommonQueryParam: api.GetCommonQueryParam(request),
	}

	// filter the IDs that current user has permission
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		orgUnitIDList, err := getOrgUnitListUserHasPermission(
			s.pmDBModel.GetDB(),
			logger,
			&orgUnitListPermCheckReq{
				userID: userID,
				orgUnit: &internalapi.OrgUnit{
					Type: apicommon.Organization,
					ID:   types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
				},
				permissionID:     apicommon.PermissionViewOrganizationMeta,
				inManagementMode: inManagementMode,
			},
		)
		if err != nil {
			return nil, err
		}
		queryParams.CommonQueryParam.IDs = orgUnitIDList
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

	// convert the organization list to reply list
	orgUnitInfoList := ConvertOrganizationInfoList(organizationInfoList)
	return &pb.OrgUnitInfoList{
		OrgUnitType: apicommon.Organization,
		OrgUnitList: orgUnitInfoList,
		Page: &common.PagingInfo{
			PageSize: queryParams.PageSize,
			Page:     queryParams.Page,
			Total:    total,
		},
	}, nil
}

func (s *PlatformPMService) getProjectList(
	ctx context.Context,
	request *pb.GetOrgUnitListRequest,
) (reply *pb.OrgUnitInfoList, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()

	queryParams := &api.ProjectQuery{
		Paging:           types.NewPagingFromRequest(request.Page),
		CommonQueryParam: api.GetCommonQueryParam(request),
		OrganizationID:   types.MustParseUUIDContainEmptyStr(request.ParentId),
	}

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		orgUnitIDList, err := getOrgUnitListUserHasPermission(
			s.pmDBModel.GetDB(),
			logger,
			&orgUnitListPermCheckReq{
				userID: userID,
				orgUnit: &internalapi.OrgUnit{
					Type: apicommon.Project,
					ID:   types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
				},
				permissionID:     apicommon.PermissionViewProjectMeta,
				inManagementMode: inManagementMode,
			},
		)
		if err != nil {
			return nil, err
		}
		queryParams.CommonQueryParam.IDs = orgUnitIDList
	}

	projectInfoList, total, err := s.pmDBModel.GetProjectList(queryParams)
	if err != nil {
		logger.Errorf("failed on query project DB operations: %s", err)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on DB operations, detail: %s", err))
	}
	if request.OrgUnitId != "" && total == 0 {
		return nil, errorsrpc.NewRPCError(codes.ProjectNotExist,
			"No project is found with the query condition")
	}

	// convert the project list to reply list
	orgUnitInfoList := ConvertProjectInfoList(projectInfoList)
	getAndFillProjectParentName(s.pmDBModel.GetDB(), orgUnitInfoList)
	return &pb.OrgUnitInfoList{
		OrgUnitType: apicommon.Project,
		OrgUnitList: orgUnitInfoList,
		Page: &common.PagingInfo{
			PageSize: queryParams.PageSize,
			Page:     queryParams.Page,
			Total:    total,
		},
	}, nil
}

// GetMembers - get organization / project members info
func (s *PlatformPMService) GetMembers(ctx context.Context, request *pb.GetMembersRequest) (*pb.MemberList, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()

	isProject := true
	orgUnitType := ""
	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	if request.OrgUnitType == api.OrgUnitTypeOrganizations {
		orgUnitType = apicommon.Organization
		isProject = false
	} else {
		orgUnitType = apicommon.Project
	}

	// do permission check
	onlyAllowCurrentUser, err := getMembersPermissionCheck(
		s.pmDBModel.GetDB(), logger, &memberPermCheckReq{
			userID: userID,
			orgUnit: &internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			inManagementMode: inManagementMode,
		})
	if err != nil {
		return nil, err
	}

	// get the orgUnit's basic info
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
	if onlyAllowCurrentUser {
		queryParams.UserID = userID
	}
	memberInfoList, total, err := s.pmDBModel.GetMemberList(orgUnitType, orgUnitID, queryParams)
	if err != nil {
		errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
		logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}
	memberRolesList := make([]*pb.MemberRoleItem, len(memberInfoList))
	userIDs := make([]int64, len(memberInfoList))
	// get the reply info with the members info and orgUnit info, including the owner and roles' details info
	for i, member := range memberInfoList {
		memberRolesList[i] = BuildMemberRoleItem(orgUnitInfo[0], member)
		userIDs[i] = member.ID
	}
	if isProject {
		err = s.getAndFillUsersQuota(ctx, request.Header, orgUnitID.String(), memberRolesList)
		if err != nil {
			errMsg := fmt.Sprintf("failed to query users' quota in project %v from quota manager: %s",
				orgUnitID, err)
			logger.Errorf(errMsg)
			return nil, errorsrpc.NewRPCError(codes.FailGetMembers, errMsg)
		}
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
// When checkAncestorOrgUnit = "true", need check the org-unit's ancestor org-units' status:
//
//	-- if check pass, returns the status of queried org-unit
//	-- if check didn't pass, returns the status of org-unit which didn't pass the check
func (s *PlatformPMService) GetAndCheckInStatus(
	orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
	expectStatus []string,
	checkAncestorOrgUnit bool,
) (string, error) {
	var queriedOrgUnitStatus string
	queryOrgUnitType := orgUnitType
	queryOrgUnitID := orgUnitID
	for index := 0; queryOrgUnitType != apicommon.Platform; index++ {
		orgUnit, err := s.GetOrgUnit(queryOrgUnitType, queryOrgUnitID)
		if err != nil {
			return "", err
		}

		if !slices.Contains(expectStatus, orgUnit.Status) {
			return orgUnit.Status, fmt.Errorf("the status %v is not in expected status %v",
				orgUnit.Status, expectStatus)
		}

		if index == 0 {
			// remember the queried org-unit's status and return it finally on success
			queriedOrgUnitStatus = orgUnit.Status
		}

		if !checkAncestorOrgUnit {
			return queriedOrgUnitStatus, nil
		}

		// set parent type and id then query parent in the next round

		queryOrgUnitType = internalapi.GetParentOrgUnitType(queryOrgUnitType)
		queryOrgUnitID = orgUnit.ParentID
	}

	return queriedOrgUnitStatus, nil
}

// GetOrgUnit query an organization / project /queue
func (s *PlatformPMService) GetOrgUnit(
	orgUnitType apicommon.EntityType,
	orgUnitID types.UUID,
) (
	orgUnit *api.SimplifiedOrgUnitInfo,
	err error,
) {
	var queryResult []*api.SimplifiedOrgUnitInfo
	switch orgUnitType {
	case apicommon.Organization:
		queryResult, err = s.pmDBModel.GetOrganizationsWithIDs([]types.UUID{orgUnitID})
	case apicommon.Project:
		queryResult, err = s.pmDBModel.GetProjectsWithIDs([]types.UUID{orgUnitID})
	case apicommon.Queue:
		queryResult, err = s.pmDBModel.GetQueuesWithIDs([]types.UUID{orgUnitID})
	default:
		return nil, errorsrpc.NewRPCError(codes.InvalidParams,
			fmt.Sprintf("invalid org-unit type %s", orgUnitType))
	}

	if err != nil {
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on query %s DB operations, detail: %s", orgUnitType, err))
	}
	if len(queryResult) == 0 {
		return nil, errorsrpc.NewRPCError(codes.InvalidParams,
			fmt.Sprintf("the %s %v does not exist", orgUnitType, orgUnitID))
	}
	return queryResult[0], nil
}

// GetUserProjectListGroupByOrganizations get current user's all projects grouped by organizations
func (s *PlatformPMService) GetUserProjectListGroupByOrganizations(
	ctx context.Context,
	request *pb.GetUserProjectListRequest,
) (reply *pb.UserProjectList, err error) {
	userID, organizationID, projectID, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// do not need permission check as this request will only return organizations&projects
	// that user locates. If a user locates in an organization / project, then he/she should
	// be able to list it.

	queryParam := &api.UserInOrgUnitQuery{
		Paging:    types.NewPagingFromRequest(request.Page),
		OrgUnitID: organizationID,
	}
	// query user located organizations, the requested paging works at organization level
	userOrganizations, totalOrgs, err := s.pmDBModel.GetUserLocatedOrganizations(
		userID, queryParam, request.ReturnUserRoles)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query user %d located organizations DB operations: %s", userID, err)
		logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}
	if totalOrgs == 0 {
		return &pb.UserProjectList{}, nil
	}

	// get returned organization ids and query user located projects from this scope
	orgIDs := make([]types.UUID, len(userOrganizations))
	for i, org := range userOrganizations {
		orgIDs[i] = org.ID
	}
	// no paging for projects query here
	queryParamProjs := &api.UserInOrgUnitQuery{
		Paging:    types.NewNoPaging(),
		Parents:   orgIDs,
		OrgUnitID: projectID,
	}
	userProjects, totalProjs, err := s.pmDBModel.GetUserLocatedProjects(
		userID, queryParamProjs, request.ReturnUserRoles)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query user %d located projects DB operations: %s", userID, err)
		logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}
	if totalProjs == 0 {
		return &pb.UserProjectList{}, nil
	}

	// build the reply based on organizations and projects data, and get the userIDs
	// of creator and owner, and need to get and return these users' info
	userOrgProjs, userIDs := buildUserOrgProjReply(userOrganizations, userProjects)
	if request.ReturnDetails {
		users, err := iamapi.GetUsersSimplifiedInfo(s.pmDBModel.GetDB(), userIDs, true)
		if err != nil {
			errMsg := fmt.Sprintf("failed on query organizations and projects' user info: %s", err)
			logger.Errorf(errMsg)
			return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
		}
		fillUserInfo(userOrgProjs, users)
	}
	return &pb.UserProjectList{
		Page: &common.PagingInfo{
			PageSize: queryParam.PageSize,
			Page:     queryParam.Page,
			Total:    totalOrgs,
		},
		OrganizationProjectList: userOrgProjs,
	}, nil
}

func (s *PlatformPMService) getAndFillUsersQuota(
	ctx context.Context,
	header *common.Header,
	projectID string,
	membersInfo []*pb.MemberRoleItem,
) error {
	userIDs := make([]int64, len(membersInfo))
	for index, memberInfo := range membersInfo {
		userIDs[index] = memberInfo.UserInfo.UserId
	}
	// build request and query users' quota
	userStorageInfoList := make([]*common.UserStorageInfo, len(userIDs))
	for i, userID := range userIDs {
		userStorageInfoList[i] = &common.UserStorageInfo{
			ProjectId: projectID,
			UserId:    userID,
		}
	}
	quotaMap, rpcErr := s.QMCClient.ListUserStorageQuota(ctx, &pbqmc.ListStorageQuotaRequest{
		Header:              header,
		UserStorageInfoList: userStorageInfoList,
	})
	if rpcErr != nil {
		return rpcErr
	}

	if quotaMap != nil && quotaMap.StorageQuotaMap != nil {
		// fill users' quota into reply
		for _, memberInfo := range membersInfo {
			userID := memberInfo.UserInfo.UserId
			userQuotaInfo := quotaMap.StorageQuotaMap[userID]
			if userQuotaInfo != nil {
				memberInfo.AssetQuota = userQuotaInfo.AssetStorageQuotaGib
				memberInfo.DevelopmentQuota = userQuotaInfo.DevelopmentStorageQuotaGib
			}
		}
	}

	return nil
}
