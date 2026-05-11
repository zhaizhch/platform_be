package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	errorrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iaminternal "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pbqmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/bytedance/gopkg/util/logger"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ConvertOrganizationInfoList convert the api.OrganizationInfo list to pb.OrgUnitInfo list
func ConvertOrganizationInfoList(orgList []*api.OrganizationInfo) []*pb.OrgUnitInfo {
	result := make([]*pb.OrgUnitInfo, len(orgList))
	for i, org := range orgList {
		result[i] = &pb.OrgUnitInfo{
			Id:   org.ID.String(),
			Name: org.Name,
			Creator: &authmanager.UserSimplifiedInfo{
				UserId:      org.CreatorID,
				UserName:    org.CreatorName,
				DisplayName: org.CreatorDisplayName,
				Email:       org.CreatorEmail,
				UserDeleted: org.CreatorDeleted,
			},
			Owner: &authmanager.UserSimplifiedInfo{
				UserId:      org.OwnerID,
				UserName:    org.OwnerName,
				DisplayName: org.OwnerDisplayName,
				Email:       org.OwnerEmail,
			},
			Status:      org.Status,
			CreatedAt:   org.CreatedAt.Format(time.RFC3339),
			Description: org.Description,
		}
	}
	return result
}

// ConvertProjectInfoList convert the api.ProjectInfo list to pb.OrgUnitInfo list
func ConvertProjectInfoList(projList []*api.ProjectInfo) []*pb.OrgUnitInfo {
	result := make([]*pb.OrgUnitInfo, len(projList))
	for i, proj := range projList {
		result[i] = &pb.OrgUnitInfo{
			Id:   proj.ID.String(),
			Name: proj.Name,
			Creator: &authmanager.UserSimplifiedInfo{
				UserId:      proj.CreatorID,
				UserName:    proj.CreatorName,
				DisplayName: proj.CreatorDisplayName,
				Email:       proj.CreatorEmail,
				UserDeleted: proj.CreatorDeleted,
			},
			Owner: &authmanager.UserSimplifiedInfo{
				UserId:      proj.OwnerID,
				UserName:    proj.OwnerName,
				DisplayName: proj.OwnerDisplayName,
				Email:       proj.OwnerEmail,
			},
			Status:      proj.Status,
			CreatedAt:   proj.CreatedAt.Format(time.RFC3339),
			Description: proj.Description,
			ParentId:    proj.OrganizationID.String(),
		}
	}
	return result
}

// ConvertQueueInfoList convert the QueueInfo to pb.QueueInfo
func ConvertQueueInfoList(queueList []*api.QueueInfo) []*pb.QueueInfo {
	result := make([]*pb.QueueInfo, len(queueList))
	for i, queue := range queueList {
		result[i] = &pb.QueueInfo{
			Id:   queue.ID.String(),
			Name: queue.Name,
			Creator: &authmanager.UserSimplifiedInfo{
				UserId:      queue.CreatorID,
				UserName:    queue.CreatorName,
				DisplayName: queue.CreatorDisplayName,
				Email:       queue.CreatorEmail,
				UserDeleted: queue.CreatorDeleted,
			},
			Status:           queue.Status,
			CreatedAt:        queue.CreatedAt.Format(time.RFC3339),
			Description:      queue.Description,
			ProjectId:        queue.ProjectID.String(),
			ProjectName:      queue.ProjectName,
			OrganizationId:   queue.OrganizationID.String(),
			OrganizationName: queue.OrganizationName,
		}
	}
	return result
}

// BuildMemberRoleItem generate the MemberRoleItem reply with the orgUnit's info and member info
func BuildMemberRoleItem(orgUnitInfo *api.SimplifiedOrgUnitInfo, memberInfo *api.MemberInfo) *pb.MemberRoleItem {
	isOwner := false
	if orgUnitInfo.OwnerID == memberInfo.ID {
		isOwner = true
	}

	result := &pb.MemberRoleItem{
		IsOwner: isOwner,
		UserInfo: &authmanager.UserSimplifiedInfo{
			UserId:      memberInfo.ID,
			DisplayName: memberInfo.DisplayName,
			Email:       memberInfo.Email,
		},
	}
	result.RoleList = make([]*authmanager.RoleBasicInfo, len(memberInfo.RoleIDs))
	for i, roleID := range memberInfo.RoleIDs {
		result.RoleList[i] = apicommon.RoleInfoMap[roleID]
	}

	return result
}

// BuildQueueMemberItem generate the QueueMemberItem reply with the member info
func BuildQueueMemberItem(memberInfo *api.MemberInfo) *pb.QueueMemberItem {
	isPrivilegedUser := false
	for _, roleID := range memberInfo.RoleIDs {
		if apicommon.RoleIDMap[apicommon.QueuePrivilegedUser] == roleID {
			isPrivilegedUser = true
			break
		}
	}

	result := &pb.QueueMemberItem{
		UserInfo: &authmanager.UserSimplifiedInfo{
			UserId:      memberInfo.ID,
			DisplayName: memberInfo.DisplayName,
			Email:       memberInfo.Email,
		},
		IsPrivilegedUser: isPrivilegedUser,
	}

	return result
}

