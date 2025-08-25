package main

import (
	"flag"
	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	pmcsrv "gitlab.bjuci.io/platform-be/internal/projectmanager/service"
	"gitlab.bjuci.io/platform-be/internal/quotamanager/service"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type arguments struct {
	Name string

	ServicePort int
	MonitorPort int

	LogLevel   int
	ConfigPath string

	CenterEndpoint string

	Master     string
	KubeConfig string

	FakeK8SClient             bool
	FakeCenterComponentClient bool
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "quota-manager", "Name of this server instance.")

	flag.StringVar(&args.ConfigPath, "config-path", "", "Path to configuration file.")
	flag.IntVar(&args.ServicePort, "service-port", 31111, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 31112, "A port for collect monitor metrics.")

	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	flag.StringVar(&args.CenterEndpoint, "center-endpoint", "", "endpoint of center service")

	flag.StringVar(&args.Master, "kube-master", "", "k8s cluster master address")
	flag.StringVar(&args.KubeConfig, "kube-config", "", "k8s cluster configuration")

	flag.BoolVar(&args.FakeK8SClient, "fake-k8s-client", false, "quota manager with fake k8s client environment")
	flag.BoolVar(&args.FakeCenterComponentClient, "fake-center-client", false, "quota manager with fake center client environment")

	flag.Parse()

	return
}

func main() {
	args := parseArguments()

	var opts server.Options
	opts.Name = args.Name
	opts.ConfigPath = args.ConfigPath
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.LogLevel = zapcore.Level(args.LogLevel)
	opts.EnableComponentDB = true

	opts.ResourceClientOptions = &client.ResourceClientOptions{
		Master:         args.Master,
		KubeConfig:     args.KubeConfig,
		FakeK8S:        args.FakeK8SClient,
		CenterEndpoint: args.CenterEndpoint,
		FakeCenter:     args.FakeCenterComponentClient,
	}

	quotaServer, err := server.NewPlatformServer(opts)
	if err != nil {
		panic(err)
	}

	quotaService, _ := service.NewQuotaManagerService(quotaServer.GetComponents().GetDB())
	pmcService, _ := pmcsrv.NewPMCService(quotaServer.GetComponents().GetDB(), quotaServer.GetResourceClient())

	quotaServer.RegisterService(quotaService)
	quotaServer.RegisterService(pmcService)

	zap.S().With(
		"service-port", args.ServicePort,
		"monitor-port", args.MonitorPort,
	).Info("start arguments")
	quotaServer.Serve()
}
