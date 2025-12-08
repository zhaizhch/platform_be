// Package prometheus api stuffs.
package prometheus

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/report/helper"
)

// Query calls a Prometheus query at a specific time.
func Query(query string, at *time.Time) (helper.M, error) {
	if at == nil {
		at = helper.Ptr(time.Now())
	}
	return fetch(
		"/api/v1/query",
		"query", query,
		"time", at.Format(time.RFC3339),
	)
}

// Qrange calls a Prometheus query_range at a specific time range.
func Qrange(query string, start *time.Time, end *time.Time, step *float64) (helper.M, error) {
	if end == nil {
		end = helper.Ptr(time.Now())
	}
	if start == nil {
		start = helper.Ptr(end.Add(-time.Hour))
	}
	if step == nil {
		step = helper.Ptr(10.0 * 60)
	}
	return fetch(
		"/api/v1/query_range",
		"query", query,
		"start", start.Format(time.RFC3339),
		"end", end.Format(time.RFC3339),
		"step", *step,
	)
}

// SimpleQuery behaves like Query but returns only the results.
func SimpleQuery(query string, at *time.Time) []helper.M {
	return grabResults(func() (helper.M, error) { return Query(query, at) })
}

// SimpleQrange behaves like Qrange but returns only the results.
func SimpleQrange(query string, start *time.Time, end *time.Time, step *float64) []helper.M {
	return grabResults(func() (helper.M, error) { return Qrange(query, start, end, step) })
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
		hostnames[i] = result["metric"].(helper.M)["Hostname"].(string)
	}
	slices.Sort(hostnames)
	return hostnames
}

const hostnamesDuration = time.Minute

var hostnamesFetchedAt = time.Now().Add(-hostnamesDuration)

var hostnames = []string{}

func fetch(path string, params ...any) (helper.M, error) {
	baseURL := env.GetEnvOrDefault("PROMETHEUS_BASE_URL", "http://localhost:9090")
	values := url.Values{}
	for i := 0; i < len(params); i += 2 {
		values.Add(fmt.Sprintf("%v", params[i]), fmt.Sprintf("%v", params[i+1]))
	}
	url := fmt.Sprintf("%s%s?%s", baseURL, path, values.Encode())
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			return
		}
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	m := *helper.ParseJSON(body, &helper.M{})
	if m["status"] == "error" {
		return nil, fmt.Errorf("%s", m["error"])
	}
	data, ok := m["data"].(helper.M)
	if !ok {
		return nil, fmt.Errorf("unexpected Prometheus data format")
	}
	return data, nil
}

func grabResults(fn func() (helper.M, error)) []helper.M {
	data, err := fn()
	if err != nil {
		return []helper.M{}
	}
	dataResults, ok := data["result"].([]any)
	if !ok {
		return []helper.M{}
	}
	results := make([]helper.M, len(dataResults))
	for i, result := range dataResults {
		if results[i], ok = result.(helper.M); !ok {
			return []helper.M{}
		}
	}
	return results
}
