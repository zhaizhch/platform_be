package manager

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	internaliam "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectmanager/dbmodel"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"
	pbqmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"golang.org/x/exp/slices"
	"gorm.io/gorm"
)

// CreateOrgUnit create an organization or project
func (m *PMCManager) CreateOrgUnit(
	ctx context.Context,
	request *pbcenter.CreateOrgUnitRequest,
) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	orgUnitType := getEntityType(request.OrgUnitType)
	orgUnitID := ""
	var err error
	if orgUnitType == types.OrganizationLevel {
		orgUnitID, err = m.createOrganizationInDB(ctxD, request)
		if err != nil {
			return nil, err
		}
	} else {
		orgUnitID, err = m.createProjectInDB(ctxD, request)
		if err != nil {
			return nil, err
		}
	}

	// create quota for the created org-unit
	createQuotaReq := &pbqm.CreateQuotaRequest{
		Header:      request.Header,
		EntityQuota: buildEntityQuota(request, orgUnitID),
	}
	_, rpcErr := m.qmcClient.CreateQuota(ctx, createQuotaReq)
	if rpcErr != nil {
		ctxD.Logger.Errorf("failed to create quota for %s %s: %s",
			orgUnitType, orgUnitID, rpcErr)
		m.rollBackCreatedOrgUnit(orgUnitType, types.MustParseUUIDContainEmptyStr(orgUnitID))

		return nil, rpcErr
	}

	if orgUnitType == types.ProjectLevel {
		// create storage quota for the owner
		_, rpcErr = m.qmcClient.SaveUserStorageQuota(ctx, &pbqm.UserStorageQuotaRequest{
			Header: request.Header,
			UserStorageQuota: &pbqm.UserStorageQuota{
				UserId:                     request.OwnerId,
				DevelopmentStorageQuotaGib: 0,
				AssetStorageQuotaGib:       0,
				ProjectId:                  orgUnitID,
				OrganizationId:             request.ParentId,
			},
		})
		if rpcErr != nil {
			ctxD.Logger.Errorf("failed to add storage quota for owner %d of project %v: %s",
				request.OwnerId, orgUnitID, rpcErr)
			m.rollBackCreatedOrgUnit(orgUnitType, types.MustParseUUIDContainEmptyStr(orgUnitID))
			return nil, err
		}
	}

	return &pbcommon.SuccessResponse{Id: orgUnitID}, nil
}

