package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/report/prometheus"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report/prometheus"

	"google.golang.org/protobuf/types/known/structpb"
)

// PrometheusHostnames action.
func (*ReportService) PrometheusHostnames(_ context.Context, req *pb.Hostnames_Request) (
	*pb.Hostnames_Response, error,
) {
	if err := prometheusAuthorized(req.Header); err != nil {
		return nil, err
	}
	return &pb.Hostnames_Response{Hostnames: prometheus.Hostnames()}, nil
}

// PrometheusQuery action.
func (*ReportService) PrometheusQuery(_ context.Context, req *pb.Query_Request) (*pb.Query_Response, error) {
	if err := prometheusAuthorized(req.Header); err != nil {
		return nil, err
	}
	at := req.Time.AsTime()
	dataset, err := merge(req.Queries, req.Hostnames, func(query string) ([]any, string, error) {
		return prometheus.Query[any](query, &at)
	})
	if err != nil {
		return nil, errors.NewRPCError(codes.ConnectError, err.Error())
	}
	return &pb.Query_Response{Dataset: dataset}, nil
}

// PrometheusQrange action.
func (*ReportService) PrometheusQrange(_ context.Context, req *pb.Qrange_Request) (*pb.Qrange_Response, error) {
	if err := prometheusAuthorized(req.Header); err != nil {
		return nil, err
	}
	start := req.Start.AsTime()
	end := req.End.AsTime()
	step := int(req.Step)
	dataset, err := merge(req.Queries, req.Hostnames, func(query string) ([]any, string, error) {
		return prometheus.Qrange[any](query, &start, &end, &step)
	})
	if err != nil {
		return nil, errors.NewRPCError(codes.ConnectError, err.Error())
	}
	return &pb.Qrange_Response{Dataset: dataset}, nil
}

// PrometheusAlerts action.
func (*ReportService) PrometheusAlerts(_ context.Context, req *pb.Alerts_Request) (*pb.Alerts_Response, error) {
	if err := prometheusAuthorized(req.Header); err != nil {
		return nil, err
	}
	result, err := prometheus.Alerts()
	if err != nil {
		return nil, errors.NewRPCError(codes.ConnectError, err.Error())
	}
	alerts := make([]*structpb.Struct, len(result.Alerts))
	for i := range result.Alerts {
		bytes, err := json.Marshal(result.Alerts[i])
		if err != nil {
			return nil, errors.NewRPCError(codes.ConnectError, err.Error())
		}
		m := map[string]any{}
		if err := json.Unmarshal(bytes, &m); err != nil {
			return nil, errors.NewRPCError(codes.ConnectError, err.Error())
		}
		newStruct, err := structpb.NewStruct(m)
		if err != nil {
			return nil, errors.NewRPCError(codes.ConnectError, err.Error())
		}
		alerts[i] = newStruct
	}
	return &pb.Alerts_Response{Alerts: alerts}, nil
}

func merge(
	queries []string,
	hostnames []string,
	fn func(query string) ([]any, string, error),
) (*structpb.Struct, error) {
	dataset := util.M{}
	allHostnames := prometheus.Hostnames()
	if len(hostnames) == 0 {
		hostnames = allHostnames
	} else {
		for i := range hostnames {
			if !slices.Contains(allHostnames, hostnames[i]) {
				hostnames = append(hostnames[:i], hostnames[i+1:]...)
			}
		}
	}
	queryMap := config.Reader("prometheus/query_map.yaml")
	for i := range queries {
		rawQuery := queries[i]
		allowedQueries := queryMap.GetStringSlice("prometheus_query_map." + rawQuery)
		if len(allowedQueries) == 0 {
			return nil, fmt.Errorf("query %s is malformed", rawQuery)
		}
		data := util.M{"result": []any{}, "dataType": ""}
		for j := range allowedQueries {
			allowedQuery := allowedQueries[j]
			hostnameExpression := fmt.Sprintf(`Hostname=~%q`, strings.Join(hostnames, "|"))
			results, dataType, err := fn(strings.ReplaceAll(allowedQuery, "_HOSTNAME_", hostnameExpression))
			if err != nil {
				return nil, err
			}
			data["result"] = append(data["result"].([]any), results...)
			data["dataType"] = dataType
		}
		dataset[rawQuery] = data
	}
	datasetStruct, err := structpb.NewStruct(dataset)
	if err != nil {
		return nil, err
	}
	return datasetStruct, nil
}
