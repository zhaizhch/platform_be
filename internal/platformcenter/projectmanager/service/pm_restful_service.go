package service

import (
	"context"
	"errors"
	"fmt"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	errorrpc "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/dbmodel"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/projectmanager/internalapi"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// PlatformPMService struct.
type PlatformPMService struct {
	server.PlatformServiceBase

	pb.ProjectServiceServer

	pmDBModel dbmodel.ProjectManagementDBModel
	redis     *redis.Client
	PMCClient pbpmc.PMCServiceClient
}

// NewPlatformPMService  the project manager service at platform-center
func NewPlatformPMService(pmcEndpoint string, components components.PlatformComponents) (*PlatformPMService, error) {
	conn, err := grpc.NewClient(pmcEndpoint, grpcdial.GrpcDialOptions(grpcdial.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, errorrpc.NewRPCErrorf(codes.ConnectError,
			"project manager controller service connect err: %v, endpoint: %v", err, pmcEndpoint)
	}

	svc := &PlatformPMService{
		PMCClient: pbpmc.NewPMCServiceClient(conn),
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

// CreateOrgUnit - create organization or project.
func (s *PlatformPMService) CreateOrgUnit(ctx context.Context, request *pb.CreateOrgUnitRequest) (reply *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if request.OrgUnitType == api.ORG_UNIT_TYPE_PROJECTS {
		// when creating project, must specify parentId
		if request.ParentId == "" {
			logger.Errorf("failed to create project due to orgnizaiton id is not specified")

			return nil, errorrpc.NewRPCError(codes.FailCreateProject,
				"failed to create project, the organization id must be specified in the request's parentId")
		}

		pass, err := internalapi.IsOrgUnitActive(
			s.pmDBModel.GetDB(),
			internalapi.OrgUnit{
				Type: string(apicommon.Organization),
				ID:   types.MustParseUUID(request.ParentId),
			})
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
	}

	// TODO - add permission check logic

	return s.PMCClient.CreateOrgUnit(ctx, request)
}

// UpdateOrgUnit - update an organization or a project
func (s *PlatformPMService) UpdateOrgUnit(ctx context.Context, request *pb.UpdateOrgUnitRequest) (reply *common.SuccessResponse, err error) {
	// TODO - add API server side logic

	return s.PMCClient.UpdateOrgUnit(ctx, request)
}

// Freeze organization or project
func (s *PlatformPMService) Freeze(ctx context.Context, request *pb.FreezeUnFreezeRequest) (reply *common.SuccessResponse, err error) {
	// TODO - add API server side logic

	return s.PMCClient.FreezeUnFreeze(ctx, request)
}

// Unfreeze organization or project
func (s *PlatformPMService) Unfreeze(ctx context.Context, request *pb.FreezeUnFreezeRequest) (reply *common.SuccessResponse, err error) {
	// TODO - add API server side logic

	return s.PMCClient.FreezeUnFreeze(ctx, request)
}

func (s *PlatformPMService) getOrgUnitByType(orgUnitType apicommon.EntityType, orgUnitID string) ([]*api.SimplifiedOrgUnitInfo, error) {
	id := types.MustParseUUID(orgUnitID)
	if orgUnitType == apicommon.Organization {
		return s.pmDBModel.GetOrganizationsWithIDs([]types.UUID{id})
	}
	return s.pmDBModel.GetProjectsWithIDs([]types.UUID{id})
}

// ManageMembers - add/delete multiple members or modify one member's role
func (s *PlatformPMService) ManageMembers(ctx context.Context, request *pb.ManageMembersRequest) (
	*common.SuccessResponse,
	error,
) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if err := validateMemberCount(request); err != nil {
		logger.Errorf("validateMemberCount fails: %s", err)
		return nil, errorrpc.NewRPCError(codes.InvalidParams, err.Error())
	}

	// for update and delete, ensure any user is not the owner
	if request.Operation != apicommon.AddMemberOperation {
		if err := s.checkNotOwner(request, logger); err != nil {
			return nil, err
		}
	}

	// TODO lxj - add permission check logic

	return s.PMCClient.ManageMembers(ctx, request)
}

// DeleteOrgUnit
func (s *PlatformPMService) DeleteOrgUnit(ctx context.Context, request *pb.DeleteOrgUnitRequest) (reply *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	entityID := types.MustParseUUID(request.OrgUnitId)
	var entityType apicommon.EntityType
	if request.OrgUnitType == api.ORG_UNIT_TYPE_ORGANIZATIONS {
		entityType = apicommon.Organization
	} else {
		entityType = apicommon.Project
	}

	// TODO - add permission check logic

	// check the delete organization/project's status at API server side firstly
	status, err := s.GetAndCheckInStatus(entityType, entityID, []string{apicommon.ACTIVE, apicommon.FROZEN})
	if err != nil {
		logger.Errorf("failed to check %s status: %s", entityType, err)

		if errorrpc.IsRPCError(err) {
			return nil, err
		}
		if entityType == apicommon.Organization {
			errMsg := fmt.Sprintf("the organization in status %s cannot be deleted", status)
			logger.Error(errMsg)

			return nil, errorrpc.NewRPCError(codes.FailDeleteOrganizationOnStatusFailure, errMsg)
		}

		errMsg := fmt.Sprintf("the project in status %s cannot be deleted", status)
		logger.Error(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteProjectOnStatusFailure, errMsg)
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

	// check if the project (including its ancestors) is active
	pass, err := internalapi.IsOrgUnitActive(
		s.pmDBModel.GetDB(),
		internalapi.OrgUnit{
			Type: string(apicommon.Project),
			ID:   types.MustParseUUID(request.ProjectId),
		})
	if err != nil {
		return nil, errorrpc.NewRPCError(codes.FailOnDBOperations,
			"failed on query project's status DB operations")
	}
	if !pass {
		errMsg := fmt.Sprintf(
			"failed to create queue because the project %v (or any of its ancestors) is inactive",
			request.ProjectId,
		)
		logger.Error(errMsg)

		return nil, errorrpc.NewRPCError(codes.InactiveUserOrOrgUnit, errMsg)
	}

	// TODO - add permission check logic

	return s.PMCClient.CreateQueue(ctx, request)
}

// UpdateQueue
func (s *PlatformPMService) UpdateQueue(ctx context.Context, request *pb.UpdateQueueRequest) (reply *common.SuccessResponse, err error) {
	// TODO - add API server side logic
	return s.PMCClient.UpdateQueue(ctx, request)
}

// ManageQueueMembers add / remove / update queue's member(s)
func (s *PlatformPMService) ManageQueueMembers(ctx context.Context, request *pb.ManageQueueMembersRequest) (reply *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if request.Operation == apicommon.ModifyMemberOperation &&
		len(request.MemberList) != 1 {
		errMsg := "only one member can be updated once"
		logger.Error(errMsg)

		return nil, errorrpc.NewRPCError(codes.InvalidParams, errMsg)
	}

	// TODO lxj - add permission check logic

	return s.PMCClient.ManageQueueMembers(ctx, request)
}

// DeleteQueue
func (s *PlatformPMService) DeleteQueue(ctx context.Context, request *pb.DeleteQueueRequest) (reply *common.SuccessResponse, err error) {
	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	queueID := types.MustParseUUID(request.QueueId)
	// TODO - add permission check logic

	// check the delete queue's status at API server side firstly
	status, err := s.GetAndCheckInStatus(apicommon.Queue, queueID, []string{apicommon.ACTIVE, apicommon.FROZEN})
	if err != nil {
		logger.Errorf("failed to check queue's status: %s", err)

		if errorrpc.IsRPCError(err) {
			return nil, err
		}
		errMsg := fmt.Sprintf("the queue in status %s cannot be deleted", status)
		logger.Error(errMsg)

		return nil, errorrpc.NewRPCError(codes.FailDeleteQueueOnStatusFailure, errMsg)
	}

	return s.PMCClient.DeleteQueue(ctx, request)
}

func validateMemberCount(req *pb.ManageMembersRequest) error {
	switch {
	case req.Operation == apicommon.ModifyMemberOperation && len(req.MemberRolesList) != 1:
		// update member - only support add one once
		return errors.New("only one member can be updated at a time")
	case req.Operation == apicommon.AddMemberOperation &&
		req.OrgUnitType == api.ORG_UNIT_TYPE_PROJECTS &&
		len(req.MemberRolesList) != 1:
		// add member into project -  only support add one once
		return errors.New("only one member can be added to project at a time")
	}
	return nil
}

// checkNotOwner return error if the requested user is owner of the requested org-unit
func (s *PlatformPMService) checkNotOwner(req *pb.ManageMembersRequest, logger *zap.SugaredLogger) error {
	orgUnitType := ConvertOrgUnitType(req.OrgUnitType)
	orgUnit, err := s.getOrgUnitByType(orgUnitType, req.OrgUnitId)
	if err != nil {
		errMsg := fmt.Sprintf("failed on query %s DB operations: %s", orgUnitType, err)
		logger.Error(errMsg)

		return errorrpc.NewRPCError(codes.FailOnDBOperations, errMsg)
	}
	if len(orgUnit) == 0 {
		logger.Errorf("failed to get %s with id %v", orgUnitType, req.OrgUnitId)
		return errorrpc.NewRPCError(codes.InvalidParams,
			fmt.Sprintf("the %s %v does not exist", orgUnitType, req.OrgUnitId))
	}

	ownerID := orgUnit[0].OwnerID
	for _, m := range req.MemberRolesList {
		if m.UserId == ownerID {
			logger.Errorf("user %d is the owner of %s %v", m.UserId, orgUnitType, req.OrgUnitId)
			return errorrpc.NewRPCError(codes.InvalidParams,
				"cannot update owner's roles or remove the owner")
		}
	}
	return nil
}

// following are APIs that do not need call controller

// GetUserQueueList  get queues which the current user belongs to
func (s *PlatformPMService) GetUserQueueList(ctx context.Context, request *pb.GetUserQueueListRequest) (reply *pb.UserQueueList, err error) {
	return &pb.UserQueueList{}, nil
}

// GetUserProjectListGroupByOrganizations get current user's all projects grouped by organizations
func (s *PlatformPMService) GetUserProjectListGroupByOrganizations(ctx context.Context, request *pb.GetUserProjectListRequest) (reply *pb.UserProjectList, err error) {
	return &pb.UserProjectList{}, nil
}