func (m *PMCManager) createOrganizationInDB(
	ctxD *internalapi.CtxData,
	request *pbcenter.CreateOrgUnitRequest,
) (string, error) {
	// create organization in DB
	organization := api.Organization{
		Name:        request.Name,
		Creator:     request.Header.User.Id,
		Owner:       request.OwnerId,
		Description: request.Description,
		Status:      apicommon.ACTIVE,
	}
	err := m.pmcDBModel.CreateOrganization(&organization)
	if err != nil {
		ctxD.Logger.Errorf("failed to create organization %v: %s", organization, err)
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return "", errorrpc.NewRPCError(
				codes.FailCreateOrganization,
				i18n.T(ctxD.Lang, i18n.DuplicatedOrganizationName.ID),
			)
		}

		return "", errorrpc.NewRPCError(codes.FailOnDBOperations, internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	return organization.ID.String(), nil
}

func (m *PMCManager) createProjectInDB(
	ctxD *internalapi.CtxData,
	request *pbcenter.CreateOrgUnitRequest,
) (string, error) {
	// create the project in DB
	project := api.Project{
		Name:           request.Name,
		Creator:        request.Header.User.Id,
		Owner:          request.OwnerId,
		Description:    request.Description,
		Status:         apicommon.ACTIVE,
		OrganizationID: types.MustParseUUID(request.ParentId),
	}
	err := m.pmcDBModel.CreateProject(&project)
	if err != nil {
		ctxD.Logger.Errorf("failed to create project %v: %s", project, err)
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return "", errorrpc.NewRPCError(codes.FailCreateProject,
				i18n.T(ctxD.Lang, i18n.DuplicatedProjectName.ID))
		}

		return "", errorrpc.NewRPCError(codes.FailOnDBOperations, internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	return project.ID.String(), nil
}

func (m *PMCManager) rollBackCreatedOrgUnit(orgUnitType string, orgUnitID types.UUID) {
	retryCount := 0
	var err error
	for retryCount < 3 {
		if orgUnitType == types.OrganizationLevel {
			err = m.pmcDBModel.DeleteOrganization(orgUnitID)
		} else {
			err = m.pmcDBModel.DeleteProject(orgUnitID)
		}
		if err == nil {
			break
		}
		retryCount++
		time.Sleep(time.Millisecond * 100)
	}
	if retryCount == 3 {
		m.orgUnitsDelHandler.AddOrgUnitDelItem(
			orgUnitType,
			types.MustParseUUID(orgUnitType), false)
	}
}

// DeleteOrgUnit delete an organization or project
func (m *PMCManager) DeleteOrgUnit(
	ctx context.Context,
	request *pbcenter.DeleteOrgUnitRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	if request.OrgUnitType == api.OrgUnitTypeOrganizations {
		return m.DeleteOrganization(ctxD, orgUnitID, request.KeepStorage)
	}
	return m.DeleteProject(ctxD, orgUnitID, request.KeepStorage)
}

// DeleteOrganization delete an organization with the id
func (m *PMCManager) DeleteOrganization(
	ctxD *internalapi.CtxData,
	id types.UUID,
	keepStorage bool,
) (reply *pbcommon.SuccessResponse, err error) {
	// freeze the organization
	if err := m.pmcDBModel.UpdateOrganizationStatus(
		id,
		apicommon.FROZEN,
		[]string{apicommon.ACTIVE, apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := "the organization does not exist or is in status that cannot be deleted"
			ctxD.Logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure,
				i18n.T(ctxD.Lang, i18n.OrganizationCannotBeDeleted.ID))
		}
		errMsg := fmt.Sprintf("failed on freeze organization %v DB operations: %s", id, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	// query if there is projects under the organization
	_, total, err := m.pmDBModel.GetProjectList(
		&api.ProjectQuery{
			OrganizationID: id,
			Paging:         types.Paging{PageSize: 1, Page: 1},
		})
	if err != nil {
		errMsg := fmt.Sprintf("failed to query projects in organization %v: %s", id, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	} else if total > 0 {
		errMsg := fmt.Sprintf("the organization %v has %d projects and cannot be deleted", id, total)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteOrganizationWithProjects,
			i18n.T(ctxD.Lang, i18n.NonEmptyOrganizationCannotBeDeleted.ID))
	}

	// update status to "deleting", then do async delete
	err = m.pmcDBModel.UpdateOrganization(id,
		map[dbmodel.OrgUnitCommonColumn]interface{}{
			dbmodel.OrgUnitStatus:       apicommon.DELETING,
			dbmodel.KeepStorageOnDelete: keepStorage,
		}, false)
	if err != nil {
		errMsg := fmt.Sprintf("failed on update organization status DB operations, detail: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	// put the organization to list to do async deleting
	m.orgUnitsDelHandler.AddOrgUnitDelItem(types.OrganizationLevel, id, keepStorage)

	// update organization related kept-storage flag
	err = m.updateOrgUnitRelatedKeepStorageToFalse(types.OrganizationLevel, id)
	if err != nil {
		errMsg := fmt.Sprintf("failed on update organization members' and projects' kept-storage DB operations, "+
			"detail: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	return &pbcommon.SuccessResponse{}, nil
}

// DeleteProject delete a project with the id
func (m *PMCManager) DeleteProject(
	ctxD *internalapi.CtxData,
	id types.UUID,
	keepStorage bool,
) (reply *pbcommon.SuccessResponse, err error) {
	if err := m.pmcDBModel.UpdateProjectStatus(
		id,
		apicommon.FROZEN,
		[]string{apicommon.ACTIVE, apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("the project %v does not exist or is in status that cannot be deleted", id)
			ctxD.Logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure,
				i18n.T(ctxD.Lang, i18n.ProjectCannotBeDeleted.ID))
		}

		errMsg := fmt.Sprintf("failed on freeze project %v DB operations: %s", id, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	// call JM to check if there is active jobs
	numActiveJob, err := m.GetActiveJobInOrgUnit(ctxD.Ctx, types.ProjectLevel, id)
	if err != nil {
		errMsg := fmt.Sprintf("failed to query active jobs in project %v: %s", id, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteProject,
			i18n.TWithData(ctxD.Lang, i18n.FailQueryJobsInProject.ID,
				map[string]interface{}{
					"err": err.Error(),
				}))
	}
	if numActiveJob > 0 {
		errMsg := fmt.Sprintf("there are %d active jobs in project %v", numActiveJob, id)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteProjectWithActiveJob,
			i18n.T(ctxD.Lang, i18n.ProjectWithActiveJobsCannotBeDeleted.ID))
	}

	// update status to "deleting", then do async delete
	err = m.pmcDBModel.UpdateProject(id,
		map[dbmodel.OrgUnitCommonColumn]interface{}{
			dbmodel.OrgUnitStatus:       apicommon.DELETING,
			dbmodel.KeepStorageOnDelete: keepStorage,
		}, false, false)
	if err != nil {
		errMsg := fmt.Sprintf("failed on update project status DB operations, detail: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	// put the project into list to do async deleting
	m.orgUnitsDelHandler.AddOrgUnitDelItem(types.ProjectLevel, id, keepStorage)

	// update organization related kept-storage flag
	err = m.updateOrgUnitRelatedKeepStorageToFalse(types.ProjectLevel, id)
	if err != nil {
		errMsg := fmt.Sprintf("failed on update project members' kept-storage DB operations, detail: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	return &pbcommon.SuccessResponse{}, nil
}

// AddMembers add new members with roles into organization or project
func (m *PMCManager) AddMembers(ctx context.Context, request *pbcenter.ManageMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	failedUserIDs := make([]int64, 0, len(request.MemberRolesList))
	addMemberParam := &dbmodel.AddMemberParam{}
	orgUnitType := types.ProjectLevel
	var parentOrgUnit *internalapi.OrgUnit
	if request.OrgUnitType == api.OrgUnitTypeOrganizations {
		orgUnitType = types.OrganizationLevel
	} else {
		// get project's organization
		ancestorOrgUnits, err := internalapi.GetAncestorOrgUnits(m.pmDBModel.GetDB(), &internalapi.OrgUnit{
			Type: types.ProjectLevel,
			ID:   orgUnitID,
		})
		if err != nil {
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err))
		}
		// need to check member's status in ancestor org-unit for add
		addMemberParam = &dbmodel.AddMemberParam{
			AncestorOrgUnits: ancestorOrgUnits,
			MemberStatus:     []string{apicommon.ACTIVE},
		}
		parentOrgUnit = ancestorOrgUnits[0]
	}

	var err error
	containUserErr := false
	orgUnit := &internalapi.OrgUnit{
		Type: orgUnitType,
		ID:   orgUnitID,
	}
	// add members one by one and record the failed users
	for _, member := range request.MemberRolesList {
		var hasUserErr bool
		hasUserErr, err = m.validateBeforeAddMember(orgUnit, parentOrgUnit, member.UserId)
		if err != nil {
			ctxD.Logger.Errorf("failed to validate before add member: %v", err)
			failedUserIDs = append(failedUserIDs, member.UserId)
			if hasUserErr {
				containUserErr = true
			}
			continue
		}

		addMemberParam.UserID = member.UserId
		if err = m.pmcDBModel.AddMember(orgUnitType, orgUnitID, member, addMemberParam); err != nil {
			ctxD.Logger.Errorf("failed to add user %d into %s %v with roles %v: %s",
				member.UserId, orgUnitType, orgUnitID, member.RoleIdList, err)
			failedUserIDs = append(failedUserIDs, member.UserId)
			if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
				containUserErr = true
			}
		}
	}
	if len(failedUserIDs) > 0 {
		return nil, generateErrorForBatchUserOperations(ctxD, len(request.MemberRolesList), failedUserIDs,
			containUserErr,
			apicommon.AddMemberOperation)
	}

	if orgUnitType == types.OrganizationLevel {
		return &pbcommon.SuccessResponse{}, nil
	}

	// Call QM to add user's storage quota, currently only one user is supported
	if parentOrgUnit == nil {
		ctxD.Logger.Error("parentOrgUnit is nil")

		return nil, errorrpc.NewRPCError(codes.UnknownInternalError,
			i18n.T(ctxD.Lang, i18n.InternalServerErr.ID))
	}
	addMemberInfo := request.MemberRolesList[0]
	_, rpcErr := m.qmcClient.SaveUserStorageQuota(ctx, &pbqm.UserStorageQuotaRequest{
		Header:           request.Header,
		UserStorageQuota: buildUserStorageQuota(request, parentOrgUnit.ID.String()),
	})
	if rpcErr != nil {
		ctxD.Logger.Errorf("failed to create storage quota for newly added member %d in %s %v: %s",
			addMemberInfo.UserId,
			request.OrgUnitType,
			request.OrgUnitId,
			rpcErr)
		m.rollBackAddedMember(addMemberInfo.UserId, orgUnitType, orgUnitID)
		return nil, rpcErr
	}

	return &pbcommon.SuccessResponse{}, nil
}

// RemoveMembers remove members from organization or project
func (m *PMCManager) RemoveMembers(ctx context.Context, request *pbcenter.ManageMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	orgUnitType := types.ProjectLevel
	if request.OrgUnitType == api.OrgUnitTypeOrganizations {
		orgUnitType = types.OrganizationLevel
	}

	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	failedUserIDs := make([]int64, 0, len(request.MemberRolesList))
	containUserErr := false
	// allow removing the member only when member's status is in active / frozen status
	updateMemberParam := &dbmodel.UpdMemberParam{
		OrgUnitType: orgUnitType,
		OrgUnitID:   orgUnitID,
		Status:      []string{apicommon.ACTIVE, apicommon.FROZEN},
		IsNotOwner:  true,
	}
	// for organization / project member update, need update "status" and "keep_storage_on_delete"
	updateColNames := []dbmodel.MemberColumn{dbmodel.Status}
	var updateColValues []interface{}
	updateColValues = append(updateColValues, apicommon.DELETING)
	if request.KeepStorage {
		updateColNames = append(updateColNames, dbmodel.KeepStorage)
		updateColValues = append(updateColValues, true)
	}
	var err error
	for _, member := range request.MemberRolesList {
		var hasUserErr bool
		hasUserErr, err = m.validateBeforeRemoveMember(&internalapi.OrgUnit{
			Type: orgUnitType,
			ID:   orgUnitID,
		}, member.UserId)
		if err != nil {
			ctxD.Logger.Errorf("failed to validate before removing member: %v", err)
			failedUserIDs = append(failedUserIDs, member.UserId)
			if hasUserErr {
				containUserErr = true
			}
			continue
		}

		updateMemberParam.UserID = member.UserId
		if err = m.pmcDBModel.UpdateMember(updateMemberParam, updateColNames, updateColValues, false); err != nil {
			failedUserIDs = append(failedUserIDs, member.UserId)
			ctxD.Logger.Errorf("failed to remove user %d from %s %v: %s",
				member.UserId, orgUnitType, orgUnitID, err)
			if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
				containUserErr = true
			}
		} else {
			// put the member to list to do async deleting
			m.orgUnitsDelHandler.AddOrgMemberDelItem(orgUnitType, orgUnitID, member.UserId, request.KeepStorage)

			err = m.updateUserRelatedKeepStorage(orgUnitType, orgUnitID, member.UserId)
			if err != nil {
				errMsg := fmt.Sprintf("failed to update user %d keep storage flag in related org-units of %s %v: %s",
					member.UserId, orgUnitType, orgUnitID, err.Error())
				ctxD.Logger.Errorf(errMsg)
			}
		}
	}
	if len(failedUserIDs) > 0 {
		return nil, generateErrorForBatchUserOperations(ctxD,
			len(request.MemberRolesList),
			failedUserIDs,
			containUserErr,
			apicommon.RemoveMemberOperation)
	}

	return &pbcommon.SuccessResponse{}, nil
}

// validateBeforeRemoveMember validate the user can be removed from orgUnit or not
// return values:
//   - containUserErr: whether the error is user caused error, when it is true, the returned "err" won't be nil
func (m *PMCManager) validateBeforeRemoveMember(
	orgUnit *internalapi.OrgUnit,
	userID int64,
) (containUserErr bool, err error) {
	// only removing member from organization need to check the ownership in underlying projects
	if orgUnit.Type == types.OrganizationLevel {
		var hasOwner bool
		hasOwner, err = internalapi.HasOwnerOfOrgUnit(m.pmDBModel.GetDB(),
			[]int64{userID}, *orgUnit, true)
		if err != nil {
			return false, err
		}
		if hasOwner {
			containUserErr = true
			return containUserErr, fmt.Errorf("user %d is owner of orgUnit %s %v or its descendants",
				userID, orgUnit.Type, orgUnit.ID)
		}
	}
	return false, nil
}

// UpdateMember update a member's role in organization or project
func (m *PMCManager) UpdateMember(ctx context.Context, request *pbcenter.ManageMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	memberRole := request.MemberRolesList[0]
	if len(memberRole.RoleIdList) > 1 {
		slices.Sort(memberRole.RoleIdList)
		slices.Compact(memberRole.RoleIdList)
	}

	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	orgUnitType := types.ProjectLevel
	if request.OrgUnitType == api.OrgUnitTypeOrganizations {
		orgUnitType = types.OrganizationLevel
	}

	if err := m.pmcDBModel.UpdateMemberRole(orgUnitType, orgUnitID, memberRole.UserId, memberRole.RoleIdList); err != nil {
		ctxD.Logger.Errorf("failed to update member role: %s", err)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorrpc.NewRPCError(codes.NoMemberFound,
				i18n.TWithData(request.Header.AcceptLanguage,
					i18n.InvalidMemberID.ID,
					map[string]interface{}{
						"id": memberRole.UserId,
					}))
		}
		if errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
			return nil, errorrpc.NewRPCError(codes.InvalidParams,
				i18n.TWithData(request.Header.AcceptLanguage,
					i18n.InvalidParams.ID,
					map[string]interface{}{
						"err": err.Error(),
					}))
		}

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	if orgUnitType == types.OrganizationLevel {
		return &pbcommon.SuccessResponse{}, nil
	}

	// get project's organization
	ancestorOrgUnits, err := internalapi.GetAncestorOrgUnits(m.pmDBModel.GetDB(), &internalapi.OrgUnit{
		Type: types.ProjectLevel,
		ID:   orgUnitID,
	})
	if err != nil {
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	// if failed on quota update, returns related failure but do not rollback the updated roles anymore
	_, err = m.qmcClient.SaveUserStorageQuota(ctx, &pbqm.UserStorageQuotaRequest{
		Header:           request.Header,
		UserStorageQuota: buildUserStorageQuota(request, ancestorOrgUnits[0].ID.String()),
	})
	if err != nil {
		ctxD.Logger.Errorf("failed to update storage quota for updated member %d in %s %v: %s",
			memberRole.UserId,
			request.OrgUnitType,
			request.OrgUnitId,
			err)

		return nil, err
	}

	return &pbcommon.SuccessResponse{}, nil
}

// Freeze organization or project or queue
func (m *PMCManager) Freeze(ctx context.Context, request *pb.FreezeUnFreezeRequest) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	ctxD.Logger.Debugf("start freeze %s %v", request.OrgUnitType, request.OrgUnitId)

	var err error
	var i18nMsgID string
	switch request.OrgUnitType {
	case types.OrganizationLevel:
		err = m.pmcDBModel.UpdateOrganizationStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.FROZEN,
			[]string{apicommon.ACTIVE, apicommon.FROZEN})
		i18nMsgID = i18n.OrganizationCannotBeFrozen.ID
	case types.ProjectLevel:
		err = m.pmcDBModel.UpdateProjectStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.FROZEN,
			[]string{apicommon.ACTIVE, apicommon.FROZEN})
		i18nMsgID = i18n.ProjectCannotBeFrozen.ID
	case types.QueueLevel:
		err = m.pmcDBModel.UpdateQueueStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.FROZEN,
			[]string{apicommon.ACTIVE, apicommon.FROZEN})
		i18nMsgID = i18n.QueueCannotBeFrozen.ID
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("the %s %v does not exist or is in status that cannot be frozen",
				request.OrgUnitType, request.OrgUnitId)
			ctxD.Logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailFreezeOnStatusFailure,
				i18n.T(request.Header.AcceptLanguage, i18nMsgID))
		}
		errMsg := fmt.Sprintf("failed on freeze %s %v DB operations: %s", request.OrgUnitType, request.OrgUnitId, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	return &pbcommon.SuccessResponse{}, nil
}

// Unfreeze organization or project or queue
func (m *PMCManager) Unfreeze(
	ctx context.Context,
	request *pb.FreezeUnFreezeRequest,
) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	ctxD.Logger.Debugf("start unfreeze %s %v", request.OrgUnitType, request.OrgUnitId)

	var err error
	var i18nMsgID string
	switch request.OrgUnitType {
	case types.OrganizationLevel:
		err = m.pmcDBModel.UpdateOrganizationStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.ACTIVE,
			[]string{apicommon.FROZEN})
		i18nMsgID = i18n.OrganizationCannotBeUnfrozen.ID
	case types.ProjectLevel:
		err = m.pmcDBModel.UpdateProjectStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.ACTIVE,
			[]string{apicommon.FROZEN})
		i18nMsgID = i18n.ProjectCannotBeUnfrozen.ID
	case types.QueueLevel:
		err = m.pmcDBModel.UpdateQueueStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.ACTIVE,
			[]string{apicommon.FROZEN})
		i18nMsgID = i18n.QueueCannotBeUnfrozen.ID
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("the %s %v does not exist or is in status that cannot be unfrozen",
				request.OrgUnitType, request.OrgUnitId)
			ctxD.Logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailUnFreezeOnStatusFailure,
				i18n.T(request.Header.AcceptLanguage, i18nMsgID))
		}
		errMsg := fmt.Sprintf("failed on unfreeze %s %v DB operations: %s", request.OrgUnitType, request.OrgUnitId, err)
		ctxD.Logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}
	return &pbcommon.SuccessResponse{}, nil
}

