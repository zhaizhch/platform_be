package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/report/helper"
	"gitlab.bjuci.io/platform-be/internal/report/prometheus"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report/prometheus"

	"google.golang.org/protobuf/types/known/structpb"
)

// PrometheusHostnames action.
func (*ReportService) PrometheusHostnames(_ context.Context, req *pb.Hostnames_Request) (
	*pb.Hostnames_Response, error,
) {
	if ok, err := prometheusAuthorized(req.Header); !ok {
		return nil, err
	}
	return &pb.Hostnames_Response{Hostnames: prometheus.Hostnames()}, nil
}

// PrometheusQuery action.
func (*ReportService) PrometheusQuery(_ context.Context, req *pb.Query_Request) (*pb.Query_Response, error) {
	if ok, err := prometheusAuthorized(req.Header); !ok {
		return nil, err
	}
	at := helper.Ptr(req.Time.AsTime())
	dataset, err := merge(req.Queries, req.Hostnames, func(query string) (helper.M, error) {
		return prometheus.Query(query, at)
	})
	if err != nil {
		return nil, err
	}
	return &pb.Query_Response{Dataset: dataset}, nil
}

// PrometheusQrange action.
func (*ReportService) PrometheusQrange(_ context.Context, req *pb.Qrange_Request) (*pb.Qrange_Response, error) {
	if ok, err := prometheusAuthorized(req.Header); !ok {
		return nil, err
	}
	start := helper.Ptr(req.Start.AsTime())
	end := helper.Ptr(req.End.AsTime())
	step := helper.Ptr(req.Step)
	dataset, err := merge(req.Queries, req.Hostnames, func(query string) (helper.M, error) {
		return prometheus.Qrange(query, start, end, step)
	})
	if err != nil {
		return nil, err
	}
	return &pb.Qrange_Response{Dataset: dataset}, nil
}

func merge(queries []string, hostnames []string, fn func(query string) (helper.M, error)) (*structpb.Struct, error) {
	dataset := helper.M{}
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
	queryMap := helper.Config("prometheus/query_map.yaml")
	for i := range queries {
		rawQuery := queries[i]
		allowedQueries := queryMap.GetStringSlice("prometheus_query_map." + rawQuery)
		if len(allowedQueries) == 0 {
			return nil, fmt.Errorf("query %s is malformed", rawQuery)
		}
		allData := helper.M{"result": []any{}}
		for j := range allowedQueries {
			allowedQuery := allowedQueries[j]
			hostnameExpression := fmt.Sprintf(`Hostname=~%q`, strings.Join(hostnames, "|"))
			data, err := fn(strings.ReplaceAll(allowedQuery, "_HOSTNAME_", hostnameExpression))
			if err != nil {
				return nil, err
			}
			if allData == nil {
				allData = data
			} else {
				allDataResult, ok1 := allData["result"].([]any)
				dataResult, ok2 := data["result"].([]any)
				if !ok1 || !ok2 {
					return nil, fmt.Errorf("query %s result is not an array", rawQuery)
				}
				allData["result"] = append(allDataResult, dataResult...)
			}
		}
		dataset[rawQuery] = allData
	}
	datasetStruct, err := structpb.NewStruct(dataset)
	if err != nil {
		return nil, err
	}
	return datasetStruct, nil
}
