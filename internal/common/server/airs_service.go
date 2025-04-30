package server

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
)

// AirsService represented an implemented gprc.Service
type AirsService interface {
	AttachToServer(server *grpc.Server)

	IsAllClientConnected() bool

	CollectMetrics() []prometheus.Collector

	ServiceName() string
}

// ServiceHandlerRegisterFn is the grpc-gateway generated function to register to a started
// http server.
type ServiceHandlerRegisterFn func(context.Context, *runtime.ServeMux, *grpc.ClientConn) error

// AirsServiceWithGateway interface
type AirsServiceWithGateway interface {
	AirsService

	// Return the grpc-gateway generated service handler register function.
	GetServiceHandlerRegisterFn() ServiceHandlerRegisterFn
}

// AirsHTTPService interface
type AirsHTTPService interface {
	// RegisterHandlers register http handlers
	RegisterHandlers(engine *gin.Engine, authenticator gin.HandlerFunc)
}

// AirsServiceBase base
type AirsServiceBase struct {
	downwardClientConns map[string]*grpc.ClientConn
}

// AddDownwardClientConn add downward client conn
func (s *AirsServiceBase) AddDownwardClientConn(name string, cc *grpc.ClientConn) {
	if s.downwardClientConns == nil {
		s.downwardClientConns = make(map[string]*grpc.ClientConn)
	}
	s.downwardClientConns[name] = cc
}

// IsAllClientConnected check all client connected
// The status is idle, but attempting to connect is considered to be on ready
func (s *AirsServiceBase) IsAllClientConnected() bool {
	for name, cc := range s.downwardClientConns {
		state := cc.GetState()
		if state == connectivity.Ready {
			continue
		}

		if state == connectivity.Idle {
			cc.Connect()
			continue
		}
		logrus.WithFields(logrus.Fields{"name": name, "state": cc.GetState()}).Warn("IsAllClientConnected not connected")
		return false
	}

	return true
}
