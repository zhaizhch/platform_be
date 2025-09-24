package manager

import (
	"context"
	"errors"
	"fmt"
	"log"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	errorrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectmanager/dbmodel"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"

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
	logger := trace.GetLogger(ctx)

	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		// todo - call QM to create quota and volcano queue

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
			// todo - call QM to delete the quota and volcano queue

			logger.Errorf("failed to create organization %v: %s", organization, err)

			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return nil, errorrpc.NewRPCError(codes.FailCreateOrganization, "same organization name already existed")
			}

			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed on DB operations, detail: %s", err))
		}
		return &pbcommon.SuccessResponse{Id: organization.ID.String()}, nil

	} else {
		// todo - call QM to create quota and volcano queue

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
			// todo - call QM to delete the quota and volcano queue

			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return nil, errorrpc.NewRPCError(codes.FailCreateProject,
					fmt.Sprintf("same project name already existed in the organization %v", project.OrganizationID))
			}

			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed on DB operations, detail: %s", err))
		}

		return &pbcommon.SuccessResponse{Id: project.ID.String()}, nil
	}
}

// DeleteOrgUnit delete an organization or project
func (m *PMCManager) DeleteOrgUnit(
	ctx context.Context,
	request *pbcenter.DeleteOrgUnitRequest,
) (reply *pbcommon.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		return m.DeleteOrganization(ctx, orgUnitID)
	}
	return m.DeleteProject(ctx, orgUnitID)
}

// DeleteOrganization delete an organization with the id
func (m *PMCManager) DeleteOrganization(
	ctx context.Context,
	id types.UUID,
) (reply *pbcommon.SuccessResponse, err error) {
	logger := trace.GetLogger(ctx)

	// freeze the organization
	if err := m.pmcDBModel.UpdateOrganizationStatus(
		id,
		apicommon.FROZEN,
		[]string{apicommon.ACTIVE, apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := "the organization does not exist or is in status that cannot be deleted"
			logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		}
		errMsg := fmt.Sprintf("failed on freeze organization %v DB operations: %s", id, err)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)

	}

	// query if there is projects under the organization
	_, total, err := m.pmDBModel.GetProjectList(
		&api.ProjectQuery{
			OrganizationId: id,
			Paging:         types.Paging{PageSize: 1, Page: 1},
		})
	log.Printf("got err %v, total %d", err, total)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("failed to query projects in organization %v: %s", id, err)
			logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
		}
	} else {
		errMsg := fmt.Sprintf("the organization %v has %d projects and cannot be deleted", id, total)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteOrganizationWithProjects, errMsg)
	}

	// update status to "deleting", then do async delete
	// freeze the organization
	if err := m.pmcDBModel.UpdateOrganizationStatus(
		id,
		apicommon.DELETING,
		[]string{apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := "failed to update organization to 'deleting' status because the organization is not in frozen status"
			logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		}

		errMsg := fmt.Sprintf("failed on update organization status DB operations, detail: %s", err)
		logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}

	// todo - put the organization to list to do async deleting

	return &pbcommon.SuccessResponse{}, nil
}

// DeleteProject delete a project with the id
func (m *PMCManager) DeleteProject(ctx context.Context, id types.UUID) (reply *pbcommon.SuccessResponse, err error) {
	logger := trace.GetLogger(ctx)

	if err := m.pmcDBModel.UpdateProjectStatus(
		id,
		apicommon.FROZEN,
		[]string{apicommon.ACTIVE, apicommon.FROZEN}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("the project %v does not exist or is in status that cannot be deleted", id)
			logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		}

		errMsg := fmt.Sprintf("failed on freeze project %v DB operations: %s", id, err)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}

	// todo - call JM to query if there is running job in the project

	// todo - put the project into list to do async deleting

	return &pbcommon.SuccessResponse{}, nil
}

