package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"strings"
	"time"

	airscodes "bjuci/internal/common/codes"
	"bjuci/internal/common/components"
	"bjuci/internal/common/controller/framework"
	"bjuci/internal/common/interceptor/accesslogging"
	"bjuci/internal/common/interceptor/authn"
	"bjuci/internal/common/interceptor/errorhandling"
	"bjuci/internal/common/interceptor/metadata2pb"
	"bjuci/internal/common/interceptor/recovery"
	"bjuci/internal/common/types"
	"bjuci/internal/config"

	"github.com/gin-gonic/gin"
	grpc_middleware "github.com/grpc-ecosystem/go-grpc-middleware"
	grpc_logrus "github.com/grpc-ecosystem/go-grpc-middleware/logging/logrus"
	grpc_ctxtags "github.com/grpc-ecosystem/go-grpc-middleware/tags"
	grpc_validator "github.com/grpc-ecosystem/go-grpc-middleware/validator"
	grpc_prometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	log "github.com/sirupsen/logrus"
	ginlogrus "github.com/toorop/gin-logrus"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"sigs.k8s.io/controller-runtime/pkg/manager/signals"
)

// AirsServer the common implementation of a running grpc server.
type AirsServer interface {
	RegisterService(interface{})
	AddRunner(runner Runner)

	Serve()

	GetComponents() components.AirsComponents

	IsAllClientConnected() bool
}

// Runner interface
type Runner interface {
	Run(ctx context.Context) error
}

type airsCommonServer struct {
	name string

	enableComponentDB    bool
	enableComponentRedis bool
	enableComponentES    bool
	configPath           string

	servicePort int
	monitorPort int

	pprofPort int

	enableGateway bool
	gatewayPort   int

	extractIncomingHTTPHeaderFields map[string]string
	extractIncomingMetadataFields   map[string][]string
	exportOutgoingMetadataFields    map[string]string
	httpStatusConverter             HTTPStatusConverterFunc

	accessLogger *log.Logger

	authFuncBuilder AuthFuncBuilder
	authFunc        authn.AuthFunc
	grpcServer      *grpc.Server
	gatewayServer   *http.Server

	monitorServer      *http.Server
	prometheusRegistry *prometheus.Registry

	pprofServer *http.Server

	airsComponents components.AirsComponents

	services     []AirsService
	httpServices []AirsHTTPService
	runners      []Runner

	controllerWorkerNum uint32
	schedulePeriod      time.Duration

	group *errgroup.Group

	disablePanicRecovery bool
	enableNetworkConfig  bool
}

var (
	// DefaultExtractIncomingHTTPHeaderFields http-header -> metadata
	DefaultExtractIncomingHTTPHeaderFields = map[string]string{
		types.HeaderRequestID:     "trace-id",
		types.HeaderAirsToken:     "token",
		types.HeaderProjsetID:     "projset-id",
		types.HeaderProjID:        "proj-id",
		types.HeaderXForwardedFor: "x-forwarded-for",
		types.HeaderZoneID:        "zone-id",
		types.HeaderClusterID:     "cluster-id",
	}
	// DefaultExtractIncomingMetadataFields metadata -> request-fields
	DefaultExtractIncomingMetadataFields = map[string][]string{
		"trace-id":        {"header", "trace", "id"},
		"token":           {"header", "token"},
		"projset-id":      {"header", "context", "projset_id"},
		"proj-id":         {"header", "context", "proj_id"},
		"x-forwarded-for": {"header", "x_forwarded_for"},
		"zone-id":         {"header", "context", "zone_id"},
		"cluster-id":      {"header", "context", "cluster_id"},
	}
	// DefaultExportOutgoingMetadataFields metadata -> http-header
	DefaultExportOutgoingMetadataFields = map[string]string{
		"token": types.HeaderAirsToken,
	}
	grpcMetrics = grpc_prometheus.NewServerMetrics()
)

// AuthFuncBuilder build AuthFunc
type AuthFuncBuilder func(components.AirsComponents) (authn.AuthFunc, error)

