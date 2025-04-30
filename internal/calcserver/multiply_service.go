package calcserver

import (
	"context"

	"bjuci/internal/common/server"
	"bjuci/internal/common/types"
	pb "bjuci/proto/demo/v1"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

var _ server.AirsService = &MultiService{}

// MultiService struct.
type MultiService struct {
	server.AirsServiceBase

	pb.UnimplementedMultiServiceServer
}

// NewMultiService return empty for now.
func NewMultiService() server.AirsService {
	s := &MultiService{}
	return s
}

// CollectMetrics just empty for now.
func (s *MultiService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds MultiService with grpc server.
func (s *MultiService) AttachToServer(server *grpc.Server) {
	pb.RegisterMultiServiceServer(server, s)
}

// ServiceName return service name
func (s *MultiService) ServiceName() string {
	return types.JMProxyService
}

// Multiply Biz Method.
func (s *MultiService) Multiply(ctx context.Context, request *pb.MultiplyRequest) (reply *pb.MultiplyResponse, err error) {
	reply = &pb.MultiplyResponse{}

	reply.Result = request.Lhs * request.Rhs
	return reply, nil
}
