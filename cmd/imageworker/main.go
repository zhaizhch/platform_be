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

func parseOptions() (options server.Options, quotaManagerEndpoint string, centerEndpoint string) {
	var logLevel int
	var fakeRegistry bool

	flag.StringVar(&options.Name, "name", "ImageWorker", "The name of image worker.")

	flag.StringVar(&options.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	flag.IntVar(&options.ServicePort, "service-port", 8000, "The port for gRPC server.")
	flag.IntVar(&options.MonitorPort, "monitor-port", 8001, "The port for monitoring metrics.")
	flag.IntVar(&options.GatewayPort, "gateway-port", 8443, "The port for HTTP gateway server.")

	flag.StringVar(&options.ConfigPath, "config-path", "", "Path to configuration file.")
	flag.IntVar(&logLevel, "log-level", int(zapcore.InfoLevel), "level of this server instance's log.")
	flag.StringVar(&quotaManagerEndpoint, "quota-manager-endpoint", "", "Override quota manager endpoint.")
	flag.StringVar(&centerEndpoint, "center-endpoint", "", "Override platform center endpoint.")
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

	return options, quotaManagerEndpoint, centerEndpoint
}

func main() {
	options, quotaManagerEndpoint, centerEndpoint := parseOptions()

	options.EnableComponentDB = true
	options.EnableComponentRedis = false
	options.EnableComponentMQ = true
	options.EnableGateway = false
	options.DisablePanicRecovery = false

	srv, err := server.NewPlatformServer(&options)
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

	srv.RegisterService(service.NewService(db, mq, quotaManagerEndpoint, centerEndpoint))

	srv.Serve()
}
