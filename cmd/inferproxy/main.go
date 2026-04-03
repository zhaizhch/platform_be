// Package envoy exp_proc
package main

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/auth"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/service"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	"github.com/spf13/pflag"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	args := NewServerOptions()
	args.AddFlags(pflag.CommandLine)
	pflag.Parse()

	// Create connection to infercenter
	inferConn, err := createInfercenterConnection(args)
	if err != nil {
		zap.S().Panicf("Failed to connect to infercenter: %v", err)
	}
	defer func() {
		if err = inferConn.Close(); err != nil {
			zap.S().Panicf("Failed to close infercenter connection: %v", err)
		}
	}()

	// Create inference service client
	inferClient := pb.NewOnlineInferenceServiceClient(inferConn)

	// Build auth handler registry for non-inference paths (APP, Jupyter, ...)
	registry, err := auth.NewRegistry()
	if err != nil {
		zap.S().Panicf("Failed to create auth registry: %v", err)
	}
	registry.Register(auth.NewAppAuthHandler(inferClient))

	// Create extprocess service
	extProcessService, err := service.NewService(
		inferClient,
		service.WithRegistry(registry),
		service.WithCookieName(args.PlatformCookieName),
	)
	if err != nil {
		zap.S().Panicf("Failed to create ext_proc services: %v", err)
	}

	// Build PlatformServer options
	opts := server.Options{
		Name:                 "inferproxy",
		BindingHost:          args.BindingHost,
		ServicePort:          args.ServicePort,
		MonitorPort:          args.MonitorPort,
		ConfigPath:           args.ConfigPath,
		UseEmptyGrpcServer:   true,                         // Use empty gRPC server without interceptors
		LogLevel:             zapcore.Level(args.LogLevel), //nolint:gosec // 后面会校验
		EnableComponentDB:    false,
		EnableComponentRedis: false,
		EnableComponentMQ:    false,
		EnableGateway:        false,
		EnableUnixSocket:     args.EnableUnixSocket,
		UnixSocketPath:       args.UnixSocketPath,
	}

	// Create PlatformServer
	platformServer, err := server.NewPlatformServer(&opts)
	if err != nil {
		zap.S().Panicf("Failed to create PlatformServer: %v", err)
	}

	// Register inferproxy service
	platformServer.RegisterService(extProcessService)

	zap.S().With(
		"service-port", args.ServicePort,
		"monitor-port", args.MonitorPort,
		"infercenter-endpoint", args.InfercenterEndpoint,
	).Info("inferproxy started")

	// Start server (this will block until shutdown)
	platformServer.Init()
	platformServer.Serve()
}

// createInfercenterConnection creates a connection to infercenter
func createInfercenterConnection(args *Arguments) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(
		args.InfercenterEndpoint,
		append(
			grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout)),
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to infercenter(%s): %w", args.InfercenterEndpoint, err)
	}

	return conn, nil
}
