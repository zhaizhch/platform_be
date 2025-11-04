package main

import (
	"github.com/spf13/pflag"
)

// Arguments defines the command line arguments for infercenter
type Arguments struct {
	BindingHost  string `json:"bindingHost"`
	ServicePort  int    `json:"servicePort"`
	MonitorPort  int    `json:"monitorPort"`
	GatewayPort  int    `json:"gatewayPort"`
	ConfigPath   string `json:"configPath"`
	TemplatePath string `json:"templatePath"`

	CenterEndpoint       string `json:"centerEndpoint"`
	QuotaManagerEndpoint string `json:"quotaManagerEndpoint"`

	Master     string `json:"master"`
	KubeConfig string `json:"kubeConfig"`

	FakeK8SClient          bool `json:"fakeK8SClient"`
	FakeCenterClient       bool `json:"fakeCenterClient"`
	FakeQuotaManagerClient bool `json:"fakeQuotaManagerClient"`

	DisablePanicRecovery  bool `json:"disablePanicRecovery"`
	DisableAuth           bool `json:"disableAuth"`
	DisableLeaderElection bool `json:"disableLeaderElection"`

	LogLevel int `json:"logLevel"`
}

// NewServerOptions creates a new Arguments instance with default values
func NewServerOptions() *Arguments {
	return &Arguments{
		BindingHost:          "",
		ServicePort:          22111,
		MonitorPort:          22112,
		GatewayPort:          22113,
		ConfigPath:           "./configs/*/*/*.yaml",
		TemplatePath:         "./template",
		CenterEndpoint:       "localhost:21111",
		QuotaManagerEndpoint: "localhost:31111",
	}
}

// AddFlags adds flags to the provided flag set
func (args *Arguments) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	fs.IntVar(&args.ServicePort, "service-port", 22111, "The server's grpc serving port.")
	fs.IntVar(&args.MonitorPort, "monitor-port", 22112, "A port for collect monitor metrics.")
	fs.IntVar(&args.GatewayPort, "gateway-port", 22113, "The server's http serving port.")
	fs.StringVar(&args.ConfigPath, "config-path", "./configs/*/*/*.yaml", "Path to configuration file.")
	fs.StringVar(&args.TemplatePath, "template-dir", "./template", "Path to template files directory.")

	fs.StringVar(&args.CenterEndpoint, "center-endpoint", "localhost:21111", "gRPC endpoint of Platform Center")
	fs.StringVar(&args.QuotaManagerEndpoint, "qm-endpoint", "localhost:31111", "gRPC endpoint of Quota Manager")

	fs.BoolVar(&args.FakeCenterClient, "fake-center-client", false, "run with fake center client")
	fs.BoolVar(&args.FakeQuotaManagerClient, "fake-qm-client", false, "run with fake quota manager client")

	fs.StringVar(&args.Master, "kube-master", "", "k8s cluster master address")
	fs.StringVar(&args.KubeConfig, "kube-config", "", "k8s cluster configuration")
	fs.BoolVar(&args.FakeK8SClient, "fake-k8s-client", false, "run with fake k8s client")

	fs.BoolVar(&args.DisablePanicRecovery, "disable-panic-recovery", false, "disable panic recovery")
	fs.BoolVar(&args.DisableAuth, "disable-auth", false, "Disable the authentication")
	fs.BoolVar(&args.DisableLeaderElection, "disable-leader-election", false, "Disable leader election")
	fs.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")
}
