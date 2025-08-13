package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/ticketmanager/business"
	pbcommon "gitlab.bjuci.io/platform-be/proto/platform/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/ticketmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TicketManagerService struct.
type TicketManagerService struct {
	server.PlatformServiceBase

	pb.UnimplementedTicketManagerServiceServer

	ticketBusiness business.TicketBusiness
}

// NewTicketManagerService
func NewTicketManagerService(comp components.PlatformComponents) (server.PlatformService, error) {
	if comp.GetDB() == nil {
		return nil, fmt.Errorf("DB instance is nil")
	}

	return &TicketManagerService{ticketBusiness: business.NewTicketBusiness(comp.GetDB())}, nil
}

// CollectMetrics just empty for now.
func (s *TicketManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *TicketManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterTicketManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *TicketManagerService) ServiceName() string {
	return "TicketManagerService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *TicketManagerService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterTicketManagerServiceHandler
}

// CreateTicket function.
func (s *TicketManagerService) CreateTicket(ctx context.Context, request *pb.CreateTicketRequest) (reply *pbcommon.SuccessResponse, err error) {
	return &pbcommon.SuccessResponse{Id: types.NewUUID().String()}, nil

}

// UpdateTicket function.
func (s *TicketManagerService) UpdateTicket(ctx context.Context, request *pb.UpdateTicketRequest) (reply *pbcommon.SuccessResponse, err error) {
	return nil, status.Errorf(codes.Unimplemented, "method UpdateTicket not implemented")

}

// ListTickets function.
func (s *TicketManagerService) ListTickets(ctx context.Context, request *pb.ListTicketsRequest) (reply *pb.ListTicketsResponse, err error) {
	return nil, status.Errorf(codes.Unimplemented, "method ListTickets not implemented")

}