// Options is the options for AirsServer.
type Options struct {
	Name string

	EnableComponentDB    bool
	EnableComponentRedis bool
	EnableComponentES    bool
	ConfigPath           string

	ServicePort int
	MonitorPort int

	PProfPort int

	EnableGateway bool
	GatewayPort   int

	// Map: {field-in-http-header -> field-in-metadata}
	ExtractIncomingHTTPHeaderFields map[string]string
	// Map: {field-in-metadata -> member-list-in-request-pb-message}
	// e.g: x-request-id -> []string{"trace", "id"} will get value of
	//      "x-request-id" and set it to the member field of "XXXRequest.trace.id"
	ExtractIncomingMetadataFields map[string][]string
	// Map: {field-in-metadata -> field-in-http-header}
	ExportOutgoingMetadataFields map[string]string
	AuthFuncBuilder              AuthFuncBuilder

	// WorkerNum is controller worker num
	WorkerNum uint32
	// SchedulePeriod is period between each scheduling cycle
	SchedulePeriod time.Duration
	// DisablePanicRecovery disable panic recovery for debug
	DisablePanicRecovery bool
	// ServerRole is server role
	ServerRole types.ServerRole
	// EnableNetworkConfig enable manage network config
	EnableNetworkConfig bool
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

	if (opts.EnableComponentDB || opts.EnableComponentRedis || opts.EnableComponentES) && opts.ConfigPath == "" {
		return fmt.Errorf("configPath should not be empty, when enable DB or Redis or ES")
	}

	return nil
}

// NewAirsServer is the suggested method to create an AirsServer instance.
func NewAirsServer(opts Options) (AirsServer, error) {
	opts.defaulting()
	err := opts.checkValid()
	if err != nil {
		return nil, err
	}

	lowerName := strings.ToLower(opts.Name)
	s := &airsCommonServer{
		name: opts.Name,

		enableComponentDB:    opts.EnableComponentDB,
		enableComponentRedis: opts.EnableComponentRedis,
		enableComponentES:    opts.EnableComponentES,
		configPath:           opts.ConfigPath,

		servicePort: opts.ServicePort,
		monitorPort: opts.MonitorPort,

		pprofPort: opts.PProfPort,

		enableGateway: opts.EnableGateway,
		gatewayPort:   opts.GatewayPort,

		extractIncomingHTTPHeaderFields: opts.ExtractIncomingHTTPHeaderFields,
		extractIncomingMetadataFields:   opts.ExtractIncomingMetadataFields,
		exportOutgoingMetadataFields:    opts.ExportOutgoingMetadataFields,
		authFuncBuilder:                 opts.AuthFuncBuilder,

		accessLogger: InitLogger(lowerName),

		controllerWorkerNum:  opts.WorkerNum,
		schedulePeriod:       opts.SchedulePeriod,
		disablePanicRecovery: opts.DisablePanicRecovery,
		enableNetworkConfig:  opts.EnableNetworkConfig,
	}
	s.httpStatusConverter = airscodes.Factory.GetHTTPCode

	err = s.initializeAirsComponents(opts.ServerRole)
	if err != nil {
		return nil, err
	}

	if err := s.initializeGrpcServer(); err != nil {
		return nil, err
	}
	s.initializeMonitorServer()

	s.initializePProfServer()

	return s, nil
}

// RegisterService register service to server
func (s *airsCommonServer) RegisterService(service interface{}) {
	switch svc := service.(type) {
	case AirsService:
		s.registerGRPCService(svc)
	case AirsHTTPService:
		s.registerHTTPService(svc)
	}
}

func (s *airsCommonServer) registerGRPCService(service AirsService) {
	service.AttachToServer(s.grpcServer)

	metrics := service.CollectMetrics()
	for _, item := range metrics {
		s.prometheusRegistry.MustRegister(item)
	}

	s.services = append(s.services, service)
}

func (s *airsCommonServer) registerHTTPService(service AirsHTTPService) {
	s.httpServices = append(s.httpServices, service)
}

// AddRunner add runner to server and manage its lifecycle
func (s *airsCommonServer) AddRunner(r Runner) {
	s.runners = append(s.runners, r)
}

func (s *airsCommonServer) initializeAirsComponents(serverRole types.ServerRole) error {
	if len(s.configPath) == 0 {
		//初始化空的airsComponents
		s.airsComponents, _ = components.NewAirsComponents(nil, nil)
		return nil
	}

	cfg := &config.Configuration{}
	cfg.ParseConfigs(s.configPath)

	componentsOpts := &components.Options{
		EnableDB:    s.enableComponentDB,
		EnableRedis: s.enableComponentRedis,
		EnableES:    s.enableComponentES,
	}

	components, err := components.NewAirsComponents(cfg, componentsOpts)
	if err != nil {
		return fmt.Errorf("initializeAirsComponents: %w", err)
	}
	s.airsComponents = components
	return nil
}

