// Package main provides the entry point for the ImageWorker service.
package main

import (
	"flag"

	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/imageworker/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func parseOptions() (options server.Options) {
	var logLevel int

	flag.StringVar(&options.Name, "name", "ImageWorker", "The name of image worker.")

	flag.IntVar(&options.ServicePort, "service-port", 8000, "The port for gRPC server.")
	flag.IntVar(&options.MonitorPort, "monitor-port", 8001, "The port for monitoring metrics.")
	flag.IntVar(&options.GatewayPort, "gateway-port", 8443, "The port for HTTP gateway server.")

	flag.StringVar(&options.ConfigPath, "config-path", "", "Path to configuration file.")
	flag.IntVar(&logLevel, "log-level", int(zapcore.InfoLevel), "level of this server instance's log.")

	flag.Parse()

	options.LogLevel = zapcore.Level(logLevel) //nolint:gosec // flag donot support int8

	return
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
	opts.EnableGateway = true
	opts.DisablePanicRecovery = false

	srv, err := server.NewPlatformServer(opts)
	if err != nil {
		zap.S().Panic(err)
	}

	zap.S().With(
		"service-port", options.ServicePort,
		"monitor-port", options.MonitorPort,
		"gateway-port", options.GatewayPort,
		"log-level", options.LogLevel,
		"config-path", options.ConfigPath,
	).Info("Start Job Manager with options", "options", options)

	db := srv.GetComponents().GetDB()
	if db == nil {
		zap.S().Panic("failed to get db component")
	}

	// TODO: use message queue when ready.
	// mq := srv.GetComponents().GetMQ()
	// if mq == nil {
	// 	zap.S().Panic("failed to get mq component")
	// }

	srv.RegisterService(service.NewService(db, nil))

	srv.Serve()
}
