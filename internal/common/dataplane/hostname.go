package dataplane

import (
	"net/url"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// HostnameFromEndpoint returns the hostname from a dataplane endpoint URL (no scheme, no port).
// Examples: "https://gateway.example.com" -> "gateway.example.com"; "http://localhost:8080" -> "localhost".
func HostnameFromEndpoint(endpoint string) string {
	if endpoint == "" {
		return ""
	}

	parsedURL, err := url.Parse(endpoint)
	if err != nil {
		endpoint = strings.TrimPrefix(endpoint, "https://")
		endpoint = strings.TrimPrefix(endpoint, "http://")
		if idx := strings.Index(endpoint, ":"); idx != -1 {
			endpoint = endpoint[:idx]
		}
		return endpoint
	}

	hostname := parsedURL.Hostname()
	if hostname == "" {
		hostname = strings.TrimPrefix(parsedURL.Path, "/")
	}

	return hostname
}

// AppSubdomainLabelFromTaskID builds a stable DNS label from the serving task UUID, e.g. app-a690fa3a-907f33fd.
// Uses the first two 8-hex groups of the UUID (without hyphens) so the label stays stable across stop/start
// (same infer_serving.id).
func AppSubdomainLabelFromTaskID(id types.UUID) string {
	if id.IsEmpty() {
		return ""
	}
	s := strings.ReplaceAll(id.String(), "-", "")
	if len(s) != 32 {
		return ""
	}
	return "app-" + s[0:8] + "-" + s[8:16]
}

// AppDedicatedHostnameFQDN returns <label>.<dataplane host>, e.g. app-a690fa3a-907f33fd.dev.bjuci.com.
func AppDedicatedHostnameFQDN(taskID types.UUID, dataplaneEndpoint string) string {
	parent := HostnameFromEndpoint(dataplaneEndpoint)
	if parent == "" {
		return ""
	}
	label := AppSubdomainLabelFromTaskID(taskID)
	if label == "" {
		return ""
	}
	return label + "." + parent
}
