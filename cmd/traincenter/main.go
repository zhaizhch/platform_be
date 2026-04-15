// Package main provide train/batch-job service
package main

import (
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	batchsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/service"
	trainsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/service"
	workspacesvc "gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// mergeConfigWithArgs 将配置文件中的配置与命令行参数合并
func mergeConfigWithArgs(args *config.Arguments, cfg *config.Configuration) {
	if cfg == nil {
		return
	}

	// 从通用配置中提取 train center 相关配置
	trainCfg := cfg.Train

	zap.S().Info("TrainCenter config: %+v, %+v", args, trainCfg)
}

// authFuncBuilder 认证函数构建器
func authFuncBuilder(comps components.PlatformComponents) (authn.AuthFunc, error) {
	// do auth related initialization
	if err := authn.Init(comps.GetDB()); err != nil {
		return nil, err
	}
	// 实现认证相关的逻辑
	return authn.ValidateAuth, nil
}

func main() {
	args := (&config.Arguments{
		BindingHost:    "",
		ServicePort:    23111,
		MonitorPort:    23112,
		GatewayPort:    23113,
		ConfigPath:     filepath.Join("configs", "*", "*.yaml"),
		TemplatePath:   "template",
		LogLevel:       0,
		CenterEndpoint: "localhost:21111",
		QMEndpoint:     "localhost:31111",
	}).Parse()

	authBuilder := authFuncBuilder
	if args.DisableAuth {
		authBuilder = nil
	}

	var opts server.Options
	opts.Name = "traincenter"
	opts.BindingHost = args.BindingHost
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.GatewayPort = args.GatewayPort
	opts.ConfigPath = args.ConfigPath
	opts.EnableComponentDB = true
	opts.EnableComponentMQ = true
	opts.EnableComponentRedis = true
	opts.EnableGateway = true
	opts.AuthFuncBuilder = authBuilder
	opts.LogLevel = zapcore.Level(args.LogLevel) //nolint:gosec // 后面会校验

	// 配置HTTP header到gRPC请求字段的映射，确保认证信息正确传递
	opts.ExtractIncomingMetadataFields = server.DefaultExtractIncomingMetadataFields

	opts.ResourceClientOptions = &client.ResourceClientOptions{
		CenterEndpoint: args.CenterEndpoint,
		FakeCenter:     args.FakeCenterClient,
		FakeQMClient:   args.FakeQuotaManagerClient,
		FakeK8S:        args.FakeK8SClient,
		QmClient:       nil, // 这里传nil，因为infercenter启动阶段不依赖
	}

	platformConn := client.CreateConnectionOrDie(opts.ResourceClientOptions)
	trainCenter, err := server.NewPlatformServer(&opts)
	if err != nil {
		panic(err)
	}

	// 在 NewPlatformServer 之后获取配置
	cfg := config.GetConfig()
	if cfg != nil {
		// 合并配置
		mergeConfigWithArgs(args, cfg)
	}
	factory, err := runtime.NewFactoryWithAdapter(args.TemplatePath)
	if err != nil {
		zap.S().Panic("failed to initialize template factory: %v", err)
	}

	// 创建训练中心，
	qmEndpoint := args.QMEndpoint
	trainService, err := trainsvc.NewTrainService(trainCenter.GetComponents(), qmEndpoint, platformConn, factory)
	if err != nil {
		zap.S().Panic("failed to create train manager service: %v", err)
	}

	// 创建批处理任务中心服务
	batchService, err := batchsvc.NewBatchService(trainCenter.GetComponents(), qmEndpoint, platformConn, factory)
	if err != nil {
		zap.S().Panic("failed to create batch jobs manager service: %v", err)
	}

	// 创建workspace服务
	workspaceService, err := workspacesvc.NewWorkspaceService(trainCenter.GetComponents(), qmEndpoint,
		platformConn, factory)
	if err != nil {
		zap.S().Panic("failed to create workspace service: %v", err)
	}

	trainCenter.RegisterService(trainService)
	trainCenter.RegisterService(batchService)
	trainCenter.RegisterService(workspaceService)

	zap.S().With(
		"binding-host", args.BindingHost,
		"service-port", args.ServicePort,
		"gateway-port", args.GatewayPort,
		"monitor-port", args.MonitorPort,
		"center-endpoint", args.CenterEndpoint,
		"qm-endpoint", args.QMEndpoint,
	).Info("starting train/batch-job center with arguments")

	// 启动服务
	trainCenter.Serve()
}
