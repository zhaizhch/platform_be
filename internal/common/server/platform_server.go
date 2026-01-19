// Package server provides a common implementation of a running grpc server.
package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	platformcodes "gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/controller/framework"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/accesslogging"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/authn"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/errorhandling"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/metadata2pb"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/orgunit"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/recovery"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	grpc_middleware "github.com/grpc-ecosystem/go-grpc-middleware"
	grpc_zap "github.com/grpc-ecosystem/go-grpc-middleware/logging/zap"
	grpc_ctxtags "github.com/grpc-ecosystem/go-grpc-middleware/tags"
	grpc_validator "github.com/grpc-ecosystem/go-grpc-middleware/validator"
	grpc_prometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/protobuf/encoding/protojson"
	"sigs.k8s.io/controller-runtime/pkg/manager/signals"
)

// PlatformServer the common implementation of a running grpc server.
type PlatformServer interface {
	RegisterService(interface{})
	AddRunner(runner Runner)

	Init()

	Serve()

	GetComponents() components.PlatformComponents

	IsAllClientConnected() bool

	GetResourceClient() client.ResourceClientOperation
}

// Runner interface
type Runner interface {
	Run(ctx context.Context) error
}

type platformCommonServer struct {
	name string

	enableComponentDB    bool
	enableComponentRedis bool
	enableComponentMQ    bool
	configPath           string

	bindingHost string
	servicePort int
	monitorPort int

	enableGateway bool
	gatewayPort   int

	enableUnixSocket bool
	unixSocketPath   string

	extractIncomingHTTPHeaderFields map[string]string
	extractIncomingMetadataFields   map[string][]string
	exportOutgoingMetadataFields    map[string]string
	httpStatusConverter             HTTPStatusConverterFunc

	accessLogger *zap.Logger

	authFuncBuilder AuthFuncBuilder
	authFunc        authn.AuthFunc
	grpcServer      *grpc.Server
	gatewayServer   *http.Server

	monitorServer      *http.Server
	prometheusRegistry *prometheus.Registry

	platformComponents components.PlatformComponents

	services     []PlatformService
	httpServices []PlatformHTTPService
	runners      []Runner

	resourceClient      client.ResourceClientOperation
	controllerWorkerNum uint64
	schedulePeriod      time.Duration

	group *errgroup.Group

	disablePanicRecovery bool
	enableNetworkConfig  bool
	useEmptyGrpcServer   bool
}

var (
	// DefaultExtractIncomingHTTPHeaderFields http-header -> metadata
	DefaultExtractIncomingHTTPHeaderFields = map[string]string{
		types.HeaderRequestID:        "trace-id",
		types.HeaderPlatformToken:    "token",
		types.HeaderOrganizationID:   "organization-id",
		types.HeaderProjectID:        "project-id",
		types.HeaderXForwardedFor:    "x-forwarded-for",
		types.HeaderInManagementMode: "in-management-mode",
		// header fields for upload
		types.HeaderOriginalFileName: "x-original-file-name",
		types.HeaderXFileName:        "x-file-name",
		types.HeaderXFileSizeBytes:   "x-file-size-bytes",
		types.HeaderXOriginalURI:     "x-original-uri",

		types.HeaderLanguage: "accept-language",
	}
	// DefaultExtractIncomingMetadataFields metadata -> request-fields
	DefaultExtractIncomingMetadataFields = map[string][]string{
		"trace-id":             {"header", "trace", "id"},
		"token":                {"header", "token"},
		"authorization":        {"header", "token"}, // HTTP Authorization header映射到token字段
		"organization-id":      {"header", "context", "organization_id"},
		"project-id":           {"header", "context", "project_id"},
		"in-management-mode":   {"header", "context", "in_management_mode"},
		"x-forwarded-for":      {"header", "x_forwarded_for"},
		"x-original-file-name": {"header", "upload", "x_original_file_name"},
		"x-file-name":          {"header", "upload", "x_file_name"},
		"x-file-size-bytes":    {"header", "upload", "x_file_size_bytes"},
		"x-original-uri":       {"header", "upload", "x_original_uri"},
		"accept-language":      {"header", "accept_language"},
	}
	// DefaultExportOutgoingMetadataFields metadata -> http-header
	DefaultExportOutgoingMetadataFields = map[string]string{
		"token": types.HeaderPlatformToken,
	}
	grpcMetrics = grpc_prometheus.NewServerMetrics()
)

// AuthFuncBuilder build AuthFunc
type AuthFuncBuilder func(components.PlatformComponents) (authn.AuthFunc, error)