// UpdateOrgUnit update an organization or project
func (m *PMCManager) UpdateOrgUnit(
	ctx context.Context,
	request *pbcenter.UpdateOrgUnitRequest,
) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	ctxD.Logger.Debugf("start update %s %v", request.OrgUnitType, request.OrgUnitId)

	var err error
	var projectSnapshot *api.Project

	updatedColumns := map[dbmodel.OrgUnitCommonColumn]interface{}{
		dbmodel.Owner:       request.OwnerId,
		dbmodel.Description: request.Description,
	}
	orgUnit := internalapi.OrgUnit{
		Type: types.ProjectLevel,
		ID:   types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
	}
	isOwnerAnOldMember := true
	switch request.OrgUnitType {
	case api.OrgUnitTypeOrganizations:
		err = m.pmcDBModel.UpdateOrganization(types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			updatedColumns, false)
	case api.OrgUnitTypeProjects:
		isOwnerAnOldMember, err = internalapi.IsMemberOfOrgUnit(m.pmDBModel.GetDB(), request.OwnerId, orgUnit)
		if err != nil {
			ctxD.Logger.Errorf("failed on query owner %d membership with project %v", request.OwnerId, orgUnit.ID)
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err))
		}
		if !isOwnerAnOldMember {
			// get project's snapshot before update, in case needs roll back later
			projects, _, err := m.pmDBModel.GetProjects(&api.QueryOrgUnitsParam{
				IDs: []types.UUID{orgUnit.ID},
			})
			if err != nil || len(projects) == 0 {
				return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
					internalapi.GetDBOpFailI18nMsg(ctxD, err))
			}
			projectSnapshot = projects[0]
		}
		err = m.pmcDBModel.UpdateProject(orgUnit.ID,
			updatedColumns, false, false)
	}
	if err != nil {
		if errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
			return nil, errorrpc.NewRPCError(codes.InvalidParams,
				i18n.TWithData(request.Header.AcceptLanguage,
					i18n.InvalidParams.ID,
					map[string]interface{}{
						"err": err.Error(),
					}))
		}

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	if !isOwnerAnOldMember {
		// the new owner is a new member in the project, need to create storage quota item
		ancestorOrgUnits, err := internalapi.GetAncestorOrgUnits(m.pmDBModel.GetDB(), &orgUnit)
		if err != nil {
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err))
		}

		_, rpcErr := m.qmcClient.SaveUserStorageQuota(ctx, &pbqm.UserStorageQuotaRequest{
			Header: request.Header,
			UserStorageQuota: &pbqm.UserStorageQuota{
				UserId:                     request.OwnerId,
				DevelopmentStorageQuotaGib: 0,
				AssetStorageQuotaGib:       0,
				ProjectId:                  orgUnit.ID.String(),
				OrganizationId:             ancestorOrgUnits[0].ID.String(),
			},
		})
		if rpcErr != nil {
			ctxD.Logger.Errorf("failed to add storage quota for new owner %d of project %v: %s",
				request.OwnerId, orgUnit.ID, rpcErr)

			m.rollBackUpdatedProject(ctxD.Logger, projectSnapshot)
			return nil, rpcErr
		}
	}

	return &pbcommon.SuccessResponse{}, nil
}

