package service

import (
	"context"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pbcenter "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/quotamanager"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

// QuotaManagerService struct.
type QuotaManagerService struct {
	server.PlatformServiceBase

	pb.UnimplementedQuotaManagerServiceServer
}

// NewQuotaManagerService just empty for now.
func NewQuotaManagerService() (server.PlatformService, error) {
	return &QuotaManagerService{}, nil
}

// CollectMetrics just empty for now.
func (s *QuotaManagerService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds AddService with a grpc server.
func (s *QuotaManagerService) AttachToServer(server *grpc.Server) {
	pb.RegisterQuotaManagerServiceServer(server, s)
}

// ServiceName returns the service name of AddService.
func (s *QuotaManagerService) ServiceName() string {
	return "QuotaManagerService"
}

// CreateQuota function.
func (s *QuotaManagerService) CreateQuota(ctx context.Context, request *pbcenter.CreateQuotaRequest) (reply *pbcenter.CreateQuotaResponse, err error) {
	zap.S().Infof("CreateQuota called with request, Test Infof: %v", request)
	zap.S().Debugf("CreateQuota called with request, Test Debugf: %v", request)
	zap.S().Warnf("CreateQuota called with request, Test Warnf: %v", request)
	zap.S().Errorf("CreateQuota called with request, Test Errorf: %v", request)
	fmt.Print(string(request.Rhs))
	if err != nil {
		return nil, errors.NewRPCError(codes.QuotaNotEnough, "create quota error")
	}
	return &pbcenter.CreateQuotaResponse{
		QuotaId: "test",
	}, nil
}
