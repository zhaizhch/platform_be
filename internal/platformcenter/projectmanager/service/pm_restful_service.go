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
	"gitlab.bjuci.io/platform-be/internal/i18n/projectmgr"
	iamapi "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	iaminternal "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"
	pbqmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
	}

	if request.OrgUnitType == api.OrgUnitTypeProjects {
		// when creating project, must specify parentId
		if request.ParentId == "" {
			logger.Errorf("failed to create project due to orgnizaiton id is not specified")

			return nil, errorrpc.NewRPCError(codes.FailCreateProject,
				"failed to create project, the organization id must be specified in the request's parentId")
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
				"failed on query organization's status DB operations")
		}
		if !pass {
			errMsg := fmt.Sprintf(
				"failed to create project because the user %d is inactive or the organization %v is inactive",
				userID, request.ParentId)
			logger.Error(errMsg)

			return nil, errorrpc.NewRPCError(codes.InactiveUserOrOrgUnit, errMsg)
		}

		err = s.validateOwnerInParent(parentOrgUnit.Type, parentOrgUnit.ID, request.OwnerId, logger)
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
			s.pmDBModel.GetDB(),
			logger,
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	if err := s.checkOwnerOnChange(orgUnitType, orgUnitID, request.OwnerId, userID, logger); err != nil {
		return nil, err
	}
	return s.PMCClient.UpdateOrgUnit(ctx, request)
}

// Freeze organization or project
func (s *PlatformPMService) Freeze(
	ctx context.Context,
	request *pb.FreezeUnFreezeRequest,
) (reply *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
	}

	orgUnitType := ConvertOrgUnitType(request.OrgUnitType)
	orgUnitID := types.MustParseUUID(request.OrgUnitId)

	// do permission check for freeze organization / project
	err = freezeUnfreezePermissionCheck(
		s.pmDBModel.GetDB(), logger, userID, orgUnitType, orgUnitID, "freeze")
	if err != nil {
		return nil, err
	}

	status, err := s.preCheckOrgUnitStatus(
		orgUnitType,
		orgUnitID,
		Freeze,
		[]string{apicommon.ACTIVE, apicommon.FROZEN},
		false,
		logger,
	)
	if err != nil {
		return nil, err
	}
	if status == apicommon.FROZEN {
		// it has been at frozen status, do nothing
		return &common.SuccessResponse{}, nil
	}

	return s.PMCClient.FreezeUnfreeze(ctx, &pbpmc.FreezeUnFreezeRequest{
		Header:      request.Header,
		OrgUnitType: orgUnitType,
		OrgUnitId:   orgUnitID.String(),
		Operation:   "freeze",
	})
}

// Unfreeze organization or project
func (s *PlatformPMService) Unfreeze(
	ctx context.Context,
	request *pb.FreezeUnFreezeRequest,
) (reply *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
	}

	orgUnitType := ConvertOrgUnitType(request.OrgUnitType)
	orgUnitID := types.MustParseUUID(request.OrgUnitId)

	// do permission check for unfreeze organization / project
	err = freezeUnfreezePermissionCheck(
		s.pmDBModel.GetDB(), logger, userID, orgUnitType, orgUnitID, "unfreeze")
	if err != nil {
		return nil, err
	}

	status, err := s.preCheckOrgUnitStatus(
		orgUnitType,
		orgUnitID,
		Unfreeze,
		[]string{apicommon.FROZEN, apicommon.ACTIVE},
		false,
		logger)
	if err != nil {
		return nil, err
	}
	if status == apicommon.ACTIVE {
		// it has been at active status, do nothing
		return &common.SuccessResponse{}, nil
	}

	return s.PMCClient.FreezeUnfreeze(ctx, &pbpmc.FreezeUnFreezeRequest{
		Header:      request.Header,
		OrgUnitType: orgUnitType,
		OrgUnitId:   orgUnitID.String(),
		Operation:   "unfreeze",
	})
}