// DeleteOrgUnitStorageQuota delete an organization or project's storage quota
// This API is only for handling deleted items
func (m *PMCManager) DeleteOrgUnitStorageQuota(
	ctx context.Context,
	request *pbcenter.DeleteStorageKeptRequest,
) (response *pbcommon.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	// call QM to delete the storage quota firstly
	deleteReq := &pbcommon.DeleteWithScopeRequest{
		Header:    request.Header,
		ScopeType: GetPbScopeType(types.GetScopeTypeFromString(request.Type)),
		ScopeId:   request.Id,
	}
	err = m.DelScopedQuotaOrgUnit(ctx, deleteReq, true, false)
	if err != nil {
		ctxD.Logger.Errorf("failed to delete storage quota of org-unit %s:%v, err: %s",
			request.Type, request.Id, err)
		i18nMsgID := i18n.FailDeleteOrganizationStorageQuota.ID
		if request.Type == types.ProjectLevel {
			i18nMsgID = i18n.FailDeleteProjectStorageQuota.ID
		}
		return nil, errorrpc.NewRPCError(codes.FailDeleteStorageQuota,
			i18n.T(ctxD.Lang, i18nMsgID))
	}

	// update storage-kept to false
	orgUnitID := types.MustParseUUID(request.Id)
	updateColumns := map[dbmodel.OrgUnitCommonColumn]interface{}{
		dbmodel.KeepStorageOnDelete: false,
	}

	if request.Type == types.OrganizationLevel {
		err = m.pmcDBModel.UpdateOrganization(orgUnitID, updateColumns, true)
	} else {
		err = m.pmcDBModel.UpdateProject(orgUnitID, updateColumns, true, false)
	}
	if err != nil {
		errMsg := fmt.Sprintf("failed on update %s columns DB operations: %s", dbmodel.KeepStorageOnDelete, err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	return &pbcommon.SuccessResponse{}, nil
}

// DeleteMemberStorageQuota delete a member's storage quota in project or all projects under organization
// This API is only for handling deleted items
func (m *PMCManager) DeleteMemberStorageQuota(
	ctx context.Context,
	request *pbcenter.DeleteStorageKeptRequest,
) (response *pbcommon.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	// call QM to delete the user's storage quota firstly
	memberID, _ := strconv.ParseInt(request.Id, 10, 64)
	_, err = m.qmcClient.DeleteQuota(ctx, &pbqmc.DeleteQuotaRequest{
		Header: request.Header,
		EntityOrUserInfo: &pbqmc.DeleteQuotaRequest_UserInfo{
			UserInfo: &pbqmc.DeleteUserStorageInfo{
				UserId:         memberID,
				ProjectId:      request.ProjectId,
				OrganizationId: request.OrganizationId,
			},
		},
		EntityType:         "user",
		DeleteStorageQuota: true,
	})
	if err != nil {
		ctxD.Logger.Errorf("failed to delete storage quota of user %d, projectID %s, organizatinoID %s, err: %s",
			memberID, request.ProjectId, request.OrganizationId, err)
		return nil, errorrpc.NewRPCError(codes.FailDeleteStorageQuota,
			i18n.TWithData(ctxD.Lang, i18n.FailDeleteMemberStorageQuota.ID,
				map[string]interface{}{
					"id": memberID,
				}))
	}

	// update storage-kept to false
	orgUnitType := types.ProjectLevel
	orgUnitID := types.MustParseUUIDContainEmptyStr(request.ProjectId)
	if request.ProjectId == "" {
		orgUnitType = types.OrganizationLevel
		orgUnitID = types.MustParseUUIDContainEmptyStr(request.OrganizationId)
	}

	err = m.updateMemberKeepStorageFlagToFalse(orgUnitType, orgUnitID, memberID)
	if err != nil {
		ctxD.Logger.Errorf("failed to remove user %d storage quota from %s %v: %s",
			memberID, orgUnitType, orgUnitID, err)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err))
	}

	return &pbcommon.SuccessResponse{}, nil
}

