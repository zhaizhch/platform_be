package server

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
)

// PlatformService represented an implemented gprc.Service
type PlatformService interface {
	AttachToServer(server *grpc.Server)

	IsAllClientConnected() bool

	CollectMetrics() []prometheus.Collector

	ServiceName() string
}

// ServiceHandlerRegisterFn is the grpc-gateway generated function to register to a started
// http server.
type ServiceHandlerRegisterFn func(context.Context, *runtime.ServeMux, *grpc.ClientConn) error

// PlatformServiceWithGateway interface
type PlatformServiceWithGateway interface {
	PlatformService

	// Return the grpc-gateway generated service handler register function.
	GetServiceHandlerRegisterFn() ServiceHandlerRegisterFn

	// GetDownwardClientConn retrieves a downward client connection by name.
	GetDownwardClientConn(name string) *grpc.ClientConn
}

// PlatformHTTPService interface
type PlatformHTTPService interface {
	// RegisterHandlers register http handlers
	RegisterHandlers(engine *gin.Engine, authenticator gin.HandlerFunc)
}

// PlatformServiceBase base
type PlatformServiceBase struct {
	downwardClientConns map[string]*grpc.ClientConn
}

// AddDownwardClientConn add downward client conn
func (s *PlatformServiceBase) AddDownwardClientConn(name string, cc *grpc.ClientConn) {
	if s.downwardClientConns == nil {
		s.downwardClientConns = make(map[string]*grpc.ClientConn)
	}
	s.downwardClientConns[name] = cc
}

// GetDownwardClientConn retrieves a downward client connection by name.
// Returns nil if the connection doesn't exist or if the connection map is not initialized.
func (s *PlatformServiceBase) GetDownwardClientConn(name string) *grpc.ClientConn {
	if s.downwardClientConns == nil {
		return nil
	}
	return s.downwardClientConns[name]
}

// IsAllClientConnected check all client connected
// The status is idle, but attempting to connect is considered to be on ready
func (s *PlatformServiceBase) IsAllClientConnected() bool {
	for name, cc := range s.downwardClientConns {
		state := cc.GetState()
		if state == connectivity.Ready {
			continue
		}

		if state == connectivity.Idle {
			cc.Connect()
			continue
		}
		zap.S().With(
			"name", name,
			"state", cc.GetState(),
		).Warn("IsAllClientConnected not connected")
		return false
	}

	return true
}
