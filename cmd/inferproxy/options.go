package main

import (
	"github.com/spf13/pflag"
)

// Arguments defines the command line arguments for inferproxy
type Arguments struct {
	BindingHost string `json:"bindingHost"`
	ConfigPath  string `json:"configPath"`

	InfercenterEndpoint string `json:"infercenterEndpoint"`

	// ExtProcess service configuration
	ServicePort    int     `json:"servicePort"`
	MonitorPort    int     `json:"monitorPort"`
	RateLimitRPS   float64 `json:"rateLimitRPS"`
	RateLimitBurst int     `json:"rateLimitBurst"`

	LogLevel int `json:"logLevel"`

	EnableUnixSocket bool   `json:"enableUnixSocket"`
	UnixSocketPath   string `json:"unixSocketPath"`
}

// NewServerOptions creates a new Arguments instance with default values
func NewServerOptions() *Arguments {
	return &Arguments{
		BindingHost:         "",
		ConfigPath:          "./configs/*/*/*.yaml",
		InfercenterEndpoint: "localhost:22111",
		ServicePort:         22121,
		MonitorPort:         22122,
		RateLimitRPS:        10.0,
		RateLimitBurst:      20,
	}
}

// AddFlags adds flags to the provided flag set
func (args *Arguments) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	fs.StringVar(&args.ConfigPath, "config-path", "./configs/*/*/*.yaml", "Path to configuration file.")

	fs.StringVar(&args.InfercenterEndpoint, "infercenter-endpoint", "localhost:22111", "gRPC endpoint of Infercenter")

	fs.IntVar(&args.ServicePort, "service-port", 22121, "The External Processing gRPC server port for Envoy.")
	fs.IntVar(&args.MonitorPort, "monitor-port", 22122, "A port for collect monitor metrics for Envoy proxy.")
	fs.Float64Var(&args.RateLimitRPS, "rate-limit-rps", 10.0, "Rate limit requests per second per user.")
	fs.IntVar(&args.RateLimitBurst, "rate-limit-burst", 20, "Rate limit burst size per user.")

	fs.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	fs.BoolVar(&args.EnableUnixSocket, "enable-unix-socket", false, "enable Unix socket server on this server.")
	fs.StringVar(&args.UnixSocketPath, "unix-socket-path", "/var/run/inferproxy/extproc.sock", "Unix socket path.")
}
