// Package main provides the entry point for the ImageWorker service.
package main

import (
	"flag"
	"os"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/imageworker/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func parseOptions() (options server.Options) {
	var logLevel int
	var fakeRegistry bool

	flag.StringVar(&options.Name, "name", "ImageWorker", "The name of image worker.")

	flag.IntVar(&options.ServicePort, "service-port", 8000, "The port for gRPC server.")
	flag.IntVar(&options.MonitorPort, "monitor-port", 8001, "The port for monitoring metrics.")
	flag.IntVar(&options.GatewayPort, "gateway-port", 8443, "The port for HTTP gateway server.")

	flag.StringVar(&options.ConfigPath, "config-path", "", "Path to configuration file.")
	flag.IntVar(&logLevel, "log-level", int(zapcore.InfoLevel), "level of this server instance's log.")
	flag.BoolVar(
		&fakeRegistry,
		"fake-registry",
		false,
		"Run imageworker with fake registry implementation (for localfvt)",
	)

	flag.Parse()

	options.LogLevel = zapcore.Level(logLevel) //nolint:gosec // flag donot support int8
	if fakeRegistry {
		os.Setenv("FAKE_REGISTRY", "true") //nolint:errcheck // Ignore unlikely error
	}

	return options
}

func main() {
	options := parseOptions()

	var opts server.Options
	opts.Name = options.Name
	opts.ServicePort = options.ServicePort
	opts.MonitorPort = options.MonitorPort
	opts.GatewayPort = options.GatewayPort
	opts.ConfigPath = options.ConfigPath
	opts.LogLevel = options.LogLevel

	opts.EnableComponentDB = true
	opts.EnableComponentRedis = false
	opts.EnableComponentMQ = true
	opts.EnableGateway = false
	opts.DisablePanicRecovery = false

	srv, err := server.NewPlatformServer(&opts)
	if err != nil {
		zap.S().Panic(err)
	}

	zap.S().Infof("Starting image worker with options: %+v", options)

	db := srv.GetComponents().GetDB()
	if db == nil {
		zap.S().Panic("failed to get db component")
	}

	mq := srv.GetComponents().GetMQ()
	if mq == nil {
		zap.S().Panic("failed to get mq component")
	}

	srv.RegisterService(service.NewService(db, mq))

	srv.Serve()
}
