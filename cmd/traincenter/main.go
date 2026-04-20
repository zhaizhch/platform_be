// Package main provide train/batch-job service
package main

import (
	"flag"
	"path/filepath"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/runtime"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	batchsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/batchjobsmanager/service"
	traininternalapi "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/internalapi"
	trainsvc "gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/service"
	workspacesvc "gitlab.bjuci.io/platform-be/internal/platformcenter/workspacemanager/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
)

// authFuncBuilder 认证函数构建器
func authFuncBuilder(comps components.PlatformComponents) (authn.AuthFunc, error) {
	// do auth related initialization
	if err := authn.Init(comps.GetDB()); err != nil {
		return nil, err
	}
	// 实现认证相关的逻辑
	return authn.ValidateAuth, nil
}

type arguments struct {
	Name string

	BindingHost string
	ServicePort int
	MonitorPort int
	GatewayPort int

	LogLevel     int
	ConfigPath   string
	TemplatePath string

	CenterEndpoint string
	QMEndpoint     string
	InferEndpoint  string

	FakeK8SClient          bool
	FakeCenterClient       bool
	FakeQuotaManagerClient bool
	DisableAuth            bool
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "train-center", "Name of this server instance.")

	flag.StringVar(&args.ConfigPath, "config-path", filepath.Join("configs", "*", "*.yaml"),
		"Path to configuration file.")
	flag.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	flag.IntVar(&args.ServicePort, "service-port", 23111, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 23112, "A port for collect monitor metrics.")
	flag.IntVar(&args.GatewayPort, "gateway-port", 23113, "The server's gateway serving port.")

	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")
	flag.StringVar(&args.TemplatePath, "template-path", "template", "Path to template directory.")

	flag.StringVar(&args.CenterEndpoint, "center-endpoint", "localhost:21111", "endpoint of center service")
	flag.StringVar(&args.QMEndpoint, "qm-endpoint", "localhost:31111", "endpoint of quota manager service")
	flag.StringVar(&args.InferEndpoint, "infer-endpoint", "", "endpoint of inference center")

	flag.BoolVar(&args.FakeK8SClient, "fake-k8s-client", false, "train center with fake k8s client environment")
	flag.BoolVar(
		&args.FakeCenterClient,
		"fake-center-client",
		false,
		"train center with fake center client environment",
	)
	flag.BoolVar(
		&args.FakeQuotaManagerClient,
		"fake-qm-client",
		false,
		"train center with fake quota manager client environment",
	)
	flag.BoolVar(&args.DisableAuth, "disable-auth", false, "disable authentication")

	flag.Parse()

	return args
}

func main() {
	args := parseArguments()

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

	platformConn, inferConn := createConnectionOrDie(&args)
	trainCenter, err := server.NewPlatformServer(&opts)
	if err != nil {
		panic(err)
	}

	// 在 NewPlatformServer 之后获取配置
	factory, err := runtime.NewFactoryWithAdapter(args.TemplatePath)
	if err != nil {
		zap.S().Panic("failed to initialize template factory: %v", err)
	}

	// 初始化gRPC客户端（只初始化一次）
	grpcClients, err := traininternalapi.InitGRPCClients(args.QMEndpoint, platformConn, inferConn)
	if err != nil {
		zap.S().Panic("failed to initialize gRPC clients: %v", err)
	}

	// 创建训练中心，
	trainService, err := trainsvc.NewTrainService(trainCenter.GetComponents(), grpcClients, factory)
	if err != nil {
		zap.S().Panic("failed to create train manager service: %v", err)
	}

	// 创建批处理任务中心服务
	batchService, err := batchsvc.NewBatchService(trainCenter.GetComponents(), grpcClients, factory)
	if err != nil {
		zap.S().Panic("failed to create batch jobs manager service: %v", err)
	}

	// 创建workspace服务
	workspaceService, err := workspacesvc.NewWorkspaceService(trainCenter.GetComponents(), grpcClients, factory)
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
	).Info("starting train/batch-job/workspace center with arguments")

	// 启动服务
	trainCenter.Serve()
}

func createConnectionOrDie(arg *arguments) (*grpc.ClientConn, *grpc.ClientConn) {
	var platformConn *grpc.ClientConn
	var inferConn *grpc.ClientConn

	platformConn, err := grpc.NewClient(
		arg.CenterEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Panicf("Failed to create grpc client: %v", err)
	}
	zap.S().Debugf("grpc client created: grpc center endpoint: %s", arg.CenterEndpoint)

	inferConn, err = grpc.NewClient(
		arg.InferEndpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		zap.S().Panicf("Failed to create grpc client: %v", err)
	}
	zap.S().Debugf("grpc client created: inference center endpoint: %s", arg.InferEndpoint)

	return platformConn, inferConn
}