func (s *airsCommonServer) initializeGrpcServer() error {
	logger := log.NewEntry(log.StandardLogger())
	// grpc_logrus.ReplaceGrpcLogger(logger) // replace grpclog to initialized logrus
	accessLogger := log.NewEntry(s.accessLogger)

	interceptors := []grpc.UnaryServerInterceptor{}

	interceptors = append(interceptors, []grpc.UnaryServerInterceptor{
		// metadata -> request fields
		metadata2pb.UnaryServerInterceptor(log.StandardLogger(), s.extractIncomingMetadataFields),
		// extract certain common fields from request to context(will be logged by the following two grpc_logrus interceptors)
		grpc_ctxtags.UnaryServerInterceptor(grpc_ctxtags.WithFieldExtractor(accesslogging.ExtractFields)),
		// access log with rpc service, method, code, duration, ...
		grpc_logrus.UnaryServerInterceptor(accessLogger, grpc_logrus.WithDurationField(accesslogging.DurationToField)),
		// log request and response payload
		grpc_logrus.PayloadUnaryServerInterceptor(accessLogger, accesslogging.ServerPayloadLoggingDecider),
		// validate request message by calling req.Validate()
		grpc_validator.UnaryServerInterceptor(),
		// RPCError -> status.Status(contains pb.ErrorResponse)
		errorhandling.UnaryServerInterceptor(),
	}...)

	if !s.disablePanicRecovery {
		interceptors = append(interceptors, recovery.UnaryServerInterceptor(logger, true))
	}

	if s.authFuncBuilder != nil {
		authFunc, err := s.authFuncBuilder(s.GetComponents())
		if err != nil {
			return fmt.Errorf("failed to build authFunc: %w", err)
		}
		s.authFunc = authFunc
		// authentication
		interceptors = append(interceptors, authn.UnaryServerInterceptor(logger, authFunc))
	}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(grpc_middleware.ChainUnaryServer(interceptors...)),
	)

	reflection.Register(grpcServer)
	s.grpcServer = grpcServer
	return nil
}

func (s *airsCommonServer) initializeMonitorServer() {
	s.prometheusRegistry = prometheus.NewRegistry()
	s.prometheusRegistry.MustRegister(collectors.NewGoCollector())
	s.prometheusRegistry.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	grpcMetrics.EnableHandlingTimeHistogram()
	s.prometheusRegistry.MustRegister(grpcMetrics)

	// Register Prometheus metrics handler.
	http.Handle("/metrics", promhttp.Handler())

	// Create a HTTP server for prometheus.
	s.monitorServer = &http.Server{
		Handler: promhttp.HandlerFor(s.prometheusRegistry, promhttp.HandlerOpts{}),
		Addr:    fmt.Sprintf("0.0.0.0:%d", s.monitorPort),
	}
}

func (s *airsCommonServer) initializePProfServer() {
	if s.GetComponents() != nil && s.GetComponents().GetDebug() {
		mux := http.NewServeMux()
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

		s.pprofServer = &http.Server{
			Addr:    fmt.Sprintf("0.0.0.0:%d", s.pprofPort),
			Handler: mux,
		}
	}
}

func (s *airsCommonServer) waitServerTerminate(ctx context.Context) {
	<-ctx.Done()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if s.grpcServer != nil {
		s.grpcServer.GracefulStop()
	}

	if s.monitorServer != nil {
		err := s.monitorServer.Shutdown(shutdownCtx)
		if err != nil {
			log.WithError(err).Error("shutdown monitor failed")
		}
	}

	if s.gatewayServer != nil {
		err := s.gatewayServer.Shutdown(shutdownCtx)
		if err != nil {
			log.WithError(err).Error("shutdown gateway failed")
		}
	}

	if s.pprofServer != nil {
		err := s.pprofServer.Shutdown(shutdownCtx)
		if err != nil {
			log.WithError(err).Error("shutdown pprof failed")
		}
	}

	if s.group != nil {
		err := s.group.Wait()
		if err != nil {
			log.WithError(err).Error("graceful-shutdown failed")
			os.Exit(2)
		}
	}

	log.Infof("%v gracefully-shutdown succeed", s.name)
	fmt.Printf("%v gracefully-shutdown succeed\n", s.name)
}