// AddMembers add new members with roles into organization or project
func (m *PMCManager) AddMembers(ctx context.Context, request *pbcenter.ManageMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// todo lxj - call QM to add the storage quota firstly

	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	failedUserIDs := make([]int64, 0, len(request.MemberRolesList))
	addMemberParam := &dbmodel.AddMemberParam{}
	orgUnitType := apicommon.Project
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		orgUnitType = apicommon.Organization
	} else {
		// get project's organization
		ancestorOrgUnits, err := internalapi.GetAncestorOrgUnits(m.pmDBModel.GetDB(), &internalapi.OrgUnit{
			Type: string(apicommon.Project),
			ID:   orgUnitID,
		})
		if err != nil {
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, err.Error())
		}
		// need to check member's status in ancestor org-unit for add
		addMemberParam = &dbmodel.AddMemberParam{
			AncestorOrgUnits: ancestorOrgUnits,
			MemberStatus:     []string{apicommon.ACTIVE},
		}
	}
	containUserErr := false
	// add members one by one and record the failed users
	for _, member := range request.MemberRolesList {
		addMemberParam.UserID = member.UserId
		if err := m.pmcDBModel.AddMember(orgUnitType, orgUnitID, member, addMemberParam); err != nil {
			logger.Errorf("failed to add user %d into %s %v with roles %v: %s",
				member.UserId,
				orgUnitType,
				orgUnitID,
				member.RoleIdList,
				err)
			failedUserIDs = append(failedUserIDs, member.UserId)

			if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
				containUserErr = true
			}
		}
	}

	if len(failedUserIDs) > 0 {
		// todo lxj - call QM to remove the failed users' storage quota

		// failed to add part users
		if len(failedUserIDs) != len(request.MemberRolesList) {
			if containUserErr {
				return nil, errorrpc.NewRPCError(
					codes.FailAddSomeMembers,
					fmt.Sprintf(
						"failed to add following users %v: some user(s) already exist in the %s with different roles"+
							"or users are not active in organization",
						failedUserIDs,
						orgUnitType,
					),
				)
			}
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed to add following users %v due to failed DB operation",
					failedUserIDs))
		}
		// failed to add all users
		if containUserErr {
			return nil, errorrpc.NewRPCError(codes.FailAddAllMembers,
				fmt.Sprintf("failed to add all users: some user(s) already exist in the %s with different roles, "+
					"or users are not active in organization",
					orgUnitType))
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			"failed to add all users due to failed DB operation")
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
	logger := trace.GetLogger(ctx)

	orgUnitType := apicommon.Project
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		orgUnitType = apicommon.Organization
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
	updateColValues = append(updateColValues, apicommon.FROZEN)
	if request.KeepStorage {
		updateColNames = append(updateColNames, dbmodel.KeepStorage)
		updateColValues = append(updateColValues, true)
	}
	for _, member := range request.MemberRolesList {
		updateMemberParam.UserID = member.UserId
		if err := m.pmcDBModel.UpdateMember(updateMemberParam, updateColNames, updateColValues); err != nil {
			failedUserIDs = append(failedUserIDs, member.UserId)
			logger.Errorf("failed to remove user %d from %s %v: %s",
				member.UserId, orgUnitType, orgUnitID, err)
			if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
				containUserErr = true
			}
		}
	}
	if len(failedUserIDs) > 0 {
		// failed to remove some members
		if len(failedUserIDs) != len(request.MemberRolesList) {
			if containUserErr {
				return nil, errorrpc.NewRPCError(
					codes.FailRemoveSomeMembers,
					fmt.Sprintf(
						"failed to remove following users %v: some user(s) does not exist in the %s or cannot be removed",
						failedUserIDs,
						orgUnitType,
					),
				)
			}
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed to remove following users %v due to failed DB operation",
					failedUserIDs))
		}
		// failed to remove all members
		if containUserErr {
			return nil, errorrpc.NewRPCError(
				codes.FailRemoveAllMembers,
				fmt.Sprintf(
					"failed to remove all users: some or all user(s) does not exist in the %s or cannot be removed",
					orgUnitType,
				),
			)
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			"failed to remove all users due to failed DB operation")
	}

	// todo - lxj put the user into list to do async deleting

	return &pbcommon.SuccessResponse{}, nil
}

