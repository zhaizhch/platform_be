package service

import (
	"testing"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
)

func TestGetHandleRequestHeadersHeaderValue(t *testing.T) {
	tests := []struct {
		name          string
		headers       []*corev3.HeaderValue
		expectedModel string
	}{
		{
			name: "Standard path with X-Model-ID",
			headers: []*corev3.HeaderValue{
				{Key: ":path", Value: "/apps/serving/v1/chat/completions"},
				{Key: "X-Model-ID", Value: "test-model"},
			},
			expectedModel: "test-model",
		},
		{
			name: "Custom framework path",
			headers: []*corev3.HeaderValue{
				{Key: ":path", Value: "/apps/serving/custom-model/v1/predict"},
			},
			expectedModel: "custom-model",
		},
		{
			name: "Path starting with v1 should not extract model-id",
			headers: []*corev3.HeaderValue{
				{Key: ":path", Value: "/apps/serving/v1/chat/completions"},
			},
			expectedModel: "",
		},
		{
			name: "Path priority over X-Model-ID (Path first)",
			headers: []*corev3.HeaderValue{
				{Key: ":path", Value: "/apps/serving/path-model/v1/predict"},
				{Key: "X-Model-ID", Value: "header-model"},
			},
			expectedModel: "path-model",
		},
		{
			name: "Path priority over X-Model-ID (Header first)",
			headers: []*corev3.HeaderValue{
				{Key: "X-Model-ID", Value: "header-model"},
				{Key: ":path", Value: "/apps/serving/path-model/v1/predict"},
			},
			expectedModel: "path-model",
		},
		{
			name: "Standard path respects X-Model-ID",
			headers: []*corev3.HeaderValue{
				{Key: ":path", Value: "/apps/serving/v1/chat/completions"},
				{Key: "X-Model-ID", Value: "header-model"},
			},
			expectedModel: "header-model",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getHandleRequestHeadersHeaderValue(tt.headers)
			if got.ModelID != tt.expectedModel {
				t.Errorf("expected ModelID %s, got %s", tt.expectedModel, got.ModelID)
			}
		})
	}
}