// updateMemberKeepStorageFlagToFalse update the memberID's keepStorage flag in the org-unit to "false", including both
// deleted and not-deleted items
func (m *PMCManager) updateMemberKeepStorageFlagToFalse(
	orgUnitType string,
	orgUnitID types.UUID,
	memberID int64,
) error {
	updateMemberParam := &dbmodel.UpdMemberParam{
		OrgUnitType: orgUnitType,
		OrgUnitID:   orgUnitID,
		UserID:      memberID,
		IsNotOwner:  false,
	}
	updateColNames := []dbmodel.MemberColumn{dbmodel.KeepStorage}
	var updateColValues []interface{}
	updateColValues = append(updateColValues, false)
	if err := m.pmcDBModel.UpdateMember(updateMemberParam, updateColNames, updateColValues, false); err != nil {
		return err
	}
	if err := m.pmcDBModel.UpdateMember(updateMemberParam, updateColNames, updateColValues, true); err != nil {
		return err
	}

	return nil
}

// updateOrgUnitRelatedKeepStorageToFalse update the organization / project related kept storage to false
// For organization type, update following items if there is "true" kept-storage flag:
//   - update organization's deleted members' kept storage flag to "false"
//   - update its deleted projects' kept storage flag to "false"
//   - update its deleted projects' deleted members' kept storage flag to "false"
//
// For project's type, update following items if there is "true" kept-storage flag:
//   - update its deleted members' kept storage flag to "false"
func (m *PMCManager) updateOrgUnitRelatedKeepStorageToFalse(orgUnitType string, orgUnitID types.UUID) error {
	if orgUnitType != types.OrganizationLevel && orgUnitType != types.ProjectLevel {
		return nil
	}
	err := m.updateMemberKeepStorageFlagToFalse(orgUnitType, orgUnitID, 0)
	if err != nil {
		return fmt.Errorf("failed on update all members' keep storage flag with %s %v DB operations: %w",
			orgUnitType, orgUnitID, err)
	}

	if orgUnitType == types.OrganizationLevel {
		var projectIDs []types.UUID
		projectIDs, err = m.pmDBModel.GetProjectsInOrg(context.Background(),
			orgUnitID, true)
		if err != nil {
			return fmt.Errorf("failed on get projects in organization %v DB operations: %s",
				orgUnitID, err.Error())
		}

		// update user's keepStorage in all projects under the organization to "false"
		for _, projectID := range projectIDs {
			err = m.updateMemberKeepStorageFlagToFalse(types.ProjectLevel, projectID, 0)
			if err != nil {
				return fmt.Errorf("failed on update all members' keep storage flag with project %v DB operations: %w",
					orgUnitID, err)
			}

			updateColumns := map[dbmodel.OrgUnitCommonColumn]interface{}{
				dbmodel.KeepStorageOnDelete: false,
			}
			err = m.pmcDBModel.UpdateProject(projectID, updateColumns, true, false)
			if err != nil {
				return fmt.Errorf(
					"failed on update project %v keep storage flag DB operations: %s",
					projectID,
					err.Error(),
				)
			}
		}

	}
	return nil
}

