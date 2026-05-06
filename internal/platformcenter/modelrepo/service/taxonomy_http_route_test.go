package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// taxonomyRouteStub 用于断言 GET /api/v2/models/taxonomy 不会误走 GetModel（{model_id} 通配）。
type taxonomyRouteStub struct {
	pb.UnimplementedModelServiceServer
	getModelCalls atomic.Int32
}

func (s *taxonomyRouteStub) GetModel(context.Context, *pb.GetModelRequest) (*pb.GetModelResponse, error) {
	s.getModelCalls.Add(1)
	return nil, status.Errorf(codes.Internal, "unexpected: GetModel invoked for taxonomy path")
}

func (s *taxonomyRouteStub) GetModelTaxonomy(
	context.Context,
	*pb.GetModelTaxonomyRequest,
) (*pb.GetModelTaxonomyResponse, error) {
	return &pb.GetModelTaxonomyResponse{
		Categories: []*pb.ModelTaxonomyCategory{},
	}, nil
}

// TestGateway_GET_Models_Taxonomy_NotMatchedAsGetModel 回归：grpc-gateway ServeMux 须先匹配字面量 /taxonomy，
// 否则会把 taxonomy 当作 {model_id} 进入 GetModel（UUID 校验失败）。
func TestGateway_GET_Models_Taxonomy_NotMatchedAsGetModel(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	gwmux := runtime.NewServeMux()
	stub := &taxonomyRouteStub{}
	require.NoError(t, pb.RegisterModelServiceHandlerServer(ctx, gwmux, stub))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v2/models/taxonomy", http.NoBody)
	req.Header.Set("Accept", "application/json")
	gwmux.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	require.Zero(t, stub.getModelCalls.Load(), "GetModel must not run for /api/v2/models/taxonomy")
}
