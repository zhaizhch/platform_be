package service

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/inferproxy/auth"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
)

func TestExtractCookieToken(t *testing.T) {
	tests := []struct {
		name       string
		headers    []*corev3.HeaderValue
		cookieName string
		want       string
	}{
		{
			name: "cookie found",
			headers: []*corev3.HeaderValue{
				{Key: "Cookie", Value: "foo=bar; platform_session=tok123; other=val"},
			},
			cookieName: "platform_session",
			want:       "tok123",
		},
		{
			name: "cookie not found",
			headers: []*corev3.HeaderValue{
				{Key: "Cookie", Value: "foo=bar; other=val"},
			},
			cookieName: "platform_session",
			want:       "",
		},
		{
			name:       "no cookie header",
			headers:    []*corev3.HeaderValue{{Key: "Authorization", Value: "Bearer xxx"}},
			cookieName: "platform_session",
			want:       "",
		},
		{
			name: "cookie in RawValue",
			headers: []*corev3.HeaderValue{
				{Key: "cookie", RawValue: []byte("sid=abc123")},
			},
			cookieName: "sid",
			want:       "abc123",
		},
		{
			name: "single cookie",
			headers: []*corev3.HeaderValue{
				{Key: "Cookie", Value: "platform_session=onlyone"},
			},
			cookieName: "platform_session",
			want:       "onlyone",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hm := &corev3.HeaderMap{Headers: tt.headers}
			got := extractCookieToken(hm, tt.cookieName)
			if got != tt.want {
				t.Errorf("extractCookieToken() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAuthResultToHeaderOptions(t *testing.T) {
	result := &auth.Result{
		Success: true,
		User:    "42",
		Headers: []*auth.HeaderKV{
			{Key: "x-platform-user-id", Value: "42"},
			{Key: "x-platform-project-id", Value: "proj-1"},
		},
	}

	opts := authResultToHeaderOptions(result)
	if len(opts) != 2 {
		t.Fatalf("expected 2 header options, got %d", len(opts))
	}

	if opts[0].Header.Key != "x-platform-user-id" || string(opts[0].Header.RawValue) != "42" {
		t.Errorf("unexpected first header: %+v", opts[0].Header)
	}
	if opts[1].Header.Key != "x-platform-project-id" || string(opts[1].Header.RawValue) != "proj-1" {
		t.Errorf("unexpected second header: %+v", opts[1].Header)
	}
}

func TestAuthResultToHeaderOptions_Empty(t *testing.T) {
	result := &auth.Result{Success: true}
	opts := authResultToHeaderOptions(result)
	if opts != nil {
		t.Errorf("expected nil for empty headers, got %v", opts)
	}
}
