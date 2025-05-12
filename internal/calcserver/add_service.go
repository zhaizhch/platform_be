package calcserver

import (
	"context"

	"compass/internal/common/codes"
	"compass/internal/common/errors"
	"compass/internal/common/server"
	pb "compass/proto/demo/v1"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

var _ server.CompassServiceWithGateway = &AddService{}

// AddService struct.
type AddService struct {
	server.CompassServiceBase

	pb.UnimplementedAddServiceServer
}

// NewAddService just empty for now.
func NewAddService() server.CompassServiceWithGateway {
	return &AddService{}
}

// CollectMetrics just empty for now.
func (s *AddService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *AddService) AttachToServer(server *grpc.Server) {
	pb.RegisterAddServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *AddService) ServiceName() string {
	return "addService"
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *AddService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterAddServiceHandler
}

// Add function.
func (s *AddService) Add(ctx context.Context, request *pb.AddRequest) (reply *pb.AddResponse, err error) {
	reply = &pb.AddResponse{}

	if request.Lhs > 1000 || request.Rhs > 1000 {
		return nil, errors.NewRPCErrorf(codes.NumberTooLarge,
			"number should not larger than 1000: lhs=%d, rhs=%d", request.Lhs, request.Rhs)
	}

	reply.Result = request.Lhs + request.Rhs
	zap.S().Info("test test test ")
	zap.S().Errorf("test test test %d", reply.Result)
	return reply, nil
}