// updateUserRelatedKeepStorage when a user's or organization member's kept storage is cleaned up,
// update its related items' kept storage if there is.
//
// For user's kept-storage clean up, update following items if there is "true" kept-storage flag:
//   - update the user's kept storage flag in all peers' to "false"
//
// For organization member's  kept-storage clean up, update following items if there is "true" kept-storage flag:
//   - update this member's kept storage flag in sub-projects to "false"
func (m *PMCManager) updateUserRelatedKeepStorage(orgUnitType string, orgUnitID types.UUID, userID int64) error {
	if orgUnitType != types.OrganizationLevel && orgUnitType != types.PlatformLevel {
		return nil
	}

	if orgUnitType == types.PlatformLevel {
		err := m.updateMemberKeepStorageFlagToFalse("", types.UUID{}, userID)
		if err != nil {
			return fmt.Errorf("failed on update user %d keep storage flag DB operations: %w",
				userID, err)
		}
	} else {
		projectIDs, err := m.pmDBModel.GetProjectsInOrg(context.Background(),
			orgUnitID, true)
		if err != nil {
			return fmt.Errorf("failed on get projects in organization %v DB operations: %s",
				orgUnitID, err.Error())
		}

		for _, projectID := range projectIDs {
			err = m.updateMemberKeepStorageFlagToFalse(types.ProjectLevel, projectID, userID)
			if err != nil {
				return fmt.Errorf("failed on update user %d keep storage flag with project %v DB operations: %w",
					userID, orgUnitID, err)
			}
		}
	}
	return nil
}

