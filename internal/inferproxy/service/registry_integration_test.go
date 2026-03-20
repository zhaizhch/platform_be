package service

import (
	"context"
	"net"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/dataplane"
	"gitlab.bjuci.io/platform-be/internal/inferproxy/auth"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/serving"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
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

type stubOnlineInferenceForAppAuth struct {
	pb.UnimplementedOnlineInferenceServiceServer
}

func (stubOnlineInferenceForAppAuth) AuthorizeAppService(
	_ context.Context, _ *pb.AuthorizeAppServiceRequest,
) (*pb.AuthorizeAppServiceResponse, error) {
	return &pb.AuthorizeAppServiceResponse{
		Success:  true,
		AuthMode: dataplane.AppAuthModePlatform,
		UserId:   "42",
		IdentityHeaders: []*pb.HeaderValue{
			{Key: "x-platform-user-id", Value: "42"},
		},
	}, nil
}

func TestTryRegistryAuth_AppAuthorizesViaGRPC(t *testing.T) {
	const bufSize = 1024 * 1024
	lis := bufconn.Listen(bufSize)
	s := grpc.NewServer()
	pb.RegisterOnlineInferenceServiceServer(s, stubOnlineInferenceForAppAuth{})
	go func() { _ = s.Serve(lis) }()
	defer s.Stop()

	conn, err := grpc.NewClient("passthrough://bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	client := pb.NewOnlineInferenceServiceClient(conn)

	reg, err := auth.NewRegistry()
	require.NoError(t, err)
	reg.Register(auth.NewAppAuthHandler(client))
	svc := &Service{registry: reg}
	extProCtx := &ExtProcContext{
		logger: zap.NewNop().Sugar(),
		hvalue: getHandleRequestHeadersHeaderValue([]*corev3.HeaderValue{
			{Key: ":path", Value: "/apps/22222222-2222-2222-2222-222222222222/"},
			{Key: "authorization", Value: "Bearer tok"},
		}),
	}
	resp, opts := svc.tryRegistryAuth(context.Background(), extProCtx, &corev3.HeaderMap{})
	require.Nil(t, resp)
	require.NotEmpty(t, opts)
	require.True(t, extProCtx.authAlready)
	require.Equal(t, "42", extProCtx.user)
}
