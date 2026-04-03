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
	ServicePort int `json:"servicePort"`
	MonitorPort int `json:"monitorPort"`

	LogLevel int `json:"logLevel"`

	EnableUnixSocket bool   `json:"enableUnixSocket"`
	UnixSocketPath   string `json:"unixSocketPath"`

	// PlatformCookieName is the cookie name used to extract platform session
	// tokens for browser-based APP auth. Empty means cookie auth is disabled.
	PlatformCookieName string `json:"platformCookieName"`
}

// NewServerOptions creates a new Arguments instance with default values
func NewServerOptions() *Arguments {
	return &Arguments{
		BindingHost:         "",
		ConfigPath:          "./configs/*/*.yaml",
		InfercenterEndpoint: "localhost:22111",
		ServicePort:         22121,
		MonitorPort:         22122,
	}
}

// AddFlags adds flags to the provided flag set
func (args *Arguments) AddFlags(fs *pflag.FlagSet) {
	fs.StringVar(&args.BindingHost, "binding-host", "", "Bind servers to the specified IP.")
	fs.StringVar(&args.ConfigPath, "config-path", "./configs/*/*.yaml", "Path to configuration file.")

	fs.StringVar(&args.InfercenterEndpoint, "infercenter-endpoint", "localhost:22111", "gRPC endpoint of Infercenter")

	fs.IntVar(&args.ServicePort, "service-port", 22121, "The External Processing gRPC server port for Envoy.")
	fs.IntVar(&args.MonitorPort, "monitor-port", 22122, "A port for collect monitor metrics for Envoy proxy.")

	fs.IntVar(&args.LogLevel, "log-level", 0, "level of this server instance's log.")

	fs.BoolVar(&args.EnableUnixSocket, "enable-unix-socket", false, "enable Unix socket server on this server.")
	fs.StringVar(&args.UnixSocketPath, "unix-socket-path", "/var/run/inferproxy/extproc.sock", "Unix socket path.")

	fs.StringVar(&args.PlatformCookieName, "platform-cookie-name", "",
		"Cookie name for platform session token (empty = disabled).")
}
