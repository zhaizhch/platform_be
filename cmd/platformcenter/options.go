package main

import (
	"github.com/spf13/pflag"
)

type Arguments struct {
	ServicePort  int    `json:"servicePort"`
	MonitorPort  int    `json:"monitorPort"`
	GatewayPort  int    `json:"gatewayPort"`
	ConfigPath   string `json:"configPath"`
	TemplatePath string `json:"templatePath"`
	DisableAuth  bool   `json:"disableAuth"`
	NoDatabase   bool   `json:"NoDatabase"`
	LogLevel     int    `json:"logLevel"`
	KeyPath      string `json:"keyPath"`

	QuotaManagerEndpoint       string `json:"quotaManagerEndpoint"`
	InternalJobManagerEndpoint string `json:"internalJobManagerEndpoint"`
	FakeDataWorkerClient       bool   `json:"fakeDataWorkerClient"`
	DataWorkerEndpoint         string `json:"dataWorkerEndpoint"`
}

func NewServerOptions() *Arguments {
	return &Arguments{
		ServicePort: 21111,
		MonitorPort: 21112,
		GatewayPort: 21113,
	}
}

func (args *Arguments) AddFlags(flag *pflag.FlagSet) {
	flag.IntVar(&args.ServicePort, "service-port", 21111, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 21112, "A port for collect monitor metrics.")
	flag.IntVar(&args.GatewayPort, "gateway-port", 21113, "The server's http serving port.")
	flag.StringVar(&args.ConfigPath, "config-path", "./configs/*/*/*.yaml", "Path to configuration file.")
	// TODO: template-dir will be removed when infer/train as a standalone process
	flag.StringVar(&args.TemplatePath, "template-dir", "./template", "Path to template files directory.")
	flag.BoolVar(&args.DisableAuth, "disable-auth", args.DisableAuth, "Disable the authentication")
	flag.BoolVar(&args.NoDatabase, "disable-db", args.NoDatabase, "Not connect to the database")
	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	flag.StringVar(
		&args.QuotaManagerEndpoint, "quota-manager-endpoint", "localhost:31111", "Name of this server instance.")
	flag.StringVar(
		&args.InternalJobManagerEndpoint,
		"internal-job-manager-endpoint", "localhost:21111", "Endpoint of internal job-manager service.")
	flag.StringVar(&args.KeyPath, "key-path", "./configs/auth/key.sample", "Path to store keys.")
	flag.BoolVar(
		&args.FakeDataWorkerClient,
		"fake-data-worker-client", true, "Use fake worker client instead of real worker client.")
	flag.StringVar(
		&args.DataWorkerEndpoint,
		"data-worker-endpoint", "http://localhost:8081", "Endpoint of data worker service.")
}
