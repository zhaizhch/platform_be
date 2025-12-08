// Package jm
package main

import (
	"flag"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/cache"
	"gitlab.bjuci.io/platform-be/internal/jobmanager/service"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/repo"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	_ "gitlab.bjuci.io/platform-be/internal/jobmanager/controller/pruner"
	_ "gitlab.bjuci.io/platform-be/internal/jobmanager/controller/resources"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
)

type arguments struct {
	Name string

	BindingHost string
	ServicePort int
	MonitorPort int

	CenterEndpoint       string
	QuotaManagerEndpoint string

	Master     string
	KubeConfig string

	FakeK8SClient             bool
	FakeCenterComponentClient bool
	FakeQuotaManagerClient    bool
	WorkerNum                 uint64

	ConfigPath string

	SchedulePeriod time.Duration

	DisablePanicRecovery bool

	LogLevel int
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "JobManager", "Name of this server instance.")

	flag.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	flag.IntVar(&args.ServicePort, "service-port", 21111, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 21112, "A port for collect monitor metrics.")

	flag.StringVar(&args.CenterEndpoint, "center-endpoint", "", "endpoint of center service")
	flag.StringVar(&args.QuotaManagerEndpoint, "qm-endpoint", "", "endpoint of quota manager service")

	flag.StringVar(&args.Master, "kube-master", "", "k8s cluster master address")
	flag.StringVar(&args.KubeConfig, "kube-config", "", "k8s cluster configuration")

	flag.BoolVar(&args.FakeK8SClient, "fake-k8s-client", false, "job master with fake k8s client environment")
	flag.BoolVar(
		&args.FakeCenterComponentClient,
		"fake-center-client",
		false,
		"job master with fake center client environment",
	)
	flag.BoolVar(
		&args.FakeQuotaManagerClient,
		"fake-qm-client",
		false,
		"job master with fake quota manager client environment",
	)
	flag.Uint64Var(&args.WorkerNum, "worker-num", 3, "Worker num of controller")

	flag.DurationVar(&args.SchedulePeriod, "schedule-period", time.Second, "The period between each scheduling cycle")

	flag.StringVar(&args.ConfigPath, "config-path", "", "Path to configuration file.")

	flag.BoolVar(&args.DisablePanicRecovery, "disable-panic-recovery", false, "disable panic recovery")

	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	flag.Parse()

	return args
}

func main() {
	args := parseArguments()

	var opts server.Options
	opts.Name = args.Name
	opts.BindingHost = args.BindingHost
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.EnableComponentDB = true
	opts.EnableComponentMQ = true
	opts.WorkerNum = args.WorkerNum
	opts.SchedulePeriod = args.SchedulePeriod
	opts.ConfigPath = args.ConfigPath
	opts.DisablePanicRecovery = args.DisablePanicRecovery
	opts.LogLevel = zapcore.Level(args.LogLevel) //nolint // zapcore.Level is int8

	fakeK8S := args.FakeK8SClient

	if (args.CenterEndpoint == "") &&
		!args.FakeCenterComponentClient {
		zap.S().Panic("Need provide center endpoint or enable fake-center-client")
	}

	if (args.QuotaManagerEndpoint == "") &&
		!args.FakeQuotaManagerClient {
		zap.S().Panic("Need provide quota manager endpoint or enable fake-qm-client")
	}

	platformConn, qmConn := createConnectionOrDie(&args)

	opts.ResourceClientOptions = &client.ResourceClientOptions{
		Master:         args.Master,
		KubeConfig:     args.KubeConfig,
		FakeK8S:        fakeK8S,
		CenterEndpoint: args.CenterEndpoint,
		FakeCenter:     args.FakeCenterComponentClient,
		FakeQMClient:   args.FakeQuotaManagerClient,
		QmClient:       qmpb.NewQuotaManagerServiceClient(qmConn),
		QPS:            50,
		Burst:          100,
	}

	srv, err := server.NewPlatformServer(&opts)
	if err != nil {
		zap.S().Panic(err)
	}

	zap.S().With(
		"binding-host", args.BindingHost,
		"service-port", args.ServicePort,
		"monitor-port", args.MonitorPort,
	).Infof("Start Job Manager with arguments:%+v", args)

	initializeOrDie(srv)

	srv.RegisterService(service.NewService(platformConn, qmConn, srv.GetComponents().GetMQ()))

	srv.Serve()
}

func initializeOrDie(srv server.PlatformServer) {
	repo.InitDB(srv.GetComponents().GetDB())
	cache.Init()
	srv.Init()
}

func createConnectionOrDie(arg *arguments) (*grpc.ClientConn, *grpc.ClientConn) {
	var platformConn, qmConn *grpc.ClientConn
	var err error
	if arg.FakeCenterComponentClient {
		platformConn = nil
	} else {
		platformConn, err = grpc.NewClient(
			arg.CenterEndpoint,
			grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
		if err != nil {
			zap.S().Panic("failed to connect to center(%s): %v",
				arg.CenterEndpoint, err)
		}
	}

	if arg.FakeQuotaManagerClient {
		qmConn = nil
	} else {
		qmConn, err = grpc.NewClient(
			arg.QuotaManagerEndpoint,
			grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...)
		if err != nil {
			zap.S().Panic("failed to connect to internal quota manager(%s): %v",
				arg.QuotaManagerEndpoint, err)
		}
	}

	return platformConn, qmConn
}