func freezeUnfreezePermissionCheck(
	db *gorm.DB, logger *zap.SugaredLogger, userID int64, orgUnitType string, orgUnitID types.UUID, operation string,
) error {
	// do permission check for freeze / unfreeze organization / project
	if isGlobalAdmin(db, userID) {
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
		db,
		logger,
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	if err := validateMemberReq(request); err != nil {
		logger.Errorf("validateMemberReq fails: %s", err)
		return nil, errorrpc.NewRPCError(codes.InvalidParams, err.Error())
	}

	var err error
	operation := convertToOperation(request.Operation)
	if request.Operation == apicommon.RemoveMemberOperation {
		_, err = s.preCheckOrgUnitStatus(
			orgUnitType,
			orgUnitID,
			operation,
			[]string{apicommon.ACTIVE, apicommon.FROZEN},
			false, // there is no case to operate members of a project when its organization is deleting
			logger)
	} else {
		// for adding / updating member, it is only allowed on "active" status
		_, err = s.preCheckOrgUnitStatus(
			orgUnitType,
			orgUnitID,
			operation,
			[]string{apicommon.ACTIVE},
			true,
			logger)
	}
	if err != nil {
		return nil, err
	}

	// for update, only one user is updated once, ensure the user is not the owner
	if request.Operation == apicommon.ModifyMemberOperation {
		err = s.checkForMemberUpdate(orgUnitType, orgUnitID, request, logger)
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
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
		orgUnitType,
		orgUnitID,
		Delete,
		[]string{apicommon.ACTIVE, apicommon.FROZEN},
		false,
		logger)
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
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
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			"failed on query project's status DB operations")
	}
	if !pass {
		errMsg := i18n.TWithData(request.Header.Language,
			projectmgr.ProjectStatusInactive.ID,
			map[string]interface{}{
				"id": request.ProjectId,
			})
		logger.Error(errMsg)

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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
	}

	if request.Operation == apicommon.ModifyMemberOperation &&
		len(request.MemberList) != 1 {
		errMsg := "only one member can be updated once"
		logger.Error(errMsg)

		return nil, errorrpc.NewRPCError(codes.InvalidParams, errMsg)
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
			s.pmDBModel.GetDB(),
			logger,
			permissionItem)
		if err != nil {
			return nil, err
		}
	}

	var err error
	if request.Operation == apicommon.RemoveMemberOperation {
		_, err = s.preCheckOrgUnitStatus(
			types.QueueLevel,
			queueID,
			AddMember,
			[]string{apicommon.ACTIVE, apicommon.FROZEN},
			true,
			logger)
	} else {
		// for adding / updating member, it is only allowed on "active" status
		_, err = s.preCheckOrgUnitStatus(
			types.QueueLevel,
			queueID,
			AddMember,
			[]string{apicommon.ACTIVE},
			true,
			logger)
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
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
		types.QueueLevel,
		queueID,
		targetOperation,
		statTransformMap,
		false,
		logger)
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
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
		types.QueueLevel,
		queueID, Delete,
		[]string{apicommon.ACTIVE, apicommon.FROZEN},
		true,
		logger)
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission in non-management mode")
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
		err = verifyPermissionInternal(s.pmDBModel.GetDB(), logger, permissionItem)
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
				"the requested id (member's id) must be an integer greater than 0")
		}

		projectID = types.MustParseUUIDContainEmptyStr(request.ProjectId)
		organizationID = types.MustParseUUIDContainEmptyStr(request.OrganizationId)
		if projectID.IsEmpty() && organizationID.IsEmpty() {
			return "", types.UUID{}, errorrpc.NewRPCError(codes.InvalidParams,
				"organization_id or project_id cannot be empty")
		}
		if !projectID.IsEmpty() {
			return types.ProjectLevel, projectID, nil
		}
		return types.OrganizationLevel, organizationID, nil
	}

	orgUnitID = types.MustParseUUIDContainEmptyStr(request.Id)
	if orgUnitID.IsEmpty() {
		return "", types.UUID{}, errorrpc.NewRPCError(codes.InvalidParams,
			fmt.Sprintf("the requested id (%s's id) must be valid uuid", request.Type))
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
			return errors.New("only one member can be updated at a time")
		}
	case req.Operation == apicommon.AddMemberOperation &&
		orgUnitType == types.ProjectLevel &&
		len(req.MemberRolesList) != 1:
		// add member into project -  only support adding one once
		return errors.New("only one member can be added to project at a time")
	}

	for _, memberRoles := range req.MemberRolesList {
		if !validateRoleTypes(orgUnitType, memberRoles.RoleIdList) {
			return fmt.Errorf("the roles are not valid in %s", orgUnitType)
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
	orgUnitType string,
	orgUnitID types.UUID,
	request *pb.ManageMembersRequest,
	logger *zap.SugaredLogger,
) error {
	userIDs := []int64{request.MemberRolesList[0].UserId}
	orgUnit := internalapi.OrgUnit{
		Type: orgUnitType,
		ID:   orgUnitID,
	}
	hasOwner, err := internalapi.HasOwnerOfOrgUnit(s.pmDBModel.GetDB(), userIDs, orgUnit, false)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query %s DB operations: %s", orgUnitType, err)
		logger.Error(errMsg)

		return errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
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
			logger.Errorf(errMsg)
			return errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
		}
		if len(oldMemberInfo) == 0 || !slices.Equal(oldMemberInfo[0].RoleIDs, roleIDs) {
			return errorrpc.NewRPCError(codes.InvalidParams,
				"cannot update owner's roles")
		}
	}

	if isPureAnalyst {
		// member is updated to a pure analyst, need to ensure it does not exist in underlying org-units
		existInChildren, err := internalapi.IsMemberOfNextLevel(s.pmDBModel.GetDB(),
			request.MemberRolesList[0].UserId, orgUnit)
		if err != nil {
			errMsg := fmt.Sprintf("failed on member query DB operations: %s", err)
			logger.Errorf(errMsg)

			return errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
		}
		if existInChildren {
			return errorrpc.NewRPCError(codes.InvalidParams,
				"cannot update a member to analyst when it exists in underlying org-units")
		}
	}

	return nil
}

