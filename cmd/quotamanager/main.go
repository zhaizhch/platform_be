package main

import (
	"flag"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type arguments struct {
	Name string

	ServicePort   int
	MonitorPort   int
	GatewayPort   int
	EnableGateway bool

	LogLevel int
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "quota-manager", "Name of this server instance.")

	flag.IntVar(&args.ServicePort, "service-port", 10240, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 10241, "A port for collect monitor metrics.")

	flag.BoolVar(&args.EnableGateway, "gateway", true, "enable the support of http gateway.")
	flag.IntVar(&args.GatewayPort, "gateway-port", 10242, "The server's http serving port.")

	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")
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

	quotaServer, err := server.NewPlatformServer(opts)
	if err != nil {
		panic(err)
	}

	quotaService, _ := service.NewQuotaManagerService()
	quotaServer.RegisterService(quotaService)

	zap.S().With(
		"service-port", args.ServicePort,
		"gateway-port", args.GatewayPort,
		"monitor-port", args.MonitorPort,
		"gateway", args.EnableGateway,
	).Info("start arguments")
	quotaServer.Serve()
}