func (m *PMCManager) validateNoKeptStorage(
	orgUnitType string,
	orgUnitID types.UUID,
	userID int64,
) (bool, error) {
	_, total, err := m.pmDBModel.GetMemberRelations(&api.QueryMemberRelationParam{
		Paging:              types.NewNoPaging(),
		KeepStorageOnDelete: true,
		MemberDeleted:       true,
		PeerIDs:             []types.UUID{orgUnitID},
		UserIDs:             []int64{userID},
	})
	if err != nil {
		return true, fmt.Errorf("failed to query user %d with %s %v member relations DB operations: %w",
			userID, orgUnitType, orgUnitID, err)
	}
	if total > 0 {
		return false, fmt.Errorf("the user %d still has kept storage in %s %v",
			userID, orgUnitType, orgUnitID)
	}
	return true, nil
}

func (m *PMCManager) validateRolesInParent(
	parentOrgUnit *internalapi.OrgUnit,
	userID int64,
	rolesInParent []int64,
) (bool, error) {
	queryParam := &api.UserInOrgUnitQuery{
		Paging:      types.NewNoPaging(),
		OrgUnitID:   parentOrgUnit.ID,
		UserAsRoles: rolesInParent,
	}
	var total int64
	var err error
	if parentOrgUnit.Type == types.OrganizationLevel {
		_, total, err = m.pmDBModel.GetUserLocatedOrganizations(
			userID, queryParam, false)
	} else if parentOrgUnit.Type == types.ProjectLevel {
		var userProjects []*api.UserProject
		userProjects, err = m.pmDBModel.GetUserLocatedProjects(
			userID, queryParam, false)
		total = int64(len(userProjects))
	}

	if err != nil {
		return true, fmt.Errorf("fail to query user %d located org-units DB operations: %w", userID, err)
	}
	if total == 0 {
		return false, fmt.Errorf(
			"user %d is not with expected roles %v in %s %v",
			userID,
			rolesInParent,
			parentOrgUnit.Type,
			parentOrgUnit.ID,
		)
	}
	return true, nil
}