// Options is the options for PlatformServer.
type Options struct {
	Name string

	EnableComponentDB    bool
	EnableComponentRedis bool
	EnableComponentMQ    bool
	ConfigPath           string

	BindingHost string
	ServicePort int
	MonitorPort int

	EnableGateway bool
	GatewayPort   int

	EnableUnixSocket bool
	UnixSocketPath   string

	// Map: {field-in-http-header -> field-in-metadata}
	ExtractIncomingHTTPHeaderFields map[string]string
	// Map: {field-in-metadata -> member-list-in-request-pb-message}
	// e.g: x-request-id -> []string{"trace", "id"} will get value of
	//      "x-request-id" and set it to the member field of "XXXRequest.trace.id"
	ExtractIncomingMetadataFields map[string][]string
	// Map: {field-in-metadata -> field-in-http-header}
	ExportOutgoingMetadataFields map[string]string
	AuthFuncBuilder              AuthFuncBuilder

	// ResourceClientOptions is native k8s cluster option for client set.
	ResourceClientOptions *client.ResourceClientOptions
	// WorkerNum is controller worker num
	WorkerNum uint64
	// SchedulePeriod is period between each scheduling cycle
	SchedulePeriod time.Duration
	// DisablePanicRecovery disable panic recovery for debug
	DisablePanicRecovery bool
	// EnableNetworkConfig enable manage network config
	EnableNetworkConfig bool
	// UseEmptyGrpcServer use empty gRPC server without interceptors
	UseEmptyGrpcServer bool

	LogLevel zapcore.Level
}

func (opts *Options) defaulting() {
	if opts.ExtractIncomingHTTPHeaderFields == nil {
		opts.ExtractIncomingHTTPHeaderFields = DefaultExtractIncomingHTTPHeaderFields
	}
	if opts.ExtractIncomingMetadataFields == nil {
		opts.ExtractIncomingMetadataFields = DefaultExtractIncomingMetadataFields
	}
	if opts.ExportOutgoingMetadataFields == nil {
		opts.ExportOutgoingMetadataFields = DefaultExportOutgoingMetadataFields
	}
}

func (opts *Options) checkValid() error {
	if opts.Name == "" {
		return fmt.Errorf("server name should not be empty")
	}

	if opts.EnableGateway && opts.GatewayPort <= 0 {
		return fmt.Errorf("gateway port should larger than 0")
	}

	if (opts.EnableComponentDB || opts.EnableComponentRedis) && opts.ConfigPath == "" {
		return fmt.Errorf("configPath should not be empty, when enable DB or Redis")
	}

	if opts.LogLevel < zapcore.DebugLevel || opts.LogLevel > zapcore.FatalLevel {
		return fmt.Errorf("log level should be between DebugLevel(-1) and FatalLevel(5)")
	}

	return nil
}

// NewPlatformServer is the suggested method to create an PlatformServer instance.
func NewPlatformServer(opts *Options) (PlatformServer, error) {
	opts.defaulting()
	err := opts.checkValid()
	if err != nil {
		return nil, err
	}

	lowerName := strings.ToLower(opts.Name)
	s := &platformCommonServer{
		name: opts.Name,

		enableComponentDB:    opts.EnableComponentDB,
		enableComponentRedis: opts.EnableComponentRedis,
		enableComponentMQ:    opts.EnableComponentMQ,
		configPath:           opts.ConfigPath,

		bindingHost: opts.BindingHost,
		servicePort: opts.ServicePort,
		monitorPort: opts.MonitorPort,

		enableGateway: opts.EnableGateway,
		gatewayPort:   opts.GatewayPort,

		unixSocketPath:   opts.UnixSocketPath,
		enableUnixSocket: opts.EnableUnixSocket,

		extractIncomingHTTPHeaderFields: opts.ExtractIncomingHTTPHeaderFields,
		extractIncomingMetadataFields:   opts.ExtractIncomingMetadataFields,
		exportOutgoingMetadataFields:    opts.ExportOutgoingMetadataFields,
		authFuncBuilder:                 opts.AuthFuncBuilder,

		accessLogger: InitLogger(lowerName, opts.LogLevel),

		resourceClient:       client.NewResourceClientOrDie(opts.ResourceClientOptions),
		controllerWorkerNum:  opts.WorkerNum,
		schedulePeriod:       opts.SchedulePeriod,
		disablePanicRecovery: opts.DisablePanicRecovery,
		enableNetworkConfig:  opts.EnableNetworkConfig,
		useEmptyGrpcServer:   opts.UseEmptyGrpcServer,
	}
	s.httpStatusConverter = platformcodes.Factory.GetHTTPCode

	err = s.initializePlatformComponents()
	if err != nil {
		return nil, err
	}

	if s.useEmptyGrpcServer {
		s.initializeEmptyGrpcServer()
	} else {
		if err := s.initializeGrpcServer(); err != nil {
			return nil, err
		}
	}
	s.initializeMonitorServer()

	return s, nil
}