// ConvertOrgUnitType convert the orgUnitType got from URL to EntityType
func ConvertOrgUnitType(orgUnitType string) string {
	if orgUnitType == api.OrgUnitTypeOrganizations {
		return types.OrganizationLevel
	}
	return types.ProjectLevel
}

// BuildUserQueueInfo build the pb.UserQueueInfo from user queue list and user queue's computing quota list
func BuildUserQueueInfo(userQueues []*api.UserQueue) []*pb.UserQueueInfo {
	result := make([]*pb.UserQueueInfo, len(userQueues))
	for index, userQueue := range userQueues {
		userQueueInfo := &pb.UserQueueInfo{
			QueueInfo: &pb.QueueBasicInfo{
				Id:     userQueue.ID.String(),
				Name:   userQueue.Name,
				Status: userQueue.Status,
			},
		}
		if slices.Contains(userQueue.RoleIDs, apicommon.RoleIDMap[apicommon.QueuePrivilegedUser]) {
			userQueueInfo.IsPrivilegedUser = true
		}

		result[index] = userQueueInfo
	}
	return result
}

// buildUserOrgProjReply build the organization list and each with its project list
// input params:
// - userOrganizations: user's organization list
// - userProjects: user's project list
// output params:
// - reply: the organization list with projects under each
// - userIDs: the organizations and projects' creator and owner ids
func buildUserOrgProjReply(userOrganizations []*api.UserOrganization, userProjects []*api.UserProject) (
	reply []*pb.UserOrganizationProjectList,
	userIDs []int64,
) {
	reply = make([]*pb.UserOrganizationProjectList, len(userOrganizations))
	orgMap := make(map[types.UUID]*pb.UserOrganizationProjectList, len(userOrganizations))
	userIDs = make([]int64, 0, 2*(len(userOrganizations)+len(userProjects)))
	for index, userOrg := range userOrganizations {
		organizationInfo := pb.OrgUnitInfo{
			Id:     userOrg.ID.String(),
			Name:   userOrg.Name,
			Status: userOrg.Status,
			// fill creator's id firstly
			Creator: &authmanager.UserSimplifiedInfo{
				UserId: userOrg.Creator,
			},
			// fill owner's id firstly
			Owner: &authmanager.UserSimplifiedInfo{
				UserId: userOrg.Owner,
			},
			Description: userOrg.Description,
			CreatedAt:   userOrg.CreatedAt.Format(time.RFC3339),
		}
		userRolesInOrgs := make([]string, len(userOrg.RoleIDs))
		for i, roleID := range userOrg.RoleIDs {
			// fill user's role display name in this organization
			userRolesInOrgs[i] = apicommon.RoleInfoMap[roleID].DisplayName
		}

		userOrgReply := &pb.UserOrganizationProjectList{
			OrganizationInfo:           &organizationInfo,
			UserRoleInOrganizationList: userRolesInOrgs,
			UserProjectList:            make([]*pb.UserProject, 0, len(userProjects)),
		}
		reply[index] = userOrgReply
		orgMap[userOrg.ID] = userOrgReply
		userIDs = append(userIDs, userOrg.Creator, userOrg.Owner)
	}

	// build the project list for each above organization
	for _, userProj := range userProjects {
		projectInfo := pb.OrgUnitInfo{
			Id:     userProj.ID.String(),
			Name:   userProj.Name,
			Status: userProj.Status,
			// fill creator's id firstly
			Creator: &authmanager.UserSimplifiedInfo{
				UserId: userProj.Creator,
			},
			// fill owner's id firstly
			Owner: &authmanager.UserSimplifiedInfo{
				UserId: userProj.Owner,
			},
			Description: userProj.Description,
			CreatedAt:   userProj.CreatedAt.Format(time.RFC3339),
		}
		// fill user's role display name in this project
		userRolesInProj := make([]string, len(userProj.RoleIDs))
		for i, roleID := range userProj.RoleIDs {
			userRolesInProj[i] = apicommon.RoleInfoMap[roleID].DisplayName
		}
		userProjReply := &pb.UserProject{
			ProjectInfo:           &projectInfo,
			UserRoleInProjectList: userRolesInProj,
		}
		// add this project to its organization's project list
		orgMap[userProj.OrganizationID].UserProjectList = append(
			orgMap[userProj.OrganizationID].UserProjectList,
			userProjReply)
		userIDs = append(userIDs, userProj.Creator, userProj.Owner)
	}

	return reply, userIDs
}

func copyUserInfo(from *apicommon.SimplifiedUserInfo, to *authmanager.UserSimplifiedInfo) {
	if from != nil && to != nil {
		to.UserId = from.ID
		to.UserName = from.Username
		to.Email = from.Email
		to.DisplayName = from.DisplayName
		to.UserDeleted = from.Deleted
	}
}

func fillEntityUserInfo(entity *authmanager.UserSimplifiedInfo, userInfo map[int64]*apicommon.SimplifiedUserInfo) {
	if user := userInfo[entity.UserId]; user != nil {
		copyUserInfo(user, entity)
	}
}

