package calcserver

import (
	"context"

	"bjuci/internal/common/server"
	"bjuci/internal/common/types"
	pb "bjuci/proto/demo/v1"
	"google.golang.org/grpc"

	"github.com/prometheus/client_golang/prometheus"
)

var _ server.AirsService = &SubService{}

// SubService struct.
type SubService struct {
	server.AirsServiceBase

	pb.UnimplementedSubServiceServer
}

// NewSubService just empty for now.
func NewSubService() server.AirsService {
	return &SubService{}
}

// CollectMetrics just empty for now.
func (s *SubService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer bind SubService with grpc server.
func (s *SubService) AttachToServer(server *grpc.Server) {
	pb.RegisterSubServiceServer(server, s)
}

// ServiceName return service name
func (s *SubService) ServiceName() string {
	return types.CalcSubService
}

// Sub main logic for subduction.
func (s *SubService) Sub(ctx context.Context, request *pb.SubRequest) (reply *pb.SubResponse, err error) {
	reply = &pb.SubResponse{}

	reply.Result = request.Lhs - request.Rhs
	return reply, nil
}