// RegisterService register service to server
func (s *platformCommonServer) RegisterService(service interface{}) {
	switch svc := service.(type) {
	case PlatformService:
		s.registerGRPCService(svc)
	case PlatformHTTPService:
		s.registerHTTPService(svc)
	}
}

func (s *platformCommonServer) registerGRPCService(service PlatformService) {
	service.AttachToServer(s.grpcServer)

	metrics := service.CollectMetrics()
	for _, item := range metrics {
		s.prometheusRegistry.MustRegister(item)
	}

	s.services = append(s.services, service)
}

func (s *platformCommonServer) registerHTTPService(service PlatformHTTPService) {
	s.httpServices = append(s.httpServices, service)
}

// AddRunner add runner to server and manage its lifecycle
func (s *platformCommonServer) AddRunner(r Runner) {
	s.runners = append(s.runners, r)
}

// Init init controllers
func (s *platformCommonServer) Init() {
	s.initControllers()
}

func (s *platformCommonServer) initializePlatformComponents() error {
	if s.configPath == "" {
		// 初始化空的platformComponents
		s.platformComponents, _ = components.NewPlatformComponents(nil, nil)
		return nil
	}

	config.ParseConfigs(s.configPath)
	if s.configPath != "" {
		stopChannel := make(chan os.Signal, 1)
		signal.Notify(stopChannel, syscall.SIGTERM, syscall.SIGINT)
		go config.WatchConfig(s.configPath, stopChannel)
	}

	componentsOpts := &components.Options{
		EnableDB:    s.enableComponentDB,
		EnableRedis: s.enableComponentRedis,
		EnableMQ:    s.enableComponentMQ,
	}

	platformComponents, err := components.NewPlatformComponents(config.GetConfig(), componentsOpts)
	if err != nil {
		return fmt.Errorf("initializePlatformComponents: %w", err)
	}
	s.platformComponents = platformComponents
	return nil
}

func (s *platformCommonServer) initializeGrpcServer() error {
	interceptors := []grpc.UnaryServerInterceptor{}

	interceptors = append(interceptors, []grpc.UnaryServerInterceptor{
		// metadata -> request fields
		metadata2pb.UnaryServerInterceptor(s.extractIncomingMetadataFields),
		// extract certain common fields from request to context(will be logged by the following two grpc_zap interceptors)
		grpc_ctxtags.UnaryServerInterceptor(grpc_ctxtags.WithFieldExtractor(accesslogging.ExtractFields)),
		// access log with rpc service, method, code, duration, ...
		grpc_zap.UnaryServerInterceptor(s.accessLogger, grpc_zap.WithDurationField(accesslogging.DurationToField)),
		// log request and response payload
		grpc_zap.PayloadUnaryServerInterceptor(s.accessLogger, accesslogging.ServerPayloadLoggingDecider),
		// validate request message by calling req.Validate()
		grpc_validator.UnaryServerInterceptor(),
		// RPCError -> status.Status(contains pb.ErrorResponse)
		errorhandling.UnaryServerInterceptor(),
	}...)

	if !s.disablePanicRecovery {
		interceptors = append(interceptors, recovery.UnaryServerInterceptor(true))
	}

	if s.authFuncBuilder != nil {
		authFunc, err := s.authFuncBuilder(s.GetComponents())
		if err != nil {
			return fmt.Errorf("failed to build authFunc: %w", err)
		}
		s.authFunc = authFunc
		// authentication
		interceptors = append(interceptors, authn.UnaryServerInterceptor(authFunc))
	}

	// check and set organization / project info of header
	interceptors = append(interceptors, orgunit.UnaryServerInterceptor(s.GetComponents().GetDB()))

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(grpc_middleware.ChainUnaryServer(interceptors...)),
	)

	reflection.Register(grpcServer)
	s.grpcServer = grpcServer
	return nil
}

func (s *platformCommonServer) initializeEmptyGrpcServer() {
	grpcServer := grpc.NewServer()
	reflection.Register(grpcServer)
	s.grpcServer = grpcServer
	return
}