// fillUserInfo fills the 'rgProjList's each organization and project's creator and owner's user info
// with the data in 'userInfo'
func fillUserInfo(orgProjList []*pb.UserOrganizationProjectList, userInfo map[int64]*apicommon.SimplifiedUserInfo) {
	for _, userOrg := range orgProjList {
		fillEntityUserInfo(userOrg.OrganizationInfo.Creator, userInfo)
		fillEntityUserInfo(userOrg.OrganizationInfo.Owner, userInfo)

		for _, userProj := range userOrg.UserProjectList {
			fillEntityUserInfo(userProj.ProjectInfo.Creator, userInfo)
			fillEntityUserInfo(userProj.ProjectInfo.Owner, userInfo)
		}
	}
	return
}

// buildUserRecentJoinedProjectList builds protobuf items from DB rows; joined_at is RFC3339.
// project_info carries only id, name, status, and parent_id (organization).
func buildUserRecentJoinedProjectList(
	projects []*api.UserRecentJoinedProject,
) []*pb.UserRecentJoinedProject {
	items := make([]*pb.UserRecentJoinedProject, len(projects))
	for i, up := range projects {
		projectInfo := &pb.OrgUnitInfo{
			Id:       up.ID.String(),
			Name:     up.Name,
			Status:   up.Status,
			ParentId: up.OrganizationID.String(),
		}
		items[i] = &pb.UserRecentJoinedProject{
			ProjectInfo: projectInfo,
			JoinedAt:    up.JoinedAt.Format(time.RFC3339),
		}
	}
	return items
}

func getAndFillProjectParentName(db *gorm.DB, orgUnits []*pb.OrgUnitInfo) {
	parentIDs := make([]*internalapi.OrgUnit, 0, len(orgUnits))
	for _, orgUnit := range orgUnits {
		parentIDs = append(parentIDs, &internalapi.OrgUnit{
			Type: types.OrganizationLevel,
			ID:   types.MustParseUUID(orgUnit.ParentId),
		})
	}
	resultMap, _, _ := internalapi.GetOrgUnitsWithIDs(db, parentIDs, false)
	for _, orgUnit := range orgUnits {
		parentOrgUnit := resultMap[orgUnit.ParentId]
		if parentOrgUnit != nil {
			orgUnit.ParentName = parentOrgUnit.Name
		}
	}
}

type permissionItemInternal struct {
	UserID           int64
	OrgUnit          *internalapi.OrgUnit
	Operation        string
	Permissions      []apicommon.PlatformPermission
	InManagementMode bool
	FailOnNoneActive bool
}

