package main

import (
	"flag"

	"bjuci/internal/calcserver"
	"bjuci/internal/common/server"

	log "github.com/sirupsen/logrus"
)

type arguments struct {
	Name string

	ServicePort   int
	MonitorPort   int
	GatewayPort   int
	EnableGateway bool
}

func parseArguments() (args arguments) {
	flag.StringVar(&args.Name, "name", "server", "Name of this server instance.")

	flag.IntVar(&args.ServicePort, "service-port", 10240, "The server's grpc serving port.")
	flag.IntVar(&args.MonitorPort, "monitor-port", 10241, "A port for collect monitor metrics.")

	flag.BoolVar(&args.EnableGateway, "gateway", true, "enable the support of http gateway.")
	flag.IntVar(&args.GatewayPort, "gateway-port", 10242, "The server's http serving port.")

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
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.EnableGateway = args.EnableGateway
	opts.GatewayPort = args.GatewayPort
	opts.ExtractIncomingHTTPHeaderFields = extractIncomingHTTPHeaderFields
	opts.ExtractIncomingMetadataFields = extractIncomingMetadataFields
	opts.ExportOutgoingMetadataFields = exportOutgoingMetadataFields

	server, err := server.NewBjuciServer(opts)
	if err != nil {
		panic(err)
	}

	addService := calcserver.NewAddService()
	server.RegisterService(addService)

	fields := log.Fields{
		"service-port": args.ServicePort,
		"gateway-port": args.GatewayPort,
		"monitor-port": args.MonitorPort,
		"gateway":      args.EnableGateway,
	}
	log.WithFields(fields).Info("start arguments")
	server.Serve()
}
