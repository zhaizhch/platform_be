package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/report/prometheus"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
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
	dataset, err := merge(req.Queries, req.Hostnames, req.By, req.Header, func(query string) ([]any, string, error) {
		return prometheus.Query[any](query, &at)
	})
	if err != nil {
		return nil, commonerrors.NewRPCError(codes.ConnectError, err.Error())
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
	dataset, err := merge(req.Queries, req.Hostnames, req.By, req.Header, func(query string) ([]any, string, error) {
		return prometheus.Qrange[any](query, &start, &end, &step)
	})
	if err != nil {
		return nil, commonerrors.NewRPCError(codes.ConnectError, err.Error())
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
		return nil, commonerrors.NewRPCError(codes.ConnectError, err.Error())
	}
	alerts := make([]*structpb.Struct, len(result.Alerts))
	for i := range result.Alerts {
		bytes, err := json.Marshal(result.Alerts[i])
		if err != nil {
			return nil, commonerrors.NewRPCError(codes.ConnectError, err.Error())
		}
		m := map[string]any{}
		if err := json.Unmarshal(bytes, &m); err != nil {
			return nil, commonerrors.NewRPCError(codes.ConnectError, err.Error())
		}
		newStruct, err := structpb.NewStruct(m)
		if err != nil {
			return nil, commonerrors.NewRPCError(codes.ConnectError, err.Error())
		}
		alerts[i] = newStruct
	}
	return &pb.Alerts_Response{Alerts: alerts}, nil
}

func merge(
	queries []string,
	hostnames []string,
	by string,
	header *pbcommon.Header,
	fn func(query string) ([]any, string, error),
) (*structpb.Struct, error) {
	dataset := util.M{}
	queryMap := config.Reader("prometheus/query_map.yaml")
	hostname := strings.Join(hostnames, "|")
	for i := range queries {
		rawQuery := queries[i]
		allowedQuery := queryMap.GetString("prometheus_query_map." + rawQuery)
		if allowedQuery == "" {
			return nil, errors.New(i18n.T(header.AcceptLanguage, i18n.ReportServiceQueryMalformed.ID))
		}
		if hostname != "" {
			allowedQuery = strings.ReplaceAll(allowedQuery, `Hostname=~".*"`, fmt.Sprintf(`Hostname=~%q`, hostname))
		}
		if by != "" {
			allowedQuery = strings.ReplaceAll(allowedQuery, `by ()`, fmt.Sprintf("by (%s)", by))
		}
		results, dataType, err := fn(allowedQuery)
		if err != nil {
			return nil, err
		}
		dataset[rawQuery] = util.M{"result": results, "dataType": dataType}
	}
	datasetStruct, err := structpb.NewStruct(dataset)
	if err != nil {
		return nil, err
	}
	return datasetStruct, nil
}
