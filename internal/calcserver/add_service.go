package calcserver

import (
	"context"

	"bjuci/internal/common/codes"
	"bjuci/internal/common/errors"
	"bjuci/internal/common/server"
	"bjuci/internal/common/types"
	pb "bjuci/proto/demo/v1"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

var _ server.AirsServiceWithGateway = &AddService{}

// AddService struct.
type AddService struct {
	server.AirsServiceBase

	pb.UnimplementedAddServiceServer
}

// NewAddService just empty for now.
func NewAddService() server.AirsServiceWithGateway {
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
	return types.CalcAddService
}

// GetServiceHandlerRegisterFn returns the function of bind the service as a grpc-gateway.
func (s *AddService) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterAddServiceHandler
}

// Add function.
func (s *AddService) Add(ctx context.Context, request *pb.AddRequest) (reply *pb.AddResponse, err error) {
	reply = &pb.AddResponse{}

	err = grpc.SendHeader(ctx, metadata.Pairs("token", "new-token"))
	if err != nil {
		return nil, err
	}

	if request.Lhs > 1000 || request.Rhs > 1000 {
		return nil, errors.NewRPCErrorf(codes.NumberTooLarge,
			"number should not larger than 1000: lhs=%d, rhs=%d", request.Lhs, request.Rhs)
	}

	reply.Result = request.Lhs + request.Rhs

	return reply, nil
}
