package config

import (
	"path/filepath"

	"github.com/spf13/pflag"
)

// Arguments from flags.
type Arguments struct {
	// For common
	BindingHost                string `json:"bindingHost"`
	ServicePort                int    `json:"servicePort"`
	MonitorPort                int    `json:"monitorPort"`
	GatewayPort                int    `json:"gatewayPort"`
	ConfigPath                 string `json:"configPath"`
	TemplatePath               string `json:"templatePath"`
	DisableAuth                bool   `json:"disableAuth"`
	NoDatabase                 bool   `json:"NoDatabase"`
	LogLevel                   int    `json:"logLevel"`
	QuotaManagerEndpoint       string `json:"quotaManagerEndpoint"`
	InternalJobManagerEndpoint string `json:"internalJobManagerEndpoint"`
	FakeDataWorkerClient       bool   `json:"fakeDataWorkerClient"`
	DataWorkerEndpoint         string `json:"dataWorkerEndpoint"`
	FakeModelWorkerClient      bool   `json:"fakeModelWorkerClient"`
	LabelManagerEndpoint       string `json:"labelManagerEndpoint"`
	// For infercenter & traincenter
	CenterEndpoint         string `json:"centerEndpoint"`
	QMEndpoint             string `json:"qmEndpoint"`
	FakeK8SClient          bool   `json:"fakeK8SClient"`
	FakeCenterClient       bool   `json:"fakeCenterClient"`
	FakeQuotaManagerClient bool   `json:"fakeQuotaManagerClient"`
	// For infercenter
	Master                string `json:"master"`
	KubeConfig            string `json:"kubeConfig"`
	DisablePanicRecovery  bool   `json:"disablePanicRecovery"`
	DisableLeaderElection bool   `json:"disableLeaderElection"`
}

var arguments *Arguments

// Flags parsed for Arguments.
func Flags() *Arguments {
	if arguments != nil {
		return arguments
	}
	return (&Arguments{
		ConfigPath: filepath.Join("configs", "*", "*.yaml"),
	}).Parse()
}

// Parse parses the commond line arguments.
func (args *Arguments) Parse() *Arguments {
	if arguments != nil {
		return arguments
	}
	args.defineForCommon()
	args.defineForInfercenterAndTraincenter()
	args.defineForInfercenter()
	pflag.Parse()
	arguments = args
	return args
}

func (args *Arguments) defineForCommon() {
	name, usage := "binding-host", "Bind servers to the specified IP."
	pflag.StringVar(&args.BindingHost, name, args.BindingHost, usage)
	name, usage = "service-port", "The server's grpc serving port."
	pflag.IntVar(&args.ServicePort, name, args.ServicePort, usage)
	name, usage = "monitor-port", "A port for collect monitor metrics."
	pflag.IntVar(&args.MonitorPort, name, args.MonitorPort, usage)
	name, usage = "gateway-port", "The server's http serving port."
	pflag.IntVar(&args.GatewayPort, name, args.GatewayPort, usage)
	name, usage = "config-path", "Path to configuration file."
	pflag.StringVar(&args.ConfigPath, name, args.ConfigPath, usage)
	// TODO: template-dir will be removed when infer/train as a standalone process
	name, usage = "template-dir", "Path to template files directory."
	pflag.StringVar(&args.TemplatePath, name, args.TemplatePath, usage)
	name, usage = "disable-auth", "Disable the authentication"
	pflag.BoolVar(&args.DisableAuth, name, args.DisableAuth, usage)
	name, usage = "disable-db", "Not connect to the database"
	pflag.BoolVar(&args.NoDatabase, name, args.NoDatabase, usage)
	name, usage = "log-level", "level of this server instance's log."
	pflag.IntVar(&args.LogLevel, name, args.LogLevel, usage)
	name, usage = "quota-manager-endpoint", "Name of this server instance."
	pflag.StringVar(&args.QuotaManagerEndpoint, name, args.QuotaManagerEndpoint, usage)
	name, usage = "internal-job-manager-endpoint", "Endpoint of internal job-manager service."
	pflag.StringVar(&args.InternalJobManagerEndpoint, name, args.InternalJobManagerEndpoint, usage)
	name, usage = "fake-data-worker-client", "Use fake worker client instead of real worker client."
	pflag.BoolVar(&args.FakeDataWorkerClient, name, args.FakeDataWorkerClient, usage)
	name, usage = "data-worker-endpoint", "Endpoint of data worker service."
	pflag.StringVar(&args.DataWorkerEndpoint, name, args.DataWorkerEndpoint, usage)
	name, usage = "fake-model-worker-client", "Use fake worker client instead of real worker client for model repo."
	pflag.BoolVar(&args.FakeModelWorkerClient, name, args.FakeModelWorkerClient, usage)
	name, usage = "label-manager-endpoint", "gRPC endpoint of Label Manager Controller."
	pflag.StringVar(&args.LabelManagerEndpoint, name, args.LabelManagerEndpoint, usage)
}

func (args *Arguments) defineForInfercenterAndTraincenter() {
	name, usage := "center-endpoint", "gRPC endpoint of Platform Center"
	pflag.StringVar(&args.CenterEndpoint, name, args.CenterEndpoint, usage)
	name, usage = "qm-endpoint", "gRPC endpoint of Quota Manager"
	pflag.StringVar(&args.QMEndpoint, name, args.QMEndpoint, usage)
	name, usage = "fake-k8s-client", "run with fake k8s client"
	pflag.BoolVar(&args.FakeK8SClient, name, args.FakeK8SClient, usage)
	name, usage = "fake-center-client", "run with fake center client"
	pflag.BoolVar(&args.FakeCenterClient, name, args.FakeCenterClient, usage)
	name, usage = "fake-qm-client", "run with fake quota manager client"
	pflag.BoolVar(&args.FakeQuotaManagerClient, name, args.FakeQuotaManagerClient, usage)
}

func (args *Arguments) defineForInfercenter() {
	name, usage := "kube-master", "k8s cluster master address"
	pflag.StringVar(&args.Master, name, args.Master, usage)
	name, usage = "kube-config", "k8s cluster configuration"
	pflag.StringVar(&args.KubeConfig, name, args.KubeConfig, usage)
	name, usage = "disable-panic-recovery", "disable panic recovery"
	pflag.BoolVar(&args.DisablePanicRecovery, name, args.DisablePanicRecovery, usage)
	name, usage = "disable-leader-election", "Disable leader election"
	pflag.BoolVar(&args.DisableLeaderElection, name, args.DisableLeaderElection, usage)
}
