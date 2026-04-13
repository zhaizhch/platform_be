// Package main is the main package for the infercenter server.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/leaderelection"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	infsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
)

// mergeConfigWithArgs 将配置文件中的配置与命令行参数合并
func mergeConfigWithArgs(args *config.Arguments, cfg *config.Configuration) {
	if cfg == nil {
		return
	}

	// 从通用配置中提取 infercenter 相关配置
	inferCfg := cfg.InferCenter

	// 只处理选主配置，其他参数都通过命令行获得

	// 选主配置 - 只有disable参数通过命令行控制，其他都从配置文件读取
	if !args.DisableLeaderElection && !inferCfg.LeaderElection.Enabled {
		args.DisableLeaderElection = true
	}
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

// setupLeaderElection 设置选主管理器
func setupLeaderElection(
	args *config.Arguments,
	platformServer server.PlatformServer,
	leaderMgr *leaderElectionManager,
	cfg *config.Configuration,
) error {
	if args.DisableLeaderElection {
		zap.S().Info("Leader election is disabled, running as single instance")
		leaderMgr.setLeaderStatus(true) // 如果禁用选主，直接设为leader
		return nil
	}

	// 如果启用了fake k8s client，禁用选主功能
	if args.FakeK8SClient {
		zap.S().Warn("Fake K8s client is enabled, disabling leader election and running as single instance")
		leaderMgr.setLeaderStatus(true)
		return nil
	}

	resourceClient := platformServer.GetResourceClient()
	if resourceClient == nil {
		return fmt.Errorf("resource client is not available")
	}

	// 创建身份标识：HOSTNAME + 进程号
	hostname := os.Getenv("HOSTNAME")
	if hostname == "" {
		hostname = "unknown"
	}
	identity := fmt.Sprintf("%s-%d", hostname, os.Getpid())

	// 创建选主配置
	config := leaderelection.Config{
		LockName:      cfg.InferCenter.LeaderElection.LockName,
		LockNamespace: cfg.InferCenter.LeaderElection.LockNamespace,
		Identity:      identity,
		// 下面的默认值会从配置文件里覆盖
		LeaseDuration: 15 * time.Second,
		RenewDeadline: 10 * time.Second,
		RetryPeriod:   2 * time.Second,
	}

	// 如果配置文件中有选主时间配置，使用配置文件中的值
	if cfg != nil && cfg.InferCenter.LeaderElection.LeaseDuration != 0 {
		config.LeaseDuration = cfg.InferCenter.LeaderElection.LeaseDuration
	}
	if cfg != nil && cfg.InferCenter.LeaderElection.RenewDeadline != 0 {
		config.RenewDeadline = cfg.InferCenter.LeaderElection.RenewDeadline
	}
	if cfg != nil && cfg.InferCenter.LeaderElection.RetryPeriod != 0 {
		config.RetryPeriod = cfg.InferCenter.LeaderElection.RetryPeriod
	}

	// 创建选主回调函数
	callbacks := leaderelection.LeaderCallbacks{
		OnStartedLeading: func(_ context.Context) {
			zap.S().Infof("Started leading with identity: %s", config.Identity)
			// setLeaderStatus 内部会处理数据同步和MQ消费者启动
			leaderMgr.setLeaderStatus(true)
		},
		OnStoppedLeading: func() {
			zap.S().Infof("Stopped leading with identity: %s", config.Identity)
			leaderMgr.setLeaderStatus(false)
		},
		OnNewLeader: func(identity string) {
			zap.S().Infof("New leader elected: %s", identity)
		},
	}

	// 创建选主管理器
	manager, err := leaderelection.NewManager(config, resourceClient, callbacks)
	if err != nil {
		return fmt.Errorf("failed to create leader election manager: %w", err)
	}

	leaderMgr.leaderManager = manager
	return nil
}

// createConnectionOrDie 创建连接到PlatformCenter的gRPC连接 (failover时对账需要JM的连接)
func createConnectionOrDie(copts *client.ResourceClientOptions) *grpc.ClientConn {
	var platformConn *grpc.ClientConn
	var err error
	if copts.FakeCenter {
		platformConn = nil
	} else {
		// platform-center是多实例的, 设置负载均衡策略为轮询
		// 需要单独为gRPC端口建立无头服务: "dns:///my-grpc-svc.my-ns.svc.cluster.local:50051"
		const svcConfig = `{"loadBalancingPolicy":"round_robin"}`
		platformConn, err = grpc.NewClient(
			copts.CenterEndpoint,
			append(
				grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout)),
				grpc.WithDefaultServiceConfig(svcConfig),
			)...,
		)
		if err != nil {
			zap.S().Panic("failed to connect to platform-center(%s): %v", copts.CenterEndpoint, err)
		}
	}

	return platformConn
}