func (s *airsCommonServer) startServers(ctx context.Context, listen net.Listener) context.Context {
	s.group, ctx = errgroup.WithContext(ctx)

	healthService := NewHealthService(s)
	grpc_health_v1.RegisterHealthServer(s.grpcServer, healthService)

	s.group.Go(func() error {
		err := s.grpcServer.Serve(listen)
		if err != nil {
			log.WithError(err).Fatal("grpc server start failed")
		}

		return err
	})

	s.group.Go(func() error {
		// Start your http server for prometheus.
		if err := s.monitorServer.ListenAndServe(); err != nil {
			if errors.Is(err, http.ErrServerClosed) {
				fmt.Println("monitorServer shutdown")
				log.WithError(err).Fatal("monitorServer shutdown")
				return nil
			}

			log.WithError(err).Fatal("failed to ListenAndServe monitorServer")
			return err
		}

		return nil
	})

	if s.GetComponents() != nil && s.GetComponents().GetDebug() {
		s.group.Go(func() error {
			if err := s.pprofServer.ListenAndServe(); err != nil {
				if errors.Is(err, http.ErrServerClosed) {
					fmt.Println("pprofServer shutdown")
					log.WithError(err).Fatal("pprofServer shutdown")
					return nil
				}

				log.WithError(err).Fatal("failed to ListenAndServe pprofServer")
				return err
			}
			return nil
		})
	}

	if s.enableGateway {
		// Create a client connection to the gRPC server we just started
		// This is where the gRPC-Gateway proxies the requests
		grpcAddr := fmt.Sprintf("127.0.0.1:%d", s.servicePort)
		conn, err := grpc.DialContext(
			context.Background(),
			grpcAddr,
			grpc.WithBlock(),
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			log.WithError(err).Fatal("failed to dial grpc server")
		}

		// gin engine
		engine := gin.New()
		engine.Use(ginlogrus.Logger(s.accessLogger), gin.Recovery())
		authenticator := authn.Middleware(log.NewEntry(log.StandardLogger()), s.authFunc)
		for _, service := range s.httpServices {
			service.RegisterHandlers(engine, authenticator)
		}

		// grpc-gateway server mux
		gwmux := runtime.NewServeMux(
			runtime.WithMetadata(s.extractMetaFromHeader),
			runtime.WithErrorHandler(s.handleHTTPError),
			runtime.WithOutgoingHeaderMatcher(s.exportMetaToHeader),
			runtime.WithRoutingErrorHandler(s.buildRoutingErrorHandler(engine)),
		)
		for _, service := range s.services {
			if gatewayedService, ok := service.(AirsServiceWithGateway); ok {
				fn := gatewayedService.GetServiceHandlerRegisterFn()
				err := fn(context.Background(), gwmux, conn)
				if err != nil {
					log.WithError(err).Fatal("Failed to register gateway")
				}
			}
		}

		// http server for gateway
		gatewayAddr := fmt.Sprintf(":%d", s.gatewayPort)
		s.gatewayServer = &http.Server{
			Addr:    gatewayAddr,
			Handler: gwmux,
		}

		log.Infof("Serving gRPC-Gateway on http://0.0.0.0:%d\n", s.gatewayPort)

		s.group.Go(func() error {
			err := s.gatewayServer.ListenAndServe()
			if err != nil {
				log.WithError(err).Fatal("grpc server start failed")
			}
			return err
		})
	}

	for i := range s.runners {
		r := s.runners[i]
		s.group.Go(func() error {
			log.Infof("starting runner: %T", r)
			return r.Run(ctx)
		})
	}

	s.startControllers(ctx)

	log.Infof("%v started\n", s.name)
	return ctx
}

func (s *airsCommonServer) Serve() {
	listenAddr := fmt.Sprintf(":%d", s.servicePort)
	listen, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.WithError(err).Fatal(fmt.Sprintf("failed to listen:%v", s.servicePort), nil)
	}
	defer listen.Close()

	ctx := signals.SetupSignalHandler()

	ctx = s.startServers(ctx, listen) // 重新赋值ctx，有任一goroutine失败，则ctx被cancel

	s.waitServerTerminate(ctx)
}

// GetComponents returns airsComponents
func (s *airsCommonServer) GetComponents() components.AirsComponents {
	return s.airsComponents
}

func (s *airsCommonServer) startControllers(ctx context.Context) {
	controllerOpt := &framework.ControllerOption{}
	controllerOpt.WorkerNum = s.controllerWorkerNum
	controllerOpt.SchedulePeriod = s.schedulePeriod

	framework.ForeachController(func(c framework.Controller) {
		if err := c.Initialize(controllerOpt); err != nil {
			log.Errorf("Failed to initialize controller <%s>: %v", c.Name(), err)
			return
		}
		go c.Run(ctx.Done())
	})
}

func (s *airsCommonServer) IsAllClientConnected() bool {
	for _, svc := range s.services {
		if !svc.IsAllClientConnected() {
			return false
		}
	}

	return true
}