func (s *platformCommonServer) initializeMonitorServer() {
	s.prometheusRegistry = prometheus.NewRegistry()
	s.prometheusRegistry.MustRegister(collectors.NewGoCollector())
	s.prometheusRegistry.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	grpcMetrics.EnableHandlingTimeHistogram()
	s.prometheusRegistry.MustRegister(grpcMetrics)

	// Register Prometheus metrics handler.
	http.Handle("/metrics", promhttp.Handler())

	// Create a HTTP server for prometheus.
	s.monitorServer = &http.Server{
		Handler:           promhttp.HandlerFor(s.prometheusRegistry, promhttp.HandlerOpts{}),
		Addr:              fmt.Sprintf("%s:%d", autoHost(s.bindingHost), s.monitorPort),
		ReadHeaderTimeout: 30 * time.Second,
	}
}

func (s *platformCommonServer) waitServerTerminate(ctx context.Context) {
	<-ctx.Done()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	// 优雅关闭MQ消费者
	if s.platformComponents != nil {
		if mqClient := s.platformComponents.GetMQ(); mqClient != nil {
			zap.S().Info("Closing MQ connection...")
			if err := mqClient.Close(); err != nil {
				zap.S().Errorf("Failed to close MQ connection: %v", err)
			} else {
				zap.S().Info("MQ connection closed successfully")
			}
		}
	}

	if s.grpcServer != nil {
		s.grpcServer.GracefulStop()
	}

	if s.monitorServer != nil {
		err := s.monitorServer.Shutdown(shutdownCtx)
		if err != nil {
			zap.S().Errorf("shutdown monitor failed, err: %v", err)
		}
	}

	if s.gatewayServer != nil {
		err := s.gatewayServer.Shutdown(shutdownCtx)
		if err != nil {
			zap.S().Errorf("shutdown gateway failed: %v", err)
		}
	}

	if s.group != nil {
		err := s.group.Wait()
		if err != nil {
			zap.S().Errorf("shutdown group failed: %v", err)
			// Use panic instead of os.Exit to allow defer functions to run
			panic(fmt.Sprintf("shutdown group failed: %v", err))
		}
	}

	zap.S().Infof("%v gracefully-shutdown succeed", s.name)
	fmt.Printf("%v gracefully-shutdown succeed\n", s.name)
}

func (s *platformCommonServer) startServers(ctx context.Context, listen net.Listener) context.Context {
	s.group, ctx = errgroup.WithContext(ctx)

	healthService := NewHealthService(s)
	grpc_health_v1.RegisterHealthServer(s.grpcServer, healthService)

	s.group.Go(func() error {
		err := s.grpcServer.Serve(listen)
		if err != nil {
			zap.S().Fatalf("grpc server start failed, err: %v", err)
		}

		return err
	})

	s.group.Go(func() error {
		// Start your http server for prometheus.
		if err := s.monitorServer.ListenAndServe(); err != nil {
			if errors.Is(err, http.ErrServerClosed) {
				fmt.Println("monitorServer shutdown")
				zap.S().Errorf("monitorServer shutdown: %v", err)
				return nil
			}

			zap.S().Fatalf("failed to ListenAndServe monitorServer, err: %v", err)
			return err
		}

		return nil
	})

	if s.enableGateway {
		s.startGateway(ctx)
	}

	zap.S().Infof("%v started\n", s.name)
	return ctx
}

func (s *platformCommonServer) startRunners(ctx context.Context) {
	for i := range s.runners {
		r := s.runners[i]
		s.group.Go(func() error {
			zap.S().Infof("starting runner: %T", r)
			return r.Run(ctx)
		})
	}
}

func (s *platformCommonServer) startGateway(_ context.Context) {
	// Create a client connection to the gRPC server we just started
	// This is where the gRPC-Gateway proxies the requests
	grpcAddr := fmt.Sprintf("127.0.0.1:%d", s.servicePort)
	conn, err := grpc.NewClient(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		zap.S().Errorf("failed to dial grpc server: %v", err)
		return
	}

	// grpc-gateway server mux
	// 创建自定义序列化器
	jsonPb := &runtime.JSONPb{
		MarshalOptions: protojson.MarshalOptions{
			UseProtoNames: true, // 使用 proto 文件中定义的蛇形字段名
		},
	}
	gwmux := runtime.NewServeMux(
		runtime.WithMarshalerOption(runtime.MIMEWildcard, jsonPb),
		runtime.WithMetadata(s.extractMetaFromHeader),
		runtime.WithErrorHandler(s.handleHTTPError),
		runtime.WithOutgoingHeaderMatcher(s.exportMetaToHeader),
	)
	for _, service := range s.services {
		if gatewayedService, ok := service.(PlatformServiceWithGateway); ok {
			fn := gatewayedService.GetServiceHandlerRegisterFn()
			err := fn(context.Background(), gwmux, conn)
			if err != nil {
				zap.S().Fatalf("Failed to register gateway: %v", err)
			}
		}
	}

	// http server for gateway
	gatewayAddr := fmt.Sprintf("%s:%d", autoHost(s.bindingHost), s.gatewayPort)
	s.gatewayServer = &http.Server{
		Addr:              gatewayAddr,
		Handler:           gwmux,
		ReadHeaderTimeout: 30 * time.Second,
	}

	zap.S().Infof("Serving gRPC-Gateway on %s\n", gatewayAddr)

	s.group.Go(func() error {
		err := s.gatewayServer.ListenAndServe()
		if err != nil {
			zap.S().Fatalf("grpc server start failed: %v", err)
		}
		return err
	})
}

