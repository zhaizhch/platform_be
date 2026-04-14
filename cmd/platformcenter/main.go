// Package main is the main package for the platformcenter server.
package main

import (
	"fmt"
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/server"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func main() {
	args := (&config.Arguments{
		BindingHost:                "",
		ServicePort:                21111,
		MonitorPort:                21112,
		GatewayPort:                21113,
		ConfigPath:                 filepath.Join("configs", "*", "*.yaml"),
		TemplatePath:               "template",
		QuotaManagerEndpoint:       "localhost:31111",
		InternalJobManagerEndpoint: "localhost:21111",
		DataWorkerEndpoint:         "http://localhost:8081",
		LabelManagerEndpoint:       "localhost:34111",
	}).Parse()

	authBuilder := authFuncBuilder
	if args.DisableAuth {
		authBuilder = nil
	}

	var opts server.Options
	opts.Name = "platformcenter"
	opts.BindingHost = args.BindingHost
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.GatewayPort = args.GatewayPort
	opts.LogLevel = zapcore.Level(args.LogLevel) //nolint:gosec // 后面会校验
	opts.ConfigPath = args.ConfigPath
	opts.EnableComponentDB = !args.NoDatabase
	// 启用 Redis 组件，否则 failover 会拿到 nil 的 redis client
	opts.EnableComponentRedis = true
	opts.EnableComponentMQ = true
	opts.EnableGateway = true
	opts.AuthFuncBuilder = authBuilder
	// 配置HTTP header到gRPC请求字段的映射，确保认证信息正确传递
	opts.ExtractIncomingMetadataFields = server.DefaultExtractIncomingMetadataFields
	// 配置gRPC metadata到HTTP响应头的映射，用于Nginx auth_request
	opts.ExportOutgoingMetadataFields = map[string]string{
		"x-error-code":    "x-error-code",
		"x-error-reason":  "x-error-reason",
		"x-error-message": "x-error-message",
	}

	platformServer, err := server.NewPlatformServer(&opts)
	if err != nil {
		panic(err)
	}

	svcs, err := BuildServices(platformServer, args)
	if err != nil {
		panic(fmt.Sprintf("failed to build services: %v", err))
	}
	for _, svc := range svcs {
		platformServer.RegisterService(svc)
	}

	zap.S().With(
		"binding-host", args.BindingHost,
		"service-port", args.ServicePort,
		"gateway-port", args.GatewayPort,
		"monitor-port", args.MonitorPort,
	).Info("start arguments")
	platformServer.Init()
	platformServer.Serve()
}
