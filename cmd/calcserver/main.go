package main

import (
	"flag"

	"compass/internal/calcserver"
	"compass/internal/common/server"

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

	var opts server.Options
	opts.Name = args.Name
	opts.ServicePort = args.ServicePort
	opts.MonitorPort = args.MonitorPort
	opts.EnableGateway = args.EnableGateway
	opts.GatewayPort = args.GatewayPort

	server, err := server.NewCompassServer(opts)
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