func (s *platformCommonServer) Serve() {
	lc := &net.ListenConfig{}
	var err error
	var listenAddr string
	var listen net.Listener
	if s.enableUnixSocket {
		listenAddr = s.unixSocketPath
		listen, err = getListenerBySocketPath(lc, s.unixSocketPath)
		if err != nil {
			zap.S().Fatalf("failed to listen:%s", listenAddr)
		}
	} else {
		listenAddr = fmt.Sprintf("%s:%d", autoHost(s.bindingHost), s.servicePort)
		listen, err = lc.Listen(context.Background(), "tcp", listenAddr)
		if err != nil {
			zap.S().Fatalf("failed to listen:%s", listenAddr)
		}
	}
	defer func(listen net.Listener) {
		err := listen.Close()
		if err != nil {
			zap.S().Errorf("failed to close listen:%s", listenAddr)
		}
	}(listen)

	ctx := signals.SetupSignalHandler()

	s.startControllers(ctx)

	ctx = s.startServers(ctx, listen) // 重新赋值ctx，有任一goroutine失败，则ctx被cancel

	s.startRunners(ctx)

	s.waitServerTerminate(ctx)
}

// getListenerBySocketPath 确认socke文件的有效性和父目录是否存在，并创建net.Listener
func getListenerBySocketPath(lc *net.ListenConfig, socketPath string) (net.Listener, error) {
	// 1. 确保父目录存在
	dir := filepath.Dir(socketPath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		// 父目录不存在 -> 创建
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("failed to create socket dir %s: %w", dir, err)
		}
	}

	// 2. 如果 socket 文件已经存在报错（否则 Listen 会报错）
	if _, err := os.Stat(socketPath); err == nil {
		return nil, fmt.Errorf("socket path [%s] already exists", socketPath)
	}

	// 3. 测试是否能正常 Listen（顺便就是最终监听）
	l, err := lc.Listen(context.Background(), "unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on unix socket %s: %w", socketPath, err)
	}

	// listen 成功就说明没问题
	_ = os.Chmod(socketPath, 0o666) // 设置为可读写，避免 Envoy等服务 权限不足
	return l, nil
}

// GetComponents returns platformComponents
func (s *platformCommonServer) GetComponents() components.PlatformComponents {
	return s.platformComponents
}

// GetResourceClient return resourceClient
func (s *platformCommonServer) GetResourceClient() client.ResourceClientOperation {
	return s.resourceClient
}

// initControllers start server controllers
func (s *platformCommonServer) initControllers() {
	controllerOpt := &framework.ControllerOption{}
	controllerOpt.ResourceClient = s.resourceClient
	controllerOpt.Components = s.platformComponents
	controllerOpt.WorkerNum = s.controllerWorkerNum
	controllerOpt.SchedulePeriod = s.schedulePeriod

	framework.ForeachController(func(c framework.Controller) {
		if err := c.Initialize(controllerOpt); err != nil {
			zap.S().Errorf("Failed to initialize controller <%s>: %v", c.Name(), err)
			return
		}
	})
}

// startControllers start server controllers
func (s *platformCommonServer) startControllers(ctx context.Context) {
	framework.ForeachController(func(c framework.Controller) {
		go c.Run(ctx.Done())
	})
}

func (s *platformCommonServer) IsAllClientConnected() bool {
	for _, svc := range s.services {
		if !svc.IsAllClientConnected() {
			return false
		}
	}

	return true
}

// Defaults to 'localhost' in development and '0.0.0.0' otherwise if the given host is blank.
func autoHost(host string) string {
	if host == "" {
		if env.GetEnv("APP_ENV") == "development" {
			return "localhost"
		}
		return "0.0.0.0"
	}
	return host
}
