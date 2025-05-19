package server

import (
	"context"

	pb "google.golang.org/grpc/health/grpc_health_v1"
)

var _ pb.HealthServer = &PlatformHealthService{}

type PlatformHealthService struct {
	// Following the GRPC Health Checking protocol
	// reference to: https://github.com/grpc/grpc/blob/master/doc/health-checking.md
	pb.UnimplementedHealthServer

	server PlatformServer
}

func NewHealthService(server PlatformServer) *PlatformHealthService {
	return &PlatformHealthService{server: server}
}

func (s *PlatformHealthService) Check(context.Context, *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	status := pb.HealthCheckResponse_NOT_SERVING
	if s.server.IsAllClientConnected() {
		status = pb.HealthCheckResponse_SERVING
	}

	return &pb.HealthCheckResponse{Status: status}, nil
}
