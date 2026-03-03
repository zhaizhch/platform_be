package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	errorrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iaminternal "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/api"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"
	pbqmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// PlatformPMService struct.
type PlatformPMService struct {
	server.PlatformServiceBase

	pb.ProjectServiceServer

	pmDBModel dbmodel.ProjectManagementDBModel
	redis     *redis.Client
	PMCClient pbpmc.PMCServiceClient
	QMCClient pbqmc.QuotaManagerServiceClient
}

// NewPlatformPMService  the project manager service at platform-center
func NewPlatformPMService(pmcEndpoint string, components components.PlatformComponents) (*PlatformPMService, error) {
	conn, err := grpc.NewClient(
		pmcEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, errorrpc.NewRPCErrorf(codes.ConnectError,
			"project manager controller service connect err: %v, endpoint: %v", err, pmcEndpoint)
	}

	svc := &PlatformPMService{
		PMCClient: pbpmc.NewPMCServiceClient(conn),
		QMCClient: pbqmc.NewQuotaManagerServiceClient(conn),
		redis:     components.GetRedis(),
		pmDBModel: dbmodel.NewDBModel(components.GetDB()),
	}
	svc.AddDownwardClientConn("project-manager-controller", conn)
	return svc, nil
}

// CollectMetrics just empty for now.
func (s *PlatformPMService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *PlatformPMService) AttachToServer(server *grpc.Server) {
	pb.RegisterProjectServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *PlatformPMService) ServiceName() string {
	return "PlatformPMService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *PlatformPMService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterProjectServiceHandler
}

type operationOnOrgUnit string

func (operation operationOnOrgUnit) String() string {
	return string(operation)
}

const (
	// Freeze operation "freeze"
	Freeze operationOnOrgUnit = "freeze"
	// Unfreeze operation "unfreeze"
	Unfreeze operationOnOrgUnit = "unfreeze"
	// Delete operation "delete"
	Delete operationOnOrgUnit = "delete"
	// AddMember operation "add member"
	AddMember operationOnOrgUnit = "add member"
	// RemoveMember operation "remove member"
	RemoveMember operationOnOrgUnit = "remove member"
	// ModifyMember operation "modify member"
	ModifyMember operationOnOrgUnit = "modify member"
)

func convertToOperation(in string) operationOnOrgUnit {
	switch in {
	case apicommon.AddMemberOperation:
		return AddMember
	case apicommon.ModifyMemberOperation:
		return ModifyMember
	case apicommon.RemoveMemberOperation:
		return RemoveMember
	}
	return ""
}

// CreateOrgUnit - create organization or project.
func (s *PlatformPMService) CreateOrgUnit(
	ctx context.Context,
	request *pb.CreateOrgUnitRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID))
	}

	if request.OrgUnitType == api.OrgUnitTypeProjects {
		// when creating project, must specify parentId
		if request.ParentId == "" {
			ctxD.Logger.Errorf("failed to create project due to orgnizaiton id is not specified")

			return nil, errorrpc.NewRPCError(codes.FailCreateProject,
				i18n.TWithData(ctxD.Lang, i18n.MandatoryParamNotSpecified.ID,
					map[string]interface{}{
						"param": "parent_id",
					}))
		}

		parentOrgUnit := internalapi.OrgUnit{
			Type: types.OrganizationLevel,
			ID:   types.MustParseUUID(request.ParentId),
		}
		pass, err := internalapi.IsOrgUnitActive(
			s.pmDBModel.GetDB(),
			parentOrgUnit)
		if err != nil {
			return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
		if !pass {
			errMsg := i18n.TWithData(ctxD.Lang, i18n.FailCreateProjectInInactiveOrganization.ID,
				map[string]interface{}{
					"id": request.ParentId,
				})
			ctxD.Logger.Error(errMsg)

			return nil, errorrpc.NewRPCError(codes.InactiveUserOrOrgUnit, errMsg)
		}

		err = s.validateOwnerInParent(ctxD, parentOrgUnit.Type, parentOrgUnit.ID, request.OwnerId)
		if err != nil {
			return nil, err
		}
	}

	// do permission check
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		permissionItem := &permissionItemInternal{
			UserID:           userID,
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		if request.OrgUnitType == api.OrgUnitTypeProjects {
			permissionItem.OrgUnit = &internalapi.OrgUnit{
				Type: types.OrganizationLevel,
				ID:   types.MustParseUUID(request.ParentId),
			}
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionCreateProject,
			}
			permissionItem.Operation = "create project"
		} else {
			permissionItem.OrgUnit = &internalapi.OrgUnit{
				Type: types.PlatformLevel,
				ID:   apicommon.GetPlatformID(),
			}
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionCreateOrganization,
			}
			permissionItem.Operation = "create organization"
		}

		err := verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	return s.PMCClient.CreateOrgUnit(ctx, request)
}

