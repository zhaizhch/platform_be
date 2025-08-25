package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// PlatformPMService struct.
type PlatformPMService struct {
	server.PlatformServiceBase

	pb.ProjectServiceServer

	PMCClient pbpmc.PMCServiceClient
}

// NewPlatformPMService  the project manager service at platform-center
func NewPlatformPMService(pmcEndpoint string) (*PlatformPMService, error) {
	conn, err := grpc.NewClient(pmcEndpoint, grpcdial.GrpcDialOptions(grpcdial.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		return nil, errors.NewRPCErrorf(codes.ConnectError,
			"project manager controller service connect err: %v, endpoint: %v", err, pmcEndpoint)
	}
	svc := &PlatformPMService{
		PMCClient: pbpmc.NewPMCServiceClient(conn),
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
	//TODO - add API server side logic
	return s.PMCClient.CreateOrgUnit(ctx, request)
}

// UpdateOrgUnit - update an organization or a project
func (s *PlatformPMService) UpdateOrgUnit(ctx context.Context, request *pb.UpdateOrgUnitRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.UpdateOrgUnit(ctx, request)
}

// Freeze organization or project
func (s *PlatformPMService) Freeze(ctx context.Context, request *pb.FreezeUnFreezeRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.FreezeUnFreeze(ctx, request)
}

// Unfreeze organization or project
func (s *PlatformPMService) Unfreeze(ctx context.Context, request *pb.FreezeUnFreezeRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.FreezeUnFreeze(ctx, request)
}

// ManageMembers - add/delete multiple members or modify one member's role
func (s *PlatformPMService) ManageMembers(ctx context.Context, request *pb.ManageMembersRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.ManageMembers(ctx, request)
}

// DeleteOrgUnit
func (s *PlatformPMService) DeleteOrgUnit(ctx context.Context, request *pb.DeleteOrgUnitRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.DeleteOrgUnit(ctx, request)
}

// CreateQueue
func (s *PlatformPMService) CreateQueue(ctx context.Context, request *pb.CreateQueueRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.CreateQueue(ctx, request)
}

// UpdateQueue
func (s *PlatformPMService) UpdateQueue(ctx context.Context, request *pb.UpdateQueueRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.UpdateQueue(ctx, request)
}

// ManageQueueMembers
func (s *PlatformPMService) ManageQueueMembers(ctx context.Context, request *pb.ManageQueueMembersRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.ManageQueueMembers(ctx, request)
}

// DeleteQueue
func (s *PlatformPMService) DeleteQueue(ctx context.Context, request *pb.DeleteQueueRequest) (reply *common.SuccessResponse, err error) {
	//TODO - add API server side logic

	return s.PMCClient.DeleteQueue(ctx, request)
}

// following are APIs that do not need call controller

// GetOrgUnitList - get organization list or project list
func (s *PlatformPMService) GetOrgUnitList(ctx context.Context, request *pb.GetOrgUnitListRequest) (reply *pb.OrgUnitInfoList, err error) {
	return &pb.OrgUnitInfoList{}, nil
}

// GetMembers - get organization / project members info
func (s *PlatformPMService) GetMembers(ctx context.Context, request *pb.GetMembersRequest) (reply *pb.MemberList, err error) {
	return &pb.MemberList{}, nil
}

// GetQueueList
func (s *PlatformPMService) GetQueueList(ctx context.Context, request *pb.GetQueueListRequest) (reply *pb.QueueInfoList, err error) {
	return &pb.QueueInfoList{}, nil
}

// GetUserQueueList  get queues which the current user belongs to
func (s *PlatformPMService) GetUserQueueList(ctx context.Context, request *pb.GetUserQueueListRequest) (reply *pb.UserQueueList, err error) {
	return &pb.UserQueueList{}, nil
}

// GetUserProjectListGroupByOrganizations  get current user's all projects grouped by organizations
func (s *PlatformPMService) GetUserProjectListGroupByOrganizations(ctx context.Context, request *pb.GetUserProjectListRequest) (reply *pb.UserProjectList, err error) {
	return &pb.UserProjectList{}, nil
}

// GetQueueMembers get members of queue
func (s *PlatformPMService) GetQueueMembers(ctx context.Context, request *pb.GetQueueMembersRequest) (reply *pb.QueueMemberList, err error) {
	return &pb.QueueMemberList{}, nil
}
