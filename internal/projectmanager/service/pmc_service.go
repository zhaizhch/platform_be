package service

import (
	"context"
	pbpmc "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"
	"gorm.io/gorm"

	"github.com/prometheus/client_golang/prometheus"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbcenter "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/projectmanager"
	"google.golang.org/grpc"
)

// PMCService struct.
type PMCService struct {
	server.PlatformServiceBase

	pbpmc.UnimplementedPMCServiceServer
}

// NewPMCService just empty for now.
func NewPMCService(db *gorm.DB) (server.PlatformService, error) {
	return &PMCService{}, nil
}

// CollectMetrics just empty for now.
func (s *PMCService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *PMCService) AttachToServer(server *grpc.Server) {
	pbpmc.RegisterPMCServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *PMCService) ServiceName() string {
	return "PMCService"
}

func (s *PMCService) CreateOrgUnit(ctx context.Context, request *pbcenter.CreateOrgUnitRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{Id: types.NewUUID().String()}, nil
}

// UpdateOrgUnit - update an organization or a project
func (s *PMCService) UpdateOrgUnit(ctx context.Context, request *pbcenter.UpdateOrgUnitRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}

// Freeze organization or project
func (s *PMCService) Freeze(ctx context.Context, request *pbcenter.FreezeUnFreezeRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}

// Unfreeze organization or project
func (s *PMCService) Unfreeze(ctx context.Context, request *pbcenter.FreezeUnFreezeRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}

// ManageMembers - add/delete multiple members or modify one member's role
func (s *PMCService) ManageMembers(ctx context.Context, request *pbcenter.ManageMembersRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}

// DeleteOrgUnit
func (s *PMCService) DeleteOrgUnit(ctx context.Context, request *pbcenter.DeleteOrgUnitRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}

// CreateQueue
func (s *PMCService) CreateQueue(ctx context.Context, request *pbcenter.CreateQueueRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{Id: "fake-id"}, nil

}

// UpdateQueue
func (s *PMCService) UpdateQueue(ctx context.Context, request *pbcenter.UpdateQueueRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}

// ManageQueueMembers
func (s *PMCService) ManageQueueMembers(ctx context.Context, request *pbcenter.ManageQueueMembersRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}

// DeleteQueue
func (s *PMCService) DeleteQueue(ctx context.Context, request *pbcenter.DeleteQueueRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{}, nil
}