// UpdateOrgUnit - update an organization or a project
func (s *PlatformPMService) UpdateOrgUnit(
	ctx context.Context,
	request *pb.UpdateOrgUnitRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	orgUnitType := ConvertOrgUnitType(request.OrgUnitType)
	orgUnitID := types.MustParseUUID(request.OrgUnitId)
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		// do permission check for update meta (do not includes permission check for owner change which will be
		// covered in checkOwnerOnChange)
		permissionItem := &permissionItemInternal{
			UserID: userID,
			OrgUnit: &internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		if orgUnitType == types.ProjectLevel {
			permissionItem.Operation = "update project"
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionModifyProjectMeta,
			}
		} else {
			permissionItem.Operation = "update organization"
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionModifyOrganizationMeta,
			}
		}

		err := verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	if err := s.checkOwnerOnChange(ctxD, orgUnitType, orgUnitID, request.OwnerId, userID); err != nil {
		return nil, err
	}
	return s.PMCClient.UpdateOrgUnit(ctx, request)
}

// Freeze organization or project
func (s *PlatformPMService) Freeze(
	ctx context.Context,
	request *pb.FreezeUnFreezeRequest,
) (reply *common.SuccessResponse, err error) {
	return s.freezeUnfreeze(ctx, request, Freeze)
}

// Unfreeze organization or project
func (s *PlatformPMService) Unfreeze(
	ctx context.Context,
	request *pb.FreezeUnFreezeRequest,
) (reply *common.SuccessResponse, err error) {
	return s.freezeUnfreeze(ctx, request, Unfreeze)
}

func (s *PlatformPMService) freezeUnfreeze(
	ctx context.Context,
	request *pb.FreezeUnFreezeRequest,
	operation operationOnOrgUnit,
) (reply *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang, i18n.NonManagementModeDenied.ID))
	}

	orgUnitType := ConvertOrgUnitType(request.OrgUnitType)
	orgUnitID := types.MustParseUUID(request.OrgUnitId)

	// do permission check for freeze / unfreeze organization / project
	err = freezeUnfreezePermissionCheck(ctxD, userID, orgUnitType, orgUnitID, operation.String())
	if err != nil {
		return nil, err
	}

	status, err := s.preCheckOrgUnitStatus(ctxD,
		orgUnitType,
		orgUnitID,
		operation,
		[]string{apicommon.ACTIVE, apicommon.FROZEN},
		false)
	if err != nil {
		return nil, err
	}

	expectResultStatus := apicommon.FROZEN
	if operation == Unfreeze {
		expectResultStatus = apicommon.ACTIVE
	}
	if status == expectResultStatus {
		// it has been at expected status, do nothing
		return &common.SuccessResponse{}, nil
	}

	return s.PMCClient.FreezeUnfreeze(ctx, &pbpmc.FreezeUnFreezeRequest{
		Header:      request.Header,
		OrgUnitType: orgUnitType,
		OrgUnitId:   orgUnitID.String(),
		Operation:   operation.String(),
	})
}

func freezeUnfreezePermissionCheck(
	ctxD *internalapi.CtxData, userID int64, orgUnitType string, orgUnitID types.UUID, operation string,
) error {
	// do permission check for freeze / unfreeze organization / project
	if isGlobalAdmin(ctxD.Db, userID) {
		return nil
	}
	permissionItem := &permissionItemInternal{
		UserID:           userID,
		InManagementMode: true,
		FailOnNoneActive: false,
		Operation:        operation + " " + orgUnitType,
	}
	switch operation {
	case "freeze":
		if orgUnitType == types.ProjectLevel {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionFreezeProject,
			}
		} else {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionFreezeOrganization,
			}
		}
	case "unfreeze":
		if orgUnitType == types.ProjectLevel {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionUnfreezeProject,
			}
		} else {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionUnfreezeOrganization,
			}
		}
	}
	err := verifyPermissionOnParent(
		ctxD,
		&internalapi.OrgUnit{
			Type: orgUnitType,
			ID:   orgUnitID,
		},
		permissionItem)
	if err != nil {
		return err
	}

	return nil
}

