package service

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorsrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbqmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
)

// this file defines the organization and project related business logic of api-server side

// GetOrgUnitList - get organization list or project list that user can manage
func (s *PlatformPMService) GetOrgUnitList(
	ctx context.Context,
	request *pb.GetOrgUnitListRequest,
) (reply *pb.OrgUnitInfoList, err error) {
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorsrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(request.Header.AcceptLanguage,
				i18n.NonManagementModeDenied.ID),
		)
	}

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
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	queryParams := &api.OrganizationQuery{
		Paging:           types.NewPagingFromRequest(request.Page),
		CommonQueryParam: api.GetCommonQueryParam(request),
	}

	// filter the IDs that current user has management permission
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		orgUnitIDList, err := getOrgUnitListUserHasPermission(
			ctxD,
			&orgUnitListPermCheckReq{
				userID: userID,
				orgUnit: &internalapi.OrgUnit{
					Type: types.OrganizationLevel,
					ID:   types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
				},
				permissionID:     apicommon.PermissionModifyOrganizationMeta,
				inManagementMode: true,
			},
		)
		if err != nil {
			return nil, err
		}
		if len(orgUnitIDList) == 0 {
			return &pb.OrgUnitInfoList{
				OrgUnitType: types.OrganizationLevel,
				Page: &common.PagingInfo{
					PageSize: queryParams.PageSize,
					Page:     queryParams.Page,
				},
			}, nil
		}
		queryParams.CommonQueryParam.IDs = orgUnitIDList
	}

	organizationInfoList, total, err := s.pmDBModel.GetOrganizationList(queryParams)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query organization DB operations: %s", err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if request.OrgUnitId != "" && total == 0 {
		ctxD.Logger.Infof("no organization is found with query %v", queryParams)

		return nil, errorsrpc.NewRPCError(codes.OrganizationNotExist,
			i18n.T(ctxD.Lang, i18n.OrganizationNotFound.ID))
	}

	// convert the organization list to reply list
	orgUnitInfoList := ConvertOrganizationInfoList(organizationInfoList)
	return &pb.OrgUnitInfoList{
		OrgUnitType: types.OrganizationLevel,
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	queryParams := &api.ProjectQuery{
		Paging:           types.NewPagingFromRequest(request.Page),
		CommonQueryParam: api.GetCommonQueryParam(request),
		OrganizationID:   types.MustParseUUIDContainEmptyStr(request.ParentId),
	}

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		// get project list that user can manage
		orgUnitIDList, err := getOrgUnitListUserHasPermission(
			ctxD,
			&orgUnitListPermCheckReq{
				userID: userID,
				orgUnit: &internalapi.OrgUnit{
					Type: types.ProjectLevel,
					ID:   types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
				},
				permissionID:     apicommon.PermissionModifyProjectMeta,
				inManagementMode: true,
			},
		)
		if err != nil {
			return nil, err
		}
		if len(orgUnitIDList) == 0 {
			return &pb.OrgUnitInfoList{
				OrgUnitType: types.ProjectLevel,
				Page: &common.PagingInfo{
					PageSize: queryParams.PageSize,
					Page:     queryParams.Page,
				},
			}, nil
		}
		queryParams.CommonQueryParam.IDs = orgUnitIDList
	}

	projectInfoList, total, err := s.pmDBModel.GetProjectList(queryParams)
	if err != nil {
		ctxD.Logger.Errorf("failed on query project DB operations: %s", err)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if request.OrgUnitId != "" && total == 0 {
		return nil, errorsrpc.NewRPCError(codes.ProjectNotExist,
			i18n.T(ctxD.Lang, i18n.ProjectNotFound.ID),
		)
	}

	// convert the project list to reply list
	orgUnitInfoList := ConvertProjectInfoList(projectInfoList)
	getAndFillProjectParentName(s.pmDBModel.GetDB(), orgUnitInfoList)
	return &pb.OrgUnitInfoList{
		OrgUnitType: types.ProjectLevel,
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()

	isProject := true
	orgUnitType := ""
	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	if request.OrgUnitType == api.OrgUnitTypeOrganizations {
		orgUnitType = types.OrganizationLevel
		isProject = false
	} else {
		orgUnitType = types.ProjectLevel
	}

	// do permission check
	err := getMembersPermissionCheck(
		ctxD,
		&memberPermCheckReq{
			userID: userID,
			orgUnit: &internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			locatedOrgID:     types.MustParseUUIDContainEmptyStr(request.Header.GetContext().GetOrganizationId()),
			locatedProjID:    types.MustParseUUIDContainEmptyStr(request.Header.GetContext().GetProjectId()),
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
		ctxD.Logger.Errorf("failed on %s query DB operations: %s", orgUnitType, err)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if len(orgUnitInfo) == 0 {
		if isProject {
			return nil, errorsrpc.NewRPCError(codes.ProjectNotExist,
				i18n.T(ctxD.Lang, i18n.ProjectNotFound.ID))
		}
		return nil, errorsrpc.NewRPCError(codes.OrganizationNotExist,
			i18n.T(ctxD.Lang, i18n.OrganizationNotFound.ID))
	}

	// get members with roles' id
	queryParams := &api.MemberQuery{
		Paging:   types.NewPagingFromRequest(request.Page),
		UserName: request.Name,
	}
	memberInfoList, total, err := s.pmDBModel.GetMemberList(orgUnitType, orgUnitID, queryParams)
	if err != nil {
		errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	memberRolesList := make([]*pb.MemberRoleItem, len(memberInfoList))
	// get the reply info with the members info and orgUnit info, including the owner and roles' details info
	for i, member := range memberInfoList {
		memberRolesList[i] = BuildMemberRoleItem(orgUnitInfo[0], member)
	}
	if isProject && len(memberRolesList) > 0 {
		err = s.getAndFillUsersQuota(ctxD, request.Header, orgUnitID.String(), memberRolesList)
		if err != nil {
			errMsg := fmt.Sprintf("failed to query users' quota in project %v from quota manager: %s",
				orgUnitID, err)
			ctxD.Logger.Errorf(errMsg)
			return nil, errorsrpc.NewRPCError(codes.FailGetMembers,
				i18n.TWithData(ctxD.Lang, i18n.QueryProjectMemberQuotaFail.ID,
					map[string]interface{}{
						"id": orgUnitID,
					}),
			)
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
	ctxD *internalapi.CtxData,
	orgUnitType string,
	orgUnitID types.UUID,
	expectStatus []string,
	checkAncestorOrgUnit bool,
) (string, error) {
	var queriedOrgUnitStatus string
	queryOrgUnitType := orgUnitType
	queryOrgUnitID := orgUnitID
	for index := 0; queryOrgUnitType != types.PlatformLevel; index++ {
		orgUnit, err := s.GetOrgUnit(ctxD, queryOrgUnitType, queryOrgUnitID)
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
	ctxD *internalapi.CtxData,
	orgUnitType string,
	orgUnitID types.UUID,
) (
	orgUnit *api.SimplifiedOrgUnitInfo,
	err error,
) {
	var queryResult []*api.SimplifiedOrgUnitInfo
	switch orgUnitType {
	case types.OrganizationLevel:
		queryResult, err = s.pmDBModel.GetOrganizationsWithIDs([]types.UUID{orgUnitID})
	case types.ProjectLevel:
		queryResult, err = s.pmDBModel.GetProjectsWithIDs([]types.UUID{orgUnitID})
	case types.QueueLevel:
		queryResult, err = s.pmDBModel.GetQueuesWithIDs([]types.UUID{orgUnitID})
	default:
		return nil, errorsrpc.NewRPCError(codes.InvalidParams,
			i18n.TWithData(ctxD.Lang, i18n.InvalidOrgUnitType.ID,
				map[string]interface{}{
					"type": orgUnitType,
				}),
		)
	}

	if err != nil {
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if len(queryResult) == 0 {
		i18nMsgID := i18n.OrganizationNotFound.ID
		switch orgUnitType {
		case types.ProjectLevel:

			i18nMsgID = i18n.ProjectNotFound.ID
		case types.QueueLevel:
			i18nMsgID = i18n.QueueNotFound.ID
		}
		return nil, errorsrpc.NewRPCError(codes.InvalidParams,
			i18n.T(ctxD.Lang, i18nMsgID))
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
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	// do not need permission check as this request will only return organizations&projects
	// that user locates. If a user locates in an organization / project, then he/she should
	// be able to list it.

	queryParam := &api.UserInOrgUnitQuery{
		Paging:    types.NewPagingFromRequest(request.Page),
		OrgUnitID: organizationID,
		UserAsRoles: []int64{
			// do not return the organization when the user is only an analyst
			apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin],
			apicommon.RoleIDMap[apicommon.OrganizationRoleUser],
		},
	}
	// query user located organizations, the requested paging works at organization level
	userOrganizations, totalOrgs, err := s.pmDBModel.GetUserLocatedOrganizations(
		userID, queryParam, request.ReturnUserRoles)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query user %d located organizations DB operations: %s", userID, err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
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
		UserAsRoles: []int64{
			// do not return the project when the user is only an analyst
			apicommon.RoleIDMap[apicommon.ProjectRoleAdmin],
			apicommon.RoleIDMap[apicommon.ProjectRoleUser],
		},
	}
	userProjects, err := s.pmDBModel.GetUserLocatedProjects(
		userID, queryParamProjs, request.ReturnUserRoles)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query user %d located projects DB operations: %s", userID, err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}

	// build the reply based on organizations and projects data, and get the userIDs
	// of creator and owner, and need to get and return these users' info
	userOrgProjs, userIDs := buildUserOrgProjReply(userOrganizations, userProjects)
	if request.ReturnDetails {
		users, err := iamapi.GetUsersSimplifiedInfo(s.pmDBModel.GetDB(), userIDs, true)
		if err != nil {
			errMsg := fmt.Sprintf("failed on query organizations and projects' user info: %s", err)
			ctxD.Logger.Errorf(errMsg)
			return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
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

// GetUserRecentJoinedProjects returns the current user's projects ordered by time they joined the project
// (user_peer_relations.created_at), most recent first.
func (s *PlatformPMService) GetUserRecentJoinedProjects(
	ctx context.Context,
	request *pb.GetUserRecentJoinedProjectsRequest,
) (reply *pb.UserRecentJoinedProjectList, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	queryParam := &api.UserRecentJoinedProjectsQuery{
		Paging: types.NewPagingFromRequest(request.Page),
	}

	rows, total, err := s.pmDBModel.GetUserRecentJoinedProjects(userID, queryParam)
	if err != nil {
		ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())
		ctxD.Logger.Errorf("failed on query user %d recent joined projects: %v", userID, err)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	return &pb.UserRecentJoinedProjectList{
		Page: &common.PagingInfo{
			PageSize: queryParam.PageSize,
			Page:     queryParam.Page,
			Total:    total,
		},
		RecentProjectList: buildUserRecentJoinedProjectList(rows),
	}, nil
}

func (s *PlatformPMService) getAndFillUsersQuota(
	ctxD *internalapi.CtxData,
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
	quotaMap, rpcErr := s.QMCClient.ListUserStorageQuota(ctxD.Ctx, &pbqmc.ListStorageQuotaRequest{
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
			memberInfo.AssetQuota, memberInfo.DevelopmentQuota = getUserQuotaInProjects(
				quotaMap.StorageQuotaMap,
				userID,
				[]types.UUID{types.MustParseUUID(projectID)},
			)
		}
	}

	return nil
}

// GetStorageKeptItemList get the deleted but storage-kept items, including members / projects / organizations
func (s *PlatformPMService) GetStorageKeptItemList(
	ctx context.Context,
	request *pb.GetStorageKeptRequest,
) (*pb.StorageKeptItemList, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())
	inManagementMode := request.Header.GetContext().GetInManagementMode()

	if !inManagementMode {
		return nil, errorsrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}
	pagingParams := types.NewPagingFromRequest(request.Page)
	var orgUnitIDsAllowed []types.UUID
	var err error
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		orgUnitIDsAllowed, err = getStorageKeptPermissionCheck(ctxD, userID, request.Type)
		if err != nil {
			return nil, err
		}
		if len(orgUnitIDsAllowed) == 0 {
			return &pb.StorageKeptItemList{
				Page: &common.PagingInfo{
					PageSize: pagingParams.PageSize,
					Page:     pagingParams.Page,
					Total:    0,
				},
			}, nil
		}
	}

	var storageItems []*pb.StorageKeptItem
	var total int64
	switch request.Type {
	case types.MemberStr:
		storageItems, total, err = s.queryMemberStorageKept(
			ctxD, request.Header, pagingParams, orgUnitIDsAllowed, request.Name)
	case types.ProjectLevel, types.OrganizationLevel:
		storageItems, total, err = s.queryOrgUnitStorageKept(
			ctxD, request.Header, pagingParams, orgUnitIDsAllowed, request.Type, request.Name)
	}
	if err != nil {
		return nil, err
	}

	return &pb.StorageKeptItemList{
		Page: &common.PagingInfo{
			PageSize: pagingParams.PageSize,
			Page:     pagingParams.Page,
			Total:    total,
		},
		StorageKeptItemList: storageItems,
	}, nil
}

// queryMemberStorageKept query the deleted but storage-kept members items
// input params:
// - orgUnitIDsAllowed: the organization / project ids scope that the member is removed from
// - nameFilter: the member's username/display_name to do fuzzy search
func (s *PlatformPMService) queryMemberStorageKept(
	ctxD *internalapi.CtxData,
	header *common.Header,
	paging types.Paging,
	orgUnitIDsAllowed []types.UUID,
	nameFilter string,
) ([]*pb.StorageKeptItem, int64, error) {
	var storageItems []*pb.StorageKeptItem
	var userIDsFiltered []int64
	var usersFiltered map[int64]*apicommon.SimplifiedUserInfo
	var err error

	if nameFilter != "" {
		// get the IDs if name filter is specified
		usersFiltered, err = iamapi.GetUsersSimplifiedInfoWithFuzzyName(s.pmDBModel.GetDB(), nameFilter)
		if err != nil {
			errMsg := fmt.Sprintf("failed on query users DB operations: %s", err)
			ctxD.Logger.Errorf(errMsg)

			return nil, 0, errorsrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
		if len(usersFiltered) == 0 {
			return nil, 0, nil
		}

		userIDsFiltered = make([]int64, 0, len(usersFiltered))
		for userID := range usersFiltered {
			userIDsFiltered = append(userIDsFiltered, userID)
		}
	}
	relations, total, err := s.pmDBModel.GetMemberRelations(&api.QueryMemberRelationParam{
		Paging:              paging,
		KeepStorageOnDelete: true,
		MemberDeleted:       true,
		PeerIDs:             orgUnitIDsAllowed,
		UserIDs:             userIDsFiltered,
	})
	if err != nil {
		errMsg := fmt.Sprintf("failed on query member relations DB operations: %s", err)
		ctxD.Logger.Errorf(errMsg)

		return nil, 0, errorsrpc.NewRPCError(codes.FailOnDBOperations, internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	if len(relations) == 0 {
		return nil, 0, nil
	}

	storageItems = make([]*pb.StorageKeptItem, len(relations))
	orgUnits := make([]*internalapi.OrgUnit, len(relations))
	userIDs := make([]int64, 0, len(relations))
	userOrgUnits := make([]*userOrgUnitPair, len(relations))

	for index, relation := range relations {
		storageItem := &pb.StorageKeptItem{
			Id: strconv.FormatInt(relation.UserID, 10),
			MemberInfo: &authmanager.UserSimplifiedInfo{
				UserId: relation.UserID,
			},
		}
		if relation.PeerType == types.ProjectLevel {
			storageItem.ProjectId = relation.PeerID.String()
		} else {
			storageItem.OrganizationId = relation.PeerID.String()
		}

		// the org-units to be queried details
		orgUnits[index] = &internalapi.OrgUnit{
			Type: relation.PeerType,
			ID:   relation.PeerID,
		}
		// the user,org-unit pairs to be queried quota
		userOrgUnits[index] = &userOrgUnitPair{
			userID:  relation.UserID,
			orgUnit: *orgUnits[index],
		}

		if userInfo, exist := usersFiltered[relation.UserID]; exist {
			storageItem.MemberInfo = &authmanager.UserSimplifiedInfo{
				UserId:      userInfo.ID,
				UserName:    userInfo.Username,
				DisplayName: userInfo.DisplayName,
				Email:       userInfo.Email,
			}
		} else {
			userIDs = append(userIDs, relation.UserID)
		}
		storageItems[index] = storageItem
	}

	var userQuotaMap map[string][2]int64
	userQuotaMap, err = getUserQuotaInOrgUnits(ctxD, header, s.QMCClient, s.pmDBModel.GetDB(), userOrgUnits)
	if err != nil {
		return nil, 0, err
	}
	fillQuota(storageItems, userQuotaMap, true)

	err = queryAndFillStorageDetail(ctxD, storageItems, userIDs, orgUnits)
	if err != nil {
		return nil, 0, err
	}

	return storageItems, total, nil
}

// queryOrgUnitStorageKept query the deleted but storage-kept org-unit items
// input params:
// - orgUnitIDsAllowed: the organization / project ids scope
// - orgUnitType: the org-unit's type, can be organization / project
// - nameFilter: the org-unit's name to do fuzzy search
func (s *PlatformPMService) queryOrgUnitStorageKept(
	ctxD *internalapi.CtxData,
	header *common.Header,
	paging types.Paging,
	orgUnitIDsAllowed []types.UUID,
	orgUnitType string,
	nameFilter string,
) ([]*pb.StorageKeptItem, int64, error) {
	queryParam := &api.QueryOrgUnitsParam{
		Paging:              paging,
		Name:                nameFilter,
		KeepStorageOnDelete: true,
		Deleted:             true,
		IDs:                 orgUnitIDsAllowed,
	}
	var err error
	var orgUnits []*internalapi.OrgUnit
	var total int64
	var storageItems []*pb.StorageKeptItem

	if orgUnitType == types.OrganizationLevel {
		var organizations []*api.Organization
		organizations, total, err = s.pmDBModel.GetOrganizations(queryParam)
		if total > 0 {
			storageItems = make([]*pb.StorageKeptItem, total)
			orgUnits = make([]*internalapi.OrgUnit, len(organizations))
			for index, organization := range organizations {
				storageItems[index] = &pb.StorageKeptItem{
					Id:             organization.ID.String(),
					OrganizationId: organization.ID.String(),
				}
				orgUnits[index] = &internalapi.OrgUnit{
					Type: types.OrganizationLevel,
					ID:   organization.ID,
				}
			}
		}
	} else {
		var projects []*api.Project
		projects, total, err = s.pmDBModel.GetProjects(queryParam)
		if total > 0 {
			storageItems = make([]*pb.StorageKeptItem, total)
			orgUnits = make([]*internalapi.OrgUnit, 0, 2*len(projects))
			for index, project := range projects {
				storageItems[index] = &pb.StorageKeptItem{
					Id:             project.ID.String(),
					OrganizationId: project.OrganizationID.String(),
					ProjectId:      project.ID.String(),
				}
				orgUnits = append(orgUnits, &internalapi.OrgUnit{
					Type: types.ProjectLevel,
					ID:   project.ID,
				}, &internalapi.OrgUnit{
					Type: types.OrganizationLevel,
					ID:   project.OrganizationID,
				})
			}
		}
	}

	if err != nil {
		errMsg := fmt.Sprintf("failed on query %s DB operations: %s", orgUnitType, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, 0, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if total == 0 {
		return nil, 0, nil
	}

	var orgQuotaMap map[string][2]int64
	orgQuotaMap, err = getOrgUnitsQuota(ctxD, header, s.QMCClient, orgUnits)
	if err != nil {
		return nil, 0, err
	}
	fillQuota(storageItems, orgQuotaMap, false)

	err = queryAndFillStorageDetail(ctxD, storageItems, nil, orgUnits)
	if err != nil {
		return nil, 0, err
	}

	return storageItems, total, nil
}

// GetManageableTree get the manageable tree in management mode.
// The API should return the organization level when the user can manage the organization OR when the user can
// manage at least one project under an organization.
// It returns the complete manageable tree without paging support.
func (s *PlatformPMService) GetManageableTree(
	ctx context.Context,
	request *pb.GetManageableTreeRequest,
) (*pb.ManageableTree, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())
	inManagementMode := request.Header.GetContext().GetInManagementMode()

	if !inManagementMode {
		return nil, errorsrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(request.Header.AcceptLanguage,
				i18n.NonManagementModeDenied.ID),
		)
	}

	var orgUnitsManageable []*internalapi.OrgUnitInTree
	var err error
	if request.IsOrgunitManageableTree {
		// get the user org-unit manageable trees (from top to down,
		// which can include some standalone project subtrees without organization)
		orgUnitsManageable, err = s.GetUserManageableOrgUnitTree(userID, ctxD.Logger)
	} else {
		// get the user assets manageable trees (from top to down,
		// which can include some standalone project subtrees without organization)
		orgUnitsManageable, err = internalapi.GetUserLocatedOrgUnitTree(s.pmDBModel.GetDB(), userID, true, false, internalapi.OrgUnitTreeRoleModeManagement)
	}
	if err != nil {
		ctxD.Logger.Errorf("failed to get user manageable trees, err: %v", err)
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}

	if len(orgUnitsManageable) == 0 {
		return nil, nil
	}

	// build the final manageable tree which should return organization level when any under project is manageable
	resultList, err := buildManageableTreeWithOrgs(ctxD, orgUnitsManageable)
	if err != nil {
		return nil, err
	}

	return &pb.ManageableTree{
		OrganizationProjectList: resultList,
	}, nil
}

// GetOrgUnitStatusStatistics get platform's organizations or an organization's projects numbers by status
func (s *PlatformPMService) GetOrgUnitStatusStatistics(
	ctx context.Context,
	request *pb.GetOrgUnitStatisticReq,
) (*pb.OrgUnitStatistic, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()

	var orgUnitID types.UUID
	if request.OrgUnitType == types.OrganizationLevel {
		orgUnitID = types.MustParseUUIDContainEmptyStr(request.OrgUnitId)
		if orgUnitID.IsEmpty() {
			return nil, errorsrpc.NewRPCError(codes.InvalidParams,
				i18n.TWithData(request.Header.AcceptLanguage,
					i18n.MandatoryParamNotSpecified.ID,
					map[string]interface{}{
						"param": "org_unit_id",
					}),
			)
		}
	}
	if !inManagementMode {
		return nil, errorsrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(request.Header.AcceptLanguage,
				i18n.NonManagementModeDenied.ID),
		)
	}

	// check permissions
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		if request.OrgUnitType == types.PlatformLevel {
			return nil, errorsrpc.NewRPCError(codes.PermissionDenied,
				i18n.T(request.Header.AcceptLanguage,
					i18n.GetPlatformStatisticsDenied.ID),
			)
		}

		err := verifyPermissionInternal(
			ctxD,
			&permissionItemInternal{
				UserID: userID,
				OrgUnit: &internalapi.OrgUnit{
					Type: types.OrganizationLevel,
					ID:   orgUnitID,
				},
				Permissions: []apicommon.PlatformPermission{
					apicommon.PermissionViewProject,
				},
				InManagementMode: true,
				FailOnNoneActive: false,
			})
		if err != nil {
			return nil, err
		}
	}

	var statusNumMap map[string]int64
	var err error
	if request.OrgUnitType == types.PlatformLevel {
		statusNumMap, err = s.pmDBModel.GetOrganizationsStatusCount()
	} else {
		statusNumMap, err = s.pmDBModel.GetProjectsStatusCount(orgUnitID)
	}
	if err != nil {
		return nil, errorsrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	return &pb.OrgUnitStatistic{
		StatusNumCount: statusNumMap,
	}, nil
}

// GetUserManageableOrgUnitTree get user's manageable organization-project trees
// When user can only manage the project, it will be a standalone node without parent
func (s *PlatformPMService) GetUserManageableOrgUnitTree(
	userID int64,
	logger *zap.SugaredLogger,
) ([]*internalapi.OrgUnitInTree, error) {
	if isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		return internalapi.GetFullOrgUnitTree(s.pmDBModel.GetDB())
	}

	organizations, projects, err := s.getManageableOrgUnits(userID, logger)
	if err != nil {
		logger.Errorf("failed to get user %d manageable organizations and projects, err: %v", userID, err)
		return nil, err
	}

	manageableOrgUnits := internalapi.ConvertToOrgUnitInTree(projects, organizations, nil, true)

	return manageableOrgUnits, nil
}

// getManageableOrgUnits get user manageable organizations and projects
func (s *PlatformPMService) getManageableOrgUnits(userID int64, logger *zap.SugaredLogger) (
	organizations []*api.Organization,
	projects []*api.Project,
	err error,
) {
	var filteredIDs []types.UUID
	filteredIDs, err = getOrgUnitIDsWithPermission(
		s.pmDBModel.GetDB(),
		&permissionQuery{
			userID:           userID,
			permissionID:     apicommon.PermissionIDMap[apicommon.PermissionModifyOrganizationMeta],
			returnType:       types.OrganizationLevel,
			inManagementMode: true,
		})
	if err != nil {
		logger.Errorf("failed to get user manageable organizations, err: %v", err)
		return nil, nil, err
	}

	if len(filteredIDs) > 0 {
		organizations, _, err = s.pmDBModel.GetOrganizations(&api.QueryOrgUnitsParam{
			Paging: types.NewNoPaging(),
			IDs:    filteredIDs,
		})
		if err != nil {
			logger.Errorf("failed to get query organizations, err: %v", err)
			return nil, nil, err
		}
	}

	filteredIDs, err = getOrgUnitIDsWithPermission(
		s.pmDBModel.GetDB(),
		&permissionQuery{
			userID:           userID,
			permissionID:     apicommon.PermissionIDMap[apicommon.PermissionModifyProjectMeta],
			returnType:       types.ProjectLevel,
			inManagementMode: true,
		})
	if err != nil {
		logger.Errorf("failed to get user manageable projects, err: %v", err)
		return nil, nil, err
	}
	if len(filteredIDs) > 0 {
		projects, _, err = s.pmDBModel.GetProjects(&api.QueryOrgUnitsParam{
			Paging: types.NewNoPaging(),
			IDs:    filteredIDs,
		})
		if err != nil {
			logger.Errorf("failed to get query projects, err: %v", err)
			return nil, nil, err
		}
	}
	return organizations, projects, nil
}