// buildServerOptions 构建服务器选项
func buildServerOptions(args *config.Arguments) server.Options {
	authBuilder := authFuncBuilder
	if args.DisableAuth {
		authBuilder = nil
	}

	opts := server.Options{
		Name:                          "infercenter",
		BindingHost:                   args.BindingHost,
		ServicePort:                   args.ServicePort,
		MonitorPort:                   args.MonitorPort,
		GatewayPort:                   args.GatewayPort,
		ConfigPath:                    args.ConfigPath,
		EnableComponentDB:             true,
		EnableComponentMQ:             true,
		EnableGateway:                 true,
		AuthFuncBuilder:               authBuilder,
		LogLevel:                      zapcore.Level(args.LogLevel), //nolint:gosec // 后面会校验
		ExtractIncomingMetadataFields: server.DefaultExtractIncomingMetadataFields,
		ResourceClientOptions: &client.ResourceClientOptions{
			Master:         args.Master,
			KubeConfig:     args.KubeConfig,
			FakeK8S:        args.FakeK8SClient,
			CenterEndpoint: args.CenterEndpoint,
			FakeCenter:     args.FakeCenterClient,
			FakeQMClient:   args.FakeQuotaManagerClient,
			QmClient:       nil, // 这里传nil，因为infercenter启动阶段不依赖
		},
	}

	return opts
}

// initializeService 初始化推理服务
func initializeService(
	factory *runtime.FactoryWithAdapter,
	comps components.PlatformComponents,
	platformConn *grpc.ClientConn,
	qmEndpoint string,
) (*infsvc.Service, error) {
	svc, err := infsvc.NewService(factory, comps, platformConn, qmEndpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to create onlineinference manager service: %w", err)
	}
	return svc.(*infsvc.Service), nil
}

// setupShutdownHandler 设置关闭处理器
func setupShutdownHandler(leaderMgr *leaderElectionManager) {
	go func() {
		<-leaderMgr.shutdownChan
		zap.S().Info("Received shutdown signal due to leadership loss, exiting...")
		os.Exit(0)
	}()
}

func main() {
	args := (&config.Arguments{
		BindingHost:    "",
		ServicePort:    22111,
		MonitorPort:    22112,
		GatewayPort:    22113,
		ConfigPath:     filepath.Join("configs", "*", "*.yaml"),
		TemplatePath:   "template",
		LogLevel:       0,
		CenterEndpoint: "localhost:21111",
		QMEndpoint:     "localhost:31111",
	}).Parse()

	opts := buildServerOptions(args)
	platformConn := createConnectionOrDie(opts.ResourceClientOptions)

	infercenter, err := server.NewPlatformServer(&opts)
	if err != nil {
		panic(err)
	}

	cfg := config.GetConfig()
	if cfg != nil {
		mergeConfigWithArgs(args, cfg)
	}

	factory, err := runtime.NewFactoryWithAdapter(args.TemplatePath)
	if err != nil {
		zap.S().Panic("failed to initialize template factory: %v", err)
	}

	qmEndpoint := args.QMEndpoint
	if args.FakeQuotaManagerClient {
		qmEndpoint = ""
	}

	inferService, err := initializeService(factory, infercenter.GetComponents(), platformConn, qmEndpoint)
	if err != nil {
		zap.S().Panic("%v", err)
	}

	infercenter.RegisterService(inferService)

	if cfg != nil {
		if err := inferService.InitHealthPoller(cfg); err != nil {
			zap.S().Warnf("Failed to initialize health poller: %v", err)
		}
		if err := inferService.InitStuckSendingHousekeeping(cfg); err != nil {
			zap.S().Warnf("Failed to initialize stuck-sending housekeeping: %v", err)
		}
		inferService.InitInferServingEventDaemons(cfg)
	}

	leaderMgr := &leaderElectionManager{
		shutdownChan: make(chan struct{}),
		inferService: inferService,
	}
	if err := setupLeaderElection(args, infercenter, leaderMgr, cfg); err != nil {
		zap.S().Panic("failed to setup leader election: %v", err)
	}

	if leaderMgr.leaderManager != nil {
		infercenter.AddRunner(leaderMgr)
	}

	zap.S().With(
		"binding-host", args.BindingHost,
		"service-port", args.ServicePort,
		"gateway-port", args.GatewayPort,
		"monitor-port", args.MonitorPort,
		"center-endpoint", args.CenterEndpoint,
		"qm-endpoint", args.QMEndpoint,
		"leader-election-enabled", !args.DisableLeaderElection,
	).Info("starting infercenter with arguments")

	setupShutdownHandler(leaderMgr)
	infercenter.Serve()
}
