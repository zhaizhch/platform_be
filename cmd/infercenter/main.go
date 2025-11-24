// Package main is the main package for the infercenter server.
package main

import (
	"context"
	"fmt"
	"os"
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
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/infra/metrics"

	"github.com/spf13/pflag"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
)

// mergeConfigWithArgs 将配置文件中的配置与命令行参数合并
func mergeConfigWithArgs(args *Arguments, cfg *config.Configuration) {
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
	args *Arguments,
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

func main() {
	args := NewServerOptions()
	args.AddFlags(pflag.CommandLine)
	pflag.Parse()

	authBuilder := authFuncBuilder
	if args.DisableAuth {
		authBuilder = nil
	}

	var opts server.Options
	opts.Name = "infercenter"
	opts.BindingHost = args.BindingHost
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.GatewayPort = args.GatewayPort
	opts.ConfigPath = args.ConfigPath
	opts.EnableComponentDB = true
	opts.EnableComponentMQ = true
	opts.EnableGateway = true
	opts.AuthFuncBuilder = authBuilder
	opts.LogLevel = zapcore.Level(args.LogLevel) //nolint:gosec // 后面会校验

	// 配置HTTP header到gRPC请求字段的映射，确保认证信息正确传递
	opts.ExtractIncomingMetadataFields = server.DefaultExtractIncomingMetadataFields

	opts.ResourceClientOptions = &client.ResourceClientOptions{
		Master:         args.Master,
		KubeConfig:     args.KubeConfig,
		FakeK8S:        args.FakeK8SClient,
		CenterEndpoint: args.CenterEndpoint,
		FakeCenter:     args.FakeCenterClient,
		FakeQMClient:   args.FakeQuotaManagerClient,
		QmClient:       nil, // 这里传nil，因为infercenter启动阶段不依赖
	}
	platformConn := createConnectionOrDie(opts.ResourceClientOptions)

	infercenter, err := server.NewPlatformServer(&opts)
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

	// 创建推理服务，初始状态为非leader
	qmEndpoint := args.QuotaManagerEndpoint
	if args.FakeQuotaManagerClient {
		qmEndpoint = ""
	}
	inferService, err := infsvc.NewService(factory, infercenter.GetComponents(), platformConn, qmEndpoint)
	if err != nil {
		zap.S().Panic("failed to create onlineinference manager service: %v", err)
	}

	infercenter.RegisterService(inferService)

	// 注册健康状态轮询器（在主节点启动时会自动启动）
	if cfg != nil {
		if err := metrics.RegisterHealthPoller(infercenter.GetComponents().GetDB(), cfg); err != nil {
			zap.S().Warnf("Failed to register health poller: %v", err)
		}
	}

	// 创建选主管理器
	leaderMgr := &leaderElectionManager{
		shutdownChan: make(chan struct{}),
		inferService: inferService.(*infsvc.Service),
	}
	if err := setupLeaderElection(args, infercenter, leaderMgr, cfg); err != nil {
		zap.S().Panic("failed to setup leader election: %v", err)
	}

	// 将选主管理器作为Runner添加到服务器
	if leaderMgr.leaderManager != nil {
		infercenter.AddRunner(leaderMgr)
	}

	zap.S().With(
		"binding-host", args.BindingHost,
		"service-port", args.ServicePort,
		"gateway-port", args.GatewayPort,
		"monitor-port", args.MonitorPort,
		"center-endpoint", args.CenterEndpoint,
		"qm-endpoint", args.QuotaManagerEndpoint,
		"leader-election-enabled", !args.DisableLeaderElection,
	).Info("starting infercenter with arguments")

	// 在goroutine中监听从主变成备的信号，为了防止脑裂直接退出
	go func() {
		<-leaderMgr.shutdownChan
		zap.S().Info("Received shutdown signal due to leadership loss, exiting...")
		os.Exit(0)
	}()

	infercenter.Serve()
}
