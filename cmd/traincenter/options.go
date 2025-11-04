// Package main contains the command line options for the Train Center application.
package main

import (
	"github.com/spf13/pflag"
)

// Arguments defines the arguments for the Train Center application.
type Arguments struct {
	BindingHost  string `json:"bindingHost"`
	ServicePort  int    `json:"servicePort"`
	MonitorPort  int    `json:"monitorPort"`
	GatewayPort  int    `json:"gatewayPort"`
	ConfigPath   string `json:"configPath"`
	TemplatePath string `json:"templatePath"`

	DisableAuth bool `json:"disableAuth"`
	NoDatabase  bool `json:"NoDatabase"`
	LogLevel    int  `json:"logLevel"`

	FakeCenterClient       bool `json:"fakeCenterClient"`
	FakeQuotaManagerClient bool `json:"fakeQuotaManagerClient"`
	FakeK8SClient          bool `json:"fakeK8SClient"`

	CenterEndpoint       string `json:"centerEndpoint"`
	QuotaManagerEndpoint string `json:"quotaManagerEndpoint"`
}

// NewServerOptions creates a new Arguments with default values.
func NewServerOptions() *Arguments {
	return &Arguments{
		BindingHost:  "",
		ServicePort:  23111,
		MonitorPort:  23112,
		GatewayPort:  23113,
		ConfigPath:   "./configs/*/*/*.yaml",
		TemplatePath: "./template",
	}
}

// AddFlags adds the flags to the flag set.
func (args *Arguments) AddFlags(flag *pflag.FlagSet) {
	flag.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	flag.IntVar(&args.ServicePort, "service-port", 23111, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 23112, "A port for collect monitor metrics.")
	flag.IntVar(&args.GatewayPort, "gateway-port", 23113, "The server's http serving port.")
	flag.StringVar(&args.ConfigPath, "config-path", "./configs/*/*/*.yaml", "Path to configuration file.")
	flag.StringVar(&args.TemplatePath, "template-dir", "./template", "Path to template files directory.")
	flag.BoolVar(&args.DisableAuth, "disable-auth", args.DisableAuth, "Disable the authentication")
	flag.BoolVar(&args.NoDatabase, "disable-db", args.NoDatabase, "Not connect to the database")
	flag.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	flag.BoolVar(&args.FakeCenterClient, "fake-center-client", false, "run with fake center client")
	flag.BoolVar(&args.FakeQuotaManagerClient, "fake-qm-client", false, "run with fake quota manager client")
	flag.BoolVar(&args.FakeK8SClient, "fake-k8s-client", false, "run with fake k8s client")

	flag.StringVar(&args.CenterEndpoint, "center-endpoint", "localhost:21111", "gRPC endpoint of Platform Center")
	flag.StringVar(
		&args.QuotaManagerEndpoint, "qm-endpoint", "localhost:31111", "Name of this server instance.")
}
