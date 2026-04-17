// Package main is the entry point for the LabelManager Controller (LMC).
// Single-pod deployment. No gateway, no auth.
// Accepts internal gRPC calls from the LabelManager APIServer only.
package main

import (
	"flag"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	lmcsvc "gitlab.bjuci.io/platform-be/internal/labelmanager/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type arguments struct {
	Name                string
	BindingHost         string
	ServicePort         int
	MonitorPort         int
	ConfigPath          string
	LogLevel            int
	CenterEndpoint      string
	InferCenterEndpoint string
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "LabelManager", "Name of this server instance.")
	flag.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	flag.IntVar(&args.ServicePort, "service-port", 34111, "The server's gRPC serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 34112, "A port for collecting monitor metrics.")
	flag.StringVar(&args.ConfigPath, "config-path", "", "Path to configuration file.")
	flag.IntVar(&args.LogLevel, "log-level", 0, "Log level.")
	flag.StringVar(&args.CenterEndpoint, "center-endpoint", "", "gRPC endpoint of Platform Center.")
	flag.StringVar(&args.InferCenterEndpoint, "infer-center-endpoint", "", "gRPC endpoint of Infer Center.")
	flag.Parse()
	return args
}

func main() {
	args := parseArguments()

	var opts server.Options
	opts.Name = args.Name
	opts.BindingHost = args.BindingHost
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.LogLevel = zapcore.Level(args.LogLevel) //nolint // zapcore.Level is int8
	opts.ConfigPath = args.ConfigPath
	opts.EnableComponentDB = true

	srv, err := server.NewPlatformServer(&opts)
	if err != nil {
		zap.S().Panic(err)
	}

	zap.S().With(
		"binding-host", args.BindingHost,
		"service-port", args.ServicePort,
		"monitor-port", args.MonitorPort,
	).Infof("Start LabelManager Controller with arguments: %+v", args)

	initializeOrDie(srv)

	lmcService, err := lmcsvc.NewLMCService(srv.GetComponents())
	if err != nil {
		zap.S().Panicf("failed to create LMC service: %v", err)
	}

	srv.RegisterService(lmcService)
	srv.Serve()
}

func initializeOrDie(srv server.PlatformServer) {
	srv.Init()
}