// UpdateMember update a member's role in organization or project
func (m *PMCManager) UpdateMember(ctx context.Context, request *pbcenter.ManageMembersRequest) (
	*pbcommon.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	memberRole := request.MemberRolesList[0]
	if len(memberRole.RoleIdList) > 1 {
		slices.Sort(memberRole.RoleIdList)
		slices.Compact(memberRole.RoleIdList)
	}

	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	orgUnitType := apicommon.Project
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		orgUnitType = apicommon.Organization
	}

	if err := m.pmcDBModel.UpdateMemberRole(orgUnitType, orgUnitID, memberRole.UserId, memberRole.RoleIdList); err != nil {
		logger.Errorf("failed to update member role: %s", err)

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorrpc.NewRPCError(codes.NoMemberFound,
				fmt.Sprintf("the user %d does not exist in the %s %v",
					memberRole.UserId, orgUnitType, orgUnitID))
		}
		if errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
			return nil, errorrpc.NewRPCError(codes.InvalidParams, err.Error())
		}

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on update member role DB operations: %s", err))
	}

	// todo - lxj call QM to update user's storage quota for project member update;
	// if failed on quota update, returns related failure but do not rollback the updated roles anymore

	return &pbcommon.SuccessResponse{}, nil
}

// Freeze organization or project or queue
func (m *PMCManager) Freeze(ctx context.Context, request *pb.FreezeUnFreezeRequest) (*pbcommon.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	logger.Debug("start freeze %s %v", request.OrgUnitType, request.OrgUnitId)

	var err error
	switch request.OrgUnitType {
	case string(apicommon.Organization):
		err = m.pmcDBModel.UpdateOrganizationStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.FROZEN,
			[]string{apicommon.ACTIVE, apicommon.FROZEN})
	case string(apicommon.Project):
		err = m.pmcDBModel.UpdateProjectStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.FROZEN,
			[]string{apicommon.ACTIVE, apicommon.FROZEN})
	case string(apicommon.Queue):
		err = m.pmcDBModel.UpdateQueueStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.FROZEN,
			[]string{apicommon.ACTIVE, apicommon.FROZEN})
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("the %s %v does not exist or is in status that cannot be freezed",
				request.OrgUnitType, request.OrgUnitId)
			logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		}
		errMsg := fmt.Sprintf("failed on freeze %s %v DB operations: %s", request.OrgUnitType, request.OrgUnitId, err)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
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
	logger := trace.GetLogger(ctx)

	logger.Debug("start unfreeze %s %v", request.OrgUnitType, request.OrgUnitId)

	var err error
	switch request.OrgUnitType {
	case string(apicommon.Organization):
		err = m.pmcDBModel.UpdateOrganizationStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.ACTIVE,
			[]string{apicommon.FROZEN})
	case string(apicommon.Project):
		err = m.pmcDBModel.UpdateProjectStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.ACTIVE,
			[]string{apicommon.FROZEN})
	case string(apicommon.Queue):
		err = m.pmcDBModel.UpdateQueueStatus(
			types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			apicommon.ACTIVE,
			[]string{apicommon.FROZEN})
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("the %s %v does not exist or is in status that cannot be unfreezed",
				request.OrgUnitType, request.OrgUnitId)
			logger.Errorf(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		}
		errMsg := fmt.Sprintf("failed on unfreeze %s %v DB operations: %s", request.OrgUnitType, request.OrgUnitId, err)
		logger.Errorf(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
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
	logger := trace.GetLogger(ctx)

	logger.Debug("start update %s %v", request.OrgUnitType, request.OrgUnitId)

	var err error
	switch request.OrgUnitType {
	case api.ORG_UNIT_TYPE_ORGANIZATIONS:
		err = m.pmcDBModel.UpdateOrganization(types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			map[dbmodel.OrgUnitCommonColumn]interface{}{
				dbmodel.Owner:       request.OwnerId,
				dbmodel.Description: request.Description,
			})
	case api.ORG_UNIT_TYPE_PROJECTS:
		err = m.pmcDBModel.UpdateProject(types.MustParseUUIDContainEmptyStr(request.OrgUnitId),
			map[dbmodel.OrgUnitCommonColumn]interface{}{
				dbmodel.Owner:       request.OwnerId,
				dbmodel.Description: request.Description,
			})
	}
	if err != nil {
		if errors.Is(err, dbmodel.ErrOperationConstraintFailed) {
			return nil, errorrpc.NewRPCError(codes.InvalidParams,
				fmt.Sprintf("failed to update %s %v: %s",
					request.OrgUnitType, request.OrgUnitId, err))
		}

		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			fmt.Sprintf("failed on update %s %v DB operations: %s",
				request.OrgUnitType, request.OrgUnitId, err))
	}
	return &pbcommon.SuccessResponse{}, nil
}
