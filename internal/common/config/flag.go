package config

import (
	"path/filepath"

	"github.com/spf13/pflag"
)

// Arguments from flags.
type Arguments struct {
	BindingHost  string `json:"bindingHost"`
	ServicePort  int    `json:"servicePort"`
	MonitorPort  int    `json:"monitorPort"`
	GatewayPort  int    `json:"gatewayPort"`
	ConfigPath   string `json:"configPath"`
	TemplatePath string `json:"templatePath"`
	DisableAuth  bool   `json:"disableAuth"`
	NoDatabase   bool   `json:"NoDatabase"`
	LogLevel     int    `json:"logLevel"`

	QuotaManagerEndpoint       string `json:"quotaManagerEndpoint"`
	InternalJobManagerEndpoint string `json:"internalJobManagerEndpoint"`
	FakeDataWorkerClient       bool   `json:"fakeDataWorkerClient"`
	DataWorkerEndpoint         string `json:"dataWorkerEndpoint"`
	FakeModelWorkerClient      bool   `json:"fakeModelWorkerClient"`
}

var arguments = Arguments{}

var flag = pflag.NewFlagSet("arguments", pflag.ExitOnError)

// Flags parsed for Arguments.
func Flags() *Arguments {
	if !flag.Parsed() {
		flag.StringVar(
			&arguments.BindingHost, "binding-host",
			"", "Bind servers to the specified IP.",
		)
		flag.IntVar(
			&arguments.ServicePort, "service-port",
			21111, "The server's grpc serving port.",
		)
		flag.IntVar(
			&arguments.MonitorPort, "monitor-port",
			21112, "A port for collect monitor metrics.",
		)
		flag.IntVar(
			&arguments.GatewayPort, "gateway-port",
			21113, "The server's http serving port.",
		)
		flag.StringVar(
			&arguments.ConfigPath, "config-path",
			filepath.Join("configs", "*", "*", "*.yaml"), "Path to configuration file.",
		)
		// TODO: template-dir will be removed when infer/train as a standalone process
		flag.StringVar(
			&arguments.TemplatePath, "template-dir",
			"template", "Path to template files directory.",
		)
		flag.BoolVar(
			&arguments.DisableAuth, "disable-auth",
			arguments.DisableAuth, "Disable the authentication",
		)
		flag.BoolVar(
			&arguments.NoDatabase, "disable-db",
			arguments.NoDatabase, "Not connect to the database",
		)
		flag.IntVar(
			&arguments.LogLevel, "log-level",
			0, "level of this server instance's log.",
		)
		flag.StringVar(
			&arguments.QuotaManagerEndpoint, "quota-manager-endpoint",
			"localhost:31111", "Name of this server instance.",
		)
		flag.StringVar(
			&arguments.InternalJobManagerEndpoint, "internal-job-manager-endpoint",
			"localhost:21111", "Endpoint of internal job-manager service.",
		)
		flag.BoolVar(
			&arguments.FakeDataWorkerClient, "fake-data-worker-client",
			false, "Use fake worker client instead of real worker client.",
		)
		flag.StringVar(
			&arguments.DataWorkerEndpoint, "data-worker-endpoint",
			"http://localhost:8081", "Endpoint of data worker service.",
		)
		flag.BoolVar(
			&arguments.FakeModelWorkerClient, "fake-model-worker-client",
			false, "Use fake worker client instead of real worker client for model repo.",
		)
		pflag.Parse()
	}
	return &arguments
}
