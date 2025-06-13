package main

import (
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager"

	"github.com/spf13/pflag"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func main() {
	args := NewServerOptions()
	args.AddFlags(pflag.CommandLine)
	pflag.Parse()

	authBuilder := authFuncBuilder
	if args.DisableAuth {
		authBuilder = nil
	}

	var opts server.Options
	opts.Name = "platformcenter"
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.GatewayPort = args.GatewayPort
	opts.LogLevel = zapcore.Level(args.LogLevel)
	opts.ConfigPath = args.ConfigPath
	opts.EnableGateway = true
	opts.AuthFuncBuilder = authBuilder

	platformServer, err := server.NewPlatformServer(opts)
	if err != nil {
		panic(err)
	}

	svcs, err := BuildServices(args)
	if err != nil {
		panic(fmt.Sprintf("failed to build services: %v", err))
	}
	for _, svc := range svcs {
		platformServer.RegisterService(svc)
	}

	iamService, err := authmanager.NewPlatformAuthService()
	if err != nil {
		panic(fmt.Sprintf("failed to create IAM service: %v", err))
	}
	platformServer.RegisterService(iamService)

	zap.S().With("service-port", args.ServicePort,
		"gateway-port", args.GatewayPort,
		"monitor-port", args.MonitorPort,
	).Info("start arguments")
	platformServer.Serve()
}
