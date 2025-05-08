package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	compasscodes "compass/internal/common/codes"
	"compass/internal/common/components"
	"compass/internal/common/controller/framework"
	"compass/internal/common/interceptor/accesslogging"
	"compass/internal/common/interceptor/authn"
	"compass/internal/common/interceptor/errorhandling"
	"compass/internal/common/interceptor/metadata2pb"
	"compass/internal/common/interceptor/recovery"
	"compass/internal/common/types"
	"compass/internal/config"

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

// CompassServer the common implementation of a running grpc server.
type CompassServer interface {
	RegisterService(interface{})
	AddRunner(runner Runner)

	Serve()

	GetComponents() components.CompassComponents

	IsAllClientConnected() bool
}

// Runner interface
type Runner interface {
	Run(ctx context.Context) error
}

type compassCommonServer struct {
	name string

	enableComponentDB    bool
	enableComponentRedis bool
	configPath           string

	servicePort int
	monitorPort int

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

	compassComponents components.CompassComponents

	services     []CompassService
	httpServices []CompassHTTPService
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
		types.HeaderRequestID:      "trace-id",
		types.HeaderCompassToken:   "token",
		types.HeaderOrganizationID: "organization-id",
		types.HeaderProjectID:      "project-id",
		types.HeaderXForwardedFor:  "x-forwarded-for",
	}
	// DefaultExtractIncomingMetadataFields metadata -> request-fields
	DefaultExtractIncomingMetadataFields = map[string][]string{
		"trace-id":        {"header", "trace", "id"},
		"token":           {"header", "token"},
		"organization-id": {"header", "context", "organization_id"},
		"project-id":      {"header", "context", "project_id"},
		"x-forwarded-for": {"header", "x_forwarded_for"},
	}
	// DefaultExportOutgoingMetadataFields metadata -> http-header
	DefaultExportOutgoingMetadataFields = map[string]string{
		"token": types.HeaderCompassToken,
	}
	grpcMetrics = grpc_prometheus.NewServerMetrics()
)

// AuthFuncBuilder build AuthFunc
type AuthFuncBuilder func(components.CompassComponents) (authn.AuthFunc, error)

// Options is the options for CompassServer.
type Options struct {
	Name string

	EnableComponentDB    bool
	EnableComponentRedis bool
	ConfigPath           string

	ServicePort int
	MonitorPort int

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

	if (opts.EnableComponentDB || opts.EnableComponentRedis) && opts.ConfigPath == "" {
		return fmt.Errorf("configPath should not be empty, when enable DB or Redis")
	}

	return nil
}

// NewCompassServer is the suggested method to create an CompassServer instance.
func NewCompassServer(opts Options) (CompassServer, error) {
	opts.defaulting()
	err := opts.checkValid()
	if err != nil {
		return nil, err
	}

	lowerName := strings.ToLower(opts.Name)
	s := &compassCommonServer{
		name: opts.Name,

		enableComponentDB:    opts.EnableComponentDB,
		enableComponentRedis: opts.EnableComponentRedis,
		configPath:           opts.ConfigPath,

		servicePort: opts.ServicePort,
		monitorPort: opts.MonitorPort,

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
	s.httpStatusConverter = compasscodes.Factory.GetHTTPCode

	err = s.initializeCompassComponents()
	if err != nil {
		return nil, err
	}

	if err := s.initializeGrpcServer(); err != nil {
		return nil, err
	}
	s.initializeMonitorServer()

	return s, nil
}

// RegisterService register service to server
func (s *compassCommonServer) RegisterService(service interface{}) {
	switch svc := service.(type) {
	case CompassService:
		s.registerGRPCService(svc)
	case CompassHTTPService:
		s.registerHTTPService(svc)
	}
}

func (s *compassCommonServer) registerGRPCService(service CompassService) {
	service.AttachToServer(s.grpcServer)

	metrics := service.CollectMetrics()
	for _, item := range metrics {
		s.prometheusRegistry.MustRegister(item)
	}

	s.services = append(s.services, service)
}

func (s *compassCommonServer) registerHTTPService(service CompassHTTPService) {
	s.httpServices = append(s.httpServices, service)
}

// AddRunner add runner to server and manage its lifecycle
func (s *compassCommonServer) AddRunner(r Runner) {
	s.runners = append(s.runners, r)
}

func (s *compassCommonServer) initializeCompassComponents() error {
	if len(s.configPath) == 0 {
		//初始化空的compassComponents
		s.compassComponents, _ = components.NewCompassComponents(nil, nil)
		return nil
	}

	cfg := &config.Configuration{}
	cfg.ParseConfigs(s.configPath)

	componentsOpts := &components.Options{
		EnableDB:    s.enableComponentDB,
		EnableRedis: s.enableComponentRedis,
	}

	components, err := components.NewCompassComponents(cfg, componentsOpts)
	if err != nil {
		return fmt.Errorf("initializeCompassComponents: %w", err)
	}
	s.compassComponents = components
	return nil
}

func (s *compassCommonServer) initializeGrpcServer() error {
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

func (s *compassCommonServer) initializeMonitorServer() {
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

func (s *compassCommonServer) waitServerTerminate(ctx context.Context) {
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

func (s *compassCommonServer) startServers(ctx context.Context, listen net.Listener) context.Context {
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

	if s.enableGateway {
		// Create a client connection to the gRPC server we just started
		// This is where the gRPC-Gateway proxies the requests
		grpcAddr := fmt.Sprintf("127.0.0.1:%d", s.servicePort)
		conn, err := grpc.NewClient(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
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
			if gatewayedService, ok := service.(CompassServiceWithGateway); ok {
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

func (s *compassCommonServer) Serve() {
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

// GetComponents returns compassComponents
func (s *compassCommonServer) GetComponents() components.CompassComponents {
	return s.compassComponents
}

func (s *compassCommonServer) startControllers(ctx context.Context) {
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

func (s *compassCommonServer) IsAllClientConnected() bool {
	for _, svc := range s.services {
		if !svc.IsAllClientConnected() {
			return false
		}
	}

	return true
}
