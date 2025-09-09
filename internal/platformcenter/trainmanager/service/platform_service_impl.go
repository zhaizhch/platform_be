// Package service implements the gRPC service for managing training tasks.
package service

import (
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

// trainPlatformServiceHelper 实现了平台服务接口中的样板方法
type trainPlatformServiceHelper struct {
	serviceName string
}

// newTrainPlatformServiceHelper 创建一个新的平台服务助手实例
func newTrainPlatformServiceHelper(serviceName string) *trainPlatformServiceHelper {
	return &trainPlatformServiceHelper{
		serviceName: serviceName,
	}
}

// AttachToServer 绑定服务到 gRPC 服务器
func (h *trainPlatformServiceHelper) AttachToServer(srv *grpc.Server, trainService pb.TrainServiceServer) {
	pb.RegisterTrainServiceServer(srv, trainService)
}

// GetServiceHandlerRegisterFn 返回 grpc-gateway 处理器注册函数
func (h *trainPlatformServiceHelper) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return pb.RegisterTrainServiceHandler
}

// CollectMetrics 返回服务的 Prometheus 收集器
func (h *trainPlatformServiceHelper) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName 返回服务名称
func (h *trainPlatformServiceHelper) ServiceName() string {
	return h.serviceName
}
