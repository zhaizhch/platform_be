// Package qm
package main

import (
	"flag"
	"strconv"

	authsrv "gitlab.bjuci.io/platform-be/internal/authmanager/service"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pmcsrv "gitlab.bjuci.io/platform-be/internal/projectmanager/service"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/service"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/local"
	"gitlab.bjuci.io/platform-be/internal/storagemanager/filesystem/mock"
	smmgr "gitlab.bjuci.io/platform-be/internal/storagemanager/manager"
	smsvc "gitlab.bjuci.io/platform-be/internal/storagemanager/service"
	pbjob "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	inferpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"
	pbpm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/projectmanager"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
)

type arguments struct {
	Name string

	BindingHost string
	ServicePort int
	MonitorPort int

	LogLevel   int
	ConfigPath string
	HostRoot   string

	CenterEndpoint string
	InferEndpoint  string

	Master     string
	KubeConfig string

	FakeK8SClient             bool
	FakeCenterComponentClient bool
	MockFileSystem            bool
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "quota-manager", "Name of this server instance.")

	flag.StringVar(&args.ConfigPath, "config-path", "", "Path to configuration file.")
	flag.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	flag.IntVar(&args.ServicePort, "service-port", 31111, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 31112, "A port for collect monitor metrics.")

	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	flag.StringVar(&args.CenterEndpoint, "center-endpoint", "", "endpoint of center service")
	flag.StringVar(&args.InferEndpoint, "infer-endpoint", "", "endpoint of inference center")

	flag.StringVar(&args.Master, "kube-master", "", "k8s cluster master address")
	flag.StringVar(&args.KubeConfig, "kube-config", "", "k8s cluster configuration")

	flag.BoolVar(&args.FakeK8SClient, "fake-k8s-client", false, "quota manager with fake k8s client environment")
	flag.BoolVar(&args.FakeCenterComponentClient,
		"fake-center-client",
		false,
		"quota manager with fake center client environment")
	flag.BoolVar(&args.MockFileSystem, "mock-file-system", false,
		"quota manager with fake filesystem environment")
	flag.StringVar(&args.HostRoot, "host-root", "", "host root path for file system")

	flag.Parse()

	return args
}

func main() {
	args := parseArguments()

	var opts server.Options
	opts.Name = args.Name
	opts.ConfigPath = args.ConfigPath
	opts.BindingHost = args.BindingHost
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.LogLevel = zapcore.Level(args.LogLevel) //nolint // zapcore.Level is int8
	opts.EnableComponentDB = true

	platformConn, inferConn := createConnectionOrDie(&args)
	opts.ResourceClientOptions = &client.ResourceClientOptions{
		Master:             args.Master,
		KubeConfig:         args.KubeConfig,
		FakeK8S:            args.FakeK8SClient,
		CenterEndpoint:     args.CenterEndpoint,
		FakeCenter:         args.FakeCenterComponentClient,
		PlatformCenterConn: platformConn,
	}

	quotaServer, err := server.NewPlatformServer(&opts)
	if err != nil {
		panic(err)
	}
	quotaServer.Init()

	var fileSystem filesystem.FileSystem
	if args.MockFileSystem {
		fileSystem = mock.NewMock(nil, args.HostRoot)
	} else {
		fileSystem = local.NewLocal(args.HostRoot)
	}

	jobClient := pbjob.NewJobManagerServiceClient(platformConn)

	quotaService, _ := service.NewQuotaManagerService(quotaServer.GetComponents().GetDB(),
		fileSystem,
		quotaServer.GetResourceClient(),
		jobClient,
		args.FakeK8SClient,
		args.MockFileSystem,
	)

	qmConnection, err := grpc.NewClient(
		"localhost:"+strconv.Itoa(args.ServicePort),
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Panic("failed to connect to internal quota manager controller with port %s: %v",
			args.ServicePort, err)
	}

	qmcClient := pbqm.NewQuotaManagerServiceClient(qmConnection)
	inferClient := inferpb.NewOnlineInferenceServiceClient(inferConn)
	pmcService, pmcSrvRunner, _ := pmcsrv.NewPMCService(quotaServer.GetComponents(),
		qmcClient,
		inferClient,
		platformConn,
	)

	// create and register internal auth manager service
	pmcClient := pbpm.NewPMCServiceClient(qmConnection)
	authService, _ := authsrv.NewAuthManagerService(quotaServer.GetComponents().GetDB(), pmcClient)

	// Wire the async storage manager: a single workqueue-backed manager
	// drives both the grpc service and the failover recovery runner. The
	// service persists each create/delete request first and the worker
	// pool performs the filesystem operation asynchronously.
	storageMgr := smmgr.NewManager(
		quotaServer.GetComponents().GetDB(),
		fileSystem,
		smmgr.Options{},
	)
	storageService := smsvc.NewService(storageMgr)

	quotaServer.RegisterService(quotaService)
	quotaServer.RegisterService(authService)
	quotaServer.RegisterService(pmcService)
	quotaServer.RegisterService(storageService)
	// AddRunner so the manager starts its workers and performs failover
	// recovery of unfinished storage_task rows when the server boots.
	quotaServer.AddRunner(storageMgr)
	if pmcSrvRunner != nil {
		quotaServer.AddRunner(pmcSrvRunner)
	}

	zap.S().With(
		"binding-host", args.BindingHost,
		"service-port", args.ServicePort,
		"monitor-port", args.MonitorPort,
	).Info("start arguments")
	quotaServer.Serve()
}

func createConnectionOrDie(arg *arguments) (*grpc.ClientConn, *grpc.ClientConn) {
	var platformConn *grpc.ClientConn
	var inferConn *grpc.ClientConn

	if arg.FakeCenterComponentClient {
		platformConn = nil
	} else {
		var err error
		platformConn, err = grpc.NewClient(
			arg.CenterEndpoint,
			grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
		if err != nil {
			zap.S().Panicf("Failed to create grpc client: %v", err)
		}
		zap.S().Debugf("grpc client created: grpc center endpoint: %s", arg.CenterEndpoint)
	}

	inferConn, err := grpc.NewClient(
		arg.InferEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Panicf("Failed to create grpc client: %v", err)
	}
	zap.S().Debugf("grpc client created: inference center endpoint: %s", arg.InferEndpoint)

	return platformConn, inferConn
}
