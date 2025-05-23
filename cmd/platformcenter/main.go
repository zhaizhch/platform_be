package main

import (
	"flag"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/quotamanager/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type arguments struct {
	Name string

	ServicePort   int
	MonitorPort   int
	GatewayPort   int
	EnableGateway bool

	quotaManagerEndpoint string

	LogLevel int

	ConfigPath string
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "platform-center", "Name of this server instance.")

	flag.IntVar(&args.ServicePort, "service-port", 10080, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 10081, "A port for collect monitor metrics.")

	flag.BoolVar(&args.EnableGateway, "gateway", true, "enable the support of http gateway.")
	flag.IntVar(&args.GatewayPort, "gateway-port", 10082, "The server's http serving port.")

	flag.StringVar(&args.quotaManagerEndpoint, "quota-manager-endpoint", "localhost:10240", "Name of this server instance.")

	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	flag.StringVar(&args.ConfigPath, "config-path", "./configs/*/*/*.yaml", "Path to configuration file.")

	flag.Parse()

	return
}

func main() {
	args := parseArguments()

	var opts server.Options
	opts.Name = args.Name
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.EnableGateway = args.EnableGateway
	opts.GatewayPort = args.GatewayPort
	opts.LogLevel = zapcore.Level(args.LogLevel)
	opts.ConfigPath = args.ConfigPath

	platformServer, err := server.NewPlatformServer(opts)
	if err != nil {
		panic(err)
	}

	quotaManagerService, err := service.NewQuotaManagerService(args.quotaManagerEndpoint)
	if err != nil {
		zap.S().Errorf("failed to create quota manager service: %v", err)
	}
	platformServer.RegisterService(quotaManagerService)

	zap.S().With("service-port", args.ServicePort,
		"gateway-port", args.GatewayPort,
		"monitor-port", args.MonitorPort,
		"gateway", args.EnableGateway,
	).Info("start arguments")
	platformServer.Serve()
}