func verifyPermissionInternal(
	ctxD *internalapi.CtxData,
	permissionItem *permissionItemInternal,
) error {
	permissionIDs := make([]int64, len(permissionItem.Permissions))
	for index, permission := range permissionItem.Permissions {
		permissionIDs[index] = apicommon.PermissionIDMap[permission]
	}
	isAllowed, lackedPermissions, err := iaminternal.VerifyPermissions(
		ctxD.Db,
		permissionItem.UserID,
		[]iaminternal.VerifyPermissionItem{
			{
				OrgUnit:       *permissionItem.OrgUnit,
				PermissionIDs: permissionIDs,
			},
		},
		permissionItem.InManagementMode, permissionItem.FailOnNoneActive)
	if err != nil {
		logger.Errorf("Failed to verify permissions for user %d on %s %v: %s",
			permissionItem.UserID,
			permissionItem.OrgUnit.Type,
			permissionItem.OrgUnit.ID,
			err.Error())

		return errorrpc.NewRPCError(codes.FailCheckPermissions, internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	if !isAllowed {
		logger.Infof("User %d doesn't have specified permissions %v on %s %v, lacked permissions: %v",
			permissionItem.UserID,
			permissionItem.Permissions,
			permissionItem.OrgUnit.Type,
			permissionItem.OrgUnit.ID,
			lackedPermissions,
		)
		var lackedPermissionsNames []string
		for _, lackedPermission := range lackedPermissions {
			lackedPermissionsNames = append(lackedPermissionsNames, lackedPermission.PermissionNames...)
		}
		return errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.TWithData(ctxD.Lang, i18n.PermissionsLackedForOperations.ID,
				map[string]interface{}{
					"uid":   permissionItem.UserID,
					"names": lackedPermissionsNames,
				}),
		)

	}
	return nil
}

func verifyPermissionOnParent(
	ctxD *internalapi.CtxData,
	orgUnit *internalapi.OrgUnit,
	permissionItem *permissionItemInternal,
) error {
	orgUnit, err := internalapi.GetParentOrgUnit(ctxD.Db, orgUnit, false)
	if err != nil {
		return errorrpc.NewRPCError(codes.FailCheckPermissions,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	permissionItem.OrgUnit = orgUnit
	err = verifyPermissionInternal(
		ctxD,
		permissionItem)
	if err != nil {
		return err
	}
	return nil
}

func isGlobalAdmin(db *gorm.DB, userID int64) bool {
	roleIDs, err := iaminternal.GetUserRolesInOrgUnit(
		db,
		userID,
		internalapi.OrgUnit{
			Type: types.PlatformLevel,
			ID:   apicommon.GetPlatformID(),
		})
	if err != nil {
		return false
	}
	if len(roleIDs) == 0 || !slices.Contains(roleIDs, apicommon.RoleIDMap[apicommon.PlatformRoleAdmin]) {
		return false
	}
	return true
}

type permissionQuery struct {
	userID           int64
	permissionID     int64
	returnType       string
	inManagementMode bool
	includeDeleted   bool
}

// getOrgUnitIDsWithPermission return the org-units ids that the user has specified permission
// when returnType is specified, the returned ids are the org-units with this type
func getOrgUnitIDsWithPermission(
	db *gorm.DB,
	queryParam *permissionQuery,
) ([]types.UUID, error) {
	orgUnits, err := iaminternal.GetOrgUnitsUserHasPermission(db, queryParam.userID, queryParam.permissionID,
		queryParam.inManagementMode, false)
	if err != nil {
		return nil, err
	}

	resultIDs := make([]types.UUID, 0, len(orgUnits))
	dbModel := dbmodel.NewDBModel(db)
	var ids []types.UUID

	for _, orgUnitHasPermission := range orgUnits {
		// 型匹配或没有类型限制，直接添加
		if queryParam.returnType == "" || orgUnitHasPermission.Type == queryParam.returnType {
			resultIDs = append(resultIDs, orgUnitHasPermission.ID)
			continue
		}

		// 处理需要获取下级的情况
		switch {
		case orgUnitHasPermission.Type == types.OrganizationLevel && queryParam.returnType == types.ProjectLevel:
			ids, err = dbModel.GetProjectsInOrg(
				context.Background(),
				orgUnitHasPermission.ID,
				queryParam.includeDeleted,
			)
		case orgUnitHasPermission.Type == types.OrganizationLevel && queryParam.returnType == types.QueueLevel:
			ids, err = dbModel.GetQueuesInOrg(orgUnitHasPermission.ID, types.UUID{})
		case orgUnitHasPermission.Type == types.ProjectLevel && queryParam.returnType == types.QueueLevel:
			ids, err = dbModel.GetQueuesInOrg(types.UUID{}, orgUnitHasPermission.ID)
		default:
			continue
		}

		if err != nil {
			return nil, err
		}
		resultIDs = append(resultIDs, ids...)
	}

	return resultIDs, nil
}

type orgUnitListPermCheckReq struct {
	userID           int64
	orgUnit          *internalapi.OrgUnit
	permissionID     apicommon.PlatformPermission
	inManagementMode bool
}

type memberPermCheckReq struct {
	userID           int64
	orgUnit          *internalapi.OrgUnit
	locatedOrgID     types.UUID
	locatedProjID    types.UUID
	inManagementMode bool
}

func getOrgUnitListUserHasPermission(
	ctxD *internalapi.CtxData,
	checkReq *orgUnitListPermCheckReq,
) ([]types.UUID, error) {
	if !checkReq.orgUnit.ID.IsEmpty() {
		// verify permission on a specific orgUnit
		err := verifyPermissionInternal(
			ctxD,
			&permissionItemInternal{
				UserID:  checkReq.userID,
				OrgUnit: checkReq.orgUnit,
				Permissions: []apicommon.PlatformPermission{
					checkReq.permissionID,
				},
				Operation:        "query " + checkReq.orgUnit.Type,
				InManagementMode: checkReq.inManagementMode,
				FailOnNoneActive: false,
			})
		if err != nil {
			return nil, err
		}
		return []types.UUID{checkReq.orgUnit.ID}, nil
	}
	orgUnitIDs, err := getOrgUnitIDsWithPermission(
		ctxD.Db,
		&permissionQuery{
			userID:           checkReq.userID,
			permissionID:     apicommon.PermissionIDMap[checkReq.permissionID],
			returnType:       checkReq.orgUnit.Type,
			inManagementMode: checkReq.inManagementMode,
		})
	if err != nil {
		logMsg := fmt.Sprintf(
			"unable to get %s list with userID %d and permission %v: %s",
			checkReq.orgUnit.Type, checkReq.userID, checkReq.permissionID.String(), err)
		logger.Errorf(logMsg)
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	return orgUnitIDs, nil
}

func getMembersPermissionCheck(
	ctxD *internalapi.CtxData,
	checkReq *memberPermCheckReq,
) error {
	if isGlobalAdmin(ctxD.Db, checkReq.userID) {
		return nil
	}

	err := verifyPermissionInternal(
		ctxD,
		&permissionItemInternal{
			UserID:           checkReq.userID,
			OrgUnit:          checkReq.orgUnit,
			Permissions:      []apicommon.PlatformPermission{apicommon.PermissionViewMember},
			Operation:        "query members",
			InManagementMode: checkReq.inManagementMode,
			FailOnNoneActive: false,
		})
	if err == nil {
		return nil
	}

	// allow querying upper level's member when the user has PermissionViewMember of current level
	if !errorrpc.IsError(err, codes.PermissionDenied) {
		return err
	}
	locatedChildOrg := getChildOrgUnitForMemberView(ctxD.Db, checkReq)
	if locatedChildOrg == nil {
		return err
	}
	err = verifyPermissionInternal(
		ctxD,
		&permissionItemInternal{
			UserID:           checkReq.userID,
			OrgUnit:          locatedChildOrg,
			Permissions:      []apicommon.PlatformPermission{apicommon.PermissionViewMember},
			Operation:        "query members",
			InManagementMode: checkReq.inManagementMode,
			FailOnNoneActive: false,
		})
	return err
}

// getChildOrgUnitForMemberView get the queried org-unit's child org-unit to check permission
// It is only meaningful for organization's member query,
// as queue & project's member query both need permission on project level
func getChildOrgUnitForMemberView(db *gorm.DB, checkReq *memberPermCheckReq) *internalapi.OrgUnit {
	if checkReq.orgUnit.Type == types.OrganizationLevel && !checkReq.locatedProjID.IsEmpty() {
		if checkReq.locatedOrgID.IsEmpty() {
			organization, err := internalapi.GetParentOrgUnit(db, &internalapi.OrgUnit{
				Type: types.ProjectLevel,
				ID:   checkReq.locatedProjID,
			}, false)
			if err != nil {
				return nil
			}
			checkReq.locatedOrgID = organization.ID
		}
		if checkReq.locatedOrgID == checkReq.orgUnit.ID {
			return &internalapi.OrgUnit{
				Type: types.ProjectLevel,
				ID:   checkReq.locatedProjID,
			}
		}
	}

	return nil
}

// getStorageKeptPermissionCheck check permissions for getting storage-kept items
//   - for querying members items, need check the manage member permission;
//   - for querying projects items, need check the project management permissions (using delete project permission as
//     the list&cleanup storage-kept items are part of deleting projects)
func getStorageKeptPermissionCheck(
	ctxD *internalapi.CtxData,
	userID int64,
	queryType string,
) (orgUnitIDs []types.UUID, err error) {
	var permissionID apicommon.PlatformPermission
	var checkPermissionOnType []string
	switch queryType {
	case types.MemberStr:
		permissionID = apicommon.PermissionManageMember
		checkPermissionOnType = []string{types.OrganizationLevel, types.ProjectLevel}
	case types.ProjectLevel:
		permissionID = apicommon.PermissionDeleteProject
		checkPermissionOnType = []string{types.ProjectLevel}
	}

	for _, orgUnitType := range checkPermissionOnType {
		orgUnitIDWithPermission, err := getOrgUnitIDsWithPermission(
			ctxD.Db,
			&permissionQuery{
				userID:           userID,
				permissionID:     apicommon.PermissionIDMap[permissionID],
				returnType:       orgUnitType,
				inManagementMode: true,
				includeDeleted:   true,
			})
		if err != nil {
			logMsg := fmt.Sprintf(
				"unable to get %s list with userID %d and permission %v: %s",
				queryType, userID, permissionID.String(), err)
			ctxD.Logger.Errorf(logMsg)
			return nil, errorrpc.NewRPCError(codes.PermissionDenied,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
		orgUnitIDs = append(orgUnitIDs, orgUnitIDWithPermission...)
	}

	return orgUnitIDs, nil
}

// queryAndFillStorageDetail query the specified usersIDs correspond user basic info and orgUnits correspond org-unit's info
// and fill the info into the storageItems
func queryAndFillStorageDetail(
	ctxD *internalapi.CtxData,
	storageItems []*pb.StorageKeptItem,
	userIDs []int64,
	orgUnits []*internalapi.OrgUnit,
) error {
	queryAndFillOrgUnits := false
	queryAndFillUsers := false

	var orgUnitsMap map[string]*internalapi.OrgUnitInTree
	var userInfoMap map[int64]*apicommon.SimplifiedUserInfo
	var badIDs []types.UUID
	var err error
	if len(orgUnits) > 0 {
		queryAndFillOrgUnits = true

		orgUnitsMap, badIDs, err = internalapi.GetOrgUnitsWithIDs(ctxD.Db, orgUnits, false)
		if err != nil {
			return errorrpc.NewRPCError(
				codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
		if len(badIDs) > 0 {
			err = queryAndFillDeletedOrgUnits(ctxD.Db, orgUnits, badIDs, orgUnitsMap)
			if err != nil {
				return errorrpc.NewRPCError(
					codes.FailOnDBOperations,
					internalapi.GetDBOpFailI18nMsg(ctxD, err),
				)
			}
		}
	}
	if len(userIDs) > 0 {
		queryAndFillUsers = true
		userInfoMap, err = iaminternal.GetUsersSimplifiedInfo(ctxD.Db, userIDs, false)
		if err != nil {
			errMsg := fmt.Sprintf("failed on query users DB operations: %s", err)
			ctxD.Logger.Errorf(errMsg)

			return errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
	}

	for _, storageItem := range storageItems {
		if queryAndFillUsers {
			if userInfo, exist := userInfoMap[storageItem.MemberInfo.UserId]; exist {
				storageItem.MemberInfo = &authmanager.UserSimplifiedInfo{
					UserId:      userInfo.ID,
					UserName:    userInfo.Username,
					DisplayName: userInfo.DisplayName,
					Email:       userInfo.Email,
				}
			}
		}
		if queryAndFillOrgUnits {
			if orgUnitInfo, exist := orgUnitsMap[storageItem.ProjectId]; exist {
				storageItem.ProjectName = orgUnitInfo.Name
			}
			if orgUnitInfo, exist := orgUnitsMap[storageItem.OrganizationId]; exist {
				storageItem.OrganizationName = orgUnitInfo.Name
			}
		}
	}
	return nil
}

type userOrgUnitPair struct {
	userID  int64
	orgUnit internalapi.OrgUnit
}

const (
	assertQuota      = 0
	developmentQuota = 1
)

// getUserQuotaInOrgUnits get user,org-unit pairs' storage quota
// the org-unit can be project or organization.
// when the org-unit is organization, the quota should be the user's total of all located projects under that organization
func getUserQuotaInOrgUnits(
	ctxD *internalapi.CtxData,
	header *common.Header,
	qmClient pbqmc.QuotaManagerServiceClient,
	db *gorm.DB,
	userOrgUnits []*userOrgUnitPair,
) (map[string][2]int64, error) {
	userStorageInfoList := make([]*common.UserStorageInfo, 0, len(userOrgUnits))
	projsInOrg := make(map[types.UUID][]types.UUID, len(userOrgUnits))
	userQuotaMap := make(map[string][2]int64, len(userOrgUnits))
	for _, userOrgUnit := range userOrgUnits {
		if userOrgUnit.orgUnit.Type == types.OrganizationLevel {
			orgID := userOrgUnit.orgUnit.ID
			projectIDs, exist := projsInOrg[orgID]
			if !exist {
				projIDMap, err := internalapi.GetProjectIDsByOrganization(ctxD.Ctx, db, orgID)
				if err != nil {
					return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
						internalapi.GetDBOpFailI18nMsg(ctxD, err),
					)
				}
				for projectID := range projIDMap {
					projsInOrg[orgID] = append(projsInOrg[orgID], projectID)
				}
				projectIDs = projsInOrg[orgID]
			}

			for _, projectID := range projectIDs {
				userStorageInfoList = append(userStorageInfoList, &common.UserStorageInfo{
					UserId:    userOrgUnit.userID,
					ProjectId: projectID.String(),
				})
			}
		} else {
			userStorageInfoList = append(userStorageInfoList, &common.UserStorageInfo{
				UserId:    userOrgUnit.userID,
				ProjectId: userOrgUnit.orgUnit.ID.String(),
			})
		}
	}
	if len(userStorageInfoList) == 0 {
		return nil, nil
	}
	quotaMap, rpcErr := qmClient.ListUserStorageQuota(ctxD.Ctx, &pbqmc.ListStorageQuotaRequest{
		Header:              header,
		UserStorageInfoList: userStorageInfoList,
	})
	if rpcErr != nil {
		return nil, rpcErr
	}

	if quotaMap != nil && quotaMap.StorageQuotaMap != nil {
		var projectIDs []types.UUID
		for _, userOrgUnit := range userOrgUnits {
			if userOrgUnit.orgUnit.Type == types.OrganizationLevel {
				projectIDs = projsInOrg[userOrgUnit.orgUnit.ID]
			} else {
				projectIDs = []types.UUID{userOrgUnit.orgUnit.ID}
			}
			assetQuota, devQuota := getUserQuotaInProjects(quotaMap.StorageQuotaMap, userOrgUnit.userID, projectIDs)
			mapKey := fmt.Sprintf("%d_%s", userOrgUnit.userID, userOrgUnit.orgUnit.ID)
			userQuotaMap[mapKey] = [2]int64{assetQuota, devQuota}
			zap.S().Debugf("mapKey %v quotas are: assetQuota %d, devQuota %d", mapKey, assetQuota, devQuota)
		}
	}

	return userQuotaMap, nil
}

// getOrgUnitsQuota get multiple org-unit's storage quota
func getOrgUnitsQuota(
	ctxD *internalapi.CtxData,
	header *common.Header,
	qmClient pbqmc.QuotaManagerServiceClient,
	orgUnits []*internalapi.OrgUnit,
) (map[string][2]int64, error) {
	requestHeader := header
	requestHeader.Token = env.GetServiceTokenWithPrefix()
	// get the whole quota tree using service token
	quotaTree, rpcErr := qmClient.ListQuotaTree(ctxD.Ctx, &quotamanager.GetQuotaRequest{
		Header:          requestHeader,
		EntityType:      types.PlatformLevel,
		EntityId:        apicommon.GetPlatformID().String(),
		IncludeDeleting: true,
	})
	if rpcErr != nil {
		return nil, rpcErr
	}

	// build map from the tree
	quotaMap := buildMapFromTree(quotaTree)
	resultMap := make(map[string][2]int64, len(orgUnits))
	for _, orgUnit := range orgUnits {
		resultMap[orgUnit.ID.String()] = quotaMap[orgUnit.ID.String()]
	}

	return resultMap, nil
}

// buildMapFromTree build map from the quota tree
// for the result map:
// - key is the org-unit's id
// - values are the org-unit's storage quota
func buildMapFromTree(response *quotamanager.ListQuotaResponse) map[string][2]int64 {
	if response != nil && len(response.Children) > 0 {
		resultMap := make(map[string][2]int64, 2*len(response.Children))
		for _, orgQuota := range response.Children {
			resultMap[orgQuota.EntityId] = [2]int64{
				orgQuota.GetQuota().StorageQuota.AssetQuota.GetTotalQuota(),
				orgQuota.GetQuota().StorageQuota.DevelopmentQuota.GetTotalQuota(),
			}
			for _, projQuota := range orgQuota.Children {
				resultMap[projQuota.EntityId] = [2]int64{
					projQuota.GetQuota().StorageQuota.AssetQuota.GetTotalQuota(),
					projQuota.GetQuota().StorageQuota.DevelopmentQuota.GetTotalQuota(),
				}
			}
		}
		return resultMap
	}
	return nil
}

// getUserQuotaInProjects get user's storage quota in multiple projects and return the total storage quota
func getUserQuotaInProjects(
	quotaMap map[string]*pbqmc.UserStorageQuotaMap,
	userID int64,
	projectIDs []types.UUID,
) (int64, int64) {
	var totalAssetQuota int64
	var totalDevelopmentQuota int64

	var projectQuotaInfo *pbqmc.UserStorageQuotaMap
	var userQuotaInfo *pbqmc.UserStorageQuota
	for _, projectID := range projectIDs {
		projectQuotaInfo = quotaMap[projectID.String()]
		if projectQuotaInfo != nil && projectQuotaInfo.UserStorageQuotaMap != nil {
			userQuotaInfo = projectQuotaInfo.UserStorageQuotaMap[userID]
			if userQuotaInfo != nil {
				totalAssetQuota += userQuotaInfo.AssetStorageQuotaGib
				totalDevelopmentQuota += userQuotaInfo.DevelopmentStorageQuotaGib
				zap.S().Debugf("total quotas after adding project %v: assetQuota %d, devQuota %d", projectID,
					totalAssetQuota,
					totalDevelopmentQuota)
			}
		}
	}

	return totalAssetQuota, totalDevelopmentQuota
}

// fillQuota query the quota from quotaMap and fill into the storageItems
// the quotaMap can be a map of user storage quota or map of org-unit's storage quota
func fillQuota(storageItems []*pb.StorageKeptItem, quotaMap map[string][2]int64, isUserQuota bool) {
	var mapKey string
	for _, storageItem := range storageItems {
		if isUserQuota {
			// when projectID is set, the item need fill project's quota;
			// otherwise, fill the organization's quota
			if storageItem.ProjectId != "" {
				mapKey = fmt.Sprintf("%s_%s", storageItem.Id, storageItem.ProjectId)
			} else {
				mapKey = fmt.Sprintf("%s_%s", storageItem.Id, storageItem.OrganizationId)
			}
		} else {
			mapKey = storageItem.Id
		}
		storageItem.AssetQuota = quotaMap[mapKey][assertQuota]
		storageItem.DevelopmentQuota = quotaMap[mapKey][developmentQuota]
	}
}

// queryDeletedOrgUnits query the soft-deleted organizations / projects
func queryDeletedOrgUnits(
	db *gorm.DB,
	orgUnits []*internalapi.OrgUnit,
) (resultMap map[string]*internalapi.OrgUnitInTree, err error) {
	dbModel := dbmodel.NewDBModel(db)
	projectIDs := make([]types.UUID, 0, len(orgUnits))
	organizationIDs := make([]types.UUID, 0, len(orgUnits))
	resultMap = make(map[string]*internalapi.OrgUnitInTree, len(orgUnits))
	for _, orgUnit := range orgUnits {
		if orgUnit.Type == types.ProjectLevel {
			projectIDs = append(projectIDs, orgUnit.ID)
		} else if orgUnit.Type == types.OrganizationLevel {
			organizationIDs = append(organizationIDs, orgUnit.ID)
		}
	}

	var deletedProjects []*api.Project
	var deletedOrganization []*api.Organization
	if len(projectIDs) > 0 {
		deletedProjects, _, err = dbModel.GetProjects(&api.QueryOrgUnitsParam{
			Paging:  types.NewNoPaging(),
			IDs:     projectIDs,
			Deleted: true,
		})
		if err != nil {
			return nil, fmt.Errorf("query deleted projects failed: %s", err.Error())
		}
		for _, project := range deletedProjects {
			resultMap[project.ID.String()] = &internalapi.OrgUnitInTree{
				ID:     project.ID,
				Name:   project.Name,
				Status: project.Status,
			}
		}
	}

	if len(organizationIDs) > 0 {
		deletedOrganization, _, err = dbModel.GetOrganizations(&api.QueryOrgUnitsParam{
			Paging:  types.NewNoPaging(),
			IDs:     organizationIDs,
			Deleted: true,
		})
		if err != nil {
			return nil, fmt.Errorf("query deleted organizations failed: %s", err.Error())
		}
		for _, organization := range deletedOrganization {
			resultMap[organization.ID.String()] = &internalapi.OrgUnitInTree{
				ID:     organization.ID,
				Name:   organization.Name,
				Status: organization.Status,
			}
		}
	}

	return resultMap, nil
}

// queryAndFillDeletedOrgUnits query the org-units with badIDs and fill into the orgUnitsMap
func queryAndFillDeletedOrgUnits(
	db *gorm.DB,
	orgUnits []*internalapi.OrgUnit,
	badIDs []types.UUID,
	orgUnitsMap map[string]*internalapi.OrgUnitInTree,
) (err error) {
	// some organizations / projects may have been deleted, query the deleted items
	badOrgUnits := make([]*internalapi.OrgUnit, 0, len(badIDs))
	for _, orgUnit := range orgUnits {
		if slices.Contains(badIDs, orgUnit.ID) {
			badOrgUnits = append(badOrgUnits, orgUnit)
		}
	}
	var deletedOrgUnits map[string]*internalapi.OrgUnitInTree
	deletedOrgUnits, err = queryDeletedOrgUnits(db, badOrgUnits)
	if err != nil {
		return err
	}
	for _, orgUnit := range deletedOrgUnits {
		orgUnitsMap[orgUnit.ID.String()] = orgUnit
	}
	return nil
}

// buildManageableTreeWithOrgs generate the organization-project trees based on the user manageable subtress
// the input manageableTrees can include standalone projects and need fill its organization info in the result
func buildManageableTreeWithOrgs(
	ctxD *internalapi.CtxData,
	manageableTrees []*internalapi.OrgUnitInTree,
) ([]*pb.UserOrganizationProjectList, error) {
	standaloneProjects := make([]*internalapi.OrgUnit, 0, len(manageableTrees))
	// get all manageable organization ids and project ids
	for _, subTree := range manageableTrees {
		if subTree.Type == types.ProjectLevel {
			standaloneProjects = append(standaloneProjects, &internalapi.OrgUnit{
				Type: types.ProjectLevel,
				ID:   subTree.ID,
			})
		}
	}

	// get projects' parents info
	orgUnitMap, _, err := internalapi.GetOrgUnitsWithIDs(ctxD.Db, standaloneProjects, true)
	if err != nil {
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}

	// build the full subtree based on the full user located tree and manageable IDs
	resultTree := make([]*internalapi.OrgUnitInTree, 0, len(manageableTrees))
	tmpOrgMap := make(map[string]*internalapi.OrgUnitInTree, len(orgUnitMap))
	for _, orgTree := range manageableTrees {
		if orgTree.Type == types.ProjectLevel {
			// finds its organization
			organization := orgUnitMap[orgTree.ID.String()].Parent
			if organization != nil {
				var orgInTree *internalapi.OrgUnitInTree
				var exist bool
				if orgInTree, exist = tmpOrgMap[organization.ID.String()]; !exist {
					// a new organization, create it
					orgInTree = &internalapi.OrgUnitInTree{
						Type:     types.OrganizationLevel,
						ID:       organization.ID,
						Name:     organization.Name,
						Status:   organization.Status,
						Children: []*internalapi.OrgUnitInTree{},
					}
					// add organization node into tmp map
					tmpOrgMap[organization.ID.String()] = orgInTree
				}
				// add the project under organization
				orgInTree.Children = append(orgInTree.Children, orgTree)
			}
		} else {
			resultTree = append(resultTree, orgTree)
		}
	}
	for _, orgInTree := range tmpOrgMap {
		// add organizations' node built from projects into result tree
		resultTree = append(resultTree, orgInTree)
	}

	resultList := make([]*pb.UserOrganizationProjectList, len(resultTree))
	for index, orgTree := range resultTree {
		orgInfo := &pb.UserOrganizationProjectList{
			OrganizationInfo: &pb.OrgUnitInfo{
				Id:     orgTree.ID.String(),
				Name:   orgTree.Name,
				Status: orgTree.Status,
			},
			UserProjectList: make([]*pb.UserProject, len(orgTree.Children)),
			IsManageable:    true,
		}
		if tmpOrgMap[orgTree.ID.String()] != nil {
			orgInfo.IsManageable = false
		}
		for subIndex, projTree := range orgTree.Children {
			orgInfo.UserProjectList[subIndex] = &pb.UserProject{
				ProjectInfo: &pb.OrgUnitInfo{
					Id:     projTree.ID.String(),
					Name:   projTree.Name,
					Status: projTree.Status,
				},
			}
		}
		resultList[index] = orgInfo
	}
	return resultList, nil
}

func buildMemberListGroupedByRoles(
	orgUnitType string,
	members []*api.MemberInfo,
	users []*iamapi.UserDetailResponse,
) []*pb.RoleUser {
	roleUsersMap := make(map[int64][]string, 10)
	if orgUnitType == types.PlatformLevel {
		for _, user := range users {
			for _, userRole := range user.UserRoleIDs {
				if _, exist := roleUsersMap[userRole]; !exist {
					roleUsersMap[userRole] = make([]string, 0, len(users))
				}
				roleUsersMap[userRole] = append(roleUsersMap[userRole], user.UserBasicInfo.DisplayName)
			}
		}
	} else {
		for _, member := range members {
			for _, userRole := range member.RoleIDs {
				if _, exist := roleUsersMap[userRole]; !exist {
					roleUsersMap[userRole] = make([]string, 0, len(members))
				}
				roleUsersMap[userRole] = append(roleUsersMap[userRole], member.DisplayName)
			}
		}
	}

	result := make([]*pb.RoleUser, 0, len(roleUsersMap))
	for roleID, userNames := range roleUsersMap {
		result = append(result, &pb.RoleUser{
			RoleName:         apicommon.RoleInfoMap[roleID].DisplayName,
			UserDisplayNames: userNames,
		})
	}

	return result
}

func isPureAnalystOfOrgUnit(orgUnitType string, roleIDs []int64) bool {
	switch orgUnitType {
	case types.OrganizationLevel:
		if !slices.Contains(roleIDs, apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin]) && !slices.Contains(roleIDs,
			apicommon.RoleIDMap[apicommon.OrganizationRoleUser]) {
			return true
		}
	case types.ProjectLevel:
		if !slices.Contains(roleIDs, apicommon.RoleIDMap[apicommon.ProjectRoleAdmin]) && !slices.Contains(roleIDs,
			apicommon.RoleIDMap[apicommon.ProjectRoleUser]) {
			return true
		}
	}
	return false
}