// ManageMembers - add/delete multiple members or modify one member's role
func (s *PlatformPMService) ManageMembers(ctx context.Context, request *pb.ManageMembersRequest) (
	*common.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	orgUnitType := ConvertOrgUnitType(request.OrgUnitType)
	orgUnitID := types.MustParseUUID(request.OrgUnitId)

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		// do permission check
		permissionItem := &permissionItemInternal{
			UserID: userID,
			OrgUnit: &internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			Operation: "manage members",
			Permissions: []apicommon.PlatformPermission{
				apicommon.PermissionManageMember,
			},
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		err := verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	if err := validateMemberReq(request); err != nil {
		ctxD.Logger.Errorf("validateMemberReq fails: %s", err)
		return nil, err
	}

	var err error
	operation := convertToOperation(request.Operation)
	if request.Operation == apicommon.RemoveMemberOperation {
		_, err = s.preCheckOrgUnitStatus(
			ctxD,
			orgUnitType,
			orgUnitID,
			operation,
			[]string{apicommon.ACTIVE, apicommon.FROZEN},
			false, // there is no case to operate members of a project when its organization is deleting
		)
	} else {
		// for adding / updating member, it is only allowed on "active" status
		_, err = s.preCheckOrgUnitStatus(
			ctxD,
			orgUnitType,
			orgUnitID,
			operation,
			[]string{apicommon.ACTIVE},
			true,
		)
	}
	if err != nil {
		return nil, err
	}

	// for update, only one user is updated once, ensure the user is not the owner
	if request.Operation == apicommon.ModifyMemberOperation {
		err = s.checkForMemberUpdate(ctxD, request, orgUnitType, orgUnitID)
		if err != nil {
			return nil, err
		}
	}

	return s.PMCClient.ManageMembers(ctx, request)
}

// DeleteOrgUnit delete an organization or project
func (s *PlatformPMService) DeleteOrgUnit(
	ctx context.Context,
	request *pb.DeleteOrgUnitRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	orgUnitType := ConvertOrgUnitType(request.OrgUnitType)
	orgUnitID := types.MustParseUUID(request.OrgUnitId)

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		permissionItem := &permissionItemInternal{
			UserID:           userID,
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		if request.OrgUnitType == api.OrgUnitTypeProjects {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionDeleteProject,
			}
			permissionItem.Operation = "delete project"
		} else {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionDeleteOrganization,
			}
			permissionItem.Operation = "delete organization"
		}

		err := verifyPermissionOnParent(
			ctxD,
			&internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	// check the delete organization/project's status at API server side firstly
	_, err := s.preCheckOrgUnitStatus(
		ctxD,
		orgUnitType,
		orgUnitID,
		Delete,
		[]string{apicommon.ACTIVE, apicommon.FROZEN},
		false,
	)
	if err != nil {
		return nil, err
	}

	return s.PMCClient.DeleteOrgUnit(ctx, request)
}

// CreateQueue create a queue in the project
func (s *PlatformPMService) CreateQueue(ctx context.Context, request *pb.CreateQueueRequest) (
	*common.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		permissionItem := &permissionItemInternal{
			UserID: userID,
			OrgUnit: &internalapi.OrgUnit{
				Type: types.ProjectLevel,
				ID:   types.MustParseUUID(request.ProjectId),
			},
			Permissions: []apicommon.PlatformPermission{
				apicommon.PermissionCreateQueue,
			},
			Operation:        "create queue",
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		err := verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	// check if the project (including its ancestors) is active
	pass, err := internalapi.IsOrgUnitActive(
		s.pmDBModel.GetDB(),
		internalapi.OrgUnit{
			Type: types.ProjectLevel,
			ID:   types.MustParseUUID(request.ProjectId),
		})
	if err != nil {
		ctxD.Logger.Errorf("failed on query project's status DB operations, err: %s", err)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if !pass {
		errMsg := i18n.TWithData(ctxD.Lang,
			i18n.FailCreateQueueInInactiveProject.ID,
			map[string]interface{}{
				"id": request.ProjectId,
			})
		ctxD.Logger.Error(errMsg)

		return nil, errorrpc.NewRPCError(codes.InactiveUserOrOrgUnit, errMsg)
	}

	return s.PMCClient.CreateQueue(ctx, request)
}

// UpdateQueue update a queue's basic info
func (s *PlatformPMService) UpdateQueue(
	ctx context.Context,
	request *pb.UpdateQueueRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		permissionItem := &permissionItemInternal{
			UserID: userID,
			OrgUnit: &internalapi.OrgUnit{
				Type: types.QueueLevel,
				ID:   types.MustParseUUID(request.QueueId),
			},
			Permissions: []apicommon.PlatformPermission{
				apicommon.PermissionModifyQueue,
			},
			Operation:        "update queue",
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		err := verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	return s.PMCClient.UpdateQueue(ctx, request)
}

// ManageQueueMembers add / remove / update queue's member(s)
func (s *PlatformPMService) ManageQueueMembers(
	ctx context.Context,
	request *pb.ManageQueueMembersRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	if request.Operation == apicommon.ModifyMemberOperation &&
		len(request.MemberList) != 1 {
		errMsg := "only one member can be updated once"
		ctxD.Logger.Error(errMsg)

		return nil, errorrpc.NewRPCError(codes.InvalidParams,
			i18n.T(ctxD.Lang,
				i18n.OneMemberUpdatedOnce.ID),
		)
	}
	queueID := types.MustParseUUID(request.QueueId)

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		// do permission check
		permissionItem := &permissionItemInternal{
			UserID: userID,
			OrgUnit: &internalapi.OrgUnit{
				Type: types.QueueLevel,
				ID:   queueID,
			},
			Operation: "manage members",
			Permissions: []apicommon.PlatformPermission{
				apicommon.PermissionManageMember,
			},
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		err := verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	var err error
	operation := convertToOperation(request.Operation)
	if request.Operation == apicommon.RemoveMemberOperation {
		_, err = s.preCheckOrgUnitStatus(
			ctxD,
			types.QueueLevel,
			queueID,
			operation,
			[]string{apicommon.ACTIVE, apicommon.FROZEN},
			true,
		)
	} else {
		// for adding / updating member, it is only allowed on "active" status
		_, err = s.preCheckOrgUnitStatus(
			ctxD,
			types.QueueLevel,
			queueID,
			operation,
			[]string{apicommon.ACTIVE},
			true,
		)
	}
	if err != nil {
		return nil, err
	}

	return s.PMCClient.ManageQueueMembers(ctx, request)
}

// freezeOrUnFreezeQueue freeze or unfreeze a queue
func (s *PlatformPMService) freezeOrUnFreezeQueue(
	ctx context.Context,
	request *pb.FreezeUnFreezeQueueRequest,
	freeze bool,
) (reply *common.SuccessResponse, err error) {
	opcode := apicommon.PermissionFreezeQueue
	operation := "freeze"
	targetOperation := Freeze
	targetStat := apicommon.FROZEN
	statTransformMap := []string{apicommon.ACTIVE, apicommon.FROZEN}
	if !freeze {
		opcode = apicommon.PermissionUnfreezeQueue
		operation = "unfreeze"
		targetOperation = Unfreeze
		statTransformMap = []string{apicommon.FROZEN, apicommon.ACTIVE}
		targetStat = apicommon.ACTIVE
	}
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	queueID := types.MustParseUUID(request.QueueId)

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		permissionItem := &permissionItemInternal{
			UserID: userID,
			Permissions: []apicommon.PlatformPermission{
				opcode,
			},
			Operation:        operation + " queue",
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		err = verifyPermissionOnParent(
			ctxD,
			&internalapi.OrgUnit{
				Type: types.QueueLevel,
				ID:   queueID,
			},
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	status, err := s.preCheckOrgUnitStatus(
		ctxD,
		types.QueueLevel,
		queueID,
		targetOperation,
		statTransformMap,
		false,
	)
	if err != nil {
		return nil, err
	}
	if status == targetStat {
		// it has been at frozen/unfrozen status, do nothing
		return &common.SuccessResponse{}, nil
	}

	return s.PMCClient.FreezeUnfreeze(ctx, &pbpmc.FreezeUnFreezeRequest{
		Header:      request.Header,
		OrgUnitType: types.QueueLevel,
		OrgUnitId:   queueID.String(),
		Operation:   operation,
	})
}

// FreezeQueue freeze a queue
func (s *PlatformPMService) FreezeQueue(
	ctx context.Context,
	request *pb.FreezeUnFreezeQueueRequest,
) (reply *common.SuccessResponse, err error) {
	return s.freezeOrUnFreezeQueue(ctx, request, true)
}

// UnfreezeQueue unfreeze a queue
func (s *PlatformPMService) UnfreezeQueue(
	ctx context.Context,
	request *pb.FreezeUnFreezeQueueRequest,
) (reply *common.SuccessResponse, err error) {
	return s.freezeOrUnFreezeQueue(ctx, request, false)
}

// DeleteQueue delete a queue
func (s *PlatformPMService) DeleteQueue(
	ctx context.Context,
	request *pb.DeleteQueueRequest,
) (*common.SuccessResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	queueID := types.MustParseUUID(request.QueueId)

	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		permissionItem := &permissionItemInternal{
			UserID: userID,
			Permissions: []apicommon.PlatformPermission{
				apicommon.PermissionDeleteQueue,
			},
			Operation:        "delete queue",
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		err := verifyPermissionOnParent(
			ctxD,
			&internalapi.OrgUnit{
				Type: types.QueueLevel,
				ID:   queueID,
			},
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	// check the delete queue's status at API server side firstly
	_, err := s.preCheckOrgUnitStatus(
		ctxD,
		types.QueueLevel,
		queueID, Delete,
		[]string{apicommon.ACTIVE, apicommon.FROZEN},
		true,
	)
	if err != nil {
		return nil, err
	}

	return s.PMCClient.DeleteQueue(ctx, request)
}

// DeleteStorageKeptItem delete a storage-kept item
func (s *PlatformPMService) DeleteStorageKeptItem(
	ctx context.Context,
	request *pb.DeleteStorageKeptRequest,
) (response *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	// validate the request params
	orgUnitType, orgUnitID, err := validateDelStorageReq(request)
	if err != nil {
		return nil, err
	}

	// check permissions
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		permissionItem := &permissionItemInternal{
			UserID:           userID,
			InManagementMode: true,
			FailOnNoneActive: false,
			Operation:        "delete storage-kept",
			OrgUnit: &internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
		}
		if request.Type == types.MemberStr {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionManageMember,
			}
		} else if request.Type == types.OrganizationLevel {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionDeleteOrganization,
			}
		} else {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionDeleteProject,
			}
		}
		err = verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	return s.PMCClient.DeleteStorageKeptItem(ctx, request)
}

func validateDelStorageReq(request *pb.DeleteStorageKeptRequest) (
	orgUnitType string,
	orgUnitID types.UUID,
	err error,
) {
	var projectID types.UUID
	var organizationID types.UUID
	if request.Type == types.MemberStr {
		var memberID int64
		memberID, err = strconv.ParseInt(request.Id, 10, 64)
		if err != nil || memberID <= 0 {
			return "", types.UUID{}, errorrpc.NewRPCError(codes.InvalidParams,
				i18n.TWithData(request.Header.AcceptLanguage,
					i18n.InvalidMemberID.ID,
					map[string]interface{}{
						"id": request.Id,
					}),
			)
		}

		projectID = types.MustParseUUIDContainEmptyStr(request.ProjectId)
		organizationID = types.MustParseUUIDContainEmptyStr(request.OrganizationId)
		if projectID.IsEmpty() && organizationID.IsEmpty() {
			return "", types.UUID{}, errorrpc.NewRPCError(codes.InvalidParams,
				i18n.T(request.Header.AcceptLanguage,
					i18n.NonEmptyOrgUnitIDRequired.ID,
				),
			)
		}
		if !projectID.IsEmpty() {
			return types.ProjectLevel, projectID, nil
		}
		return types.OrganizationLevel, organizationID, nil
	}

	orgUnitID = types.MustParseUUIDContainEmptyStr(request.Id)
	if orgUnitID.IsEmpty() {
		return "", types.UUID{}, errorrpc.NewRPCError(codes.InvalidParams,
			i18n.TWithData(request.Header.AcceptLanguage, i18n.InvalidParamValue.ID,
				map[string]interface{}{
					"param": "id",
				}))
	}

	if request.Type == types.OrganizationLevel {
		return types.OrganizationLevel, orgUnitID, nil
	}
	return types.ProjectLevel, orgUnitID, nil
}

func validateMemberReq(req *pb.ManageMembersRequest) error {
	orgUnitType := ConvertOrgUnitType(req.OrgUnitType)
	switch {
	case req.Operation == apicommon.ModifyMemberOperation:
		if len(req.MemberRolesList) != 1 {
			// update member - only support adding one once
			return errorrpc.NewRPCError(codes.InvalidParams,
				i18n.T(req.Header.AcceptLanguage,
					i18n.OneMemberUpdatedOnce.ID,
				),
			)
		}
	case req.Operation == apicommon.AddMemberOperation &&
		orgUnitType == types.ProjectLevel &&
		len(req.MemberRolesList) != 1:
		// add member into project -  only support adding one once
		return errorrpc.NewRPCError(codes.InvalidParams,
			i18n.T(req.Header.AcceptLanguage,
				i18n.OneMemberAddedOnce.ID,
			),
		)
	}

	for _, memberRoles := range req.MemberRolesList {
		if !validateRoleTypes(orgUnitType, memberRoles.RoleIdList) {
			return errorrpc.NewRPCError(codes.InvalidParams,
				i18n.T(req.Header.AcceptLanguage,
					i18n.MemberWithInvalidRoles.ID,
				),
			)
		}
	}

	return nil
}

// validateRoleTypes validate if the roleIDs are valid for the orgUnitType
func validateRoleTypes(orgUnitType string, roleIDs []int64) bool {
	for _, roleID := range roleIDs {
		roleInfo := apicommon.RoleInfoMap[roleID]
		if roleInfo == nil || roleInfo.RoleType != orgUnitType {
			return false
		}
	}
	return true
}

// checkForMemberUpdate
// check if the updated user is the owner of the request org-unit. If it is owner,
// check if roles get updated in the request
func (s *PlatformPMService) checkForMemberUpdate(
	ctxD *internalapi.CtxData,
	request *pb.ManageMembersRequest,
	orgUnitType string,
	orgUnitID types.UUID,
) error {
	userIDs := []int64{request.MemberRolesList[0].UserId}
	orgUnit := internalapi.OrgUnit{
		Type: orgUnitType,
		ID:   orgUnitID,
	}
	hasOwner, err := internalapi.HasOwnerOfOrgUnit(s.pmDBModel.GetDB(), userIDs, orgUnit, false)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query %s DB operations: %s", orgUnitType, err)
		ctxD.Logger.Error(errMsg)

		return errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}

	newRoles := request.MemberRolesList[0].RoleIdList
	isPureAnalyst := isPureAnalystOfOrgUnit(orgUnitType, newRoles)
	if !hasOwner && !isPureAnalyst {
		return nil
	}

	if hasOwner {
		// for update, if it is owner, check if roles are updated
		roleIDs := request.MemberRolesList[0].RoleIdList
		queryParams := &api.MemberQuery{
			Paging: types.NewNoPaging(),
			UserID: request.MemberRolesList[0].UserId,
		}
		var oldMemberInfo []*api.MemberInfo
		oldMemberInfo, _, err = s.pmDBModel.GetMemberList(orgUnitType, orgUnitID, queryParams)
		if err != nil {
			errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
			ctxD.Logger.Errorf(errMsg)
			return errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
		if len(oldMemberInfo) == 0 || !slices.Equal(oldMemberInfo[0].RoleIDs, roleIDs) {
			return errorrpc.NewRPCError(codes.InvalidParams,
				i18n.T(ctxD.Lang, i18n.OwnerRoleUpdateDenied.ID),
			)
		}
	}

	if isPureAnalyst {
		// member is updated to a pure analyst, need to ensure it does not exist in underlying org-units
		existInChildren, err := internalapi.IsMemberOfNextLevel(s.pmDBModel.GetDB(),
			request.MemberRolesList[0].UserId, orgUnit)
		if err != nil {
			errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
			ctxD.Logger.Errorf(errMsg)

			return errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
		if existInChildren {
			return errorrpc.NewRPCError(codes.InvalidParams,
				i18n.T(ctxD.Lang, i18n.MemberUpdatedAnalystDenied.ID))
		}
	}

	return nil
}

func (s *PlatformPMService) preCheckOrgUnitStatus(
	ctxD *internalapi.CtxData,
	orgUnitType string,
	orgUnitID types.UUID,
	operation operationOnOrgUnit,
	expectedStatus []string,
	checkAncestorOrgUnit bool,
) (string, error) {
	// check the org-Unit's status at API server side firstly
	status, err := s.GetAndCheckInStatus(ctxD, orgUnitType, orgUnitID, expectedStatus, checkAncestorOrgUnit)
	if err != nil {
		ctxD.Logger.Errorf("failed to check %s %v status: %s", orgUnitType, orgUnitID, err)

		if errorrpc.IsRPCError(err) {
			return "", err
		}

		var errMsg string
		if checkAncestorOrgUnit {
			errMsg = fmt.Sprintf("cannot do '%s' operation on %s or its ancestor org-units in status %s",
				operation, orgUnitType, status)
		} else {
			errMsg = fmt.Sprintf("cannot do '%s' operation on %s in status %s", operation, orgUnitType, status)
		}
		ctxD.Logger.Error(errMsg)

		i18nMsg := i18n.TWithData(ctxD.Lang, i18n.UnexpectedOrgUnitStatus.ID,
			map[string]interface{}{
				"status": status,
			})

		switch operation {
		case Freeze:
			return "", errorrpc.NewRPCError(codes.FailFreezeOnStatusFailure, i18nMsg)
		case Unfreeze:
			return "", errorrpc.NewRPCError(codes.FailUnFreezeOnStatusFailure, i18nMsg)
		case Delete:
			return "", errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, i18nMsg)
		case AddMember:
			return "", errorrpc.NewRPCError(codes.FailAddMemberOnStatusFailure, i18nMsg)
		case RemoveMember:
			return "", errorrpc.NewRPCError(codes.FailRemoveMemberOnStatusFailure, i18nMsg)
		case ModifyMember:
			return "", errorrpc.NewRPCError(codes.FailModifyMemberOnStatusFailure, i18nMsg)
		}
	}
	return status, nil
}

func (s *PlatformPMService) checkOwnerOnChange(
	ctxD *internalapi.CtxData,
	orgUnitType string,
	orgUnitID types.UUID,
	newOwnerID int64,
	userID int64,
) error {
	orgUnit, err := s.GetOrgUnit(ctxD, orgUnitType, orgUnitID)
	if err != nil {
		return err
	}

	if orgUnit.OwnerID != newOwnerID && userID != orgUnit.OwnerID {
		ctxD.Logger.Debugf("owner is changed, old owner %d new owner %d current user %d",
			orgUnit.OwnerID, newOwnerID, userID)

		// do permission check for owner update
		permissionItem := &permissionItemInternal{
			UserID:           userID,
			Operation:        "update owner",
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		// for updating organization's owner, need permission to manage global users
		if orgUnitType == types.OrganizationLevel {
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionManageUserRole,
			}
		} else {
			// for updating project's owner, need permission to manage members
			permissionItem.Permissions = []apicommon.PlatformPermission{
				apicommon.PermissionManageMember,
			}
		}
		err = verifyPermissionOnParent(
			ctxD,
			&internalapi.OrgUnit{
				Type: orgUnitType,
				ID:   orgUnitID,
			},
			permissionItem)
		if err != nil {
			return err
		}
	}

	parentOrgUnitType := internalapi.GetParentOrgUnitType(orgUnitType)
	parentOrgUnitID := orgUnit.ParentID

	if parentOrgUnitType == types.OrganizationLevel {
		err = s.validateOwnerInParent(ctxD, parentOrgUnitType, parentOrgUnitID, newOwnerID)
		if err != nil {
			return err
		}
	}

	// when change organization's owner, check if it is a valid user on the platform
	userMap, err := iaminternal.GetUsersSimplifiedInfo(
		s.pmDBModel.GetDB(),
		[]int64{
			newOwnerID,
		},
		false,
	)
	if err != nil {
		errMsg := fmt.Sprintf("failed to query the new owner %d: %s", newOwnerID, err)
		ctxD.Logger.Error(errMsg)
		return errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if userMap == nil || len(userMap) == 0 {
		errMsg := fmt.Sprintf("the new owner %d is not a valid user on the platform",
			newOwnerID)
		ctxD.Logger.Error(errMsg)
		return errorrpc.NewRPCError(codes.InvalidParams,
			i18n.TWithData(ctxD.Lang, i18n.InvalidUser.ID,
				map[string]interface{}{
					"id": newOwnerID,
				}),
		)
	}

	return nil
}

// validateOwnerInParent validate the owner is a member in parent org-unit
func (s *PlatformPMService) validateOwnerInParent(
	ctxD *internalapi.CtxData, parentOrgUnitType string,
	parentOrgUnitID types.UUID,
	newOwnerID int64,
) error {
	if parentOrgUnitType == types.OrganizationLevel {
		_, err := s.pmDBModel.GetMemberRelation(parentOrgUnitType, parentOrgUnitID, newOwnerID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				errMsg := fmt.Sprintf("the new owner %d is not a member of organization %s",
					newOwnerID, parentOrgUnitID)
				ctxD.Logger.Error(errMsg)
				return errorrpc.NewRPCError(codes.InvalidParams,
					i18n.T(ctxD.Lang, i18n.OwnerNotExistInParent.ID))
			}
			errMsg := fmt.Sprintf("failed on query the new owner %d from organization %v: %s",
				newOwnerID, parentOrgUnitID, err)
			ctxD.Logger.Error(errMsg)
			return errorrpc.NewRPCError(codes.FailOnDBOperations,
				internalapi.GetDBOpFailI18nMsg(ctxD, err),
			)
		}
	}
	return nil
}

// GetScopedUsersInRoles query users in specified scope and return user list grouped by roles
func (s *PlatformPMService) GetScopedUsersInRoles(
	ctx context.Context,
	request *pb.GetScopedUsersRequest,
) (*pb.ScopedUserListInRoles, error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	ctxD := internalapi.GenCtxData(ctx, request.Header, s.pmDBModel.GetDB())

	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			i18n.T(ctxD.Lang,
				i18n.NonManagementModeDenied.ID),
		)
	}

	var scopeID types.UUID
	if request.ScopeType != types.PlatformLevel {
		scopeID = types.MustParseUUIDContainEmptyStr(request.ScopeId)
		if scopeID.IsEmpty() {
			ctxD.Logger.Errorf("scope_id must be specified for %s type", request.ScopeType)
			return nil, errorrpc.NewRPCError(codes.InvalidParams,
				i18n.TWithData(ctxD.Lang,
					i18n.MandatoryParamNotSpecified.ID,
					map[string]interface{}{
						"param": "scope_id",
					}),
			)
		}
	} else {
		scopeID = apicommon.GetPlatformID()
	}

	// check permissions
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		if request.ScopeType == types.PlatformLevel {
			return nil, errorrpc.NewRPCError(codes.PermissionDenied,
				i18n.T(ctxD.Lang,
					i18n.GetScopedUsersDenied.ID),
			)
		}
		// do permission check
		permissionItem := &permissionItemInternal{
			UserID: userID,
			OrgUnit: &internalapi.OrgUnit{
				Type: request.ScopeType,
				ID:   scopeID,
			},
			Operation: "list scoped users",
			Permissions: []apicommon.PlatformPermission{
				apicommon.PermissionViewMember,
			},
			InManagementMode: true,
			FailOnNoneActive: false,
		}
		err := verifyPermissionInternal(
			ctxD,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	var memberInfoList []*api.MemberInfo
	var userInfoList []*iamapi.UserDetailResponse
	var err error
	if request.ScopeType == types.PlatformLevel {
		userInfoList, err = iaminternal.GetUsersWithRoles(s.pmDBModel.GetDB())
	} else {
		memberInfoList, _, err = s.pmDBModel.GetMemberList(request.ScopeType, scopeID, &api.MemberQuery{
			Paging: types.NewNoPaging(),
		})
	}
	if err != nil {
		errMsg := fmt.Sprintf("failed on user query DB operations: %s", err)
		ctxD.Logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			internalapi.GetDBOpFailI18nMsg(ctxD, err),
		)
	}
	if len(userInfoList) == 0 && len(memberInfoList) == 0 {
		return nil, nil
	}

	return &pb.ScopedUserListInRoles{
		RoleUserList: buildMemberListGroupedByRoles(request.ScopeType, memberInfoList, userInfoList),
		OwnerUser:    s.getOrgUnitOwner(request.ScopeType, scopeID),
	}, nil
}

func (s *PlatformPMService) getOrgUnitOwner(orgUnitType string, orgUnitID types.UUID) string {
	commonQueryParam := api.CommonQueryParam{
		IDs: []types.UUID{orgUnitID},
	}
	if orgUnitType == types.OrganizationLevel {
		organizations, _, _ := s.pmDBModel.GetOrganizationList(&api.OrganizationQuery{
			Paging:           types.NewNoPaging(),
			CommonQueryParam: commonQueryParam,
		})
		if len(organizations) == 1 {
			return organizations[0].OwnerDisplayName
		}
	} else if orgUnitType == types.ProjectLevel {
		projects, _, _ := s.pmDBModel.GetProjectList(&api.ProjectQuery{
			Paging:           types.NewNoPaging(),
			CommonQueryParam: commonQueryParam,
		})
		if len(projects) == 1 {
			return projects[0].OwnerDisplayName
		}
	}
	return ""
}
