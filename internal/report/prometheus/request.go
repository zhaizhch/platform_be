// Package prometheus api stuffs.
package prometheus

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/util"

	v1 "github.com/prometheus/client_golang/api/prometheus/v1"
	pmodel "github.com/prometheus/common/model"
	"go.uber.org/zap"
)

// Query calls a Prometheus query at a specific time, returning results, result type.
func Query[T any](query string, at *time.Time) ([]T, string, error) {
	if at == nil {
		at = util.Ptr(time.Now())
	}
	return fetch[T](query, func() (pmodel.Value, v1.Warnings, error) {
		return prometheusAPI.Query(context.Background(), query, *at)
	})
}

// Qrange calls a Prometheus query_range in a specific time range with a step in seconds
func Qrange[T any](query string, start *time.Time, end *time.Time, step *int) ([]T, string, error) {
	if end == nil {
		end = util.Ptr(time.Now())
	}
	if start == nil {
		start = util.Ptr(end.Add(-time.Hour))
	}
	if step == nil {
		step = util.Ptr(10 * 60)
	}
	v1range := v1.Range{Start: *start, End: *end, Step: time.Duration(*step) * time.Second}
	return fetch[T](query, func() (pmodel.Value, v1.Warnings, error) {
		return prometheusAPI.QueryRange(context.Background(), query, v1range)
	})
}

// SimpleQuery behaves like Query but returns only the results.
func SimpleQuery(query string, at *time.Time) []util.M {
	if results, _, err := Query[util.M](query, at); err == nil {
		return results
	}
	return []util.M{}
}

// SimpleQrange behaves like Qrange but returns only the results.
func SimpleQrange(query string, start *time.Time, end *time.Time, step *int) []util.M {
	if results, _, err := Qrange[util.M](query, start, end, step); err == nil {
		return results
	}
	return []util.M{}
}

// Hostnames of nodes.
func Hostnames() []string {
	now := time.Now()
	if !now.After(hostnamesFetchedAt.Add(hostnamesDuration)) {
		return hostnames
	}
	hostnamesFetchedAt = now
	results := SimpleQuery("up{job='node-exporter'}", nil)
	hostnames = make([]string, len(results))
	for i, result := range results {
		metric, _ := result["metric"].(util.M)
		hostnames[i], _ = metric["Hostname"].(string)
	}
	slices.Sort(hostnames)
	return hostnames
}

// Alerts from Prometheus.
func Alerts() (*v1.AlertsResult, error) {
	if err := newPrometheusAPI(); err != nil {
		return nil, err
	}
	result, err := prometheusAPI.Alerts(context.Background())
	if err != nil {
		return nil, err
	}
	return &result, nil
}

const hostnamesDuration = time.Minute

var hostnamesFetchedAt = time.Now().Add(-hostnamesDuration)

var hostnames = []string{}

var prometheusAPI v1.API

func newPrometheusAPI() error {
	if prometheusAPI == nil {
		api, err := client.NewPrometheusAPI()
		if err != nil {
			return err
		}
		prometheusAPI = api
	}
	return nil
}

func fetch[T any](query string, fn func() (pmodel.Value, v1.Warnings, error)) ([]T, string, error) {
	if err := newPrometheusAPI(); err != nil {
		return nil, "", err
	}
	value, warnings, err := fn()
	if err != nil {
		return nil, "", err
	}
	if len(warnings) > 0 {
		zap.S().Warn("Prometheus API warnings", "query", query, "warnings", warnings)
	}
	bytes, err := json.Marshal(value)
	if err != nil {
		return nil, "", err
	}
	results := []T{}
	if err := json.Unmarshal(bytes, &results); err != nil {
		return nil, "", err
	}
	return results, value.Type().String(), nil
}