func (s *PlatformPMService) preCheckOrgUnitStatus(
	orgUnitType string,
	orgUnitID types.UUID,
	operation operationOnOrgUnit,
	expectedStatus []string,
	checkAncestorOrgUnit bool,
	logger *zap.SugaredLogger,
) (string, error) {
	// check the org-Unit's status at API server side firstly
	status, err := s.GetAndCheckInStatus(orgUnitType, orgUnitID, expectedStatus, checkAncestorOrgUnit)
	if err != nil {
		logger.Errorf("failed to check %s %v status: %s", orgUnitType, orgUnitID, err)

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
		logger.Error(errMsg)

		switch operation {
		case Freeze:
			return "", errorrpc.NewRPCError(codes.FailFreezeOnStatusFailure, errMsg)
		case Unfreeze:
			return "", errorrpc.NewRPCError(codes.FailUnFreezeOnStatusFailure, errMsg)
		case Delete:
			return "", errorrpc.NewRPCError(codes.FailDeleteOnStatusFailure, errMsg)
		case AddMember:
			return "", errorrpc.NewRPCError(codes.FailAddMemberOnStatusFailure, errMsg)
		case RemoveMember:
			return "", errorrpc.NewRPCError(codes.FailRemoveMemberOnStatusFailure, errMsg)
		case ModifyMember:
			return "", errorrpc.NewRPCError(codes.FailModifyMemberOnStatusFailure, errMsg)
		}
	}
	return status, nil
}

func (s *PlatformPMService) checkOwnerOnChange(
	orgUnitType string,
	orgUnitID types.UUID,
	newOwnerID int64,
	userID int64,
	logger *zap.SugaredLogger,
) error {
	orgUnit, err := s.GetOrgUnit(orgUnitType, orgUnitID)
	if err != nil {
		return err
	}

	if orgUnit.OwnerID != newOwnerID && userID != orgUnit.OwnerID {
		logger.Debugf("owner is changed, old owner %d new owner %d current user %d",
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
			s.pmDBModel.GetDB(),
			logger,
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
		err = s.validateOwnerInParent(parentOrgUnitType, parentOrgUnitID, newOwnerID, logger)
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
		logger.Error(errMsg)
		return errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}
	if userMap == nil || len(userMap) == 0 {
		errMsg := fmt.Sprintf("the new owner %d is not a valid user on the platform",
			newOwnerID)
		logger.Error(errMsg)
		return errorrpc.NewRPCError(codes.InvalidParams, errMsg)
	}

	return nil
}

// validateOwnerInParent validate the owner is a member in parent org-unit
func (s *PlatformPMService) validateOwnerInParent(parentOrgUnitType string, parentOrgUnitID types.UUID,
	newOwnerID int64, logger *zap.SugaredLogger,
) error {
	if parentOrgUnitType == types.OrganizationLevel {
		_, err := s.pmDBModel.GetMemberRelation(parentOrgUnitType, parentOrgUnitID, newOwnerID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				errMsg := fmt.Sprintf("the new owner %d is not a member of organization %s",
					newOwnerID, parentOrgUnitID)
				logger.Error(errMsg)
				return errorrpc.NewRPCError(codes.InvalidParams, errMsg)
			}
			errMsg := fmt.Sprintf("failed on query the new owner %d from organization %v: %s",
				newOwnerID, parentOrgUnitID, err)
			logger.Error(errMsg)
			return errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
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
	logger := trace.GetLogger(ctx)
	inManagementMode := request.Header.GetContext().GetInManagementMode()
	if !inManagementMode {
		return nil, errorrpc.NewRPCError(codes.PermissionDenied,
			"no permission in non-management mode")
	}

	var scopeID types.UUID
	if request.ScopeType != types.PlatformLevel {
		scopeID = types.MustParseUUIDContainEmptyStr(request.ScopeId)
		if scopeID.IsEmpty() {
			return nil, errorrpc.NewRPCError(codes.InvalidParams,
				fmt.Sprintf("scope_id must be specified for %s type", request.ScopeType))
		}
	} else {
		scopeID = apicommon.GetPlatformID()
	}

	// check permissions
	if !isGlobalAdmin(s.pmDBModel.GetDB(), userID) {
		if request.ScopeType == types.PlatformLevel {
			return nil, errorrpc.NewRPCError(codes.PermissionDenied,
				"no permission")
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
			s.pmDBModel.GetDB(),
			logger,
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
		logger.Errorf(errMsg)
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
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
