package main

import (
	"flag"
	"fmt"

	me "bjuci/internal/calcserver"
	"bjuci/internal/common/server"
	log "github.com/sirupsen/logrus"
)

type arguments struct {
	Name string

	EnableComponentsDB bool
	ConfigPath         string

	ServicePort int
	MonitorPort int

	GatewayPort   int
	EnableGateway bool

	Mode string

	AddServiceEndpoint      string
	SubServiceEndpoint      string
	MultiplyServiceEndpoint string
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "server", "Name of this server instance.")

	flag.BoolVar(&args.EnableComponentsDB, "enable-db", false, "enable db component")
	flag.StringVar(&args.ConfigPath, "config-path", "", "config file path")

	flag.IntVar(&args.ServicePort, "service-port", 10240, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 10241, "A port for collect monitor metrics.")

	flag.BoolVar(&args.EnableGateway, "gateway", true, "enable the support of http gateway.")
	flag.IntVar(&args.GatewayPort, "gateway-port", 10242, "The server's http serving port.")

	flag.StringVar(&args.Mode, "mode", "ADD", "running mod of calc server. It could be \"ADD\", \"SUB\", \"MUL\", \"CALC\"")

	flag.StringVar(&args.AddServiceEndpoint, "add-service", "localhost:10010", "endpoint of add service")
	flag.StringVar(&args.SubServiceEndpoint, "sub-service", "localhost:10020", "endpoint of sub service")
	flag.StringVar(&args.MultiplyServiceEndpoint, "multi-service", "localhost:10030", "endpoint of multiply service")

	flag.Parse()

	return
}

func main() {
	args := parseArguments()

	extractIncomingHTTPHeaderFields := make(map[string]string)
	extractIncomingHTTPHeaderFields["x-request-id"] = "trace-id"
	extractIncomingMetadataFields := make(map[string][]string)
	extractIncomingMetadataFields["trace-id"] = []string{"trace", "id"}
	exportOutgoingMetadataFields := make(map[string]string)
	exportOutgoingMetadataFields["token"] = "set-token" // for test

	var opts server.Options
	opts.Name = args.Name
	opts.EnableComponentDB = args.EnableComponentsDB
	opts.ConfigPath = args.ConfigPath
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.EnableGateway = args.EnableGateway
	opts.GatewayPort = args.GatewayPort
	opts.ExtractIncomingHTTPHeaderFields = extractIncomingHTTPHeaderFields
	opts.ExtractIncomingMetadataFields = extractIncomingMetadataFields
	opts.ExportOutgoingMetadataFields = exportOutgoingMetadataFields

	server, err := server.NewAirsServer(opts)
	if err != nil {
		panic(err)
	}

	switch args.Mode {
	case "ADD":
		addService := me.NewAddService()
		server.RegisterService(addService)
	case "SUB":
		subService := me.NewSubService()
		server.RegisterService(subService)
	case "MUL":
		multiService := me.NewMultiService()
		server.RegisterService(multiService)
	case "CALC":
		var calcOpts me.Options
		calcOpts.AddServiceEndpoint = args.AddServiceEndpoint
		calcOpts.SubServiceEndpoint = args.SubServiceEndpoint
		calcOpts.MultiServiceEndpoint = args.MultiplyServiceEndpoint

		calcService := me.NewCalcService(calcOpts)
		server.RegisterService(calcService)
	default:
		panic(fmt.Sprintf("unknown server mode %v", args.Mode))
	}

	fields := log.Fields{
		"service-port": args.ServicePort,
		"gateway-port": args.GatewayPort,
		"monitor-port": args.MonitorPort,
		"mode":         args.Mode,
		"gateway":      args.EnableGateway,
	}
	log.WithFields(fields).Info("start arguments")
	server.Serve()
}
