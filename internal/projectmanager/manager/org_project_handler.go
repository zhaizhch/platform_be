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
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"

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

			return nil, errorrpc.NewRPCError(codes.FailDeleteOrganizationOnStatusFailure, errMsg)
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

			return nil, errorrpc.NewRPCError(codes.FailDeleteOrganizationOnStatusFailure, errMsg)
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

			return nil, errorrpc.NewRPCError(codes.FailDeleteProjectOnStatusFailure, errMsg)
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
	orgUnitType := apicommon.Project
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		orgUnitType = apicommon.Organization
	}
	containUserErr := false
	// add members one by one and record the failed users
	for _, member := range request.MemberRolesList {
		if err := m.pmcDBModel.AddMember(orgUnitType, orgUnitID, member); err != nil {
			logger.Errorf("failed to add user %d into organization %v with roles %v: %s",
				member.UserId,
				orgUnitID,
				member.RoleIdList,
				err)
			failedUserIDs = append(failedUserIDs, member.UserId)

			if errors.Is(err, gorm.ErrDuplicatedKey) {
				containUserErr = true
			}
		}
	}

	if len(failedUserIDs) > 0 {
		// todo lxj - call QM to remove the failed users' storage quota

		// failed to add part users
		if len(failedUserIDs) != len(request.MemberRolesList) {
			if containUserErr {
				return nil, errorrpc.NewRPCError(codes.FailAddSomeMembers,
					fmt.Sprintf("failed to add following users %v: some user(s) already exist in the %s",
						failedUserIDs, orgUnitType))
			}
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				fmt.Sprintf("failed to add following users %v due to failed DB operation",
					failedUserIDs))
		}
		// failed to add all users
		if containUserErr {
			return nil, errorrpc.NewRPCError(codes.FailAddAllMembers,
				fmt.Sprintf("failed to add all users: some user(s) already exist in the %s", orgUnitType))
		}
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			"failed to add all users due to failed DB operation")
	}
	return &pbcommon.SuccessResponse{}, nil
}

// RemoveMembers remove members from organization or project
func (m *PMCManager) RemoveMembers(context.Context, *pbcenter.ManageMembersRequest) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}

// UpdateMember update a member's role in organization or project
func (m *PMCManager) UpdateMember(context.Context, *pbcenter.ManageMembersRequest) (*pbcommon.SuccessResponse, error) {
	return &pbcommon.SuccessResponse{}, nil
}
