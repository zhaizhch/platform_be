package clients

import (
	"context"
	"errors"
	"net"
	"testing"

	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type fakeQuotaServer struct {
	qmpb.UnimplementedQuotaManagerServiceServer
	lastRequest *qmpb.StorageQuotaUsageRequest
}

func (f *fakeQuotaServer) PutStorageQuotaUsage(_ context.Context, req *qmpb.StorageQuotaUsageRequest) (*qmpb.StorageQuotaResponse, error) {
	f.lastRequest = req
	return &qmpb.StorageQuotaResponse{}, nil
}

func resetQuotaStubs() func() {
	origGrpc := grpcNewClient
	origClient := newQuotaManagerSvcClient
	return func() {
		grpcNewClient = origGrpc
		newQuotaManagerSvcClient = origClient
	}
}

func TestNewQuotaClient_EmptyEndpoint(t *testing.T) {
	client, err := NewQuotaClient("")
	require.Error(t, err)
	require.Nil(t, client)
}

func TestNewQuotaClient_DialFailure(t *testing.T) {
	restore := resetQuotaStubs()
	defer restore()

	grpcNewClient = func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		return nil, errors.New("dial failure")
	}

	client, err := NewQuotaClient("invalid")
	require.Error(t, err)
	require.Nil(t, client)
}

func TestQuotaClient_Success(t *testing.T) {
	restore := resetQuotaStubs()
	defer restore()

	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := grpc.NewServer()
	quotaSrv := &fakeQuotaServer{}
	qmpb.RegisterQuotaManagerServiceServer(server, quotaSrv)

	go server.Serve(lis)
	t.Cleanup(func() {
		server.Stop()
		_ = lis.Close()
	})

	called := false
	newQuotaManagerSvcClient = func(conn grpc.ClientConnInterface) qmpb.QuotaManagerServiceClient {
		called = true
		return qmpb.NewQuotaManagerServiceClient(conn)
	}

	client, err := NewQuotaClient(lis.Addr().String())
	require.NoError(t, err)
	require.NotNil(t, client)
	require.True(t, called)

	req := &qmpb.StorageQuotaUsageRequest{}
	resp, err := client.PutStorageQuotaUsage(context.Background(), req)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.True(t, proto.Equal(req, quotaSrv.lastRequest))

	require.NoError(t, client.Close())
}

func TestQuotaClient_CloseNil(t *testing.T) {
	var qc *quotaClient
	require.NoError(t, qc.Close())

	qc = &quotaClient{}
	require.NoError(t, qc.Close())
}