// validateBeforeAddMember validate the user can be add into orgUnit or not
// return values:
//   - containUserErr: whether the error is user caused error, when it is true, the returned "err" won't be nil
func (m *PMCManager) validateBeforeAddMember(
	orgUnit *internalapi.OrgUnit,
	parentOrgUnit *internalapi.OrgUnit,
	userID int64,
) (containUserErr bool, err error) {
	if orgUnit.Type != types.OrganizationLevel && parentOrgUnit == nil {
		return false, fmt.Errorf("unexpected error: the parent of %s %v is nil", orgUnit.Type, orgUnit.ID)
	}
	if orgUnit.Type != types.OrganizationLevel {
		// check if the user is not a pure analyst in parent level
		var rolesSatisfy bool
		var expectRolesInParent []int64
		if orgUnit.Type == types.ProjectLevel {
			expectRolesInParent = []int64{
				// do not allow adding the user when the user is only an analyst in upper level
				apicommon.RoleIDMap[apicommon.OrganizationRoleAdmin],
				apicommon.RoleIDMap[apicommon.OrganizationRoleUser],
			}
		} else {
			expectRolesInParent = []int64{
				// do not allow adding the user when the user is only an analyst in upper level
				apicommon.RoleIDMap[apicommon.ProjectRoleAdmin],
				apicommon.RoleIDMap[apicommon.ProjectRoleUser],
			}
		}
		rolesSatisfy, err = m.validateRolesInParent(parentOrgUnit, userID, expectRolesInParent)
		if !rolesSatisfy {
			containUserErr = true
			err = fmt.Errorf("failed to add user %d into %s %v: %w",
				userID, orgUnit.Type, orgUnit.ID, err)
		}
		if err != nil {
			return containUserErr, err
		}
	}
	if orgUnit.Type == types.OrganizationLevel && internaliam.IsServiceUser(userID, "") {
		containUserErr = true
		return containUserErr, fmt.Errorf("service user cannot be added into orgunit")
	}

	if orgUnit.Type != types.QueueLevel {
		// check if the user has kept storage
		noKeptStorage, err := m.validateNoKeptStorage(orgUnit.Type, orgUnit.ID, userID)
		if !noKeptStorage {
			containUserErr = true
		}
		if err != nil {
			return containUserErr, err
		}
	}

	return false, nil
}

func (m *PMCManager) rollBackAddedMember(userID int64, orgUnitType string, orgUnitID types.UUID) {
	retryCount := 0
	for retryCount < 3 {
		err := m.pmcDBModel.RemoveMember(userID, orgUnitType, []types.UUID{orgUnitID})
		if err == nil {
			break
		}
		retryCount++
		time.Sleep(time.Millisecond * 100)
	}
	if retryCount == 3 {
		m.orgUnitsDelHandler.AddOrgMemberDelItem(
			orgUnitType,
			orgUnitID,
			userID, false)
	}
	return
}

func generateErrorForBatchUserOperations(
	ctxD *internalapi.CtxData,
	requestedUserNum int,
	failedUserIDs []int64,
	containUserErr bool,
	operation string,
) error {
	var errMsg string
	var rpcErrCode codes.ErrorCode

	switch operation {
	case apicommon.AddMemberOperation:
		switch containUserErr {
		case true:
			if len(failedUserIDs) == requestedUserNum {
				rpcErrCode = codes.FailAddAllMembers
			} else {
				rpcErrCode = codes.FailAddSomeMembers
			}
			errMsg = i18n.TWithData(ctxD.Lang, i18n.FailAddMembers.ID,
				map[string]interface{}{
					"ids": failedUserIDs,
				})
		case false:
			rpcErrCode = codes.FailOnDBOperations
			errMsg = i18n.TWithData(ctxD.Lang, i18n.FailAddMembersOnDBFail.ID,
				map[string]interface{}{
					"ids": failedUserIDs,
				})
		}

	case apicommon.RemoveMemberOperation:
		switch containUserErr {
		case true:
			if len(failedUserIDs) == requestedUserNum {
				rpcErrCode = codes.FailRemoveAllMembers
			} else {
				rpcErrCode = codes.FailRemoveSomeMembers
			}
			errMsg = i18n.TWithData(ctxD.Lang, i18n.FailRemoveMembers.ID,
				map[string]interface{}{
					"ids": failedUserIDs,
				})
		case false:
			rpcErrCode = codes.FailOnDBOperations
			errMsg = i18n.TWithData(ctxD.Lang, i18n.FailRemoveMembersOnDBFail.ID,
				map[string]interface{}{
					"ids": failedUserIDs,
				})
		}
	}

	return errorrpc.NewRPCError(rpcErrCode, errMsg)
}

// DeleteUserFromAllOrgUnits delete the user asynchronously
func (m *PMCManager) DeleteUserFromAllOrgUnits(ctx context.Context, request *pb.DeleteUserRequest) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, m.pmDBModel.GetDB())

	ctxD.Logger.Infof("start delete user %d from all org-units", request.UserId)
	m.orgUnitsDelHandler.AddOrgMemberDelItem(types.PlatformLevel, apicommon.GetPlatformID(), request.UserId, false)

	err := m.updateUserRelatedKeepStorage(types.PlatformLevel, apicommon.GetPlatformID(), request.UserId)
	if err != nil {
		errMsg := fmt.Sprintf("failed to update user %d keep storage flag in all related org-units: %s",
			request.UserId, err.Error())
		ctxD.Logger.Errorf(errMsg)
	}
}

// rollBackUpdatedProject rollback the updated project to its snapshot 'projectSnapshot'
// Only support rollback the owner and description
func (m *PMCManager) rollBackUpdatedProject(logger *zap.SugaredLogger, projectSnapshot *api.Project) {
	retryCount := 0
	var err error
	for retryCount < 3 {
		updatedColumns := map[dbmodel.OrgUnitCommonColumn]interface{}{
			dbmodel.Owner:       projectSnapshot.Owner,
			dbmodel.Description: projectSnapshot.Description,
		}
		err = m.pmcDBModel.UpdateProject(projectSnapshot.ID,
			updatedColumns, false, true)
		if err == nil {
			break
		}
		retryCount++
		time.Sleep(time.Millisecond * 500)
	}
	if retryCount == 3 {
		logger.Fatalf("failed to rollback project %d with its snapshot after 3 retires", projectSnapshot.ID)
	}
}
