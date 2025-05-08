package server

import (
	"context"

	pb "google.golang.org/grpc/health/grpc_health_v1"
)

var _ pb.HealthServer = &CompassHealthService{}

type CompassHealthService struct {
	// Following the GRPC Health Checking protocol
	// reference to: https://github.com/grpc/grpc/blob/master/doc/health-checking.md
	pb.UnimplementedHealthServer

	server CompassServer
}

func NewHealthService(server CompassServer) *CompassHealthService {
	return &CompassHealthService{server: server}
}

func (s *CompassHealthService) Check(context.Context, *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	status := pb.HealthCheckResponse_NOT_SERVING
	if s.server.IsAllClientConnected() {
		status = pb.HealthCheckResponse_SERVING
	}

	return &pb.HealthCheckResponse{Status: status}, nil
}
